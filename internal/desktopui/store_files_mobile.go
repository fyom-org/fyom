//go:build android || ios

package desktopui

// plaintextTokenFiles is false on phones: Android Keystore and the iOS
// Keychain back mygo.Secrets there, and a token must never fall back to
// a clear text file.
const plaintextTokenFiles = false
