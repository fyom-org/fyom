package desktopui

import (
	"testing"

	mpvplayer "github.com/arixbit/mygo-player"
)

// libmpv skips verification only for a stream served by the server the
// user accepted; other hosts and the desktop keep verification.
func TestApplyServerTLSScopedToServerStream(t *testing.T) {
	server := Server{URL: "https://media.local:27402", SelfSignedTLS: true}

	opts := mpvplayer.Options{ExtraOptions: map[string]string{"sub-auto": "no"}}
	applyServerTLS(&opts, true, server, "https://media.local:27402/api/v1/stream/m1")
	if got := opts.ExtraOptions["tls-verify"]; got != "no" {
		t.Fatalf("tls-verify = %q, want no", got)
	}
	if opts.ExtraOptions["sub-auto"] != "no" {
		t.Fatalf("sub-auto option lost: %+v", opts.ExtraOptions)
	}

	external := mpvplayer.Options{}
	applyServerTLS(&external, true, server, "https://s3.example.com/movie.mkv")
	if _, ok := external.ExtraOptions["tls-verify"]; ok {
		t.Fatal("an external URL skipped verification")
	}

	desktop := mpvplayer.Options{}
	applyServerTLS(&desktop, false, server, "https://media.local:27402/api/v1/stream/m1")
	if _, ok := desktop.ExtraOptions["tls-verify"]; ok {
		t.Fatal("the desktop applied a server's self-signed choice")
	}

	plain := Server{URL: "https://media.local:27402"}
	verified := mpvplayer.Options{}
	applyServerTLS(&verified, true, plain, "https://media.local:27402/api/v1/stream/m1")
	if _, ok := verified.ExtraOptions["tls-verify"]; ok {
		t.Fatal("a verified server skipped verification")
	}
}
