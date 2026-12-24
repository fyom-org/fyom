// Package mobileplugin adapts LAN discovery to phone platforms. The
// mDNS protocol lives in the parent discovery package; this package
// only supplies the native permissions and transports phones need.
package mobileplugin

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/fyom-org/fyom/internal/discovery"
)

const (
	pluginID = "fyomdiscovery"
	// iOS may hold the first browse in .waiting while the system
	// local-network alert is on screen. Give the user time to answer.
	iosBrowseTimeout = 10 * time.Second
)

// ErrUnavailable means the app was built without the mobile plugin.
var ErrUnavailable = errors.New("mobile discovery plugin unavailable")

// nativePlugin is the subset of the MyGo native bridge used here.
type nativePlugin interface {
	Available() bool
	Acquire(ctx context.Context) error
	Browse(ctx context.Context, timeout time.Duration) ([]discovery.Candidate, error)
	Release(ctx context.Context) error
}

type bridge struct{}

func (bridge) Available() bool { return mygo.Native(pluginID).Available() }

func (bridge) Acquire(ctx context.Context) error {
	return mygo.Native(pluginID).Call(ctx, "acquire", nil, nil)
}

func (bridge) Browse(ctx context.Context, timeout time.Duration) ([]discovery.Candidate, error) {
	var reply struct {
		Candidates []struct {
			ID        string   `json:"id"`
			Name      string   `json:"name"`
			Addresses []string `json:"addresses"`
		} `json:"candidates"`
	}
	if err := mygo.Native(pluginID).Call(ctx, "browse", map[string]any{
		"timeout": timeout.Seconds(),
	}, &reply); err != nil {
		return nil, err
	}
	candidates := make([]discovery.Candidate, 0, len(reply.Candidates))
	for _, candidate := range reply.Candidates {
		candidates = append(candidates, discovery.Candidate{
			ID:        candidate.ID,
			Name:      candidate.Name,
			Addresses: candidate.Addresses,
		})
	}
	return discovery.NormalizeCandidates(candidates), nil
}

func (bridge) Release(ctx context.Context) error {
	return mygo.Native(pluginID).Call(ctx, "release", nil, nil)
}

// platformBrowser uses the platform's native discovery where needed:
// Android holds a Wi-Fi multicast lock for Go's mDNS sockets; iOS uses
// Network/Bonjour to avoid raw multicast, which needs Apple's separately
// approved multicast entitlement.
type platformBrowser struct {
	goos     string
	native   nativePlugin
	fallback discovery.Browser
	timeout  time.Duration
}

// WrapBrowser wraps fallback with the native behavior for the current
// platform. Desktop and other unsupported platforms use fallback
// unchanged.
func WrapBrowser(fallback discovery.Browser) discovery.Browser {
	return WrapBrowserFor(runtime.GOOS, bridge{}, fallback)
}

// WrapBrowserFor is WrapBrowser with an explicit platform and native
// bridge, for tests.
func WrapBrowserFor(goos string, native nativePlugin, fallback discovery.Browser) discovery.Browser {
	return &platformBrowser{
		goos:     goos,
		native:   native,
		fallback: fallback,
		timeout:  discovery.BrowseTimeout,
	}
}

func (b *platformBrowser) Browse(ctx context.Context, onUpdate func([]discovery.Candidate)) error {
	if onUpdate == nil {
		return nil
	}
	if b.goos != "android" && b.goos != "ios" {
		return b.browseFallback(ctx, onUpdate)
	}
	if b.native == nil || !b.native.Available() {
		return fmt.Errorf("%w on %s", ErrUnavailable, b.goos)
	}

	switch b.goos {
	case "ios":
		if err := b.native.Acquire(ctx); err != nil {
			return fmt.Errorf("local network permission: %w", err)
		}
		defer func() { _ = b.native.Release(context.Background()) }()
		timeout := b.timeout
		if timeout < iosBrowseTimeout {
			timeout = iosBrowseTimeout
		}
		candidates, err := b.native.Browse(ctx, timeout)
		if err != nil {
			return err
		}
		onUpdate(candidates)
		return nil
	case "android":
		if err := b.native.Acquire(ctx); err != nil {
			return fmt.Errorf("acquire multicast lock: %w", err)
		}
		defer func() { _ = b.native.Release(context.Background()) }()
	}
	return b.browseFallback(ctx, onUpdate)
}

func (b *platformBrowser) browseFallback(ctx context.Context, onUpdate func([]discovery.Candidate)) error {
	if b.fallback == nil {
		return ErrUnavailable
	}
	return b.fallback.Browse(ctx, onUpdate)
}
