package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestProfilePasswordFieldsShowHints(t *testing.T) {
	app := NewApp(&fakeAPI{}, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 900)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Change password")
	settle(tt, 20)
	for _, label := range []string{"Current password", "New password", "Confirm new password"} {
		for range 12 {
			if tt.HasText(label) {
				break
			}
			tt.Scroll(ui.Point{X: 600, Y: 500}, 0, 400)
			settle(tt, 2)
		}
		if !tt.HasText(label) {
			t.Fatalf("%q is not visible on the password form; texts=%q", label, tt.Texts())
		}
	}
}
