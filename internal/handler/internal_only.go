package handler

import (
	"net"
	"net/http"
	"strings"
)

// localRequest reports whether a request came from this machine: the
// desktop app's in-process transport (no address), its custom scheme
// (mygo:<window>), or a loopback TCP peer.
//
// The external-player endpoints start programs on the host, so a LAN
// client must never reach them: a phone is a client of the server, not
// its console. A forwarded request is never local, even when a proxy
// on this machine is the peer, or the proxy's loopback address would
// stand in for the caller's.
func localRequest(r *http.Request) bool {
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" {
		return false
	}
	addr := r.RemoteAddr
	if addr == "" || strings.HasPrefix(addr, "mygo:") {
		return true
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
