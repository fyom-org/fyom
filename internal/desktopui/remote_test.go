package desktopui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/client"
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
