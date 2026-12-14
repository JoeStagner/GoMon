package main

import (
	"image/color"
	"testing"
)

func TestRenderIconMeterColorsMatchUtilizationScale(t *testing.T) {
	icon := renderIcon(256)
	tests := []struct {
		name string
		y    int
		want color.RGBA
	}{
		{name: "100 percent at top is red", y: 54, want: color.RGBA{R: 224, G: 62, B: 67, A: 255}},
		{name: "0 percent at bottom is green", y: 208, want: color.RGBA{R: 52, G: 211, B: 153, A: 255}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := icon.RGBAAt(128, test.y); got != test.want {
				t.Errorf("rendered meter color at y=%d = %v, want %v", test.y, got, test.want)
			}
		})
	}
}
