package desktopui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type userAdminAPI struct {
	*fakeAPI
	users     []client.AdminUser
	created   []client.AdminUserCreate
	updated   []client.AdminUserUpdate
	updatedID []string
	reset     []string
	deleted   []string
}

func newUserAdminAPI() *userAdminAPI {
	return &userAdminAPI{fakeAPI: &fakeAPI{}, users: []client.AdminUser{
		{ID: "u0", Username: "admin", Role: "admin", Current: true, CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "u1", Username: "alice", Role: "user", CreatedAt: "2026-01-02T00:00:00Z"},
		{ID: "u2", Username: "sso", Role: "user", OIDC: true, CreatedAt: "2026-01-03T00:00:00Z"},
		{ID: "guest", Username: "guest", Role: "guest", Disabled: true, CreatedAt: "2026-01-01T00:00:00Z"},
	}}
}

func (f *userAdminAPI) AdminUsers(context.Context) ([]client.AdminUser, error) {
	return append([]client.AdminUser(nil), f.users...), nil
}

func (f *userAdminAPI) AdminCreateUser(_ context.Context, in client.AdminUserCreate) (*client.AdminUser, error) {
	f.created = append(f.created, in)
	return &client.AdminUser{ID: "u3", Username: in.Username, Role: in.Role}, nil
}

func (f *userAdminAPI) AdminUpdateUser(_ context.Context, id string, in client.AdminUserUpdate) (*client.AdminUser, error) {
	f.updatedID = append(f.updatedID, id)
	f.updated = append(f.updated, in)
	return &client.AdminUser{ID: id, Username: "alice", Role: in.Role, Disabled: in.Disabled}, nil
}

func (f *userAdminAPI) AdminResetUserPassword(_ context.Context, id, password string) error {
	f.reset = append(f.reset, id+"="+password)
	return nil
}

func (f *userAdminAPI) AdminDeleteUser(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func newAdminUserTest(t *testing.T, api *userAdminAPI, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(api, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, width, height)
	t.Cleanup(tt.Close)
	loginAs(t, tt, "admin", "secret1")
	app.router.Push("/admin/users")
	waitForText(t, tt, "alice")
	settle(tt, 10)
	return app, tt
}

func TestAdminUsersPageListsAndProtectsSystemAccounts(t *testing.T) {
	api := newUserAdminAPI()
	_, tt := newAdminUserTest(t, api, 1100, 1000)

	for _, want := range []string{"admin", "alice", "sso", "guest", "You", "Single sign-on", "System"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("Created ") == false {
		t.Fatalf("created dates are not shown; texts=%q", tt.Texts())
	}

	// Current admin and guest actions are present for assistive tech but
	// disabled: verify by pressing them and checking that nothing mutates.
	for _, label := range []string{"Edit admin", "Delete admin", "Reset password admin", "Edit guest", "Delete guest"} {
		if !tt.HasText(label) {
			t.Errorf("disabled system-account control %q is missing", label)
		}
	}
	for _, label := range []string{"Edit alice", "Reset password alice", "Delete alice"} {
		if !tt.HasText(label) {
			t.Fatalf("regular user actions missing; texts=%q", tt.Texts())
		}
		node, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || node.Disabled {
			t.Fatalf("regular user action %q should be enabled; info=%+v", label, node)
		}
	}
	if tt.HasText("Reset password guest") {
		t.Fatalf("guest exposes password reset; texts=%q", tt.Texts())
	}
	// OIDC users have no local password to reset.
	if tt.HasText("Reset password sso") {
		t.Fatalf("OIDC user exposes password reset; texts=%q", tt.Texts())
	}
	for _, label := range []string{"Edit admin", "Delete admin", "Reset password admin"} {
		node, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing accessible button %q", label)
		}
		if !node.Disabled {
			t.Errorf("%q is not structurally disabled", label)
		}
		attemptClick(t, tt, label)
	}
	if len(api.updatedID) != 0 || len(api.deleted) != 0 || len(api.reset) != 0 {
		t.Fatalf("system-account controls mutated data: updates=%v deletes=%v resets=%v", api.updatedID, api.deleted, api.reset)
	}
}

func TestAdminUserCreateValidatesAndSubmits(t *testing.T) {
	api := newUserAdminAPI()
	_, tt := newAdminUserTest(t, api, 1100, 1100)

	// Empty submit is rejected before any API call.
	clickWithScroll(t, tt, "Submit user")
	waitForText(t, tt, "Username must be 3-64 characters and cannot be “guest”.")
	if len(api.created) != 0 {
		t.Fatalf("invalid form reached API: %+v", api.created)
	}

	// Fill a valid form and create the user.
	if err := tt.Focus("New user username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bob")
	if err := tt.Focus("New user password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret123")
	clickWithScroll(t, tt, "Submit user")
	waitFor(t, tt, "user created", func() bool { return len(api.created) == 1 })
	if api.created[0].Username != "bob" || api.created[0].Password != "secret123" || api.created[0].Role != "user" {
		t.Fatalf("created = %+v", api.created[0])
	}
}

func TestAdminUserEditTogglesDisabledAndRole(t *testing.T) {
	api := newUserAdminAPI()
	_, tt := newAdminUserTest(t, api, 1100, 1100)

	clickWithScroll(t, tt, "Edit alice")
	waitForText(t, tt, "Save user")
	// The new-user form is replaced by the edit form.
	if tt.HasText("Submit user") {
		t.Fatalf("create form still visible while editing; texts=%q", tt.Texts())
	}
	if err := tt.Click("Edit user role"); err != nil {
		t.Fatalf("open role: %v; texts=%q", err, tt.Texts())
	}
	if err := tt.Click("Administrator"); err != nil {
		t.Fatalf("choose admin: %v; texts=%q", err, tt.Texts())
	}
	if err := tt.Click("Disable user"); err != nil {
		t.Fatalf("toggle disabled: %v; texts=%q", err, tt.Texts())
	}
	clickWithScroll(t, tt, "Save user")
	waitFor(t, tt, "user updated", func() bool { return len(api.updated) == 1 })
	if api.updatedID[0] != "u1" || api.updated[0].Role != "admin" || !api.updated[0].Disabled {
		t.Fatalf("update = %q %+v", api.updatedID[0], api.updated[0])
	}
}

func TestAdminUserPasswordReset(t *testing.T) {
	api := newUserAdminAPI()
	_, tt := newAdminUserTest(t, api, 1100, 1000)

	clickWithScroll(t, tt, "Reset password alice")
	waitForText(t, tt, "Reset password for alice")
	if err := tt.Focus("Reset user password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("short")
	if err := tt.Click("Confirm password reset"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Password must be 8-72 characters.")
	if len(api.reset) != 0 {
		t.Fatalf("invalid reset reached API: %v", api.reset)
	}

	// Replace the invalid input instead of appending to it.
	if err := tt.Focus("Reset user password"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("newsecret123")
	if err := tt.Click("Confirm password reset"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "password reset", func() bool { return len(api.reset) == 1 })
	if api.reset[0] != "u1=newsecret123" {
		t.Fatalf("reset = %v", api.reset)
	}
}

func TestAdminUserDeleteRequiresConfirmation(t *testing.T) {
	api := newUserAdminAPI()
	_, tt := newAdminUserTest(t, api, 1100, 1000)

	clickWithScroll(t, tt, "Delete alice")
	waitForText(t, tt, "Delete alice? This cannot be undone.")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if len(api.deleted) != 0 {
		t.Fatalf("cancel deleted: %v", api.deleted)
	}

	clickWithScroll(t, tt, "Delete alice")
	waitForText(t, tt, "Delete alice? This cannot be undone.")
	if err := tt.Click("Confirm delete"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "user deleted", func() bool { return len(api.deleted) == 1 })
	if api.deleted[0] != "u1" {
		t.Fatalf("deleted = %v", api.deleted)
	}
}

func TestAdminUsersReadOnlyOnLAN(t *testing.T) {
	api := newUserAdminAPI()
	app, tt := lanAdminApp(t, api)
	app.router.Push("/admin/users")
	waitForText(t, tt, "alice")
	waitForText(t, tt, "Read-only on phones")

	if tt.HasText("Submit user") || tt.HasText("New user") {
		t.Fatalf("LAN user creation form is shown; texts=%q", tt.Texts())
	}
	for _, label := range []string{"Edit alice", "Reset password alice", "Delete alice"} {
		if !tt.HasText(label) {
			t.Errorf("LAN should still show disabled control %q", label)
		}
	}
	for _, label := range []string{"Edit alice", "Reset password alice", "Delete alice"} {
		node, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || !node.Disabled {
			t.Errorf("LAN control %q should be structurally disabled; info=%+v", label, node)
		}
		attemptClick(t, tt, label)
	}
	if len(api.updatedID) != 0 || len(api.deleted) != 0 || len(api.reset) != 0 {
		t.Fatalf("LAN user management mutated data: updates=%v deletes=%v resets=%v", api.updatedID, api.deleted, api.reset)
	}
}

func TestAdminUserDateFormattingAndPhoneDialogBounds(t *testing.T) {
	api := newUserAdminAPI()
	app, tt := newAdminUserTest(t, api, 390, 844)

	if got := app.adminUserDate("2026-01-02T00:00:00Z"); got == "" || got == "2026-01-02T00:00:00Z" {
		t.Fatalf("created date is not formatted: %q", got)
	}
	if got := app.adminUserDate("2026-01-02 00:00:00"); got == "" || got == "2026-01-02 00:00:00" {
		t.Fatalf("legacy created date is not formatted: %q", got)
	}
	if !tt.HasText("Created ") {
		t.Fatalf("formatted created date missing; texts=%q", tt.Texts())
	}
	clickWithScroll(t, tt, "Reset password alice")
	waitForText(t, tt, "Reset password for alice")
	settle(tt, 20)

	for _, label := range []string{
		"Reset password for alice", "Reset user password", "Cancel password reset", "Confirm password reset",
		"New user username", "New user password", "User role", "Submit user",
		"alice", "Edit alice", "Delete alice",
	} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("control %q missing; texts=%q", label, tt.Texts())
		}
		if r.X < 0 || r.X+r.W > 390 || r.Y < 0 || r.Y+r.H > 844 {
			t.Errorf("control %q escapes phone: %+v", label, r)
		}
	}
}

func TestAdminUserTranslations(t *testing.T) {
	keys := []string{
		"admin.users", "admin.users.summary", "admin.users.empty",
		"admin.users.new", "admin.users.username", "admin.users.password",
		"admin.users.newPassword", "admin.users.role", "admin.users.roleAdmin",
		"admin.users.roleUser", "admin.users.roleGuest", "admin.users.editTitle",
		"admin.users.disabled", "admin.users.enabled", "admin.users.local",
		"admin.users.oidc", "admin.users.system", "admin.users.you",
		"admin.users.created", "admin.users.reset", "admin.users.resetTitle",
		"admin.users.usernameInvalid", "admin.users.passwordInvalid",
	}
	for _, lang := range []string{"en", "zh", "ja"} {
		for _, key := range keys {
			if got := translate(lang, key); got == "" || got == key {
				t.Errorf("missing %s translation for %s", lang, key)
			}
		}
	}
}

func TestAdminUserNameValidation(t *testing.T) {
	valid := []string{"alice", "bob", "管理员一", "ユーザー一"}
	for _, name := range valid {
		if !adminUserNameValid(name) {
			t.Errorf("valid username rejected: %q", name)
		}
	}
	invalid := []string{"", "ab", "guest", " guest ", "bad\nname", strings.Repeat("x", 65)}
	for _, name := range invalid {
		if adminUserNameValid(name) {
			t.Errorf("invalid username accepted: %q", name)
		}
	}
	if adminUserPasswordValid("short") || !adminUserPasswordValid("secret123") {
		t.Fatal("password validation is inconsistent")
	}
}
