//go:build android

package repository

// Android's app seccomp policy allows unlinkat but not the legacy unlink
// syscall the pure-Go SQLite uses for its WAL and journal files on
// x86_64. A rollback journal truncated in place creates and removes
// nothing, and keeping temp tables in memory avoids temp files.
const (
	sqliteJournalMode = "TRUNCATE"
	sqliteTempStore   = "MEMORY"
)
