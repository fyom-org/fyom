package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDesktopArgs(t *testing.T) {
	assert.Equal(t, []string{"--mode", "desktop"}, desktopArgs(nil))
	assert.Equal(t, []string{"--mode", "desktop", "-db-path", "x.db"}, desktopArgs([]string{"-db-path", "x.db"}))
	assert.Equal(t, []string{"-mode", "serve"}, desktopArgs([]string{"-mode", "serve"}))
	assert.Equal(t, []string{"--mode=serve"}, desktopArgs([]string{"--mode=serve"}))
	assert.Equal(t, []string{"-mode=backup", "-backup-path", "b.db"}, desktopArgs([]string{"-mode=backup", "-backup-path", "b.db"}))
}
