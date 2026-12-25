package desktopui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/client"
	"github.com/fyom-org/fyom/internal/playback"
)

func TestClientAbsoluteURL(t *testing.T) {
	remote := client.New("http://media.local:27402/")
	if got := remote.AbsoluteURL("/api/v1/media/m1/stream"); got != "http://media.local:27402/api/v1/media/m1/stream" {
		t.Fatalf("relative = %q", got)
	}
	if got := remote.AbsoluteURL("api/v1/x"); got != "http://media.local:27402/api/v1/x" {
		t.Fatalf("without slash = %q", got)
	}
	if got := remote.AbsoluteURL("https://s3.example/x?signature=1"); got != "https://s3.example/x?signature=1" {
		t.Fatalf("absolute = %q", got)
	}
}

func TestRemoteResolverLaunchesOnDesktop(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/library/m1":
			_, _ = w.Write([]byte(`{"data":{"id":"m1","type":"movie","stream_url":"/api/v1/media/m1/stream?token=abc"}}`))
		case "/api/v1/media/m1/progress":
			_, _ = w.Write([]byte(`{"data":{"position":42,"duration":600}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	resolver := &remoteResolver{api: client.New(ts.URL)}
	var gotTarget playback.LaunchTarget
	gotPosition := -1
	resolver.launchResolved = func(target playback.LaunchTarget, position int) error {
		gotTarget = target
		gotPosition = position
		return nil
	}
	if err := resolver.LaunchExternal(context.Background(), "m1"); err != nil {
		t.Fatal(err)
	}
	if gotTarget.Kind != playback.TargetURL || gotTarget.Value != ts.URL+"/api/v1/media/m1/stream?token=abc" {
		t.Fatalf("launch target = %+v", gotTarget)
	}
	if gotPosition != 42 {
		t.Fatalf("launch position = %d, want 42", gotPosition)
	}
}

type recordingExternalResolver struct {
	fakeResolver
	itemID string
}

func (r *recordingExternalResolver) LaunchExternal(_ context.Context, itemID string) error {
	r.itemID = itemID
	return nil
}

func TestRemoteAppExternalPlayUsesLocalResolver(t *testing.T) {
	api := &fakeAPI{}
	resolver := &recordingExternalResolver{}
	app := newLANApp(api, &MemoryTokenStore{}, Server{ID: "s1", URL: "http://media.local"}, resolver)
	if err := app.externalPlay(context.Background(), "m1"); err != nil {
		t.Fatal(err)
	}
	if resolver.itemID != "m1" {
		t.Fatalf("local launch item = %q, want m1", resolver.itemID)
	}
	if api.extPlayID != "" {
		t.Fatalf("remote server launch was called for %q", api.extPlayID)
	}
}

func TestRemoteResolverSubtitlesAndHeaders(t *testing.T) {
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if gotAuth != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized"}}`))
			return
		}
		switch r.URL.Path {
		case "/api/v1/media/m1/subtitles":
			_, _ = w.Write([]byte(`{"data":{"subtitles":[{"index":0,"file_name":"Film.en.[Group].srt","language":"en","title":"[Group]","default":true,"forced":true,"hearing_impaired":true}]}}`))
		case "/api/v1/media/m1/subtitles/0":
			_, _ = w.Write([]byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	api := client.New(ts.URL)
	api.SetToken("tok")
	resolver := &remoteResolver{api: api}

	subs, err := resolver.ResolveSubtitleFiles(context.Background(), "m1")
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if len(subs) != 1 {
		t.Fatalf("subtitles = %+v", subs)
	}
	defer cleanupSubtitleFiles(subs)
	if !subs[0].Temporary || subs[0].FileName != "Film.en.[Group].srt" || subs[0].Language != "en" || subs[0].Title != "[Group]" || !subs[0].Default || !subs[0].Forced || !subs[0].HearingImpaired {
		t.Fatalf("subtitle = %+v", subs[0])
	}
	data, err := os.ReadFile(subs[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Hello") {
		t.Fatalf("subtitle contents = %q", data)
	}
	cleanupSubtitleFiles(subs)
	if _, err := os.Stat(subs[0].Path); !os.IsNotExist(err) {
		t.Fatalf("temporary subtitle still exists after cleanup: %v", err)
	}

	// The token goes to the configured server only.
	headers := resolver.AuthHeaders(ts.URL + "/api/v1/media/m1/stream?exp=1&sig=x")
	if headers["Authorization"] != "Bearer tok" {
		t.Fatalf("headers = %+v", headers)
	}
	if headers := resolver.AuthHeaders("https://s3.example/object?signature=1"); headers != nil {
		t.Fatalf("foreign origin got headers %+v", headers)
	}
	// A relative source is by definition the configured server.
	if headers := resolver.AuthHeaders("/api/v1/media/m1/stream"); headers["Authorization"] != "Bearer tok" {
		t.Fatalf("relative source headers = %+v", headers)
	}
	if !strings.Contains(resolver.AuthHeaders(ts.URL)["Authorization"], "tok") {
		t.Fatal("same-origin source must carry the token")
	}
}
