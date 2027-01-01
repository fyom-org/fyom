// Package main is the client-only mobile entry point for fyom.
//
// Phones are LAN clients of saved fyom servers: this binary imports only
// the shared native client UI and its discovery/client dependencies. It
// deliberately does not import the server runtime or embedded web assets,
// so those stay out of the Android and iOS packages.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/desktopui"
	"github.com/fyom-org/fyom/internal/tvplatform"
)

func main() {
	mygo.App.WhenReady(func() {
		dataDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Printf("resolve user data directory: %v", err)
			dataDir = "."
		}
		opts := desktopui.LANOptions{
			Servers:     desktopui.NewFileServerStore(dataDir),
			Tokens:      desktopui.NewSecretsTokenStoreIn(dataDir),
			Preferences: desktopui.NewUserPreferencesStore(),
		}
		if tvplatform.IsTV(context.Background()) {
			opts.TV = true
			opts.MediaSession = tvplatform.NewMediaSession()
		}
		lan := desktopui.NewLAN(opts)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "fyom",
			Width:     1280,
			Height:    800,
			MinWidth:  360,
			MinHeight: 480,
			StateKey:  "fyom-main",
			Content:   ui.View(lan.View),
		})
		lan.BindWindow(win)
	})

	log.Print("fyom mobile started (LAN client)")
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "fyom mobile error: %v\n", err)
		os.Exit(1)
	}
}
