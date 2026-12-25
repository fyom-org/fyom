package desktopui

import (
	"context"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/fyom-org/fyom/internal/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func epItem(id string, season, episode int) client.MediaItem {
	return client.MediaItem{
		ID: id, Type: "episode", Title: id,
		Season: new(season), Episode: new(episode),
	}
}

func TestNextEpisodeID(t *testing.T) {
	eps := []client.MediaItem{
		epItem("s1e2", 1, 2),
		epItem("s1e1", 1, 1),
		epItem("s2e1", 2, 1),
		epItem("sp1", 0, 1),
	}
	cases := map[string]string{
		"s1e1": "s1e2",
		"s1e2": "s2e1",
		"s2e1": "",
		"sp1":  "s1e1",
		"gone": "",
	}
	for current, want := range cases {
		if got := nextEpisodeID(current, eps); got != want {
			t.Errorf("nextEpisodeID(%q) = %q, want %q", current, got, want)
		}
	}
	if got := nextEpisodeID("x", nil); got != "" {
		t.Errorf("empty list: got %q", got)
	}
	// Input order must not be mutated.
	if eps[0].ID != "s1e2" {
		t.Errorf("input mutated: first=%q", eps[0].ID)
	}
}

func TestResolveShowPlayTarget(t *testing.T) {
	mk := func(id string, season, episode int, status string) client.MediaItem {
		m := epItem(id, season, episode)
		m.UserStatus = status
		m.ShowID = "show1"
		return m
	}
	eps := []client.MediaItem{
		mk("s1e2", 1, 2, ""),
		mk("sp1", 0, 1, ""),
		mk("s1e1", 1, 1, "watched"),
		mk("s1e3", 1, 3, ""),
		mk("s2e1", 2, 1, ""),
	}
	cont := func(id, showID string) client.MediaItem {
		m := epItem(id, 1, 3)
		m.ShowID = showID
		return m
	}

	// In-progress episode for this show wins.
	if got := resolveShowPlayTarget("show1", eps, []client.MediaItem{cont("s1e3", "show1")}); got != "s1e3" {
		t.Errorf("in-progress: got %q, want s1e3", got)
	}
	// In-progress from another show is ignored; watched s1e1 -> next s1e2.
	if got := resolveShowPlayTarget("show1", eps, []client.MediaItem{cont("s1e3", "other")}); got != "s1e2" {
		t.Errorf("other-show continue: got %q, want s1e2", got)
	}
	// No records at all: S1E1, skipping the S0 special.
	fresh := []client.MediaItem{
		mk("s1e2", 1, 2, ""),
		mk("sp1", 0, 1, ""),
		mk("s1e1", 1, 1, ""),
	}
	if got := resolveShowPlayTarget("show1", fresh, nil); got != "s1e1" {
		t.Errorf("no records: got %q, want s1e1", got)
	}

	allWatched := []client.MediaItem{
		mk("sp1", 0, 1, "watched"),
		mk("s1e1", 1, 1, "watched"),
		mk("s1e2", 1, 2, "watched"),
	}
	if got := resolveShowPlayTarget("show1", allWatched, nil); got != "s1e1" {
		t.Errorf("all watched: got %q, want s1e1", got)
	}

	specialsOnly := []client.MediaItem{mk("sp2", 0, 2, ""), mk("sp1", 0, 1, "")}
	if got := resolveShowPlayTarget("show1", specialsOnly, nil); got != "sp1" {
		t.Errorf("specials only: got %q, want sp1", got)
	}

	if got := resolveShowPlayTarget("show1", nil, nil); got != "" {
		t.Errorf("empty: got %q, want empty", got)
	}
	// Continue entry not in the episode list is ignored.
	if got := resolveShowPlayTarget("show1", eps, []client.MediaItem{cont("gone", "show1")}); got != "s1e2" {
		t.Errorf("stale continue: got %q, want s1e2", got)
	}
}

func TestResumeStartPosition(t *testing.T) {
	cases := []struct {
		name string
		prog *client.Progress
		want time.Duration
	}{
		{"nil", nil, 0},
		{"no progress", &client.Progress{}, 0},
		{"mid-item", &client.Progress{Position: 600, Duration: 3600}, 600 * time.Second},
		{"finished", &client.Progress{Position: 600, Duration: 3600, Finished: true}, 0},
		{"just before 95%", &client.Progress{Position: 3419, Duration: 3600}, 3419 * time.Second},
		{"at 95%", &client.Progress{Position: 3420, Duration: 3600}, 0},
		{"at end", &client.Progress{Position: 3600, Duration: 3600}, 0},
		{"unknown duration resumes", &client.Progress{Position: 600}, 600 * time.Second},
	}
	for _, tc := range cases {
		if got := resumeStartPosition(tc.prog); got != tc.want {
			t.Errorf("%s: resumeStartPosition = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFetchPlayerBundleSubtitles(t *testing.T) {
	app := newTestApp()
	want := []client.SubtitleFile{{Path: "/media/clip.zh.ass", Language: "zh", Default: true}}
	app.SetPlaybackResolver(fakeResolver{src: "/media/clip.mkv", subs: want})
	pb, err := app.fetchPlayerBundle(context.Background(), "m1")
	require.NoError(t, err)
	assert.True(t, pb.hasResolve)
	assert.True(t, pb.embedded)
	assert.Equal(t, want, pb.subtitles)
}

func TestPickDefaultSubtitleID(t *testing.T) {
	sub := func(id int64, lang, file string, ext bool) mpvplayer.Track {
		return mpvplayer.Track{ID: id, Type: mpvplayer.TrackSub, Lang: lang, External: ext, ExternalFilename: file}
	}
	tracks := []mpvplayer.Track{
		{ID: 1, Type: mpvplayer.TrackSub, Lang: "eng", Title: "English"},
		sub(2, "zh", "/m/ep.zh.srt", true),
		sub(3, "ja", "/m/ep.ja.zh.default.ass", true),
		sub(4, "ja", "/m/ep.ja.ass", true),
	}
	files := []client.SubtitleFile{
		{Path: "/m/ep.zh.srt", Language: "zh"},
		{Path: "/m/ep.ja.zh.default.ass", Language: "zh", Default: true},
		{Path: "/m/ep.ja.ass", Language: "ja"},
	}

	// Default flag (from sidecar parsing) wins over language match.
	id, _, ok := pickDefaultSubtitleID(tracks, files, nil, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(3), id)

	// Without any default flag, UI language match wins (first ja
	// external in list order, id 3 via its track lang).
	files[1].Default = false
	files[1].Language = "zh"
	id, _, ok = pickDefaultSubtitleID(tracks, files, nil, "ja")
	assert.True(t, ok)
	assert.Equal(t, int64(3), id)

	// No language match: first external wins.
	id, _, ok = pickDefaultSubtitleID(tracks, files, nil, "ko")
	assert.True(t, ok)
	assert.Equal(t, int64(2), id)

	// Track-level Default flag (mpv) also wins.
	tracks[0].Default = true
	embeddedOnly := []mpvplayer.Track{tracks[0], tracks[1]}
	id, _, ok = pickDefaultSubtitleID(embeddedOnly, files, nil, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(2), id)

	// No external tracks: no override.
	_, _, ok = pickDefaultSubtitleID(tracks[:1], nil, nil, "en")
	assert.False(t, ok)
}

func TestPickDefaultSubtitleUserPref(t *testing.T) {
	sub := func(id int64, lang, file string) mpvplayer.Track {
		return mpvplayer.Track{ID: id, Type: mpvplayer.TrackSub, Lang: lang, External: true, ExternalFilename: file}
	}
	tracks := []mpvplayer.Track{
		sub(2, "zh", "/m/a.zh.srt"),
		sub(3, "ja", "/m/a.ja.default.ass"),
		sub(4, "eng", "/m/a.en.srt"),
	}
	files := []client.SubtitleFile{
		{Path: "/m/a.zh.srt", Language: "zh"},
		{Path: "/m/a.ja.default.ass", Language: "ja", Default: true},
		{Path: "/m/a.en.srt", Language: "en"},
	}

	// User preference wins over default flag and locale.
	id, _, ok := pickDefaultSubtitleID(tracks, files, []string{"en"}, "zh")
	assert.True(t, ok)
	assert.Equal(t, int64(4), id)

	// Later preference entries are tried in order.
	id, _, ok = pickDefaultSubtitleID(tracks, files, []string{"fr", "en"}, "zh")
	assert.True(t, ok)
	assert.Equal(t, int64(4), id)

	// No preference match: default flag wins.
	id, def, ok := pickDefaultSubtitleID(tracks, files, []string{"fr"}, "zh")
	assert.True(t, ok)
	assert.True(t, def)
	assert.Equal(t, int64(3), id)
}

func TestPickDefaultEmbeddedSubtitleID(t *testing.T) {
	emb := func(id int64, lang string, def bool) mpvplayer.Track {
		return mpvplayer.Track{ID: id, Type: mpvplayer.TrackSub, Lang: lang, Default: def}
	}
	tracks := []mpvplayer.Track{
		emb(1, "en", false),
		emb(2, "ja", true),
		emb(3, "zh-CN", false),
		{ID: 9, Type: mpvplayer.TrackSub, Lang: "zh", External: true, ExternalFilename: "/m/a.zh.srt"},
	}

	// User preference wins over default flag.
	id, ok := pickDefaultEmbeddedSubtitleID(tracks, []string{"zh"}, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(3), id)

	// Default flag wins over locale.
	id, ok = pickDefaultEmbeddedSubtitleID(tracks, nil, "zh")
	assert.True(t, ok)
	assert.Equal(t, int64(2), id)

	noDef := []mpvplayer.Track{emb(1, "en", false), emb(3, "zh-CN", false)}
	id, ok = pickDefaultEmbeddedSubtitleID(noDef, nil, "zh")
	assert.True(t, ok)
	assert.Equal(t, int64(3), id)

	id, ok = pickDefaultEmbeddedSubtitleID(noDef, nil, "fr")
	assert.True(t, ok)
	assert.Equal(t, int64(1), id)

	_, ok = pickDefaultEmbeddedSubtitleID(nil, nil, "en")
	assert.False(t, ok)
}

func TestExternalSubtitleLabelMatchesWeb(t *testing.T) {
	app := newTestApp()
	sub := client.SubtitleFile{
		Path:            "/tmp/fyom-subtitle-random.ass",
		FileName:        "Film.zh.[Group].default.forced.sdh.ass",
		Language:        "zh",
		Title:           "[Group]",
		Default:         true,
		Forced:          true,
		HearingImpaired: true,
	}
	assert.Equal(t, "zh · [Group] · Default · Forced · Hearing impaired", app.externalSubtitleLabel(sub))
	assert.Equal(t, "Film.srt", app.externalSubtitleLabel(client.SubtitleFile{FileName: "Film.srt"}))
	assert.Equal(t, "Film.sup", app.externalSubtitleLabel(client.SubtitleFile{Path: "/media/Film.sup"}))
}

func TestPickDefaultAudioID(t *testing.T) {
	aud := func(id int64, lang string, def bool) mpvplayer.Track {
		return mpvplayer.Track{ID: id, Type: mpvplayer.TrackAudio, Lang: lang, Default: def}
	}
	tracks := []mpvplayer.Track{
		aud(1, "ja", true),
		aud(2, "en", true),
		aud(3, "zh", false),
	}

	// Explicit user preference wins over origin and default.
	id, ok := pickDefaultAudioID(tracks, "ja", []string{"en"}, "zh")
	assert.True(t, ok)
	assert.Equal(t, int64(2), id)

	// Origin language wins over default flag and UI locale.
	id, ok = pickDefaultAudioID(tracks, "jpn", nil, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(1), id)

	// No origin: default flag wins over UI locale.
	id, ok = pickDefaultAudioID(tracks, "", nil, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(1), id)

	// No origin and no default flags: UI locale wins.
	tracks[0].Default = false
	tracks[1].Default = false
	id, ok = pickDefaultAudioID(tracks, "", nil, "en")
	assert.True(t, ok)
	assert.Equal(t, int64(2), id)

	// Nothing matches: first audio track.
	id, ok = pickDefaultAudioID(tracks, "", nil, "ko")
	assert.True(t, ok)
	assert.Equal(t, int64(1), id)

	// No audio tracks.
	_, ok = pickDefaultAudioID(nil, "ja", nil, "en")
	assert.False(t, ok)
}
