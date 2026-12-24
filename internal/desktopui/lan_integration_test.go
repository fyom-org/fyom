package desktopui

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/app"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
)

// TestLANClientPlaysAndLoadsSubtitlesOverHTTP runs the LAN client
// against a real HTTP server: sign-in, stream over Range, and an
// external subtitle fetched with the session token.
func TestLANClientPlaysAndLoadsSubtitlesOverHTTP(t *testing.T) {
	requireEmbeddedPlayer(t)
	ctx := context.Background()

	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=6:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6",
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}
	srt := filepath.Join(dir, "clip.en.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:00,000 --> 00:00:03,000\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rt, err := app.NewDesktopRuntime(ctx, filepath.Join(t.TempDir(), "lan.db"), "", "")
	if err != nil {
		t.Skipf("desktop runtime: %v", err)
	}
	if err := rt.Startup(ctx); err != nil {
		t.Skipf("desktop startup: %v", err)
	}
	defer func() { _ = rt.Shutdown(ctx) }()

	libRepo := repository.NewLibraryRepository(rt.DB())
	if err := libRepo.Create(ctx, &model.Library{
		ID: "lib1", Name: "Movies", Type: "movie", ProviderID: "local",
		SourcePath: dir, MetadataSource: "filename",
	}); err != nil {
		t.Fatal(err)
	}
	mediaRepo := repository.NewMediaRepository(rt.DB())
	if err := mediaRepo.Create(ctx, &model.MediaItem{
		ID: "m1", Type: "movie", Title: "Clip", FilePath: clip,
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(rt.HTTPHandler())
	defer srv.Close()

	// First registration creates the admin; the LAN app then signs in
	// through the same HTTP surface it uses in production.
	seed := client.New(srv.URL)
	if _, err := seed.Register(ctx, "admin", "secret123"); err != nil {
		t.Fatalf("register: %v", err)
	}
	login, err := seed.Login(ctx, "admin", "secret123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	seed.SetToken(login.EffectiveToken())
	me, err := seed.Me(ctx)
	if err != nil {
		t.Fatalf("me: %v", err)
	}
	if me.Role != "admin" {
		t.Fatalf("first user is not admin: %+v", me)
	}

	servers := NewMemoryServerStore()
	server, err := NewServer("E2E", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if server, err = servers.Add(server); err != nil {
		t.Fatal(err)
	}
	if err := servers.SetActive(server.ID); err != nil {
		t.Fatal(err)
	}
	tokens := &MemoryTokenStore{}
	lan := NewLAN(LANOptions{
		Servers: servers,
		Tokens:  tokens,
		NewApp: func(server Server) *App {
			api := client.NewWithOptions(server.URL, client.Options{InsecureTLS: server.SelfSignedTLS})
			return silenceEmbeddedAudio(NewRemoteApp(api, tokens, server))
		},
	})

	tt := ui.NewTester(lan.View, 390, 844)
	waitForTextReal(t, tt, "Welcome back", 10*time.Second)
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("admin")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret123")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatalf("sign in: %v (texts=%q)", err, tt.Texts())
	}
	waitForTextReal(t, tt, "Home", 10*time.Second)
	if tokens.Get(server.ID) == "" {
		t.Fatal("session token not stored for the server")
	}

	active := lan.ActiveApp()
	var mu sync.Mutex
	var player *mpvplayer.Player
	active.onPlayerOpen = func(p *mpvplayer.Player) {
		mu.Lock()
		player = p
		mu.Unlock()
	}
	getPlayer := func() *mpvplayer.Player {
		mu.Lock()
		defer mu.Unlock()
		return player
	}

	active.router.Push("/play/m1")
	waitFor(t, tt, "embedded player", func() bool { return getPlayer() != nil })
	deadline := time.Now().Add(45 * time.Second)
	var snap mpvplayer.Snapshot
	for time.Now().Before(deadline) {
		if p := getPlayer(); p != nil {
			snap = p.Snapshot()
			if snap.Duration > 3*time.Second {
				break
			}
		}
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if snap.Duration <= 3*time.Second {
		t.Fatalf("stream did not load, snapshot=%+v", snap)
	}

	// An external subtitle track proves both the presigned stream and
	// the token-authorized subtitle fetch worked.
	external := false
	for time.Now().Before(deadline) {
		if p := getPlayer(); p != nil {
			for _, track := range p.Tracks() {
				if track.Type == mpvplayer.TrackSub && track.External {
					external = true
					break
				}
			}
		}
		if external {
			break
		}
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if !external {
		t.Fatalf("external subtitle not loaded; tracks=%+v", getPlayer().Tracks())
	}
}
