//go:build !android && !ios

package desktopui

// plaintextTokenFiles keeps the file fallback on desktops, where a
// credential store may be missing (e.g. Linux without a Secret Service).
const plaintextTokenFiles = true
