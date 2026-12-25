package desktopui

import (
	"math"
	"time"
)

// Touch gesture geometry, mirroring the web player
// (frontend/src/lib/player/gestures.ts): horizontal drags seek, while
// vertical drags on the left half dim the picture and on the right
// half change the volume.
const (
	// dragRangePx is the vertical travel that spans the full volume or
	// brightness range.
	dragRangePx = 160
	// minBrightness is the darkest the dimming overlay gets.
	minBrightness = 0.15
	// seekSweepSeconds caps how much media time a full-width sweep
	// covers, so long content stays adjustable.
	seekSweepSeconds = 600
	// gestureEdgeDIP is the strip along the screen's edges where the
	// system's own gestures start; the stage leaves drags there alone so
	// a swipe seeks instead of going back or home.
	gestureEdgeDIP = 24
	// doubleTapWindow is how soon a second tap toggles playback while
	// the player fills the screen; the first one only reveals the
	// controls.
	doubleTapWindow = 300 * time.Millisecond
)

// nearStageEdge reports whether p sits in the strip the system's
// gestures start in.
func nearStageEdge(p pointXY, width, height float32) bool {
	return p.X < gestureEdgeDIP || p.X > width-gestureEdgeDIP ||
		p.Y < gestureEdgeDIP || p.Y > height-gestureEdgeDIP
}

// tapAction is what a tap on the stage does when released.
type tapAction int

const (
	// tapTogglePlay pauses or resumes playback.
	tapTogglePlay tapAction = iota
	// tapRevealControls brings the chrome back, leaving playback alone.
	tapRevealControls
)

// stageTapAction decides what a tap does: in fullscreen the first one
// reveals the controls and a quick second one toggles playback, while
// outside it toggles at once. sinceLast is negative when no tap came
// before.
func stageTapAction(fullscreen bool, sinceLast time.Duration) tapAction {
	if !fullscreen {
		return tapTogglePlay
	}
	if sinceLast >= 0 && sinceLast < doubleTapWindow {
		return tapTogglePlay
	}
	return tapRevealControls
}

// gestureSide reports which half of a width-wide stage x falls in.
func gestureSide(x, width float32) string {
	if x < width/2 {
		return "left"
	}
	return "right"
}

// stageGesture is one press on the player stage, from press to release.
type stageGesture struct {
	active bool
	touch  bool
	mode   string // pending, seek, left, right, speed, none
	start  pointXY
	width  float32
	height float32
	// edge marks a touch that began in a system gesture strip, and
	// suppressTap keeps its release from toggling playback.
	edge            bool
	suppressTap     bool
	side            string
	startVolume     float64
	startBrightness float64
	startSeconds    float64
	duration        float64
	target          float64
}

// pointXY is a point in DIPs, local to the gesture code so it does not
// depend on the widget package's Point.
type pointXY struct{ X, Y float32 }

// isHorizontalSwipe reports whether a drag moved further horizontally
// than vertically.
func isHorizontalSwipe(startX, startY, x, y float32) bool {
	return math.Abs(float64(x-startX)) > math.Abs(float64(y-startY))
}

// seekForDrag maps a horizontal drag to a target time. Sweeping the
// full width moves by the whole duration, capped at seekSweepSeconds.
func seekForDrag(startSeconds float64, startX, x, width float32, durationSeconds float64) float64 {
	if width <= 0 || durationSeconds <= 0 {
		return startSeconds
	}
	offset := float64(x-startX) / float64(width) * math.Min(durationSeconds, seekSweepSeconds)
	return min(durationSeconds, max(0, startSeconds+offset))
}

// volumeForDrag maps a vertical drag to a volume percentage: dragRangePx
// of travel spans 0–100.
func volumeForDrag(startVolume float64, startY, y float32) float64 {
	v := startVolume + float64(startY-y)/dragRangePx*100
	return min(100, max(0, v))
}

// volumeForWheel maps vertical wheel or touchpad scrolling to a volume
// percentage. Each 40 DIPs (one typical wheel notch) changes it by 5.
func volumeForWheel(startVolume float64, dy float32) float64 {
	return min(100, max(0, startVolume-float64(dy)/40*5))
}

// brightnessForDrag maps a vertical drag to brightness in
// [minBrightness, 1], where 1 means no dimming.
func brightnessForDrag(startBrightness float64, startY, y float32) float64 {
	b := startBrightness + float64(startY-y)/dragRangePx
	return min(1, max(minBrightness, b))
}
