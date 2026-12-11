package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/unicode"
)

// TestExternalSubtitlesListAndServe verifies Jellyfin-style same-directory
// subtitle discovery through the real route stack: listing parses naming
// suffixes, serving returns the indexed file's bytes, and library access
// rules apply (denied library -> 404).
func TestExternalSubtitlesListAndServe(t *testing.T) {
	fx := setupMediaAccessRouter(t)

	mediaRepo := repository.NewMediaRepository(fx.db)
	item, err := mediaRepo.Get(context.Background(), fx.mediaAllowed)
	require.NoError(t, err)
	require.NotNil(t, item)
	dir := filepath.Dir(item.FilePath) // media base name: "allowed"

	sidecars := map[string]string{
		"allowed.zh.ass":                    "[Script Info]\nTitle: zh\n",
		"allowed.en.sdh.srt":                "1\n00:00:00,000 --> 00:00:01,000\nHello\n",
		"allowed.[Group].ja.zh.default.ass": "[Script Info]\nTitle: ja/zh\n",
		"allowed2.zh.ass":                   "decoy: different media base",
		"other.zh.ass":                      "decoy: unrelated file",
		"allowed.poster.txt":                "decoy: unsupported format",
	}
	for name, content := range sidecars {
		// Fixture media files share this directory; basename matching
		// must isolate allowed.mkv's sidecars from the others.
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}

	// List as the restricted user (allowed library).
	rec := doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaAllowed+"/subtitles", fx.normalToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.NotContains(t, rec.Body.String(), dir, "list response must not leak filesystem paths")

	var envelope struct {
		Data ExternalSubtitleListResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	subs := envelope.Data.Subtitles
	require.Len(t, subs, 3, "only allowed.* sidecars in supported formats")

	// ReadDir order is by file name: "[Group]..." < "en..." < "zh...".
	assert.Equal(t, ExternalSubtitleResponse{
		Index: 0, FileName: "allowed.[Group].ja.zh.default.ass",
		Language: "zh", Title: "[Group].ja", Format: "ass", Default: true,
	}, subs[0])
	assert.Equal(t, ExternalSubtitleResponse{
		Index: 1, FileName: "allowed.en.sdh.srt",
		Language: "en", Format: "srt", HearingImpaired: true,
	}, subs[1])
	assert.Equal(t, ExternalSubtitleResponse{
		Index: 2, FileName: "allowed.zh.ass",
		Language: "zh", Format: "ass",
	}, subs[2])

	// Serve the indexed SRT file.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaAllowed+"/subtitles/1", fx.normalToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Equal(t, sidecars["allowed.en.sdh.srt"], rec.Body.String())

	// Out-of-range and malformed indexes are 404.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaAllowed+"/subtitles/9", fx.normalToken, "")
	requireDenied404(t, rec, "subtitle index out of range")
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaAllowed+"/subtitles/abc", fx.normalToken, "")
	requireDenied404(t, rec, "subtitle index malformed")

	// Denied library stays hidden (404) for the restricted user.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaDenied+"/subtitles", fx.normalToken, "")
	requireDenied404(t, rec, "subtitles of denied library")

	// Admin sees the denied library's media; it has no sidecars of its own
	// even though allowed.* files share the directory.
	rec = doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaDenied+"/subtitles", fx.adminToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"subtitles":[]`)
}

// TestExternalSubtitleServesUTF16AsUTF8 covers legacy-encoded sidecars:
// a UTF-16LE-with-BOM .ass (common for anime releases) must be served as
// UTF-8 text so the browser/liberika can parse its cues.
func TestExternalSubtitleServesUTF16AsUTF8(t *testing.T) {
	fx := setupMediaAccessRouter(t)

	mediaRepo := repository.NewMediaRepository(fx.db)
	item, err := mediaRepo.Get(context.Background(), fx.mediaAllowed)
	require.NoError(t, err)
	require.NotNil(t, item)
	dir := filepath.Dir(item.FilePath)

	const utf8Text = "[Script Info]\r\nTitle: 攻壳机动队\r\n"
	encoded, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(utf8Text))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "allowed.zh.ass"), encoded, 0o644))

	rec := doReq(t, fx.router, http.MethodGet, "/api/v1/media/"+fx.mediaAllowed+"/subtitles/0", fx.normalToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Equal(t, utf8Text, rec.Body.String())
}
