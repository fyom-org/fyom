package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveDefaultMode(t *testing.T) {
	assert.Equal(t, "serve", resolveDefaultMode("/usr/bin/fyom"))
	assert.Equal(t, "serve", resolveDefaultMode("fyom.exe"))
	assert.Equal(t, "serve", resolveDefaultMode("./dist/fyom"))
	assert.Equal(t, "desktop", resolveDefaultMode("/usr/bin/fyom-desktop"))
	assert.Equal(t, "desktop", resolveDefaultMode(`C:\fyom\fyom-desktop.exe`))
	assert.Equal(t, "desktop", resolveDefaultMode("fyom-desktop"))
}
