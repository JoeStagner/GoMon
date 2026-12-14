package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
)

const iconCanvasSize = 256

var iconSizes = [...]int{16, 32, 48, 64, 128, 256}

func main() {
	output := flag.String("output", "GoMon.ico", "output icon file")
	flag.Parse()
	if err := writeIcon(*output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeIcon(path string) error {
	frames := make([][]byte, 0, len(iconSizes))
	for _, size := range iconSizes {
		var frame bytes.Buffer
		if err := png.Encode(&frame, renderIcon(size)); err != nil {
			return fmt.Errorf("encode %dpx icon: %w", size, err)
		}
		frames = append(frames, frame.Bytes())
	}

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create icon: %w", err)
	}
	defer file.Close()

	if err := binary.Write(file, binary.LittleEndian, uint16(0)); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint16(1)); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint16(len(frames))); err != nil {
		return err
	}

	offset := uint32(6 + 16*len(frames))
	for index, frame := range frames {
		size := iconSizes[index]
		width, height := byte(size), byte(size)
		if size == 256 {
			width, height = 0, 0
		}
		entry := [16]byte{width, height, 0, 0}
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(frame)))
		binary.LittleEndian.PutUint32(entry[12:16], offset)
		if _, err := file.Write(entry[:]); err != nil {
			return err
		}
		offset += uint32(len(frame))
	}
	for _, frame := range frames {
		if _, err := file.Write(frame); err != nil {
			return err
		}
	}
	return nil
}

func renderIcon(size int) *image.RGBA {
	icon := image.NewRGBA(image.Rect(0, 0, size, size))
	fillRoundedRect(icon, 8, 8, 240, 240, 60, color.RGBA{R: 75, G: 112, B: 108, A: 255})
	fillRoundedRect(icon, 14, 14, 228, 228, 54, color.RGBA{R: 18, G: 39, B: 43, A: 255})
	fillRoundedRect(icon, 72, 28, 112, 200, 26, color.RGBA{R: 37, G: 65, B: 68, A: 255})

	colors := [...]color.RGBA{
		{R: 224, G: 62, B: 67, A: 255},
		{R: 244, G: 91, B: 62, A: 255},
		{R: 248, G: 139, B: 56, A: 255},
		{R: 244, G: 181, B: 54, A: 255},
		{R: 218, G: 211, B: 62, A: 255},
		{R: 168, G: 220, B: 78, A: 255},
		{R: 101, G: 220, B: 116, A: 255},
		{R: 52, G: 211, B: 153, A: 255},
	}
	for index, shade := range colors {
		top := 46 + index*22
		fillRoundedRect(icon, 101, top, 54, 17, 7, shade)
	}
	return icon
}

func fillRoundedRect(icon *image.RGBA, x, y, width, height, radius int, shade color.RGBA) {
	for pixelY := 0; pixelY < icon.Bounds().Dy(); pixelY++ {
		logicalY := (float64(pixelY) + 0.5) * iconCanvasSize / float64(icon.Bounds().Dy())
		for pixelX := 0; pixelX < icon.Bounds().Dx(); pixelX++ {
			logicalX := (float64(pixelX) + 0.5) * iconCanvasSize / float64(icon.Bounds().Dx())
			if insideRoundedRect(logicalX, logicalY, x, y, width, height, radius) {
				icon.SetRGBA(pixelX, pixelY, shade)
			}
		}
	}
}

func insideRoundedRect(px, py float64, x, y, width, height, radius int) bool {
	left, top := float64(x), float64(y)
	right, bottom := left+float64(width), top+float64(height)
	if px < left || px >= right || py < top || py >= bottom {
		return false
	}
	centerX := clamp(px, left+float64(radius), right-float64(radius))
	centerY := clamp(py, top+float64(radius), bottom-float64(radius))
	deltaX, deltaY := px-centerX, py-centerY
	return deltaX*deltaX+deltaY*deltaY <= float64(radius*radius)
}

func clamp(value, minimum, maximum float64) float64 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
