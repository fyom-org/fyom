//go:build desktop && !server

package main

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain runs the tests inside a MyGo app on a fake desktop, so they
// need no display server.
func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func TestCloseToTrayHidesWindowAndLetsQuitThrough(t *testing.T) {
	win := mygo.NewWindow(mygo.WindowOptions{Title: "fyom"})
	bindCloseToTray(win)
	win.Show()
	require.True(t, win.IsVisible())

	win.Close()
	require.False(t, win.IsDestroyed(), "closing the window must keep it")
	require.False(t, win.IsVisible(), "closing the window must hide it")

	// OnWillQuit runs only once every window has closed. Preventing it
	// there keeps the event loop running for the other tests.
	willQuit := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	t.Cleanup(mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		e.PreventDefault()
		willQuit <- struct{}{}
	}))
	t.Cleanup(mygo.App.OnQuitCanceled(func() { canceled <- struct{}{} }))

	mygo.App.Quit()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("quit sequence did not finish")
	}
	assert.Len(t, willQuit, 1, "the window canceled the quit")
	assert.True(t, win.IsDestroyed(), "quitting must close the window")
}
