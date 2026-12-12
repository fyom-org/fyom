// Command fyom-launcher is shipped as fyom-desktop.exe next to
// fyom.exe in the Windows package. It forwards to the real binary
// with --mode desktop unless the user passed -mode explicitly, so
// the package does not need a second full copy of the binary.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// desktopArgs prepends --mode desktop unless args already select a
// mode (-mode, --mode, with or without =value).
func desktopArgs(args []string) []string {
	for _, a := range args {
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "-mode") || strings.HasPrefix(a, "--mode") {
			return args
		}
	}
	return append([]string{"--mode", "desktop"}, args...)
}

func main() {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fyom-desktop: cannot locate executable:", err)
		os.Exit(1)
	}
	target := filepath.Join(filepath.Dir(self), "fyom.exe")
	if _, err := os.Stat(target); err != nil {
		fmt.Fprintln(os.Stderr, "fyom-desktop: fyom.exe not found next to launcher:", err)
		os.Exit(1)
	}

	cmd := exec.Command(target, desktopArgs(os.Args[1:])...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "fyom-desktop: failed to start fyom.exe:", err)
		os.Exit(1)
	}
}
