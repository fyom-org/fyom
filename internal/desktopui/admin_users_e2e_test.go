package desktopui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/app"
	"github.com/fyom-org/fyom/internal/client"
)

// TestAdminUsersEndToEnd exercises the native user-management surface
// against the real in-process server, including the RBAC and password
// changes an admin performs on another account.
func TestAdminUsersEndToEnd(t *testing.T) {
	ctx := context.Background()
	rt, err := app.NewDesktopRuntime(ctx, filepath.Join(t.TempDir(), "users-e2e.db"), "", "")
	if err != nil {
		t.Skipf("desktop runtime: %v", err)
	}
	if err := rt.Startup(ctx); err != nil {
		t.Skipf("desktop startup: %v", err)
	}
	defer func() { _ = rt.Shutdown(ctx) }()

	seed := client.NewInProcess(rt.HTTPHandler())
	if _, err := seed.Register(ctx, "admin", "secret123"); err != nil {
		t.Fatal(err)
	}
	login, err := seed.Login(ctx, "admin", "secret123")
	if err != nil {
		t.Fatal(err)
	}
	adminToken := login.EffectiveToken()

	native := client.NewInProcess(rt.HTTPHandler())
	native.SetToken(adminToken)
	store := &MemoryTokenStore{}
	store.Set(LocalServerID, adminToken)
	app := NewApp(native, store)
	tt := ui.NewTester(app.View, 1280, 1000)
	defer tt.Close()
	waitForText(t, tt, "Continue watching")
	app.router.Push("/admin/users")
	waitForText(t, tt, "New user username")
	settle(tt, 20)
	native.SetToken(adminToken)

	// Create a user through the native form.
	if err := tt.Focus("New user username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bob")
	if err := tt.Focus("New user password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret123")
	clickWithScroll(t, tt, "Submit user")
	waitFor(t, tt, "created user on server", func() bool {
		users, err := native.AdminUsers(ctx)
		if err != nil {
			return false
		}
		for _, u := range users {
			if u.Username == "bob" {
				return true
			}
		}
		return false
	})
	waitForText(t, tt, "bob")
	native.SetToken(adminToken)

	users, err := native.AdminUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var bob *client.AdminUser
	for i := range users {
		if users[i].Username == "bob" {
			bob = &users[i]
		}
	}
	if bob == nil {
		t.Fatalf("created user missing from server: %+v", users)
	}

	// The created account can log in but cannot call admin APIs.
	bobClient := client.NewInProcess(rt.HTTPHandler())
	if _, err := bobClient.Login(ctx, "bob", "secret123"); err != nil {
		t.Fatalf("bob login: %v", err)
	}
	if _, err := bobClient.AdminUsers(ctx); err == nil {
		t.Fatal("regular user reached admin users API")
	} else {
		var apiErr *client.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != 403 {
			t.Fatalf("regular user admin error = %v", err)
		}
	}

	// Update role and reset password through the native admin client.
	updated, err := native.AdminUpdateUser(ctx, bob.ID, client.AdminUserUpdate{Role: "admin", Disabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role != "admin" {
		t.Fatalf("updated = %+v", updated)
	}
	// Existing tokens are revalidated against the DB role on each request.
	if _, err := bobClient.AdminUsers(ctx); err != nil {
		t.Fatalf("promoted user should have admin access: %v", err)
	}
	if err := native.AdminResetUserPassword(ctx, bob.ID, "newsecret123"); err != nil {
		t.Fatal(err)
	}
	if _, err := bobClient.Login(ctx, "bob", "newsecret123"); err != nil {
		t.Fatalf("login with reset password: %v", err)
	}
	if err := native.AdminDeleteUser(ctx, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := native.AdminUsers(ctx); err != nil {
		t.Fatal(err)
	}

	// The UI reflects the server's user list after refresh.
	clickWithScroll(t, tt, "Refresh users")
	waitFor(t, tt, "deleted user removed", func() bool { return !tt.HasText("bob") })
}
