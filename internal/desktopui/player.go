package desktopui

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/fyom-org/fyom/internal/client"
)

// playerBundle bundles detail data with the resolved embedded-player
// source (absolute local path or presigned URL). embedded is false
// when only the external player can play the item.
type playerBundle struct {
	detail     *detailBundle
	source     string
	subtitles  []client.SubtitleFile
	headers    map[string]string
	hasResolve bool
	embedded   bool
}

// playbackAuth is implemented by resolvers that need HTTP headers for
// the player (a LAN client forwarding its session token).
type playbackAuth interface {
	AuthHeaders(source string) map[string]string
}

func (a *App) fetchPlayerBundle(ctx context.Context, id string) (*playerBundle, error) {
	b, err := a.fetchBundle(ctx, id)
	if err != nil {
		return nil, err
	}
	pb := &playerBundle{detail: b}
	if a.resolver != nil {
		pb.hasResolve = true
		if subs, serr := a.resolver.ResolveSubtitleFiles(ctx, id); serr == nil {
			pb.subtitles = subs
		}
		if src, rerr := a.resolver.ResolvePlaybackSource(ctx, id); rerr == nil && src != "" {
			pb.source = src
			pb.embedded = true
			if auth, ok := a.resolver.(playbackAuth); ok {
				pb.headers = auth.AuthHeaders(src)
			}
		}
		return pb, nil
	}
	if isAbsoluteURL(b.item.Stream()) {
		pb.source = b.item.Stream()
		pb.embedded = true
	}
	return pb, nil
}

func preferredLangs(locale string) (audio, sub []string) {
	switch locale {
	case "zh":
		return []string{"zho", "chi", "zh"}, []string{"zho", "chi", "zh", "chs", "sc"}
	case "ja":
		return []string{"jpn", "ja"}, []string{"jpn", "ja"}
	}
	return []string{"eng", "en"}, []string{"eng", "en"}
}

func seekDiffers(a, b float64) bool {
	switch int(math.Abs(a-b) * 10) {
	case 0, 1, 2, 3:
		return false
	}
	return true
}

var iso3to1 = map[string]string{
	"jpn": "ja", "eng": "en", "enm": "en", "zho": "zh", "chi": "zh",
	"kor": "ko", "ara": "ar", "ger": "de", "deu": "de", "fre": "fr",
	"fra": "fr", "spa": "es", "ita": "it", "por": "pt", "rus": "ru",
	"hin": "hi", "tha": "th", "tur": "tr", "pol": "pl", "dut": "nl",
	"nld": "nl", "ind": "id", "may": "ms", "msa": "ms", "vie": "vi",
	"heb": "he", "ukr": "uk", "ces": "cs", "hun": "hu", "ell": "el",
}

func primarySubtag(tag string) string {
	primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
	if mapped, ok := iso3to1[primary]; ok {
		return mapped
	}
	return primary
}

func parseAudioLangPrefs(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if tok := strings.TrimSpace(strings.ToLower(part)); tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

// pickDefaultAudioID chooses the initial audio track: explicit user
// audio-language preferences first, then the work's original
// language, then a default-flagged track, then the UI locale, then
// the first audio track. ok is false when there are no audio tracks.
func (a *App) userSubtitlePrefs() []string {
	if u := a.user.Peek(); u != nil {
		return parseAudioLangPrefs(u.PreferredSubtitleLangs)
	}
	return nil
}

func (a *App) userAudioPrefs() []string {
	if u := a.user.Peek(); u != nil {
		return parseAudioLangPrefs(u.PreferredAudioLangs)
	}
	return nil
}

func pickDefaultAudioID(tracks []mpvplayer.Track, originLang string, userPrefs []string, locale string) (int64, bool) {
	audios := make([]mpvplayer.Track, 0, len(tracks))
	for _, t := range tracks {
		if t.Type == mpvplayer.TrackAudio {
			audios = append(audios, t)
		}
	}
	if len(audios) == 0 {
		return 0, false
	}
	matchFirst := func(pref string) (int64, bool) {
		if pref == "" {
			return 0, false
		}
		for _, t := range audios {
			if primarySubtag(t.Lang) == pref {
				return t.ID, true
			}
		}
		return 0, false
	}
	for _, pref := range userPrefs {
		if id, ok := matchFirst(primarySubtag(pref)); ok {
			return id, true
		}
	}
	if id, ok := matchFirst(primarySubtag(originLang)); ok {
		return id, true
	}
	for _, t := range audios {
		if t.Default {
			return t.ID, true
		}
	}
	if id, ok := matchFirst(primarySubtag(locale)); ok {
		return id, true
	}
	return audios[0].ID, true
}

// pickDefaultSubtitleID mirrors the web player's policy
// (pickDefaultExternalSubtitle): external sidecars outrank embedded
// tracks; priority is the default flag, then UI-language match, then
// the first external track. Returns false when there are no external
// subtitle tracks (embedded auto-selection is left untouched). The
// middle result reports whether the pick came from the default flag.
func pickDefaultSubtitleID(tracks []mpvplayer.Track, files []client.SubtitleFile, userPrefs []string, locale string) (int64, bool, bool) {
	byPath := make(map[string]client.SubtitleFile, len(files))
	for _, f := range files {
		byPath[f.Path] = f
	}
	externals := make([]mpvplayer.Track, 0, len(tracks))
	for _, t := range tracks {
		if t.Type == mpvplayer.TrackSub && t.External {
			externals = append(externals, t)
		}
	}
	if len(externals) == 0 {
		return 0, false, false
	}
	for _, pref := range userPrefs {
		want := primarySubtag(pref)
		if want == "" {
			continue
		}
		for _, t := range externals {
			if primarySubtag(t.Lang) == want || primarySubtag(byPath[t.ExternalFilename].Language) == want {
				return t.ID, false, true
			}
		}
	}
	for _, t := range externals {
		if t.Default || byPath[t.ExternalFilename].Default {
			return t.ID, true, true
		}
	}
	if pref := primarySubtag(locale); pref != "" {
		for _, t := range externals {
			if primarySubtag(t.Lang) == pref || primarySubtag(byPath[t.ExternalFilename].Language) == pref {
				return t.ID, false, true
			}
		}
	}
	return externals[0].ID, false, true
}

// pickDefaultEmbeddedSubtitleID chooses among embedded subtitle
// tracks with the audio-style chain: user preferences, then the
// default flag, then the UI locale, then the first embedded track.
func pickDefaultEmbeddedSubtitleID(tracks []mpvplayer.Track, userPrefs []string, locale string) (int64, bool) {
	embedded := make([]mpvplayer.Track, 0, len(tracks))
	for _, t := range tracks {
		if t.Type == mpvplayer.TrackSub && !t.External {
			embedded = append(embedded, t)
		}
	}
	if len(embedded) == 0 {
		return 0, false
	}
	matchFirst := func(pref string) (int64, bool) {
		if pref == "" {
			return 0, false
		}
		for _, t := range embedded {
			if primarySubtag(t.Lang) == pref {
				return t.ID, true
			}
		}
		return 0, false
	}
	for _, pref := range userPrefs {
		if id, ok := matchFirst(primarySubtag(pref)); ok {
			return id, true
		}
	}
	for _, t := range embedded {
		if t.Default {
			return t.ID, true
		}
	}
	if id, ok := matchFirst(primarySubtag(locale)); ok {
		return id, true
	}
	return embedded[0].ID, true
}

func trackLabel(t mpvplayer.Track) string {
	name := t.DisplayName()
	if !t.External && t.Codec != "" && !strings.Contains(name, t.Codec) {
		name += " · " + t.Codec
	}
	return name
}

// externalSubtitleLabel mirrors the web player's sidecar labels. The
// original file name is only a fallback; a downloaded temporary path
// must never become the user-visible track name.
func (a *App) externalSubtitleLabel(sub client.SubtitleFile) string {
	parts := make([]string, 0, 5)
	if sub.Language != "" {
		parts = append(parts, sub.Language)
	}
	if sub.Title != "" {
		parts = append(parts, sub.Title)
	}
	if sub.Default {
		parts = append(parts, a.T("player.subtitleDefault"))
	}
	if sub.Forced {
		parts = append(parts, a.T("player.subtitleForced"))
	}
	if sub.HearingImpaired {
		parts = append(parts, a.T("player.subtitleHearingImpaired"))
	}
	if len(parts) != 0 {
		return strings.Join(parts, " · ")
	}
	if sub.FileName != "" {
		return sub.FileName
	}
	return filepath.Base(sub.Path)
}

// --- Icons (24x24 stroke SVGs, painted in current text color) ---
// Bodies use ~ as the angle-bracket placeholder; svgIcon expands it.

func svgIcon(body string) *ui.SVG {
	lt := string(rune(60))
	gt := string(rune(62))
	body = strings.ReplaceAll(body, `"/~`, `"/@`)
	text := strings.ReplaceAll(`~svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"@`+body+`~/svg@`, "~", lt)
	text = strings.ReplaceAll(text, "@", gt)
	icon, err := ui.ParseSVG([]byte(text))
	if err != nil {
		return nil
	}
	return icon
}

var (
	iconPlay     = svgIcon(`~path fill="currentColor" stroke="none" d="M8 5.14v13.72a1 1 0 0 0 1.52.85l11.03-6.86a1 1 0 0 0 0-1.7L9.52 4.29A1 1 0 0 0 8 5.14z"/~`)
	iconPause    = svgIcon(`~rect fill="currentColor" stroke="none" x="6" y="4.5" width="4" height="15" rx="1.2"/~` + `~rect fill="currentColor" stroke="none" x="14" y="4.5" width="4" height="15" rx="1.2"/~`)
	iconReplay   = svgIcon(`~path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/~` + `~path d="M3 3v5h5"/~`)
	iconBack5    = svgIcon(`~path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/~` + `~path d="M3 3v5h5"/~`)
	iconFwd5     = svgIcon(`~path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/~` + `~path d="M21 3v5h-5"/~`)
	iconNext     = svgIcon(`~path fill="currentColor" stroke="none" d="M5 5.14v13.72a1 1 0 0 0 1.52.85l9.5-6.86a1 1 0 0 0 0-1.7L6.52 4.29A1 1 0 0 0 5 5.14z"/~` + `~path d="M19 5v14"/~`)
	iconVolHigh  = svgIcon(`~path fill="currentColor" stroke="none" d="M11 5 6 9H2v6h4l5 4z"/~` + `~path d="M15.5 8.5a5 5 0 0 1 0 7"/~` + `~path d="M18.5 5.5a9.4 9.4 0 0 1 0 13"/~`)
	iconVolLow   = svgIcon(`~path fill="currentColor" stroke="none" d="M11 5 6 9H2v6h4l5 4z"/~` + `~path d="M15.5 8.5a5 5 0 0 1 0 7"/~`)
	iconVolMuted = svgIcon(`~path fill="currentColor" stroke="none" d="M11 5 6 9H2v6h4l5 4z"/~` + `~path d="m16 9 5 5M21 9l-5 5"/~`)
	iconFull     = svgIcon(`~path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/~`)
	iconFullExit = svgIcon(`~path d="M8 3v3a2 2 0 0 1-2 2H3m18 0h-3a2 2 0 0 1-2-2V3m0 18v-3a2 2 0 0 1 2-2h3M3 16h3a2 2 0 0 1 2 2v3"/~`)
	iconExternal = svgIcon(`~path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/~` + `~path d="M15 3h6v6"/~` + `~path d="M10 14 21 3"/~`)
	iconChevronL = svgIcon(`~path d="m15 18-6-6 6-6"/~`)
	iconSidebar  = svgIcon(`~rect x="3" y="4" width="18" height="16" rx="2"/~` + `~path d="M9 4v16"/~`)
	iconCopy     = svgIcon(`~rect x="9" y="9" width="11" height="11" rx="2"/~` + `~path d="M5 15V5a2 2 0 0 1 2-2h8"/~`)
	iconShare    = svgIcon(`~path d="M12 3v12"/~` + `~path d="m7 8 5-5 5 5"/~` + `~path d="M5 14v5a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-5"/~`)
	iconMore     = svgIcon(`~circle fill="currentColor" stroke="none" cx="5" cy="12" r="1.6"/~` + `~circle fill="currentColor" stroke="none" cx="12" cy="12" r="1.6"/~` + `~circle fill="currentColor" stroke="none" cx="19" cy="12" r="1.6"/~`)
)

func pillButton(label string, onClick func()) ui.Element {
	bg := ui.NewSignal(s.RGBA(255, 255, 255, 0.10))
	return ui.ButtonBase().Key("pill:"+label).Style(s.Height(func() float32 {
		if compactNow() {
			return 44
		}
		return 36
	}), s.MinWidth(func() float32 {
		if compactNow() {
			return 44
		}
		return 36
	}), s.Radius(10),
		s.Align(s.Center), s.Justify(s.Center), s.Background(bg.Get), s.TextColor(s.RGB(255, 255, 255))).
		Label(label).
		OnHover(func(h bool) {
			if h {
				bg.Set(s.RGBA(255, 255, 255, 0.22))
			} else {
				bg.Set(s.RGBA(255, 255, 255, 0.10))
			}
		}).OnClick(onClick)
}

// fullscreenBtn toggles fullscreen; its icon and label follow the state.
func (a *App) fullscreenBtn(toggle func()) {
	ui.Dynamic(func() {
		if a.fullscreenSig.Get() {
			a.iconBtn(iconFullExit, a.T("player.exitFullscreen"), toggle)
			return
		}
		a.iconBtn(iconFull, a.T("player.fullscreen"), toggle)
	})
}

func (a *App) iconBtn(icon *ui.SVG, label string, onClick func()) {
	b := pillButton(label, onClick)
	if icon != nil {
		b.Children(func() { ui.Icon(icon).Style(s.FontSize(19)) })
	} else {
		b.Children(func() { ui.Text(label).Style(s.FontSize(13)) })
	}
}

// seek5Btn renders a rotate-arrow icon with a centered 5 (Vue-style
// replay_5 / forward_5 affordance).
func (a *App) seek5Btn(icon *ui.SVG, label string, onClick func()) {
	b := pillButton(label, onClick)
	b.Children(func() {
		ui.Box().Style(s.Width(36), s.Height(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(24))
			}
			ui.Text("5").Style(s.FontSize(10), s.FontWeight(s.Bold))
		})
	})
}

func volumeIsHigh(v float64) bool {
	diff := v - 50
	return diff == math.Abs(diff) && diff != 0
}

const hideChromeTicks = 10

// playerCursorStyle hides the desktop pointer with the playback chrome.
// Moving over the stage pokes the chrome visible again, restoring it.
func (a *App) playerCursorStyle(chrome *ui.Signal[bool]) s.Attr {
	return s.Cursor(func() s.CursorShape {
		if !a.screen.phone && !chrome.Get() {
			return s.CursorNone
		}
		return s.CursorDefault
	})
}

// longPressSpeed is how long the primary button (or a finger) holds
// the stage still before playback speeds up while it is held.
const longPressSpeed = 450 * time.Millisecond

// tapMovePx is how far the pointer may travel before a held press
// stops being a long press; it matches the web player's tap threshold.
const tapMovePx = 12

// longPressRate is the rate a held press plays at, as the web
// player's: double the current rate, at least 2, at most 4.
func longPressRate(current float64) float64 {
	if current <= 0 || math.IsNaN(current) || math.IsInf(current, 0) {
		return 2
	}
	return min(max(current*2, 2), 4)
}

// speedLabel renders a speed step as the selector's option key.
func speedLabel(rate float64) string {
	return strconv.FormatFloat(rate, 'f', 2, 64)
}

// speedOptionLabels lists the speed steps as the selector's option keys.
func speedOptionLabels() []string {
	labels := make([]string, 0, len(speedSteps))
	for _, step := range speedSteps {
		labels = append(labels, speedLabel(step))
	}
	return labels
}

// speedPillStyle is the look of the rate pill shown while a held press
// boosts playback.
func speedPillStyle() s.Attr {
	return s.Of(s.Background(s.RGBA(0, 0, 0, 0.6)), s.Radius(10), s.Padding(6, 12))
}

// playerPage plays media with the embedded mygo-player (libmpv) in a
// full-window stage: click video toggles play, chrome (top title bar
// and bottom control panel) auto-hides after idle, and keyboard
// shortcuts mirror common player bindings. Local files open by
// validated absolute path (resolved in-process via
// PlaybackResolver); streamed sources open by presigned URL. When
// the embedded player is unavailable the page falls back to the
// external player, which stays one click away in all states.
func (a *App) playerPage(id string) {
	bundle := ui.NewAsync(func() string { return id }, func(ctx context.Context, key string) (*playerBundle, error) {
		return a.fetchPlayerBundle(ctx, key)
	})
	playerSig := ui.NewSignal[*mpvplayer.Player](nil)
	snapSig := ui.NewSignal[*mpvplayer.Snapshot](nil)
	loadErr := ui.NewSignal("")
	seekSig := ui.NewSignal(0.0)
	volSig := ui.NewSignal(100.0)
	subSel := ui.NewSignal("-1")
	audSel := ui.NewSignal("")
	chapterSel := ui.NewSignal("-1")
	speedSel := ui.NewSignal("1.00")
	aspectSel := ui.NewSignal("auto")
	durationSig := ui.NewSignal(0.0)
	tracksSig := ui.NewSignal("")
	chromeSig := ui.NewSignal(true)
	boostSig := ui.NewSignal(0.0)
	// Touch gestures: brightness is a dimming overlay (1 = none), and
	// the indicator names the gesture and its value while it lasts.
	brightnessSig := ui.NewSignal(1.0)
	gestureLabel := ui.NewSignal("")
	gestureValue := ui.NewSignal("")
	ctx := ui.Current()
	// A new episode after the last keeps the fullscreen the viewer
	// chose: the page before this one left the system alone for it.
	if a.playerFullscreenWanted() {
		ctx.Post(func() {
			a.enterPlayerFullscreen()
			chromeSig.Set(false)
		})
	}
	attempted := false
	watchesDone := false
	var nextEps []client.MediaItem
	subManual := false
	audManual := false
	chapterManual := false
	speedManual := false
	lastSaved := 0
	idleTicks := 0
	poke := func() {
		chromeSig.Set(true)
		idleTicks = 0
	}

	saveProgress := func(pos, dur int, finished bool) {
		if u := a.user.Peek(); u != nil && u.IsGuest() {
			return // guests do not accumulate progress (server rejects writes too)
		}
		go func() {
			_ = a.api.SetProgress(context.Background(), id, client.Progress{
				Position: pos, Duration: dur, Finished: finished,
			})
		}()
	}
	saveFromSnap := func(p *mpvplayer.Player) {
		snap := p.Snapshot()
		saveProgress(int(snap.Position.Seconds()), int(snap.Duration.Seconds()), snap.EOF)
	}
	closePlayer := func() {
		if p := playerSig.Peek(); p != nil {
			saveFromSnap(p)
			_ = p.Close()
			playerSig.Set(nil)
		}
		if pb := bundle.Peek(); pb != nil {
			cleanupSubtitleFiles(pb.subtitles)
		}
	}
	closeAll := func() {
		closePlayer()
		a.leavePlayerFullscreen()
		a.router.Back()
	}
	// toggleFs hides the chrome as it enters fullscreen, and brings the
	// controls back as it leaves.
	toggleFs := func() {
		if a.fullscreenSig.Peek() {
			a.leavePlayerFullscreen()
			poke()
			return
		}
		a.enterPlayerFullscreen()
		chromeSig.Set(false)
	}
	lastToggle := time.Time{}
	togglePlay := func() {
		p := playerSig.Peek()
		if p == nil {
			return
		}
		if time.Since(lastToggle) < 350*time.Millisecond {
			return
		}
		lastToggle = time.Now()
		snap := p.Snapshot()
		if snap.Paused || snap.EOF {
			_ = p.Play()
		} else {
			_ = p.Pause()
		}
		poke()
	}
	// Holding the primary button (or a finger) on the stage, or an
	// arrow key, plays at a boosted rate until it is released, as the
	// web player's long press. Each way in has its own pending timer
	// so one ending does not cancel the other's.
	rateBeforeBoost := 0.0
	startBoost := func(p *mpvplayer.Player) {
		if playerSig.Peek() != p {
			return
		}
		rateBeforeBoost = p.Snapshot().Speed
		target := longPressRate(rateBeforeBoost)
		boostSig.Set(target)
		_ = p.SetSpeed(target)
	}
	endBoost := func() {
		if boostSig.Peek() == 0 {
			return
		}
		boostSig.Set(0)
		if p := playerSig.Peek(); p != nil {
			_ = p.SetSpeed(rateBeforeBoost)
		}
	}
	ui.OnCleanup(endBoost)

	var gestureHideCancel func()
	showGesture := func(label, value string) {
		if gestureHideCancel != nil {
			gestureHideCancel()
			gestureHideCancel = nil
		}
		gestureLabel.Set(label)
		gestureValue.Set(value)
	}
	clearGesture := func() {
		if gestureHideCancel != nil {
			gestureHideCancel()
			gestureHideCancel = nil
		}
		gestureLabel.Set("")
		gestureValue.Set("")
	}
	hideGestureSoon := func() {
		if gestureHideCancel != nil {
			gestureHideCancel()
		}
		gestureHideCancel = ctx.After(900*time.Millisecond, func() {
			gestureHideCancel = nil
			gestureLabel.Set("")
			gestureValue.Set("")
		})
	}
	ui.OnCleanup(clearGesture)
	applyVolume := func(v float64) {
		volSig.Set(v)
		if p := playerSig.Peek(); p != nil {
			_ = p.SetVolume(v)
		}
	}
	var gestureBoostCancel func()
	cancelGestureBoost := func() {
		if gestureBoostCancel != nil {
			gestureBoostCancel()
			gestureBoostCancel = nil
		}
	}
	ui.OnCleanup(cancelGestureBoost)
	g := stageGesture{}
	var lastStageTap time.Time
	stagePointer := func(ev ui.PointerEvent) {
		p := playerSig.Peek()
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 || p == nil {
				return
			}
			poke()
			size := ctx.Size().Get()
			width := size.Width
			snap := p.Snapshot()
			start := pointXY{X: ev.Window.X, Y: ev.Window.Y}
			g = stageGesture{
				active: true, touch: ev.Pointer == ui.PointerTouch,
				mode: "pending", start: start,
				width: width, height: size.Height,
				edge: ev.Pointer == ui.PointerTouch && nearStageEdge(start, width, size.Height),
				side: gestureSide(ev.Window.X, width),
				// The snapshot is the player's actual volume; the
				// signal can lag it after a programmatic change.
				startVolume: snap.Volume, startBrightness: brightnessSig.Peek(),
				startSeconds: snap.Position.Seconds(), duration: snap.Duration.Seconds(),
			}
			cancelGestureBoost()
			gestureBoostCancel = ctx.After(longPressSpeed, func() {
				gestureBoostCancel = nil
				if !g.active || g.mode != "pending" {
					return
				}
				g.mode = "speed"
				startBoost(p)
			})
		case ui.PointerMove:
			if !g.active {
				return
			}
			dx, dy := ev.Window.X-g.start.X, ev.Window.Y-g.start.Y
			if g.mode == "pending" {
				if math.Hypot(float64(dx), float64(dy)) <= tapMovePx {
					return
				}
				cancelGestureBoost()
				// A mouse drag belongs to the seek bar and the click
				// that follows toggles playback, as before; only a
				// finger drags as a gesture.
				if !g.touch {
					g.mode = "none"
					return
				}
				// A drag from a system gesture strip belongs to the
				// system (back, home); the stage ignores it, and its
				// release does not toggle playback.
				if g.edge {
					g.mode = "none"
					g.suppressTap = true
					return
				}
				if g.duration > 0 && isHorizontalSwipe(g.start.X, g.start.Y, ev.Window.X, ev.Window.Y) {
					g.mode = "seek"
					g.target = g.startSeconds
				} else {
					g.mode = g.side
				}
			}
			switch g.mode {
			case "seek":
				g.target = seekForDrag(g.startSeconds, g.start.X, ev.Window.X, g.width, g.duration)
				delta := g.target - g.startSeconds
				sign := "+"
				if delta < 0 {
					sign = "-"
				}
				showGesture("player.seek", sign+clock(int(math.Abs(delta)))+" → "+clock(int(g.target)))
			case "left":
				b := brightnessForDrag(g.startBrightness, g.start.Y, ev.Window.Y)
				brightnessSig.Set(b)
				showGesture("player.brightness", strconv.Itoa(int(math.Round(b*100)))+"%")
			case "right":
				v := volumeForDrag(g.startVolume, g.start.Y, ev.Window.Y)
				applyVolume(v)
				showGesture("player.volume", strconv.Itoa(int(math.Round(v)))+"%")
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !g.active {
				return
			}
			cancelGestureBoost()
			mode, target := g.mode, g.target
			suppressTap := g.suppressTap
			g.active = false
			g.mode = ""
			g.suppressTap = false
			held := boostSig.Peek() != 0
			endBoost()
			released := ev.Kind == ui.PointerRelease
			switch mode {
			case "seek":
				if released {
					if p := playerSig.Peek(); p != nil {
						_ = p.Seek(time.Duration(target * float64(time.Second)))
					}
					poke()
					hideGestureSoon()
				} else {
					clearGesture()
				}
			case "left", "right", "speed":
				if released {
					hideGestureSoon()
				} else {
					clearGesture()
				}
			default:
				// A tap (or a mouse click) toggles playback; a press
				// held into the boost does not, nor does a drag the
				// system took.
				if released && !held && !suppressTap {
					if !a.screen.phone || !a.fullscreenSig.Peek() {
						togglePlay()
						break
					}
					since := time.Duration(-1)
					if !lastStageTap.IsZero() {
						since = ctx.Now().Sub(lastStageTap)
					}
					if stageTapAction(true, since) == tapRevealControls {
						lastStageTap = ctx.Now()
						poke()
						break
					}
					lastStageTap = time.Time{}
					togglePlay()
				}
			}
		}
	}
	seekBy := func(d time.Duration) {
		p := playerSig.Peek()
		if p == nil {
			return
		}
		next := p.Snapshot().Position + d
		if next >= 0 {
			_ = p.Seek(next)
		}
		poke()
	}
	// The arrow keys: a tap steps 5s, a hold past the same delay
	// boosts. The step waits for the release, so that a hold does not
	// step first: it steps when released before the boost began, and
	// a hold never does, nor does the key's auto-repeat under it.
	var keyBoostCancel func()
	arrowPressedAt := time.Time{}
	arrowSeek := time.Duration(0)
	heldArrows := func() int {
		n := 0
		if ctx.KeyDown(ui.KeyLeft) {
			n++
		}
		if ctx.KeyDown(ui.KeyRight) {
			n++
		}
		return n
	}
	ui.Watch(heldArrows, func(held, prev int) {
		if a.tv {
			return // a remote's arrows are tvPlayer's
		}
		if held > prev {
			p := playerSig.Peek()
			if p == nil || ctx.FocusTakesText() {
				return
			}
			arrowPressedAt = ctx.Now()
			arrowSeek = 5 * time.Second
			if ctx.KeyDown(ui.KeyLeft) && !ctx.KeyDown(ui.KeyRight) {
				arrowSeek = -5 * time.Second
			}
			poke()
			keyBoostCancel = ctx.After(longPressSpeed, func() {
				keyBoostCancel = nil
				startBoost(p)
			})
			return
		}
		if held == 0 {
			// Either arrow let go of ends it; the other still held
			// starts anew on its next press.
			cancelled := keyBoostCancel != nil
			if keyBoostCancel != nil {
				keyBoostCancel()
				keyBoostCancel = nil
			}
			// Released before the boost began and held for less than
			// its delay: a tap, which steps now.
			if cancelled && ctx.Now().Sub(arrowPressedAt) < longPressSpeed {
				seekBy(arrowSeek)
			}
			endBoost()
		}
	})
	ui.OnCleanup(func() {
		if keyBoostCancel != nil {
			keyBoostCancel()
		}
	})
	external := func() {
		a.mutate(func() error {
			return a.externalPlay(context.Background(), id)
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
			}
		})
	}
	// The phone's hand-off: the address, resolved afresh on each tap.
	copyURL := func() { a.copyStreamURL(id) }
	shareURL := func() { a.shareStreamURL(id) }
	ui.OnCleanup(func() {
		closePlayer()
		a.endPlayerScreen()
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if !ctx.FocusTakesText() {
			togglePlay()
		}
	})
	ui.Shortcut(0, ui.KeyK, func() {
		if !ctx.FocusTakesText() {
			togglePlay()
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if !a.tv && !ctx.FocusTakesText() {
			if p := playerSig.Peek(); p != nil {
				v := min(p.Snapshot().Volume+5, 100)
				volSig.Set(v)
				_ = p.SetVolume(v)
				poke()
			}
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if !a.tv && !ctx.FocusTakesText() {
			if p := playerSig.Peek(); p != nil {
				v := max(p.Snapshot().Volume-5, 0)
				volSig.Set(v)
				_ = p.SetVolume(v)
				poke()
			}
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if !ctx.FocusTakesText() {
			if p := playerSig.Peek(); p != nil {
				_ = p.SetMuted(!p.Snapshot().Muted)
				poke()
			}
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if !ctx.FocusTakesText() {
			toggleFs()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.fullscreenSig.Peek() {
			a.leavePlayerFullscreen()
			poke()
			return
		}
		// A remote's Back clears the video before it leaves it.
		if p := playerSig.Peek(); a.tv && p != nil && chromeSig.Peek() && !pinnedSnap(p.Snapshot()) {
			chromeSig.Set(false)
			return
		}
		closeAll()
	})

	var tv *tvPlayer
	ui.Box().Style(s.Dynamic(a.playerStageStyle), a.playerCursorStyle(chromeSig)).
		OnKey(func(k ui.KeyEvent) bool { return tv != nil && tv.key(k) }).
		OnPointerMove(func(_, _ float32) { poke() }).
		OnScroll(func(ev ui.ScrollEvent) bool {
			p := playerSig.Peek()
			if p == nil || ev.DY == 0 || ev.Momentum {
				return false
			}
			current := p.Snapshot().Volume
			next := volumeForWheel(current, ev.DY)
			if next == current {
				return true
			}
			applyVolume(next)
			showGesture("player.volume", strconv.Itoa(int(math.Round(next)))+"%")
			hideGestureSoon()
			poke()
			return true
		}).
		Children(func() {
			ui.Errored(a.errorBox(), func() {
				ui.Loading(a.loadingBox(), func() {
					ui.Dynamic(func() {
						pb := bundle.Get()
						if pb == nil || pb.detail == nil || pb.detail.item == nil {
							ui.Text(func() string { return a.T("common.loading") }).Style(s.TextColor(s.RGB(255, 255, 255)))
							return
						}
						p := playerSig.Get()
						if p == nil && loadErr.Peek() == "" && !attempted {
							attempted = true
							ctx.Post(func() {
								a.openEmbedded(ctx, pb, playerSig, snapSig, loadErr, volSig, subSel, audSel)
							})
						}
						if p == nil {
							errText := loadErr.Get()
							// No embedded player (loading failed or none
							// available): the blurred backdrop carries
							// the page instead of flat black.
							ui.Box().Style(s.Size(s.Fill)).Children(func() {
								a.backdropLayersFade(pb.detail.item.Backdrop(), playerBackdropFade)
								ui.Column().Style(s.Gap(14), s.Padding(func() s.Edges {
									if compactNow() {
										return s.Pad(16)
									}
									return s.Pad(28)
								}), s.MaxWidth(560)).Children(func() {
									ui.Text(pb.detail.item.Title).Style(s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255))))
									if errText != "" {
										ui.Text(errText).Style(smallMuted)
									}
									ui.Text(func() string {
										switch {
										case a.tv:
											return a.T("player.tvLocalNote")
										case a.phone():
											return a.T("player.phoneLocalNote")
										}
										return a.T("player.localNote")
									}).Style(s.TextColor(s.RGB(255, 255, 255)))
									switch {
									case a.tv:
										// No clipboard, share sheet or host
										// player a remote could use.
									case a.phone():
										ui.PrimaryButton(func() string { return a.T("player.copyURL") }).Label("Copy stream URL").
											OnClick(func() { a.copyStreamURL(id) })
										ui.Button(func() string { return a.T("player.share") }).Label("Open in another app").
											OnClick(func() { a.shareStreamURL(id) })
									default:
										ui.PrimaryButton(func() string { return a.T("player.openExternal") }).Label("Open external player").
											OnClick(external)
									}
									ui.Button(func() string { return a.T("player.close") }).Label("Close").
										OnClick(func() { a.router.Back() })
								})
							})
							return
						}
						item := pb.detail.item
						showID := showIDOf(item)
						inShow := item.Type == "episode" && showID != ""
						// playNext opens the next episode, or runs none
						// where there is no other.
						playNext := func(none func()) {
							// Episodes are listed by their default version,
							// so anchor next-episode lookup on that row.
							curID := defaultVersionID(item)
							a.mutate(func() error {
								eps, err := a.api.Episodes(context.Background(), showID)
								nextEps = eps
								return err
							}, func(err error) {
								if err != nil {
									return
								}
								if next := nextEpisodeID(curID, nextEps); next != "" {
									a.router.Replace("/play/" + next)
									return
								}
								none()
							})
						}
						if !watchesDone {
							watchesDone = true
							onEnded := func() {
								if inShow {
									playNext(func() {})
								}
							}
							a.setupPlayerWatches(p, ctx, playerSig, snapSig, durationSig, tracksSig, seekSig, subSel, audSel, chapterSel, speedSel, &subManual, &audManual, &chapterManual, &speedManual, chromeSig, &idleTicks, onEnded, pb.subtitles, a.userSubtitlePrefs(), pb.hasResolve, pb.detail.item.Language, a.userAudioPrefs(), a.locale.Peek(), saveProgress, &lastSaved)
							poke()
						}
						ui.Box().Style(s.Size(s.Fill)).Children(func() {
							mpvplayer.View(p).Style(s.Size(s.Fill))
							stage := ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill)).OnPointer(stagePointer)
							if a.tv {
								tv = &tvPlayer{
									a: a, p: p, ctx: ctx, snap: snapSig, chrome: chromeSig, idle: &idleTicks,
									toggle: togglePlay, settings: ui.NewSignal(false), target: ui.NewSignal(-1.0),
									stage: stage.Focusable().FocusRing(false).Label(item.Title),
								}
								if inShow {
									tv.next = func() { playNext(func() { a.toast(a.T("player.lastEpisode")) }) }
								}
								tv.controls(item.Title, a.metaLine(item), tvSelections{
									tracks: tracksSig, sub: subSel, aud: audSel, chapter: chapterSel, speed: speedSel, aspect: aspectSel,
									subManual: &subManual, audManual: &audManual, chapManual: &chapterManual, speedManual: &speedManual,
									subtitles: pb.subtitles,
								})
								tv.watch(item.Title, closeAll)
								return
							}
							a.embeddedControls(p, snapSig, chromeSig, boostSig, brightnessSig, gestureLabel, gestureValue, durationSig, tracksSig, seekSig, volSig, subSel, audSel, chapterSel, speedSel, aspectSel, &subManual, &audManual, &chapterManual, &speedManual, togglePlay, toggleFs, closeAll, external, copyURL, shareURL, poke, pb.detail.item.Title, a.metaLine(pb.detail.item), pb.subtitles)
						})
					})
				})
			})
		})
}

func (a *App) openEmbedded(ctx *ui.Context, pb *playerBundle, playerSig *ui.Signal[*mpvplayer.Player], snapSig *ui.Signal[*mpvplayer.Snapshot], loadErr *ui.Signal[string], volSig *ui.Signal[float64], subSel, audSel *ui.Signal[string]) {
	if !pb.embedded {
		loadErr.Set(a.T("player.localNote"))
		return
	}
	audioLangs, subLangs := preferredLangs(a.locale.Peek())
	if u := a.user.Peek(); u != nil {
		if subPrefs := parseAudioLangPrefs(u.PreferredSubtitleLangs); len(subPrefs) != 0 {
			subLangs = subPrefs
		}
		if prefs := parseAudioLangPrefs(u.PreferredAudioLangs); len(prefs) != 0 {
			audioLangs = prefs
		} else if origin := primarySubtag(pb.detail.item.Language); origin != "" {
			audioLangs = append([]string{origin}, audioLangs...)
		}
	}
	var p *mpvplayer.Player
	playerOpts := mpvplayer.Options{
		PreferredAudioLangs: audioLangs,
		PreferredSubLangs:   subLangs,
		AudioOutput:         a.playerAudioOutput,
	}
	playerOpts.OnEndFile = func(err error) {
		if err == nil {
			return
		}
		ctx.Post(func() {
			if p == nil || playerSig.Peek() != p {
				return
			}
			_ = p.Close()
			playerSig.Set(nil)
			loadErr.Set(err.Error())
		})
	}
	if pb.hasResolve {
		// Suppress mpv fuzzy external loading (it pulls in other
		// episodes' sidecars sharing the filename prefix); the
		// resolver already picked this episode's files exactly.
		playerOpts.ExtraOptions = map[string]string{"sub-auto": "no"}
	}
	applyServerTLS(&playerOpts, a.lan, a.server, pb.source)
	p, err := mpvplayer.New(playerOpts)
	if err == nil {
		startAt := resumeStartPosition(pb.detail.prog)
		subPaths := make([]string, 0, len(pb.subtitles))
		for _, sub := range pb.subtitles {
			subPaths = append(subPaths, sub.Path)
		}
		err = p.Open(pb.source, mpvplayer.OpenOptions{
			StartTime: startAt,
			Subtitles: subPaths,
			Headers:   pb.headers,
		})
	}
	if err != nil {
		if p != nil {
			_ = p.Close()
		}
		loadErr.Set(err.Error())
		return
	}
	snap := p.Snapshot()
	if snap.Volume != 0 {
		volSig.Set(snap.Volume)
	}
	if snap.SubTrackID != 0 {
		subSel.Set(strconv.FormatInt(snap.SubTrackID, 10))
	}
	if snap.AudioTrackID != 0 {
		audSel.Set(strconv.FormatInt(snap.AudioTrackID, 10))
	}
	snapSig.Set(&snap)
	playerSig.Set(p)
	if a.onPlayerOpen != nil {
		a.onPlayerOpen(p)
	}
}

// applyServerTLS lets libmpv read a stream from a server whose
// self-signed certificate the user accepted for that server. External
// URLs keep verification: the playback options only apply to this
// stream when it comes from the configured server.
func applyServerTLS(opts *mpvplayer.Options, lan bool, server Server, source string) {
	if !lan || !server.SelfSignedTLS || !sameOrigin(server.URL, source) {
		return
	}
	if opts.ExtraOptions == nil {
		opts.ExtraOptions = map[string]string{}
	}
	opts.ExtraOptions["tls-verify"] = "no"
}

// resumeStartPosition is where embedded playback starts for saved
// progress: the saved position, or 0 when there is none, the item
// was finished, or the position sits in the final 5% (replaying a
// finished item must not land on its tail). Mirrors the web player's
// resumePosition policy.
func resumeStartPosition(prog *client.Progress) time.Duration {
	if prog == nil || prog.Finished || prog.Position <= 0 {
		return 0
	}
	if prog.Duration > 0 && prog.Position*100 >= prog.Duration*95 {
		return 0
	}
	return time.Duration(prog.Position) * time.Second
}

func pinnedSnap(snap mpvplayer.Snapshot) bool {
	return snap.Paused || snap.Buffering || snap.EOF || snap.State == mpvplayer.StateEnded || snap.State == mpvplayer.StateLoading
}

// showIDOf returns the show an episode belongs to: parent_id when the
// server sets it, show_id otherwise (item responses carry the show's id
// in show_id).
func showIDOf(item *client.MediaItem) string {
	if item == nil {
		return ""
	}
	if item.ParentID != "" {
		return item.ParentID
	}
	return item.ShowID
}

// nextEpisodeID returns the following episode in (season, episode)
// order, or "" when the current episode is last or unknown. Nil
// season/episode sort as 0 (specials first).
func nextEpisodeID(currentID string, eps []client.MediaItem) string {
	if len(eps) == 0 {
		return ""
	}
	sorted := sortEpisodesByNumber(eps)
	for i, ep := range sorted {
		if ep.ID == currentID {
			if i+1 != len(sorted) {
				return sorted[i+1].ID
			}
			return ""
		}
	}
	return ""
}

func (a *App) setupPlayerWatches(p *mpvplayer.Player, ctx *ui.Context, playerSig *ui.Signal[*mpvplayer.Player], snapSig *ui.Signal[*mpvplayer.Snapshot], durationSig *ui.Signal[float64], tracksSig *ui.Signal[string], seekSig *ui.Signal[float64], subSel, audSel, chapterSel, speedSel *ui.Signal[string], subManual, audManual, chapterManual, speedManual *bool, chromeSig *ui.Signal[bool], idleTicks *int, onEnded func(), subs []client.SubtitleFile, subPrefs []string, hasResolve bool, originLang string, userPrefs []string, locale string, saveProgress func(int, int, bool), lastSaved *int) {
	wasEOF := false
	policyDone := false
	audioPolicyDone := false
	hideAfter := hideChromeTicks
	if a.tv {
		hideAfter = tvHideChromeTicks
	}
	var tick func()
	tick = func() {
		if playerSig.Peek() != p {
			return
		}
		snap := p.Snapshot()
		snapSig.Set(&snap)
		if dur := snap.Duration.Seconds(); dur != durationSig.Peek() {
			durationSig.Set(dur)
		}
		if sig := trackSignature(snap.Tracks, snap.Chapters); sig != tracksSig.Peek() {
			tracksSig.Set(sig)
		}
		if !*subManual && !policyDone {
			extCount := 0
			for _, t := range snap.Tracks {
				if t.Type == mpvplayer.TrackSub && t.External {
					extCount++
				}
			}
			if extCount != 0 {
				if chosen, isDef, ok := pickDefaultSubtitleID(snap.Tracks, subs, subPrefs, locale); ok && (isDef || len(subs) == 0 || extCount >= len(subs)) {
					policyDone = true
					if snap.SubTrackID != chosen {
						_ = p.SelectSubtitleTrack(chosen)
					}
				}
			} else if hasResolve && len(subs) == 0 {
				if chosen, ok := pickDefaultEmbeddedSubtitleID(snap.Tracks, subPrefs, locale); ok {
					if snap.SubTrackID == chosen {
						policyDone = true
					} else {
						_ = p.SelectSubtitleTrack(chosen)
					}
				}
			}
		}
		if !*audManual && !audioPolicyDone {
			if chosen, ok := pickDefaultAudioID(snap.Tracks, originLang, userPrefs, locale); ok {
				if snap.AudioTrackID == chosen {
					audioPolicyDone = true
				} else {
					_ = p.SelectAudioTrack(chosen)
				}
			}
		}
		if !*subManual {
			if snap.SubTrackID != 0 {
				subSel.Set(strconv.FormatInt(snap.SubTrackID, 10))
			} else {
				subSel.Set("-1")
			}
		}
		if !*audManual {
			target := snap.AudioTrackID
			if target == 0 {
				for _, t := range snap.Tracks {
					if t.Type == mpvplayer.TrackAudio {
						target = t.ID
						break
					}
				}
			}
			if target != 0 {
				audSel.Set(strconv.FormatInt(target, 10))
			}
		}
		if !*chapterManual {
			idx := -1
			for i, ch := range snap.Chapters {
				diff := snap.Position - ch.Start
				if float64(diff) == math.Abs(float64(diff)) {
					idx = i
				}
			}
			if idx != -1 {
				chapterSel.Set(strconv.Itoa(idx))
			}
		}
		if !*speedManual {
			for _, step := range speedSteps {
				if step == snap.Speed {
					speedSel.Set(speedLabel(step))
				}
			}
		}
		*idleTicks++
		if *idleTicks >= hideAfter && chromeSig.Peek() && !pinnedSnap(snap) {
			chromeSig.Set(false)
		}
		if snap.EOF && !wasEOF {
			saveProgress(int(snap.Position.Seconds()), int(snap.Duration.Seconds()), true)
			onEnded()
		}
		wasEOF = snap.EOF
		pos := snap.Position.Seconds()
		if seekDiffers(seekSig.Peek(), pos) {
			seekSig.Set(pos)
		}
		if int(pos)/10 != *lastSaved/10 {
			*lastSaved = int(pos)
			saveProgress(int(pos), int(snap.Duration.Seconds()), false)
		}
		ctx.After(250*time.Millisecond, tick)
	}
	tick()

	// Selection changes are applied from the widgets' OnChange hooks
	// (user interaction only), not from signal watches: snaps sync
	// the signals programmatically without side effects, and watch
	// registration callbacks must never apply a stale initial value.
}

func trackSignature(tracks []mpvplayer.Track, chapters []mpvplayer.Chapter) string {
	sig := ""
	for _, t := range tracks {
		sig += string(t.Type) + ":" + strconv.FormatInt(t.ID, 10) + ";"
	}
	for i, ch := range chapters {
		sig += "#" + strconv.Itoa(i) + ":" + strconv.FormatInt(int64(ch.Start/time.Second), 10) + ";"
	}
	return sig
}

var speedSteps = []float64{0.5, 1, 1.25, 1.5, 2, 3, 4}

var aspectOptionValues = []string{"auto", "16:9", "4:3", "1:1", "21:9"}

func mpvAspectProperty(value string) string {
	switch value {
	case "16:9", "4:3", "1:1", "21:9":
		return value
	default:
		return "no"
	}
}

func (a *App) playerAspectSelect(p *mpvplayer.Player, aspectSel *ui.Signal[string], poke func()) {
	a.playerField("player.aspect", func() {
		a.selectNamed(aspectSel, aspectOptionValues, func(v string) string {
			if v == "auto" {
				return a.T("player.aspectAuto")
			}
			return v
		}).Label("Aspect ratio").OnChange(func() {
			_ = p.SetPropertyString("video-aspect-override", mpvAspectProperty(aspectSel.Peek()))
			poke()
		})
	})
}

// playerSpeedSelect picks the playback rate.
func (a *App) playerSpeedSelect(p *mpvplayer.Player, speedSel *ui.Signal[string], speedManual *bool, poke func()) {
	a.playerField("player.speed", func() {
		a.selectNamed(speedSel, speedOptionLabels(), func(v string) string { return v + "x" }).
			Label("Speed").OnChange(func() {
			*speedManual = true
			if f, err := strconv.ParseFloat(speedSel.Peek(), 64); err == nil {
				_ = p.SetSpeed(f)
			}
			poke()
		})
	})
}

// playerField shows a setting of the player, named above it on a
// television, whose panel lists them all.
func (a *App) playerField(label string, field func()) {
	if !a.tv {
		field()
		return
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(a.T(label)).Style(fieldLbl)
		field()
	})
}

func (a *App) embeddedControls(p *mpvplayer.Player, snapSig *ui.Signal[*mpvplayer.Snapshot], chromeSig *ui.Signal[bool], boostSig *ui.Signal[float64], brightnessSig *ui.Signal[float64], gestureLabel, gestureValue *ui.Signal[string], durationSig *ui.Signal[float64], tracksSig *ui.Signal[string], seekSig, volSig *ui.Signal[float64], subSel, audSel, chapterSel, speedSel, aspectSel *ui.Signal[string], subManual, audManual, chapterManual, speedManual *bool, togglePlay, toggleFs, closeAll, external, copyURL, shareURL, poke func(), title, meta string, subtitles []client.SubtitleFile) {
	snapOf := func() mpvplayer.Snapshot {
		if sp := snapSig.Get(); sp != nil {
			return *sp
		}
		return mpvplayer.Snapshot{}
	}
	white := s.TextColor(s.RGB(255, 255, 255))
	fade := s.Of(s.Opacity(func() float32 {
		if chromeSig.Get() {
			return 1
		}
		return 0
	}), ui.Animate(&ui.Transition{Opacity: true}))
	// back leaves fullscreen before it leaves the player on a phone,
	// as the system's back gesture does.
	back := func() {
		if a.screen.phone && a.fullscreenSig.Peek() {
			a.leavePlayerFullscreen()
			poke()
			return
		}
		closeAll()
	}

	// The left-half swipe dims the picture with a black overlay whose
	// opacity is 1 - brightness, as the web player does. It passes
	// input through to the stage below.
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Background(func() s.Color {
		return s.RGBA(0, 0, 0, float32(1-brightnessSig.Get()))
	})).PassThrough(true).IgnoreInput(true)

	// The rate a held press plays at, as a pill near the top; it shows
	// only while the boost lasts.
	ui.Show(func() bool { return boostSig.Get() != 0 }, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(func() float32 { return 64 + a.playerInset(func(i ui.Insets) float32 { return i.Top }) }), s.Align(s.Center), s.Justify(s.Center)).
			Style(speedPillStyle()).Children(func() {
			ui.Text(func() string { return strconv.FormatFloat(boostSig.Get(), 'f', -1, 64) + "x" }).
				Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.RGB(255, 255, 255)))
		})
	})

	// A swipe names itself and its value in a chip in the middle of
	// the stage while it lasts, as the web player's gesture chip.
	ui.Show(func() bool { return gestureValue.Get() != "" }, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center)).
			PassThrough(true).IgnoreInput(true).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.6)), s.Radius(12), s.Padding(8, 14)).Children(func() {
				ui.Text(func() string { return a.T(gestureLabel.Get()) }).
					Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.75)))
				ui.Text(func() string { return gestureValue.Get() }).
					Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.RGB(255, 255, 255)))
			})
		})
	})

	// Gradient scrims behind the top and bottom chrome so titles and
	// controls stay readable over bright frames; they fade with the
	// chrome itself. Input passes through to the click-to-toggle
	// layer below.
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(func() float32 {
		return 96 + a.playerInset(func(i ui.Insets) float32 { return i.Top })
	}), ui.GradientFill(playerTopScrim), fade).PassThrough(true).IgnoreInput(true)
	ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(func() float32 {
		return 150 + a.playerInset(func(i ui.Insets) float32 { return i.Bottom })
	}), ui.GradientFill(playerBottomScrim), fade).PassThrough(true).IgnoreInput(true)

	// Center overlays: buffering spinner and big play/replay affordance.
	ui.Box().Style(s.Position(s.Absolute), s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).
		PassThrough(true).IgnoreInput(true).Children(func() {
		ui.Show(func() bool {
			snap := snapOf()
			return snap.Buffering || snap.State == mpvplayer.StateLoading
		}, func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Spinner().Style(s.Width(44), s.Height(44), s.TextColor(s.RGB(255, 255, 255)))
				ui.Text(func() string { return a.T("player.buffering") }).Style(white)
			})
		})
		ui.Show(func() bool {
			snap := snapOf()
			return snap.Paused && !snap.Buffering && snap.State != mpvplayer.StateEnded
		}, func() {
			b := ui.Button("").Label("Play").Style(s.Width(76), s.Height(76), s.Radius(999),
				s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).OnClick(togglePlay)
			b.Children(func() { ui.Icon(iconPlay).Style(s.FontSize(38), white) })
		})
		ui.Show(func() bool { return snapOf().State == mpvplayer.StateEnded }, func() {
			b := ui.Button("").Label("Replay").Style(s.Width(76), s.Height(76), s.Radius(999),
				s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).OnClick(togglePlay)
			b.Children(func() { ui.Icon(iconReplay).Style(s.FontSize(36), white) })
		})
	})

	// Top bar: back, title/meta, external and fullscreen actions.
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Padding(func() s.Edges {
		return s.Pad(12+a.playerInset(func(i ui.Insets) float32 { return i.Top }),
			16+a.playerInset(func(i ui.Insets) float32 { return i.Right }),
			12,
			16+a.playerInset(func(i ui.Insets) float32 { return i.Left }))
	}), fade).
		IgnoreInput(func() bool { return !chromeSig.Get() }).PassThrough(true).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			a.iconBtn(iconChevronL, "Back", back)
			ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)), s.MaxLines(1)))
				if meta != "" {
					ui.Text(meta).Style(s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.75))))
				}
			})
			ui.Spacer()
		})
	})

	// Bottom panel: seek row plus transport controls on a translucent card.
	ui.Box().Style(s.Position(s.Absolute),
		s.Bottom(func() float32 { return 14 + a.playerInset(func(i ui.Insets) float32 { return i.Bottom }) }),
		s.Left(func() float32 { return 14 + a.playerInset(func(i ui.Insets) float32 { return i.Left }) }),
		s.Right(func() float32 { return 14 + a.playerInset(func(i ui.Insets) float32 { return i.Right }) }), fade).
		Hidden(compactNow).
		IgnoreInput(func() bool { return !chromeSig.Get() }).Children(func() {
		ui.Column().Style(s.Background(s.RGBA(10, 10, 12, 0.66)), s.Radius(16), s.Padding(10, 14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return clock(int(snapOf().Position.Seconds())) }).
					Style(s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85))))
				ui.Dynamic(func() {
					ui.Slider(seekSig, 0, max(durationSig.Get(), 0.001)).Label("Position").Style(s.Grow(1)).
						OnChange(func() {
							v := seekSig.Peek()
							if seekDiffers(v, p.Snapshot().Position.Seconds()) {
								_ = p.Seek(time.Duration(v * float64(time.Second)))
							}
							poke()
						})
				})
				ui.Text(func() string { return clock(int(snapOf().Duration.Seconds())) }).
					Style(s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85))))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				playBtn := pillButton("Play/Pause", togglePlay)
				playBtn.Children(func() {
					ui.Icon(func() *ui.SVG {
						snap := snapOf()
						if snap.State == mpvplayer.StateEnded {
							return iconReplay
						}
						if snap.Paused {
							return iconPlay
						}
						return iconPause
					}).Style(s.FontSize(20))
				})
				a.seek5Btn(iconBack5, "Back 5 seconds", func() {
					next := p.Snapshot().Position - 5*time.Second
					if next >= 0 {
						_ = p.Seek(next)
					}
					poke()
				})
				a.seek5Btn(iconFwd5, "Forward 5 seconds", func() {
					_ = p.Seek(p.Snapshot().Position + 5*time.Second)
					poke()
				})
				volBtn := pillButton("Mute", func() {
					_ = p.SetMuted(!p.Snapshot().Muted)
					poke()
				})
				volBtn.Children(func() {
					ui.Icon(func() *ui.SVG {
						snap := snapOf()
						if snap.Muted {
							return iconVolMuted
						}
						if volumeIsHigh(snap.Volume) {
							return iconVolHigh
						}
						return iconVolLow
					}).Style(s.FontSize(19))
				})
				ui.Slider(volSig, 0, 100).Label("Volume").Style(s.Width(90)).
					OnChange(func() {
						_ = p.SetVolume(volSig.Peek())
						poke()
					})
				ui.Spacer()
				a.playerSpeedSelect(p, speedSel, speedManual, poke)
				a.playerAspectSelect(p, aspectSel, poke)
				a.playerTrackSelects(p, snapSig, tracksSig, subSel, audSel, chapterSel, subManual, audManual, chapterManual, subtitles, poke)
				// A phone has no server-side players to reach (a wide
				// tablet shows this panel, not the sheet).
				if a.phone() {
					a.iconBtn(iconCopy, a.T("player.copyURL"), copyURL)
					a.iconBtn(iconShare, a.T("player.share"), shareURL)
				} else {
					a.iconBtn(iconExternal, a.T("player.openExternal"), external)
				}
				if a.Window() != nil {
					a.fullscreenBtn(toggleFs)
				}
			})
		})
	})

	// Phone controls: seek plus transport, with everything else in a
	// sheet a thumb reaches, instead of the desktop's wide panel.
	settingsOpen := ui.NewSignal(false)
	ui.Show(compactNow, func() {
		ui.Box().Style(s.Position(s.Absolute),
			s.Bottom(func() float32 { return 8 + a.playerInset(func(i ui.Insets) float32 { return i.Bottom }) }),
			s.Left(func() float32 { return 8 + a.playerInset(func(i ui.Insets) float32 { return i.Left }) }),
			s.Right(func() float32 { return 8 + a.playerInset(func(i ui.Insets) float32 { return i.Right }) }), fade).
			IgnoreInput(func() bool { return !chromeSig.Get() }).Children(func() {
			ui.Column().Style(s.Background(s.RGBA(10, 10, 12, 0.66)), s.Radius(16), s.Padding(8, 10), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return clock(int(snapOf().Position.Seconds())) }).
						Style(s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85))))
					ui.Dynamic(func() {
						ui.Slider(seekSig, 0, max(durationSig.Get(), 0.001)).Label("Position").Style(s.Grow(1)).
							OnChange(func() {
								v := seekSig.Peek()
								if seekDiffers(v, p.Snapshot().Position.Seconds()) {
									_ = p.Seek(time.Duration(v * float64(time.Second)))
								}
								poke()
							})
					})
					ui.Text(func() string { return clock(int(snapOf().Duration.Seconds())) }).
						Style(s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.85))))
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					a.seek5Btn(iconBack5, "Back 5 seconds", func() {
						next := p.Snapshot().Position - 5*time.Second
						if next >= 0 {
							_ = p.Seek(next)
						}
						poke()
					})
					playBtn := pillButton("Play/Pause", togglePlay)
					playBtn.Children(func() {
						ui.Icon(func() *ui.SVG {
							snap := snapOf()
							if snap.State == mpvplayer.StateEnded {
								return iconReplay
							}
							if snap.Paused {
								return iconPlay
							}
							return iconPause
						}).Style(s.FontSize(22))
					})
					a.seek5Btn(iconFwd5, "Forward 5 seconds", func() {
						_ = p.Seek(p.Snapshot().Position + 5*time.Second)
						poke()
					})
					ui.Spacer()
					a.fullscreenBtn(toggleFs)
					more := pillButton(a.T("player.settings"), func() { settingsOpen.Set(true) })
					more.Children(func() { ui.Icon(iconMore).Style(s.FontSize(20)) })
				})
			})
		})
		mobile.Sheet(settingsOpen, mobile.SheetOptions{
			Detents: []float32{0.6, 0.92},
			Label:   a.T("player.settings"),
		}, func() {
			ui.ScrollView().Style(s.Grow(1), s.Padding(16, 16)).Children(func() {
				ui.Column().Style(s.Gap(14)).Children(func() {
					ui.Text(func() string { return a.T("player.settings") }).
						Style(s.Of(s.FontSize(18), s.FontWeight(s.Bold)))
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						volBtn := pillButton("Mute", func() {
							_ = p.SetMuted(!p.Snapshot().Muted)
							poke()
						})
						volBtn.Children(func() {
							ui.Icon(func() *ui.SVG {
								snap := snapOf()
								if snap.Muted {
									return iconVolMuted
								}
								if volumeIsHigh(snap.Volume) {
									return iconVolHigh
								}
								return iconVolLow
							}).Style(s.FontSize(19))
						})
						ui.Slider(volSig, 0, 100).Label("Volume").Style(s.Grow(1)).
							OnChange(func() {
								_ = p.SetVolume(volSig.Peek())
								poke()
							})
						ui.Text(func() string { return strconv.Itoa(int(snapOf().Volume)) + "%" }).
							Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
					})
					a.playerSpeedSelect(p, speedSel, speedManual, poke)
					a.playerAspectSelect(p, aspectSel, poke)
					ui.Dynamic(func() {
						a.playerTrackSelects(p, snapSig, tracksSig, subSel, audSel, chapterSel, subManual, audManual, chapterManual, subtitles, poke)
					})
					// A phone cannot reach the server's players; it hands
					// the address to an app on the phone instead.
					if a.phone() {
						ui.Button(func() string { return a.T("player.copyURL") }).Label("Copy stream URL").
							OnClick(func() {
								settingsOpen.Set(false)
								copyURL()
							})
						ui.Button(func() string { return a.T("player.share") }).Label("Open in another app").
							OnClick(func() {
								settingsOpen.Set(false)
								shareURL()
							})
					} else {
						ui.Button(func() string { return a.T("player.openExternal") }).Label("Open external player").
							OnClick(func() {
								settingsOpen.Set(false)
								external()
							})
					}
				})
			})
		})
	})
}

// errNoStreamAddress says the item has no address to hand to another app.
var errNoStreamAddress = errors.New("this item has no stream address")

// streamAddress resolves the item's playable address again for the UI
// thread: a LAN client's presigned URL expires, so a copy or a share
// must not reuse the one the player opened with.
func (a *App) streamAddress(id string, done func(address string, err error)) {
	ctx := ui.Current()
	go func() {
		var (
			address string
			err     error
		)
		if a.resolver == nil {
			err = errNoStreamAddress
		} else if address, err = a.resolver.ResolvePlaybackSource(context.Background(), id); err == nil && address == "" {
			err = errNoStreamAddress
		}
		ctx.Post(func() { done(address, err) })
	}()
}

// copyStreamURL puts the item's address on the clipboard, for pasting
// into another player on this device.
func (a *App) copyStreamURL(id string) {
	a.streamAddress(id, func(address string, err error) {
		if err != nil {
			a.toast(a.errText(err))
			return
		}
		if err := a.writeClipboard(address); err != nil {
			a.toast(err.Error())
			return
		}
		a.toast(a.T("player.urlCopied"))
	})
}

// shareStreamURL shows the system share sheet, where a video app takes
// the address and plays it. The sheet waits for the platform, so it
// runs off the UI thread (blocking there would keep the sheet from
// ever appearing).
func (a *App) shareStreamURL(id string) {
	ctx := ui.Current()
	a.streamAddress(id, func(address string, err error) {
		if err != nil {
			a.toast(a.errText(err))
			return
		}
		go func() {
			if err := a.shareLink(address); err != nil {
				ctx.Post(func() { a.toast(err.Error()) })
			}
		}()
	})
}

// playerTrackSelects shows the subtitle, audio and chapter selectors,
// rebuilt as the tracks arrive. It must run inside a Dynamic.
func (a *App) playerTrackSelects(p *mpvplayer.Player, snapSig *ui.Signal[*mpvplayer.Snapshot], tracksSig *ui.Signal[string], subSel, audSel, chapterSel *ui.Signal[string], subManual, audManual, chapterManual *bool, subtitles []client.SubtitleFile, poke func()) {
	tracksSig.Get()
	snap := mpvplayer.Snapshot{}
	if sp := snapSig.Peek(); sp != nil {
		snap = *sp
	}
	subs := []mpvplayer.Track{}
	auds := []mpvplayer.Track{}
	for _, t := range snap.Tracks {
		switch t.Type {
		case mpvplayer.TrackSub:
			subs = append(subs, t)
		case mpvplayer.TrackAudio:
			auds = append(auds, t)
		}
	}
	if len(subs) != 0 {
		subtitlesByPath := make(map[string]client.SubtitleFile, len(subtitles))
		for _, sub := range subtitles {
			subtitlesByPath[sub.Path] = sub
		}
		options := make([]string, 0, 1+len(subs))
		options = append(options, "-1")
		for _, t := range subs {
			options = append(options, strconv.FormatInt(t.ID, 10))
		}
		a.playerField("player.subtitles", func() {
			a.selectNamed(subSel, options, func(v string) string {
				if v == "-1" {
					return a.T("player.subOff")
				}
				for _, t := range subs {
					if strconv.FormatInt(t.ID, 10) == v {
						if sub, ok := subtitlesByPath[t.ExternalFilename]; t.External && ok {
							return a.externalSubtitleLabel(sub)
						}
						return trackLabel(t)
					}
				}
				return v
			}).Label("Subtitle track").OnChange(func() {
				*subManual = true
				if subSel.Peek() == "-1" {
					_ = p.DisableSubtitleTrack()
				} else if id, err := strconv.ParseInt(subSel.Peek(), 10, 64); err == nil {
					_ = p.SelectSubtitleTrack(id)
				}
				poke()
			})
		})
	}
	if len(auds) != 0 {
		options := make([]string, 0, len(auds))
		for _, t := range auds {
			options = append(options, strconv.FormatInt(t.ID, 10))
		}
		a.playerField("player.audio", func() {
			a.selectNamed(audSel, options, func(v string) string {
				for _, t := range auds {
					if strconv.FormatInt(t.ID, 10) == v {
						return trackLabel(t)
					}
				}
				return v
			}).Label("Audio track").OnChange(func() {
				*audManual = true
				if id, err := strconv.ParseInt(audSel.Peek(), 10, 64); err == nil {
					_ = p.SelectAudioTrack(id)
				}
				poke()
			})
		})
	}
	if len(snap.Chapters) != 0 {
		options := make([]string, 0, len(snap.Chapters))
		for i := range snap.Chapters {
			options = append(options, strconv.Itoa(i))
		}
		a.playerField("player.chapter", func() {
			a.selectNamed(chapterSel, options, func(v string) string {
				idx, err := strconv.Atoi(v)
				if err != nil {
					return v
				}
				if float64(idx) != math.Abs(float64(idx)) || min(idx, len(snap.Chapters)-1) != idx {
					return v
				}
				ch := snap.Chapters[idx]
				if ch.Title != "" {
					return ch.Title
				}
				return clock(int(ch.Start.Seconds()))
			}).Label("Chapter").OnChange(func() {
				*chapterManual = true
				idx, err := strconv.Atoi(chapterSel.Peek())
				if err == nil && float64(idx) == math.Abs(float64(idx)) && min(idx, len(snap.Chapters)-1) == idx {
					_ = p.Seek(snap.Chapters[idx].Start)
				}
				poke()
			})
		})
	}
}
