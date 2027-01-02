package desktopui

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/discovery"
	"github.com/fyom-org/fyom/internal/discovery/mobileplugin"
)

// LANOptions configures the multi-server LAN client shell.
type LANOptions struct {
	Servers ServerStore
	Tokens  TokenStore
	// Preferences persists native UI preferences across apps and server
	// switches; nil keeps them in memory.
	Preferences PreferencesStore
	// NewApp builds the app for a server (tests substitute fakes);
	// nil builds a remote client for server.URL.
	NewApp func(Server) *App
	// Check probes a server's address (tests substitute it); nil asks
	// the server for its status.
	Check func(Server) error
	// Browse discovers nearby fyom servers (tests substitute it); nil
	// uses mDNS. Discovery only offers candidates; saving and connecting
	// still go through Check.
	Browse func(context.Context, func([]discovery.Candidate)) error
	// LocalApp, when non-nil, adds the built-in standalone runtime
	// ("this device") to the shell. Desktop starts there by default and
	// can switch between it and saved remote servers.
	LocalApp func() *App
	// TV lays the shell and its apps out for a television and its remote,
	// and MediaSession brings the remote's media keys to the player.
	TV           bool
	MediaSession MediaSession
}

// LAN is the root of the LAN client: it picks a saved server, shows the
// server list before a first connection, and lets the user add, edit,
// remove and switch servers while the app runs.
type LAN struct {
	servers     ServerStore
	tokens      TokenStore
	preferences PreferencesStore
	newApp      func(Server) *App
	localApp    func() *App
	check       func(Server) error
	browse      func(context.Context, func([]discovery.Candidate)) error
	tv          bool
	media       MediaSession
	// scanned is set once a television looked for servers by itself.
	scanned bool

	active   *ui.Signal[*App]
	managing *ui.Signal[bool]
	activeID *ui.Signal[string]
	locale   *ui.Signal[string]

	// Server form state lives here, not in serversPage: the page sits
	// inside View's Dynamic, so page-local signals would be recreated
	// (and their values lost) on every re-render.
	refresh       *ui.Signal[int]
	formName      *ui.Signal[string]
	formAddr      *ui.Signal[string]
	formTLS       *ui.Signal[bool]
	editID        *ui.Signal[string]
	formErr       *ui.Signal[string]
	testMsg       *ui.Signal[string]
	formBusy      *ui.Signal[bool]
	pendingRemove *ui.Signal[string]
	discovered    *ui.Signal[[]discovery.Candidate]
	discovering   *ui.Signal[bool]
	discoverErr   *ui.Signal[string]

	mu     sync.Mutex
	booted bool
	win    *mygo.Window
}

// NewLAN builds the LAN shell over persistent server and token stores.
func NewLAN(opts LANOptions) *LAN {
	l := &LAN{
		servers:       opts.Servers,
		tokens:        opts.Tokens,
		preferences:   opts.Preferences,
		newApp:        opts.NewApp,
		localApp:      opts.LocalApp,
		check:         opts.Check,
		browse:        opts.Browse,
		tv:            opts.TV,
		media:         opts.MediaSession,
		active:        ui.NewSignal[*App](nil),
		managing:      ui.NewSignal(false),
		activeID:      ui.NewSignal(""),
		locale:        ui.NewSignal("en"),
		refresh:       ui.NewSignal(0),
		formName:      ui.NewSignal(""),
		formAddr:      ui.NewSignal(""),
		formTLS:       ui.NewSignal(false),
		editID:        ui.NewSignal(""),
		formErr:       ui.NewSignal(""),
		testMsg:       ui.NewSignal(""),
		formBusy:      ui.NewSignal(false),
		pendingRemove: ui.NewSignal(""),
		discovered:    ui.NewSignalFunc[[]discovery.Candidate](nil, nil),
		discovering:   ui.NewSignal(false),
		discoverErr:   ui.NewSignal(""),
	}
	if l.servers == nil {
		l.servers = NewMemoryServerStore()
	}
	if l.tokens == nil {
		l.tokens = &MemoryTokenStore{}
	}
	if l.preferences == nil {
		l.preferences = &MemoryPreferencesStore{}
	}
	if l.newApp == nil {
		l.newApp = l.defaultApp
	}
	if l.browse == nil {
		browser := discovery.NewMDNSBrowser()
		l.browse = mobileplugin.WrapBrowser(browser).Browse
	}
	if l.check == nil {
		l.check = func(server Server) error {
			api := client.NewWithOptions(server.URL, client.Options{InsecureTLS: server.SelfSignedTLS})
			_, err := api.SystemStatus(context.Background())
			return err
		}
	}
	return l
}

// defaultApp connects a remote API client to the server.
func (l *LAN) defaultApp(server Server) *App {
	api := client.NewWithOptions(server.URL, client.Options{InsecureTLS: server.SelfSignedTLS})
	return NewRemoteApp(api, l.tokens, server)
}

// BindWindow records the host window and hands it to every app it
// builds, so fullscreen and the player work across server switches.
func (l *LAN) BindWindow(win *mygo.Window) {
	l.mu.Lock()
	l.win = win
	l.mu.Unlock()
	if app := l.active.Peek(); app != nil {
		app.BindWindow(win)
	}
}

// ActiveApp returns the connected app, or nil before a connection.
func (l *LAN) ActiveApp() *App { return l.active.Peek() }

// T translates a key for the shell, using the system language until an
// app settles a preference.
func (l *LAN) T(key string, args ...any) string {
	return translate(l.locale.Get(), key, args...)
}

// View is the window's root view.
func (l *LAN) View() {
	if l.tv {
		useTV()
	}
	if c := ui.Current(); c != nil {
		if loc := c.Locale(); loc != "" {
			if normalized := NormalizeLocale(loc); normalized != l.locale.Peek() {
				l.locale.Set(normalized)
			}
		}
	}
	l.boot()
	ui.Dynamic(func() {
		app := l.active.Get()
		if app != nil && !l.managing.Get() {
			app.View()
			return
		}
		l.serversPage()
	})
}

// boot connects the active server once. A desktop shell without a saved
// choice starts in its built-in local runtime instead of an empty list.
func (l *LAN) boot() {
	l.mu.Lock()
	if l.booted {
		l.mu.Unlock()
		return
	}
	l.booted = true
	l.mu.Unlock()

	id := l.servers.Active()
	if id == LocalServerID && l.localApp != nil {
		l.connectLocal()
		return
	}
	if id == "" {
		if l.localApp != nil {
			l.connectLocal()
		}
		return
	}
	for _, server := range l.servers.List() {
		if server.ID == id {
			l.connect(server)
			return
		}
	}
	_ = l.servers.SetActive("")
	if l.localApp != nil {
		l.connectLocal()
	}
}

// connectLocal makes the built-in standalone runtime current.
func (l *LAN) connectLocal() {
	if l.localApp == nil {
		return
	}
	app := l.localApp()
	app.server = Server{ID: LocalServerID}
	app.tokenKey = LocalServerID
	app.SetPreferencesStore(l.preferences)
	app.SetManageServersHook(func() { l.managing.Set(true) })
	if win := l.window(); win != nil {
		app.BindWindow(win)
	}
	_ = l.servers.SetActive(LocalServerID)
	l.activeID.Set(LocalServerID)
	l.active.Set(app)
	l.managing.Set(false)
}

// connect builds the app for a server and makes it current.
func (l *LAN) connect(server Server) {
	if server.ID == LocalServerID {
		l.connectLocal()
		return
	}
	app := l.newApp(server)
	app.tv, app.mediaSession = l.tv, l.media
	app.SetPreferencesStore(l.preferences)
	app.SetManageServersHook(func() { l.managing.Set(true) })
	if win := l.window(); win != nil {
		app.BindWindow(win)
	}
	_ = l.servers.SetActive(server.ID)
	l.activeID.Set(server.ID)
	l.active.Set(app)
	l.managing.Set(false)
}

// disconnect drops the current app (server removed).
func (l *LAN) disconnect() {
	l.active.Set(nil)
	l.activeID.Set("")
	_ = l.servers.SetActive("")
}

func (l *LAN) window() *mygo.Window {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.win
}

// serversPage is the server list plus the add/edit form. It doubles as
// the first-run screen when no server is saved.
func (l *LAN) serversPage() {
	refresh := l.refresh
	fName := l.formName
	fAddr := l.formAddr
	fTLS := l.formTLS
	editID := l.editID
	fErr := l.formErr
	testMsg := l.testMsg
	busy := l.formBusy
	pendingRemove := l.pendingRemove
	discovered := l.discovered
	discovering := l.discovering
	discoverErr := l.discoverErr

	servers := l.servers.List()
	title := "servers.title"
	subtitle := "servers.subtitle"
	if l.localApp != nil {
		subtitle = "servers.desktopSubtitle"
	} else if len(servers) == 0 {
		title = "servers.firstRunTitle"
	}

	beginEdit := func(server Server) {
		editID.Set(server.ID)
		fName.Set(server.Name)
		fAddr.Set(server.URL)
		fTLS.Set(server.SelfSignedTLS)
		fErr.Set("")
		testMsg.Set("")
	}

	submit := func() {
		if busy.Peek() {
			return
		}
		name := strings.TrimSpace(fName.Peek())
		addr := strings.TrimSpace(fAddr.Peek())
		if addr == "" {
			fErr.Set(l.T("servers.addressRequired"))
			return
		}
		if _, err := NormalizeServerAddress(addr); err != nil {
			fErr.Set(l.T("servers.addressInvalid"))
			return
		}
		fErr.Set("")
		busy.Set(true)
		editing := editID.Peek()
		post := ui.Current().Post
		go func() {
			var server Server
			var err error
			if editing != "" {
				normalized, nerr := NormalizeServerAddress(addr)
				if nerr != nil {
					err = nerr
				} else {
					server = Server{
						ID:            editing,
						Name:          name,
						URL:           normalized,
						SelfSignedTLS: selfSignedForURL(normalized, fTLS.Peek()),
					}
					err = l.servers.Update(server)
				}
			} else {
				var created Server
				created, err = NewServerWithOptions(name, addr, fTLS.Peek())
				if err == nil {
					server, err = l.servers.Add(created)
				}
			}
			post(func() {
				busy.Set(false)
				if err != nil {
					fErr.Set(l.T("servers.saveFailed"))
					return
				}
				fName.Set("")
				fAddr.Set("")
				fTLS.Set(false)
				editID.Set("")
				refresh.Set(refresh.Peek() + 1)
				l.connect(server)
			})
		}()
	}

	scan := func() {
		if discovering.Peek() {
			return
		}
		discovering.Set(true)
		discoverErr.Set("")
		discovered.Set(nil)
		post := ui.Current().Post
		go func() {
			err := l.browse(context.Background(), func(candidates []discovery.Candidate) {
				post(func() { discovered.Set(candidates) })
			})
			post(func() {
				discovering.Set(false)
				if err != nil {
					log.Printf("lan discovery: %v", err)
					discoverErr.Set(l.T("servers.discoveryFailed"))
				}
			})
		}()
	}

	// Typing an address with a remote is slow: with no server saved, a
	// television looks for one by itself.
	if l.tv && !l.scanned && len(servers) == 0 {
		l.scanned = true
		ui.Current().Post(scan)
	}

	addDiscovered := func(candidate discovery.Candidate) {
		if busy.Peek() || candidate.DisplayName() == "" {
			return
		}
		busy.Set(true)
		fErr.Set("")
		testMsg.Set("")
		post := ui.Current().Post
		go func() {
			var server Server
			err := errors.New("discovered server has no usable address")
			for _, address := range candidate.Addresses {
				candidateServer, buildErr := NewServer(candidate.Name, address)
				if buildErr != nil {
					continue
				}
				server = candidateServer
				if err = l.check(server); err == nil {
					break
				}
			}
			if err == nil {
				server, err = l.servers.Add(server)
			}
			post(func() {
				busy.Set(false)
				if err != nil {
					fErr.Set(l.T("servers.unreachable"))
					return
				}
				refresh.Set(refresh.Peek() + 1)
				l.connect(server)
			})
		}()
	}

	check := func() {
		if busy.Peek() {
			return
		}
		addr := strings.TrimSpace(fAddr.Peek())
		if addr == "" {
			fErr.Set(l.T("servers.addressRequired"))
			return
		}
		server, err := NewServerWithOptions(strings.TrimSpace(fName.Peek()), addr, fTLS.Peek())
		if err != nil {
			fErr.Set(l.T("servers.addressInvalid"))
			return
		}
		fErr.Set("")
		testMsg.Set("")
		busy.Set(true)
		post := ui.Current().Post
		go func() {
			err := l.check(server)
			post(func() {
				busy.Set(false)
				if err != nil {
					testMsg.Set(l.T("servers.unreachable"))
					return
				}
				testMsg.Set(l.T("servers.reachable"))
			})
		}()
	}

	if l.tv && l.managing.Peek() && l.active.Peek() != nil {
		ui.Shortcut(0, ui.KeyEscape, func() { l.managing.Set(false) })
	}

	pad := s.Of(s.Grow(1), s.Padding(func() s.Edges {
		if l.tv {
			return s.Pad(tvEdgeY, tvEdgeX)
		}
		if compactNow() {
			return s.Pad(14, 16)
		}
		return s.Pad(20, 28)
	}), s.Gap(14))

	ui.ScrollView().Style(pad).Children(func() {
		ui.Column().Style(s.Gap(14), s.Width(s.Fill), s.AlignSelf(s.Center), s.MaxWidth(func() s.Length {
			if l.tv {
				return 640
			}
			return 560
		})).Children(func() {
			ui.Text(func() string { return l.T(title) }).Style(titleStyle)
			ui.Text(func() string { return l.T(subtitle) }).Style(muted)
			if l.localApp != nil {
				localActive := l.activeID.Get() == LocalServerID && l.active.Get() != nil
				ui.Column().Style(s.Gap(6), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(func() string { return l.T("servers.localName") }).Style(s.FontWeight(s.Bold))
					ui.Text(func() string { return l.T("servers.localHint") }).Style(smallMuted)
					ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
						if localActive {
							ui.Text(func() string { return l.T("servers.connected") }).Style(s.TextColor(s.Palette.Success), s.FontSize(13))
							ui.Button(func() string { return l.T("common.close") }).Label("Close server list").
								Style(tapTarget()).OnClick(func() { l.managing.Set(false) })
						} else {
							ui.Button(func() string { return l.T("servers.connectLocal") }).Label("Connect to this device").
								Style(tapTarget()).OnClick(func() { l.connectLocal() })
						}
					})
				})
			}
			if msg := testMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.TextColor(s.Palette.Success), s.FontSize(13))
			}
			ui.Text(fErr).Style(errorStyle)

			ui.Text(func() string { return l.T("servers.nearbyTitle") }).Style(sectionStyle)
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				scanBtn := ui.Button(func() string {
					if discovering.Get() {
						return l.T("servers.scanning")
					}
					return l.T("servers.scan")
				}).Label("Scan for servers").Disabled(discovering.Get).Style(tapTarget()).OnClick(scan)
				if l.tv {
					scanBtn.AutoFocus()
				}
			})
			if msg := discoverErr.Get(); msg != "" {
				ui.Text(msg).Style(errorStyle)
			}
			if discovering.Get() {
				ui.Text(func() string { return l.T("servers.scanningHint") }).Style(smallMuted)
			}
			for _, candidate := range discovered.Get() {
				candidate := candidate
				if len(candidate.Addresses) == 0 {
					continue
				}
				allKnown := true
				for _, address := range candidate.Addresses {
					if findServerByURL(servers, address) < 0 {
						allKnown = false
						break
					}
				}
				ui.Column().Style(s.Gap(6), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(candidate.DisplayName()).Style(s.FontWeight(s.Bold))
					for _, address := range candidate.Addresses {
						ui.Text(address).Style(smallMuted)
					}
					ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
						if allKnown {
							ui.Text(func() string { return l.T("servers.alreadySaved") }).Style(smallMuted)
						} else {
							ui.PrimaryButton(func() string { return l.T("servers.addAndConnect") }).
								Label("Add " + candidate.DisplayName()).Disabled(busy.Get).Style(tapTarget()).
								OnClick(func() { addDiscovered(candidate) })
						}
					})
				})
			}

			refresh.Get()
			for _, server := range l.servers.List() {
				server := server
				active := server.ID == l.activeID.Get() && l.active.Get() != nil
				ui.Column().Style(s.Gap(6), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(server.DisplayName()).Style(s.FontWeight(s.Bold))
					ui.Text(func() string {
						if server.SelfSignedTLS {
							return server.URL + " · " + l.T("servers.selfSignedBadge")
						}
						return server.URL
					}).Style(smallMuted)
					ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
						if active {
							ui.Text(func() string { return l.T("servers.connected") }).Style(s.TextColor(s.Palette.Success), s.FontSize(13))
							ui.Button(func() string { return l.T("common.close") }).Label("Close server list").
								Style(tapTarget()).OnClick(func() { l.managing.Set(false) })
						} else {
							ui.Button(func() string { return l.T("servers.connect") }).Label("Connect " + server.DisplayName()).
								Style(tapTarget()).OnClick(func() { l.connect(server) })
						}
						ui.Button(func() string { return l.T("common.edit") }).Label("Edit " + server.DisplayName()).
							Style(tapTarget()).OnClick(func() { beginEdit(server) })
						if pendingRemove.Get() == server.ID {
							ui.Button(func() string { return l.T("servers.confirmRemove") }).Label("Confirm remove "+server.DisplayName()).
								Style(tapTarget(), s.TextColor(s.Palette.Danger)).OnClick(func() {
								pendingRemove.Set("")
								if server.ID == l.servers.Active() {
									l.disconnect()
								}
								_ = l.servers.Remove(server.ID)
								l.tokens.Clear(server.ID)
								refresh.Set(refresh.Peek() + 1)
							})
						} else {
							ui.Button(func() string { return l.T("common.remove") }).Label("Remove " + server.DisplayName()).
								Style(tapTarget()).OnClick(func() { pendingRemove.Set(server.ID) })
						}
					})
				})
			}

			ui.Text(func() string {
				if editID.Peek() != "" {
					return l.T("servers.editTitle")
				}
				return l.T("servers.addTitle")
			}).Style(sectionStyle)
			ui.TextInput(fName).Placeholder(func() string { return l.T("servers.name") }).
				Label("Server name").Style(tapTarget())
			ui.TextInput(fAddr).Placeholder("http://192.168.1.10:27402").
				Label("Server address").Style(tapTarget())
			ui.Checkbox(fTLS, l.T("servers.selfSigned")).
				Disabled(func() bool { return !strings.HasPrefix(fAddr.Get(), "https://") })
			ui.Text(func() string { return l.T("servers.selfSignedHint") }).Style(smallMuted)
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.PrimaryButton(func() string {
					if busy.Get() {
						return l.T("servers.connecting")
					}
					if editID.Peek() != "" {
						return l.T("common.save")
					}
					return l.T("servers.saveAndConnect")
				}).Label("Save server").Disabled(busy.Get).Style(tapTarget()).OnClick(submit)
				ui.Button(func() string { return l.T("servers.test") }).Label("Test connection").
					Disabled(busy.Get).Style(tapTarget()).OnClick(check)
				if editID.Peek() != "" {
					ui.Button(func() string { return l.T("common.cancel") }).Label("Cancel edit").
						Style(tapTarget()).OnClick(func() {
						editID.Set("")
						fName.Set("")
						fAddr.Set("")
						fTLS.Set(false)
						fErr.Set("")
					})
				}
			})
		})
	})
}
