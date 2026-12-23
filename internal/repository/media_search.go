package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// FTS5 trigram candidates are only an optimization. Every search keeps its
// original LIKE predicate as the final authority, because trigram cannot
// represent all substring queries (shorter than three runes, NUL bytes,
// invalid UTF-8). Queries containing LIKE wildcards stay on the original
// path, whose wildcard semantics differ between the public and admin
// search endpoints.

// MediaTitleSearchPredicate returns a title/sort_title predicate for an
// aliased media_items table. The caller supplies the already escaped LIKE
// pattern and whether ESCAPE '\' is required; those semantics differ
// between public and admin search. useFTS=false forces the original LIKE
// path, which is used to retry a read when the FTS index is unavailable.
func MediaTitleSearchPredicate(alias, query, likePattern string, escape, useFTS bool) (string, []any) {
	quotedAlias := quoteSQLiteIdentifier(alias)
	like, args := mediaTitleLikePredicate(quotedAlias, likePattern, escape)
	if !useFTS || !CanUseMediaSearchFTS(query) {
		return like, args
	}

	candidate := fmt.Sprintf(`%[1]s.id IN (
	SELECT d.item_id
	FROM media_items_fts AS f
	JOIN media_search_documents AS d ON d.rowid = f.rowid
	WHERE media_items_fts MATCH ?
)`, quotedAlias)
	return "(" + candidate + " AND " + like + ")",
		[]any{mediaSearchFTSQuery(query), likePattern, likePattern}
}

// quoteSQLiteIdentifier quotes a table alias before it is interpolated
// into SQL. Callers use fixed aliases today, but this keeps the exported
// helper safe for any future caller.
func quoteSQLiteIdentifier(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// IsMediaSearchFTSError reports whether err is an FTS5 lookup failure that
// can safely fall back to the original LIKE path. Context cancellation,
// I/O failures, and unrelated SQL errors must not trigger a second query.
func IsMediaSearchFTSError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, part := range []string{
		"media_items_fts",
		"media_search_documents",
		"fts5",
		"malformed match",
		"no such tokenizer",
		"unterminated string",
		"database disk image is malformed",
	} {
		if strings.Contains(msg, part) {
			return true
		}
	}
	return false
}

// mediaTitleLikePredicate returns the original title/sort_title LIKE
// predicate. The FTS-aware predicate keeps this exact SQL as its final
// check, so both search paths share the same result semantics.
func mediaTitleLikePredicate(alias, likePattern string, escape bool) (string, []any) {
	if escape {
		return fmt.Sprintf("(%[1]s.title LIKE ? ESCAPE '\\' OR %[1]s.sort_title LIKE ? ESCAPE '\\')", alias),
			[]any{likePattern, likePattern}
	}
	return fmt.Sprintf("(%[1]s.title LIKE ? OR %[1]s.sort_title LIKE ?)", alias),
		[]any{likePattern, likePattern}
}

// mediaSearchFTSProbeLimit caps the candidate probe. If the FTS index
// matches at least this many rows, the query is not selective enough to
// beat a plain LIKE scan (all matched rows still have to be filtered by
// the LIKE predicate and then sorted), so the caller uses the LIKE path.
const mediaSearchFTSProbeLimit = 1000

// ShouldUseMediaSearchFTS reports whether the trigram candidate index is
// expected to help this query. It probes at most mediaSearchFTSProbeLimit
// rows and never falls back to a full MATCH count, which can itself be
// slower than the LIKE path for very common terms.
//
// A missing/corrupt FTS index is not an error here: the caller simply
// uses the original LIKE path. Other query failures are returned.
func (r *MediaRepository) ShouldUseMediaSearchFTS(ctx context.Context, query string) (bool, error) {
	if !CanUseMediaSearchFTS(query) {
		return false, nil
	}

	var hits int
	err := r.db.QueryRowContext(ctx,
		`SELECT count(*) FROM (
			SELECT rowid FROM media_items_fts
			WHERE media_items_fts MATCH ?
			LIMIT ?
		)`,
		mediaSearchFTSQuery(query), mediaSearchFTSProbeLimit,
	).Scan(&hits)
	if err != nil {
		if IsMediaSearchFTSError(err) {
			return false, nil
		}
		return false, err
	}
	return hits < mediaSearchFTSProbeLimit, nil
}

// CanUseMediaSearchFTS reports whether the trigram index can represent the
// query as a substring candidate search.
func CanUseMediaSearchFTS(query string) bool {
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) {
		return false
	}
	if strings.ContainsAny(query, "%_") {
		return false
	}
	return utf8.RuneCountInString(query) >= 3
}

// mediaSearchFTSQuery turns a user query into one literal FTS5 phrase.
// Quoting and doubling embedded quotes prevents FTS query operators from
// changing the UI's literal-substring search semantics.
func mediaSearchFTSQuery(query string) string {
	return `"` + strings.ReplaceAll(asciiLower(query), `"`, `""`) + `"`
}

// asciiLower matches SQLite's built-in lower() and LIKE folding: only
// ASCII A-Z changes case. strings.ToLower would also fold non-ASCII
// characters, making the indexed text differ from SQLite LIKE semantics.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
