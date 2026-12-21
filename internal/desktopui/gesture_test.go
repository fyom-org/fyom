package desktopui

import (
	"math"
	"testing"
)

func TestGestureSideSplitsTheStage(t *testing.T) {
	for _, tc := range []struct {
		x     float32
		width float32
		want  string
	}{
		{0, 1100, "left"},
		{549, 1100, "left"},
		{550, 1100, "right"},
		{1099, 1100, "right"},
		{100, 0, "right"},
	} {
		if got := gestureSide(tc.x, tc.width); got != tc.want {
			t.Errorf("gestureSide(%v, %v) = %q, want %q", tc.x, tc.width, got, tc.want)
		}
	}
}

func TestIsHorizontalSwipe(t *testing.T) {
	for _, tc := range []struct {
		dx, dy float32
		want   bool
	}{
		{100, 10, true},
		{-100, 90, true},
		{10, 100, false},
		{-10, -100, false},
		{40, 40, false},
	} {
		if got := isHorizontalSwipe(0, 0, tc.dx, tc.dy); got != tc.want {
			t.Errorf("isHorizontalSwipe(dx=%v, dy=%v) = %v, want %v", tc.dx, tc.dy, got, tc.want)
		}
	}
}

func TestSeekForDrag(t *testing.T) {
	for _, tc := range []struct {
		name     string
		start    float64
		dx       float32
		width    float32
		duration float64
		want     float64
	}{
		{"half a 60-second clip right", 10, 500, 1000, 60, 40},
		{"half a 60-second clip left", 40, -500, 1000, 60, 10},
		{"clamped at the end", 590, 500, 1000, 600, 600},
		{"clamped at zero", 10, -500, 1000, 60, 0},
		{"long content sweeps at most 600s", 0, 1000, 1000, 7200, 600},
		{"no width", 12, 500, 0, 60, 12},
		{"no duration", 12, 500, 1000, 0, 12},
	} {
		if got := seekForDrag(tc.start, 0, tc.dx, tc.width, tc.duration); got != tc.want {
			t.Errorf("%s: seekForDrag = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestVolumeForDrag(t *testing.T) {
	for _, tc := range []struct {
		start, want float64
		dy          float32
	}{
		{50, 100, -80},
		{50, 0, 80},
		{50, 100, -160},
		{90, 100, -160},
		{10, 0, 160},
		{50, 50, 0},
	} {
		if got := volumeForDrag(tc.start, 0, tc.dy); got != tc.want {
			t.Errorf("volumeForDrag(%v, dy=%v) = %v, want %v", tc.start, tc.dy, got, tc.want)
		}
	}
}

func TestBrightnessForDrag(t *testing.T) {
	for _, tc := range []struct {
		start, want float64
		dy          float32
	}{
		{1, 0.5, 80},
		{1, minBrightness, 160},
		{0.15, 1, -160},
		{0.6, minBrightness, 160},
		{1, 1, -160},
	} {
		got := brightnessForDrag(tc.start, 0, tc.dy)
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("brightnessForDrag(%v, dy=%v) = %v, want %v", tc.start, tc.dy, got, tc.want)
		}
	}
}
