package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"sync"
	"time"
)

const sampleInterval = time.Second

//go:embed index.html
var indexHTMLFile string

type Adapter struct {
	ID                string `json:"id"`
	Index             uint32 `json:"index"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	IsUp              bool   `json:"isUp"`
	IsPhysical        bool   `json:"isPhysical"`
	ReceiveLinkSpeed  uint64 `json:"receiveLinkSpeed"`
	TransmitLinkSpeed uint64 `json:"transmitLinkSpeed"`
	InOctets          uint64 `json:"-"`
	OutOctets         uint64 `json:"-"`
}

type AdapterProvider interface {
	ListAdapters() ([]Adapter, error)
}

type AdapterMetric struct {
	Adapter             Adapter `json:"adapter"`
	ReceiveBytesPerSec  float64 `json:"receiveBytesPerSec"`
	TransmitBytesPerSec float64 `json:"transmitBytesPerSec"`
	Ready               bool    `json:"ready"`
}

type MeterState struct {
	SampledAt time.Time       `json:"sampledAt"`
	Adapters  []AdapterMetric `json:"adapters"`
	Error     string          `json:"error,omitempty"`
}

type Sampler struct {
	provider AdapterProvider
	mu       sync.RWMutex
	previous map[string]Adapter
	lastTime time.Time
	state    MeterState
}

func NewSampler(provider AdapterProvider) *Sampler {
	return &Sampler{provider: provider, previous: make(map[string]Adapter)}
}

func (s *Sampler) Sample(now time.Time) error {
	adapters, err := s.provider.ListAdapters()
	if err != nil {
		s.mu.Lock()
		s.previous = make(map[string]Adapter)
		s.lastTime = time.Time{}
		s.state = MeterState{SampledAt: now.UTC(), Error: err.Error()}
		s.mu.Unlock()
		return err
	}

	sort.SliceStable(adapters, func(i, j int) bool {
		if adapters[i].IsPhysical != adapters[j].IsPhysical {
			return adapters[i].IsPhysical
		}
		if adapters[i].IsUp != adapters[j].IsUp {
			return adapters[i].IsUp
		}
		return adapters[i].Description < adapters[j].Description
	})

	s.mu.Lock()
	defer s.mu.Unlock()

	elapsed := now.Sub(s.lastTime)
	metrics := make([]AdapterMetric, 0, len(adapters))
	current := make(map[string]Adapter, len(adapters))
	for _, adapter := range adapters {
		key := adapterKey(adapter)
		metric := AdapterMetric{Adapter: adapter}
		if previous, ok := s.previous[key]; ok {
			metric.ReceiveBytesPerSec, metric.TransmitBytesPerSec, metric.Ready = CalculateRates(previous, adapter, elapsed)
		}
		metrics = append(metrics, metric)
		current[key] = adapter
	}
	s.previous = current
	s.lastTime = now
	s.state = MeterState{SampledAt: now.UTC(), Adapters: metrics}
	return nil
}

func adapterKey(adapter Adapter) string {
	if adapter.ID != "" {
		return adapter.ID
	}
	return fmt.Sprintf("index:%d", adapter.Index)
}

func CalculateRates(previous, current Adapter, elapsed time.Duration) (receiveBytesPerSec, transmitBytesPerSec float64, ready bool) {
	if elapsed <= 0 || !previous.IsUp || !current.IsUp || adapterKey(previous) != adapterKey(current) ||
		current.InOctets < previous.InOctets || current.OutOctets < previous.OutOctets {
		return 0, 0, false
	}
	seconds := elapsed.Seconds()
	return float64(current.InOctets-previous.InOctets) / seconds,
		float64(current.OutOctets-previous.OutOctets) / seconds, true
}

func UtilizationPercent(receiveBytesPerSec, transmitBytesPerSec float64, receiveLimitBps, transmitLimitBps uint64) (float64, bool) {
	var percent float64
	known := false
	if receiveLimitBps > 0 {
		percent = math.Max(percent, receiveBytesPerSec*8/float64(receiveLimitBps)*100)
		known = true
	}
	if transmitLimitBps > 0 {
		percent = math.Max(percent, transmitBytesPerSec*8/float64(transmitLimitBps)*100)
		known = true
	}
	return percent, known
}

func (s *Sampler) Snapshot() MeterState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state := s.state
	state.Adapters = append([]AdapterMetric(nil), s.state.Adapters...)
	return state
}

func (s *Sampler) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = sampleInterval
	}
	_ = s.Sample(time.Now())
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			_ = s.Sample(now)
		}
	}
}

func newHTTPHandler(sampler *Sampler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(indexHTMLFile))
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(sampler.Snapshot())
	})
	return mux
}

func main() {
	sampler := NewSampler(newPlatformAdapterProvider())
	if err := runWidget(sampler); err != nil {
		log.Fatal(err)
	}
}

func openBrowser(address string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		command = exec.Command("open", address)
	default:
		command = exec.Command("xdg-open", address)
	}
	return command.Start()
}

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>GoMon bandwidth meter</title>
<style>
:root{color-scheme:dark;font-family:Inter,Segoe UI,system-ui,sans-serif;background:#101512;color:#e8f0eb}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:radial-gradient(ellipse at 50% 0,#1c3125,#101512 65%)}main{width:min(720px,100%);background:#17201a;border:1px solid #304136;border-radius:20px;padding:28px;box-shadow:0 24px 80px #0006}h1{font-size:1.55rem;margin:0 0 6px}.subtle{color:#a7b5aa;font-size:.92rem}.layout{display:grid;grid-template-columns:150px 1fr;gap:30px;align-items:center;margin-top:24px}.meter-wrap{display:flex;justify-content:center}.meter{height:310px;width:86px;position:relative;border:2px solid #657267;border-radius:18px;overflow:hidden;background:#27322b;box-shadow:inset 0 0 14px #0009}.fill{position:absolute;bottom:0;left:0;right:0;height:0%;background:linear-gradient(to top,#ed4242 0%,#ed9142 48%,#e0db52 73%,#42d77d 100%);transition:height .45s ease}.scale{position:absolute;inset:0;display:flex;flex-direction:column;justify-content:space-between;align-items:center;padding:7px 0;font-size:.7rem;font-weight:700;text-shadow:0 1px 3px #000}.percent{font-size:2rem;font-weight:750;margin:0 0 5px}.state{min-height:1.4em;color:#a7b5aa}.rates{display:grid;grid-template-columns:1fr 1fr;gap:12px;margin:18px 0}.rate{background:#202b23;border:1px solid #35443a;border-radius:12px;padding:14px}.rate span,.label{display:block;color:#a7b5aa;font-size:.8rem;margin-bottom:6px}.rate strong{font-size:1.05rem}.controls{display:grid;grid-template-columns:1fr 1fr;gap:12px}.control{display:flex;flex-direction:column;gap:6px}.control select,.control input{width:100%;border:1px solid #526155;border-radius:8px;background:#131a15;color:#eff8f1;padding:10px;font:inherit}.note{font-size:.77rem;line-height:1.45;color:#9eaca1;margin:14px 0 0}.error{color:#ff9797}.over{color:#ff9b72}@media(max-width:560px){main{padding:20px}.layout{grid-template-columns:100px 1fr;gap:18px}.meter{height:270px;width:68px}.rates,.controls{grid-template-columns:1fr}}
</style>
</head>
<body><main>
<h1>Network bandwidth</h1><div class="subtle">Live traffic as a share of your configured connection limits</div>
<div class="layout">
<div class="meter-wrap"><div class="meter" role="meter" aria-label="Network bandwidth used" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><div class="fill" id="fill"></div><div class="scale"><span>100%</span><span>50%</span><span>0%</span></div></div></div>
<section><div class="percent" id="percent">Waiting…</div><div class="state" id="status">Reading network adapter counters</div>
<div class="rates"><div class="rate"><span>Download</span><strong id="download">—</strong></div><div class="rate"><span>Upload</span><strong id="upload">—</strong></div></div>
<div class="controls"><label class="control"><span class="label">Network adapter</span><select id="adapter"><option value="">Waiting for adapters…</option></select></label><label class="control"><span class="label">Download limit (Mbps)</span><input id="downloadLimit" type="number" min="0" step="0.1" placeholder="Set your limit"></label><label class="control"><span class="label">Upload limit (Mbps)</span><input id="uploadLimit" type="number" min="0" step="0.1" placeholder="Set your limit"></label></div>
</section></div>
<p class="note">The meter uses the higher of download and upload utilization. Detected link speeds are device link rates, not your internet plan speed; enter your actual plan limits above for a meaningful percentage. Limits are saved in this browser.</p>
</main>
<script>
(function(){
var selectedId="",adapterSelect=document.getElementById("adapter"),downloadLimit=document.getElementById("downloadLimit"),uploadLimit=document.getElementById("uploadLimit"),limits={};
try{limits=JSON.parse(localStorage.getItem("gomon-limits")||"{}");}catch(e){limits={};}
function mbps(bps){return bps>0?bps/1000000:null;}
function saveLimits(){if(selectedId){limits[selectedId]={download:downloadLimit.value,upload:uploadLimit.value};}try{localStorage.setItem("gomon-limits",JSON.stringify(limits));}catch(e){}}
function setInputs(adapter){var saved=limits[adapter.id]||{},down=mbps(adapter.receiveLinkSpeed),up=mbps(adapter.transmitLinkSpeed);downloadLimit.value=saved.download!==undefined?saved.download:(down===null?"":down.toFixed(2));uploadLimit.value=saved.upload!==undefined?saved.upload:(up===null?"":up.toFixed(2));}
function formatRate(bytes){var bits=bytes*8;if(bits>=1000000000){return(bits/1000000000).toFixed(2)+" Gbps";}if(bits>=1000000){return(bits/1000000).toFixed(2)+" Mbps";}if(bits>=1000){return(bits/1000).toFixed(1)+" Kbps";}return bits.toFixed(0)+" bps";}
function update(state){
var adapters=state.adapters||[],old=selectedId||adapterSelect.value;adapterSelect.replaceChildren();
adapters.forEach(function(entry){var option=document.createElement("option");option.value=entry.adapter.id;option.textContent=entry.adapter.description||entry.adapter.name||("Adapter "+entry.adapter.index);adapterSelect.appendChild(option);});
if(adapters.length===0){var empty=document.createElement("option");empty.value="";empty.textContent="No network adapters";adapterSelect.appendChild(empty);var emptyStatus=document.getElementById("status");emptyStatus.textContent=state.error||"No network adapters found";emptyStatus.className=state.error?"state error":"state";return;}
var chosen=adapters.find(function(entry){return entry.adapter.id===old;})||adapters[0];selectedId=chosen.adapter.id;adapterSelect.value=selectedId;if(adapterSelect.dataset.selected!==selectedId){setInputs(chosen.adapter);adapterSelect.dataset.selected=selectedId;}
var metric=chosen,status=document.getElementById("status");status.className="state";if(state.error){status.textContent=state.error;status.className="state error";}else if(!metric.adapter.isUp){status.textContent="Adapter is disconnected";}else if(!metric.ready){status.textContent="Collecting the first counter sample…";}else{status.textContent=metric.adapter.description||"Adapter active";}
document.getElementById("download").textContent=metric.ready?formatRate(metric.receiveBytesPerSec):"—";document.getElementById("upload").textContent=metric.ready?formatRate(metric.transmitBytesPerSec):"—";
var downLimit=parseFloat(downloadLimit.value)*1000000,upLimit=parseFloat(uploadLimit.value)*1000000,receiveLimit=Number.isFinite(downLimit)&&downLimit>0?downLimit:0,transmitLimit=Number.isFinite(upLimit)&&upLimit>0?upLimit:0,percent=0,known=false;
if(receiveLimit>0){percent=Math.max(percent,metric.receiveBytesPerSec*8/receiveLimit*100);known=true;}if(transmitLimit>0){percent=Math.max(percent,metric.transmitBytesPerSec*8/transmitLimit*100);known=true;}
var percentText=document.getElementById("percent"),fill=document.getElementById("fill"),meter=document.querySelector(".meter");
if(!metric.ready){percentText.textContent="Waiting…";fill.style.height="0%";meter.setAttribute("aria-valuenow","0");}else if(!known){percentText.textContent="Set a limit";fill.style.height="0%";meter.setAttribute("aria-valuenow","0");}else{percentText.textContent=percent.toFixed(1)+"%";percentText.className="percent"+(percent>100?" over":"");fill.style.height=Math.min(100,Math.max(0,percent))+"%";meter.setAttribute("aria-valuenow",String(Math.min(100,Math.max(0,percent))));if(percent>100){status.textContent="Above configured limit";status.className="state over";}}
}
adapterSelect.addEventListener("change",function(){selectedId=adapterSelect.value;adapterSelect.dataset.selected="";});downloadLimit.addEventListener("input",saveLimits);uploadLimit.addEventListener("input",saveLimits);
function load(){fetch("/api/state").then(function(response){if(!response.ok){throw new Error("Meter server returned "+response.status);}return response.json();}).then(update).catch(function(error){var status=document.getElementById("status");status.textContent=error.message;status.className="state error";});}
load();setInterval(load,1000);
})();
</script></body></html>`
