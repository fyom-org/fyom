package desktopui

import (
	"testing"

	"github.com/fyom-org/fyom/internal/client"
)

func TestShowIDOfEpisode(t *testing.T) {
	cases := []struct {
		name string
		item *client.MediaItem
		want string
	}{
		{"nil", nil, ""},
		{"parent id", &client.MediaItem{Type: "episode", ParentID: "p", ShowID: "s"}, "p"},
		{"show id fallback", &client.MediaItem{Type: "episode", ShowID: "s"}, "s"},
		{"neither", &client.MediaItem{Type: "episode"}, ""},
	}
	for _, c := range cases {
		if got := showIDOf(c.item); got != c.want {
			t.Errorf("%s: showIDOf = %q, want %q", c.name, got, c.want)
		}
	}
}
