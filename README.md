# GoMon

GoMon is a Windows desktop widget for monitoring network bandwidth, CPU, memory, and disk activity.

The legacy HTTP handler serves `index.html`, embedded into the Go binary at build time. The desktop widget uses its native Windows interface.

## Build the Windows executable with its icon

The checked-in `rsrc_windows_amd64.syso` embeds `GoMon.ico` in Windows amd64 builds. Regenerate the icon and resource after changing the icon design:

```powershell
go run ./cmd/icon-gen -output GoMon.ico
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico GoMon.ico -o rsrc_windows_amd64.syso
go build -ldflags="-H windowsgui" -o GoMon.exe .
```

The window loads that embedded icon for its title bar and taskbar. Without the icon resource, Windows uses the default application icon.