// Package fts is a small full-text index on SQLite FTS5 with its trigram
// tokenizer: "which documents contain this piece of text", answered from an
// index instead of by reading every document. gennix keeps one per
// catalogue (packages, options) next to the catalogue in its cache; it is
// built once, in the background, and replaced atomically.
package fts

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Index is an opened index file.
type Index struct{ db *sql.DB }

// Open opens an index read-only, if it exists and was built from sig.
func Open(path, sig string) (*Index, bool) {
	if _, err := os.Stat(path); err != nil {
		return nil, false
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return nil, false
	}
	var got string
	if db.QueryRow(`SELECT value FROM meta WHERE key = 'sig'`).Scan(&got) != nil || got != sig {
		db.Close()
		return nil, false
	}
	db.SetMaxOpenConns(4)
	return &Index{db: db}, true
}

// Build writes an index of docs (document i has id i) to path, atomically,
// marked with sig (what it was built from).
func Build(path, sig string, docs []string) error {
	// per process: two gennix windows may build at the same time
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	os.Remove(tmp)
	defer os.Remove(tmp)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+tmp)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, s := range []string{
		`PRAGMA journal_mode = OFF`, `PRAGMA synchronous = OFF`,
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		// contentless: only the index is kept, not the texts themselves
		`CREATE VIRTUAL TABLE docs USING fts5(hay, tokenize = 'trigram', content = '')`,
	} {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT INTO docs (rowid, hay) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	for i, d := range docs {
		if _, err := st.Exec(i, d); err != nil {
			tx.Rollback()
			return err
		}
	}
	st.Close()
	if _, err := tx.Exec(`INSERT INTO meta VALUES ('sig', ?)`, sig); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO docs (docs) VALUES ('optimize')`); err != nil {
		return err
	}
	db.Close()
	return os.Rename(tmp, path)
}

// Usable: the index can answer for this word (the trigram index needs at
// least three characters).
func Usable(word string) bool { return len([]rune(word)) >= 3 }

// Any returns the ids of the documents that contain at least one of words
// (each at least three characters).
func (x *Index) Any(words []string) ([]int, error) {
	var terms []string
	for _, w := range words {
		terms = append(terms, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
	}
	rows, err := x.db.Query(`SELECT rowid FROM docs WHERE docs MATCH ?`, strings.Join(terms, " OR "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Close closes the index.
func (x *Index) Close() error { return x.db.Close() }
