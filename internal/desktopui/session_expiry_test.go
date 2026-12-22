package desktopui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type expiryAPI struct {
	*fakeAPI
	failList    bool
	changePwErr error
}

func (f *expiryAPI) ListMedia(ctx context.Context, p client.ListParams) (*client.MediaList, error) {
	if f.failList {
		return nil, &client.APIError{Status: 401, Code: "unauthorized"}
	}
	return f.fakeAPI.ListMedia(ctx, p)
}

func (f *expiryAPI) ChangePassword(context.Context, string, string) error {
	return f.changePwErr
}

func TestRunningSessionExpiryReturnsToLogin(t *testing.T) {
	fake := &expiryAPI{fakeAPI: &fakeAPI{}}
	store := &MemoryTokenStore{}
	app := NewApp(fake, store)
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")

	fake.failList = true
	app.router.Push("/library")

	waitForText(t, tt, "Your session has expired. Please sign in again.")
	if app.User() != nil {
		t.Fatalf("expired session must clear the user, got %+v", app.User())
	}
	if got := store.Get(LocalServerID); got != "" {
		t.Fatalf("expired session must clear the token, got %q", got)
	}
	if got := app.authUser.Peek(); got != "alice" {
		t.Fatalf("expired session must prefill username, got %q", got)
	}
}

func TestGuestSessionExpiryReturnsToLogin(t *testing.T) {
	fake := &expiryAPI{fakeAPI: &fakeAPI{guestEnabled: true, guestOK: true}}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Continue watching")
	if app.User() == nil || !app.User().IsGuest() {
		t.Fatalf("expected a guest session at startup, got %+v", app.User())
	}

	fake.failList = true
	app.router.Push("/library")

	waitForText(t, tt, "Guest browsing is no longer available. Please sign in again or continue as guest.")
	if app.User() != nil {
		t.Fatalf("expired guest session must clear the user, got %+v", app.User())
	}
	if got := app.authUser.Peek(); got == "guest" {
		t.Fatalf("expired guest session must not prefill guest")
	}
}

func TestStartupRejectedTokenShowsExpiredNotice(t *testing.T) {
	store := &MemoryTokenStore{}
	store.Set(LocalServerID, "stale-token")
	app := NewApp(&fakeAPI{}, store)
	tt := ui.NewTester(app.View, 900, 700)

	waitForText(t, tt, "Your session has expired. Please sign in again.")
	if app.User() != nil {
		t.Fatalf("rejected token must not sign in, got %+v", app.User())
	}
	if got := store.Get(LocalServerID); got != "" {
		t.Fatalf("rejected token must be cleared, got %q", got)
	}
}

func TestExpireOnUnauthorizedExemptions(t *testing.T) {
	app := newTestApp()
	app.user.Set(&client.User{ID: "u1", Username: "alice", Role: "user"})
	app.store.Set(app.tokenKey, "tok")
	app.api.SetToken("tok")

	if app.expireOnUnauthorized(&client.APIError{Status: 401, Code: "invalid_credentials"}) {
		t.Fatal("invalid_credentials must not expire the session")
	}
	if app.expireOnUnauthorized(&client.APIError{Status: 403, Code: "forbidden"}) {
		t.Fatal("403 must not expire the session")
	}
	if app.User() == nil {
		t.Fatal("exempt errors must keep the signed-in user")
	}

	if !app.expireOnUnauthorized(&client.APIError{Status: 401, Code: "unauthorized"}) {
		t.Fatal("unauthorized 401 must expire the session")
	}
	if app.User() != nil || app.store.Get(app.tokenKey) != "" {
		t.Fatalf("expired session must clear user and token")
	}
}
