//go:build !android

package repository

const (
	sqliteJournalMode = "WAL"
	sqliteTempStore   = ""
)
