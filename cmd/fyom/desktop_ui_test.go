//go:build desktop && !server

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNativeUIRequestedDefaultsToNative(t *testing.T) {
	cases := map[string]bool{
		"":         true, // unset/empty: native default
		"native":   true,
		"NATIVE":   true,
		" Native ": true,
		"bogus":    true,
		"web":      false,
		"WEB":      false,
		" Web ":    false,
		"0":        false,
		"false":    false,
		"off":      false,
	}
	for value, want := range cases {
		t.Setenv("FYOM_DESKTOP_UI", value)
		assert.Equal(t, want, nativeUIRequested(), "FYOM_DESKTOP_UI=%q", value)
	}
}
