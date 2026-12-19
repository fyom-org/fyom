//go:build !android && !ios

package main

// defaultDesktopDBPath leaves the choice to app.NewDesktopRuntime, which
// keeps the database next to the executable as before.
func defaultDesktopDBPath() (string, error) { return "", nil }
