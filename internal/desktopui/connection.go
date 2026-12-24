package desktopui

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// connErrorText turns a connection failure into a user-facing message.
func (a *App) connErrorText(err error) string {
	if err == nil {
		return ""
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) && apiErr.Message != "" {
		return apiErr.Message
	}
	return a.T("servers.unreachable")
}

// retryConnection reboots the session against the same server. The
// user and system signals reset so a recovered server starts clean.
func (a *App) retryConnection() {
	a.mu.Lock()
	a.started = false
	a.mu.Unlock()
	a.connErr.Set("")
	a.booted.Set(false)
	a.user.Set(nil)
	a.system.Set(nil)
	a.start()
}

// connectionErrorView replaces the app when its server cannot be
// reached: the address, the failure, retry, and a way to switch.
func (a *App) connectionErrorView() {
	a.centered(func() {
		ui.Column().Style(authCard).Children(func() {
			ui.Text("fyom").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(a.serverName()).Style(authTitle)
			ui.Text(a.serverDetail()).Style(smallMuted)
			ui.Text(a.connErr.Get()).Style(errorStyle)
			ui.PrimaryButton(func() string { return a.T("common.retry") }).Label("Retry").
				Style(tapTarget()).OnClick(a.retryConnection)
			if a.canManageServers() {
				ui.Button(func() string { return a.T("servers.change") }).Label("Change server").
					Style(tapTarget()).OnClick(a.manageServers)
			}
		})
	})
}
