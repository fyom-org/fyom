package desktopui

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// waitForPosterBoxes pumps frames until the asynchronously fetched
// poster shows up: frames alone do not wait for the fetch goroutine.
func waitForPosterBoxes(t *testing.T, tt *ui.Tester, want int) []image.Rectangle {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var boxes []image.Rectangle
	for time.Now().Before(deadline) {
		boxes = posterBoxes(tt.Image())
		if len(boxes) >= want {
			return boxes
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	return boxes
}

// posterBoxes returns the bounding boxes of the blue components drawn
// by a solid poster, one per poster card.
func posterBoxes(img *image.RGBA) []image.Rectangle {
	isBlue := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.B > 200 && c.R < 40 && c.G < 40
	}
	seen := make(map[[2]int]bool)
	var boxes []image.Rectangle
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if !isBlue(x, y) || seen[[2]int{x, y}] {
				continue
			}
			stack := [][2]int{{x, y}}
			seen[[2]int{x, y}] = true
			n := 0
			minX, minY, maxX, maxY := x, y, x, y
			for len(stack) > 0 {
				p := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				n++
				minX, minY = min(minX, p[0]), min(minY, p[1])
				maxX, maxY = max(maxX, p[0]), max(maxY, p[1])
				for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					q := [2]int{p[0] + d[0], p[1] + d[1]}
					if q[0] < 0 || q[1] < 0 || q[0] >= img.Rect.Dx() || q[1] >= img.Rect.Dy() {
						continue
					}
					if isBlue(q[0], q[1]) && !seen[q] {
						seen[q] = true
						stack = append(stack, q)
					}
				}
			}
			if n > 2000 {
				boxes = append(boxes, image.Rect(minX, minY, maxX+1, maxY+1))
			}
		}
	}
	return boxes
}

// A poster card fills its grid cell instead of shrinking to the title
// text's width (the alpha-10 regression came back with posterFill).
func TestGridPosterCardsFillTheirCell(t *testing.T) {
	blue := solidPNG(t, 32, 48, color.RGBA{B: 255, A: 255})
	for _, tc := range []struct {
		name string
		w, h float32
	}{
		{"desktop", 1000, 760},
		{"phone", 390, 844},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAPI{
				fetchBytes: func(string) ([]byte, error) { return blue, nil },
				items: []client.MediaItem{
					{ID: "m1", Type: "movie", Title: "Film One", PosterURL: new("/poster/m1")},
					{ID: "m2", Type: "movie", Title: "A Much Longer Film Title", PosterURL: new("/poster/m2")},
				},
			}
			app := NewApp(fake, &MemoryTokenStore{})
			tt := ui.NewTester(app.View, tc.w, tc.h)
			loginAs(t, tt, "alice", "secret")
			app.router.Push("/library")
			waitForText(t, tt, "Film One")
			settle(tt, 60)

			boxes := waitForPosterBoxes(t, tt, 2)
			if len(boxes) < 2 {
				t.Fatalf("poster boxes = %v, want at least 2", boxes)
			}
			for _, b := range boxes {
				if b.Dx() < 110 {
					t.Errorf("poster width = %d, want >= 110 (squeezed to the title?)", b.Dx())
				}
				if ratio := float64(b.Dy()) / float64(b.Dx()); math.Abs(ratio-1.5) > 0.15 {
					t.Errorf("poster %v has aspect %.2f, want 2:3", b, ratio)
				}
			}
		})
	}
}
