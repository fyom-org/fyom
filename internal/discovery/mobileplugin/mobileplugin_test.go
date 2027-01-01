package mobileplugin

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/discovery"
)

type fakeNative struct {
	available bool
	acquires  int
	releases  int
	browses   int
	browse    []discovery.Candidate
	browseErr error
	acqErr    error
}

func (f *fakeNative) Available() bool { return f.available }
func (f *fakeNative) Acquire(context.Context) error {
	f.acquires++
	return f.acqErr
}
func (f *fakeNative) Browse(context.Context, time.Duration) ([]discovery.Candidate, error) {
	f.browses++
	return f.browse, f.browseErr
}
func (f *fakeNative) Release(context.Context) error {
	f.releases++
	return nil
}

type fakeBrowser struct {
	candidates []discovery.Candidate
	err        error
	calls      int
}

func (f *fakeBrowser) Browse(_ context.Context, onUpdate func([]discovery.Candidate)) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	onUpdate(f.candidates)
	return nil
}

func TestWrapBrowserDesktopUsesFallback(t *testing.T) {
	fallback := &fakeBrowser{candidates: []discovery.Candidate{{ID: "go"}}}
	native := &fakeNative{available: true}
	browser := WrapBrowserFor("linux", native, fallback)
	var got []discovery.Candidate
	if err := browser.Browse(context.Background(), func(candidates []discovery.Candidate) { got = candidates }); err != nil {
		t.Fatal(err)
	}
	if fallback.calls != 1 || native.acquires != 0 {
		t.Fatalf("fallback calls = %d, native acquires = %d", fallback.calls, native.acquires)
	}
	if !reflect.DeepEqual(got, fallback.candidates) {
		t.Fatalf("candidates = %+v", got)
	}
}

func TestWrapBrowserAndroidUsesNativeNSD(t *testing.T) {
	nativeCandidates := []discovery.Candidate{{ID: "android", Name: "Cinema", Addresses: []string{"http://192.168.1.2:27402"}}}
	fallback := &fakeBrowser{candidates: []discovery.Candidate{{ID: "go"}}}
	native := &fakeNative{available: true, browse: nativeCandidates}
	browser := WrapBrowserFor("android", native, fallback)
	var got []discovery.Candidate
	if err := browser.Browse(context.Background(), func(candidates []discovery.Candidate) { got = candidates }); err != nil {
		t.Fatal(err)
	}
	if native.acquires != 1 || native.releases != 1 || native.browses != 1 {
		t.Fatalf("acquires = %d, releases = %d, browses = %d", native.acquires, native.releases, native.browses)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback calls = %d", fallback.calls)
	}
	if !reflect.DeepEqual(got, nativeCandidates) {
		t.Fatalf("candidates = %+v", got)
	}
}

func TestWrapBrowserAndroidReleasesAfterError(t *testing.T) {
	want := errors.New("nsd failed")
	fallback := &fakeBrowser{candidates: []discovery.Candidate{{ID: "go"}}}
	native := &fakeNative{available: true, browseErr: want}
	browser := WrapBrowserFor("android", native, fallback)
	if err := browser.Browse(context.Background(), func([]discovery.Candidate) {}); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
	if native.releases != 1 {
		t.Fatalf("releases = %d", native.releases)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback calls = %d", fallback.calls)
	}
}

func TestWrapBrowserIOSUsesNativeBonjour(t *testing.T) {
	nativeCandidates := []discovery.Candidate{{ID: "ios", Name: "Cinema", Addresses: []string{"http://192.168.1.2:27402"}}}
	fallback := &fakeBrowser{candidates: []discovery.Candidate{{ID: "go"}}}
	native := &fakeNative{available: true, browse: nativeCandidates}
	browser := WrapBrowserFor("ios", native, fallback)
	var got []discovery.Candidate
	if err := browser.Browse(context.Background(), func(candidates []discovery.Candidate) { got = candidates }); err != nil {
		t.Fatal(err)
	}
	if native.acquires != 1 || native.releases != 1 {
		t.Fatalf("acquires = %d, releases = %d", native.acquires, native.releases)
	}
	if fallback.calls != 0 {
		t.Fatalf("fallback calls = %d", fallback.calls)
	}
	if !reflect.DeepEqual(got, nativeCandidates) {
		t.Fatalf("candidates = %+v", got)
	}
}

func TestWrapBrowserIOSPermissionError(t *testing.T) {
	native := &fakeNative{available: true, acqErr: errors.New("denied")}
	browser := WrapBrowserFor("ios", native, &fakeBrowser{})
	if err := browser.Browse(context.Background(), func([]discovery.Candidate) {}); err == nil {
		t.Fatal("expected permission error")
	}
	if native.releases != 0 {
		t.Fatalf("releases = %d", native.releases)
	}
}

func TestWrapBrowserUnavailableNativeFailsOnPhones(t *testing.T) {
	fallback := &fakeBrowser{candidates: []discovery.Candidate{{ID: "fallback"}}}
	native := &fakeNative{available: false}
	browser := WrapBrowserFor("android", native, fallback)
	if err := browser.Browse(context.Background(), func([]discovery.Candidate) {}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if fallback.calls != 0 || native.acquires != 0 {
		t.Fatalf("fallback calls = %d, acquires = %d", fallback.calls, native.acquires)
	}
}
