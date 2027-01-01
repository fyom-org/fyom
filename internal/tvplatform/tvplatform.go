// Package tvplatform tells whether the app runs on a television and
// carries the media keys of its remote. Android hands those keys to the
// active media session rather than to the window, so they need native code.
package tvplatform

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/egoist/mygo"
)

const pluginID = "fyomtv"

// IsTV reports whether the device is a television or a set-top box. It is
// false where the app has no such native code (iOS and desktops).
func IsTV(ctx context.Context) bool {
	native := mygo.Native(pluginID)
	if !native.Available() {
		return false
	}
	var reply struct {
		TV bool `json:"tv"`
	}
	if err := native.Call(ctx, "isTV", nil, &reply); err != nil {
		log.Printf("detect television: %v", err)
		return false
	}
	return reply.TV
}

// call is a method of the native code waiting for its turn.
type call struct {
	method string
	args   map[string]any
}

// MediaSession is the system's media session while a video plays: the
// remote's media keys reach the player through it.
type MediaSession struct {
	calls chan call
	off   func()
}

// NewMediaSession returns a session that starts with Start.
func NewMediaSession() *MediaSession {
	s := &MediaSession{calls: make(chan call, 16)}
	// One goroutine keeps the calls in order without holding the UI.
	go func() {
		for c := range s.calls {
			if err := mygo.Native(pluginID).Call(context.Background(), c.method, c.args, nil); err != nil {
				log.Printf("media session %s: %v", c.method, err)
			}
		}
	}()
	return s
}

// Start makes the session active for a video; command runs on the main
// thread with "play", "pause", "stop", "next", "forward" or "rewind".
func (s *MediaSession) Start(title string, command func(name string)) {
	s.unlisten()
	s.off = mygo.Native(pluginID).On("command", func(data []byte) {
		var event struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(data, &event); err != nil {
			log.Printf("media session command: %v", err)
			return
		}
		command(event.Name)
	})
	s.calls <- call{"start", map[string]any{"title": title}}
}

// Update tells the system whether the video plays and where it is.
func (s *MediaSession) Update(playing bool, position time.Duration) {
	s.calls <- call{"update", map[string]any{"playing": playing, "position": position.Milliseconds()}}
}

// Stop ends the session as the player closes.
func (s *MediaSession) Stop() {
	s.unlisten()
	s.calls <- call{"stop", nil}
}

func (s *MediaSession) unlisten() {
	if s.off != nil {
		s.off()
		s.off = nil
	}
}
