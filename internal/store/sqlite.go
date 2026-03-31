package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	path string
	db   *sql.DB
}

func NewSQLiteStore(path string) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("db path is empty")
	}

	// Ensure directory exists if something is passed like: data/medterm.db
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		_ = os.Mkdir(dir, 0o755)
	}

	dsn := sqliteDSN(path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	// SQLite generally prefers a small number of connections for local use
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	return &SQLiteStore{path: path, db: db}, nil
}

func (s *SQLiteStore) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *SQLiteStore) Init(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return err
	}

	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS notes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  system TEXT NOT NULL,
  code   TEXT NOT NULL,
  text   TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(system, code)
);

CREATE TABLE IF NOT EXISTS refs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  url  TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(kind, name)
);

CREATE TABLE IF NOT EXISTS concept_cache (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  system TEXT NOT NULL,
  code   TEXT NOT NULL,
  display TEXT NOT NULL,
  definition TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  UNIQUE(system, code)
);

CREATE TABLE IF NOT EXISTS views (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  system TEXT NOT NULL,
  code   TEXT NOT NULL,
  display TEXT NOT NULL,
  viewed_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS expand_cache (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  valueset_url TEXT NOT NULL,
  filter TEXT NOT NULL,
  count INTEGER NOT NULL,
  offset INTEGER NOT NULL,
  concepts_json TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  UNIQUE(valueset_url, filter, count, offset)
);

CREATE INDEX IF NOT EXISTS idx_views_id ON views(id);
CREATE INDEX IF NOT EXISTS idx_views_system_code_id ON views(system, code, id);
CREATE INDEX IF NOT EXISTS idx_expand_cache_vs_filter ON expand_cache(valueset_url, filter);
`)
	return err
}

func (s *SQLiteStore) UpsertNote(ctx context.Context, system, code, text string) (Note, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.ExecContext(ctx, `
INSERT INTO notes(system, code, text, created_at, updated_at)
VALUES(?, ?, ?, ?, ?)
ON CONFLICT(system, code) DO UPDATE SET
  text = excluded.text,
  updated_at = excluded.updated_at;
`, system, code, text, now, now)
	if err != nil {
		return Note{}, err
	}

	n, _, err := s.GetNote(ctx, system, code)
	return n, err
}

func (s *SQLiteStore) GetNote(ctx context.Context, system, code string) (Note, bool, error) {
	var n Note
	err := s.db.QueryRowContext(ctx, `
SELECT system, code, text, created_at, updated_at
FROM notes
WHERE system = ? AND code = ?;
`, system, code).Scan(&n.System, &n.Code, &n.Text, &n.CreatedAt, &n.UpdatedAt)

	if err == sql.ErrNoRows {
		return Note{}, false, nil
	}
	if err != nil {
		return Note{}, false, err
	}
	return n, true, nil
}

// Produces a safe DSN for SQLite.
// Use a file: DSN to add pragmas (busy timeout, etc.).
func sqliteDSN(path string) string {
	// Relative paths are simplest and safest across platforms.
	// For absolute paths, "file:C:/..." works fine.
	p := filepath.ToSlash(path)
	return "file:" + p + "?_pragma=busy_timeout(5000)"
}

func (s *SQLiteStore) UpsertRef(ctx context.Context, kind, name, url string) (Ref, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.ExecContext(ctx, `
INSERT INTO refs(kind, name, url, created_at, updated_at)
VALUES(?, ?, ?, ?, ?)
ON CONFLICT(kind, name) DO UPDATE SET
  url = excluded.url,
  updated_at = excluded.updated_at;
`, kind, name, url, now, now)
	if err != nil {
		return Ref{}, err
	}

	r, _, err := s.GetRef(ctx, kind, name)
	return r, err
}

func (s *SQLiteStore) GetRef(ctx context.Context, kind, name string) (Ref, bool, error) {
	var r Ref
	err := s.db.QueryRowContext(ctx, `
SELECT kind, name, url, created_at, updated_at
FROM refs
WHERE kind = ? AND name = ?;
`, kind, name).Scan(&r.Kind, &r.Name, &r.URL, &r.CreatedAt, &r.UpdatedAt)

	if err == sql.ErrNoRows {
		return Ref{}, false, nil
	}
	if err != nil {
		return Ref{}, false, err
	}
	return r, true, nil
}

func (s *SQLiteStore) ListRefs(ctx context.Context, kind string) ([]Ref, error) {
	var rows *sql.Rows
	var err error

	if strings.TrimSpace(kind) == "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT kind, name, url, created_at, updated_at
FROM refs
ORDER BY kind, name		
`)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT kind, name, url, created_at, updated_at
FROM refs
WHERE kind = ?
ORDER BY name;		
`, kind)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Ref
	for rows.Next() {
		var r Ref
		if err := rows.Scan(&r.Kind, &r.Name, &r.URL, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetConceptCache(ctx context.Context, system, code string) (ConceptCache, bool, error) {
	var c ConceptCache
	err := s.db.QueryRowContext(ctx, `
SELECT system, code, display, definition, fetched_at
FROM concept_cache
WHERE system = ? AND code = ?;
`, system, code).Scan(&c.System, &c.Code, &c.Display, &c.Definition, &c.FetchedAt)

	if err == sql.ErrNoRows {
		return ConceptCache{}, false, nil
	}
	if err != nil {
		return ConceptCache{}, false, err
	}
	return c, true, nil
}

func (s *SQLiteStore) UpsertConceptCache(ctx context.Context, system, code, display, definition string) (ConceptCache, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.ExecContext(ctx, `
INSERT INTO concept_cache(system, code, display, definition, fetched_at)
VALUES(?, ?, ?, ?, ?)
ON CONFLICT(system, code) DO UPDATE SET
  display = excluded.display,
  definition = excluded.definition,
  fetched_at = excluded.fetched_at;	
`, system, code, display, definition, now)
	if err != nil {
		return ConceptCache{}, err
	}

	c, _, err := s.GetConceptCache(ctx, system, code)
	return c, err
}

func (s *SQLiteStore) RecordView(ctx context.Context, system, code, display string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
INSERT INTO views(system, code, display, viewed_at)
VALUES(?, ?, ?, ?)	
`, system, code, display, now)
	return err
}

func (s *SQLiteStore) ListRecentViews(ctx context.Context, limit int) ([]RecentView, error) {
	if limit <= 0 {
		limit = 20
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT v.system, v.code, v.display, v.viewed_at
FROM views v
JOIN (
  SELECT system, code, MAX(id) AS mid
  FROM views
  GROUP BY system, code
) t ON v.id = t.mid
ORDER BY v.id DESC
LIMIT ?;
`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RecentView
	for rows.Next() {
		var rv RecentView
		if err := rows.Scan(&rv.System, &rv.Code, &rv.Display, &rv.ViewedAt); err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	return out, rows.Err()
}

func normalizeFilter(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func (s *SQLiteStore) GetExpandedCache(ctx context.Context, valuesetURL, filter string, count, offset int) (ExpandedCache, bool, error) {
	valuesetURL = strings.TrimSpace(valuesetURL)
	filter = normalizeFilter(filter)

	var conceptsJSON string
	var ec ExpandedCache

	err := s.db.QueryRowContext(ctx, `
SELECT valueset_url, filter, count, offset, concepts_json, fetched_at
FROM expand_cache
WHERE valueset_url = ? AND filter = ? AND count = ? AND offset = ?;	
`, valuesetURL, filter, count, offset).Scan(
		&ec.ValueSetURL, &ec.Filter, &ec.Count, &ec.Offset, &conceptsJSON, &ec.FetchedAt,
	)

	if err == sql.ErrNoRows {
		return ExpandedCache{}, false, nil
	}
	if err != nil {
		return ExpandedCache{}, false, err
	}

	if err := json.Unmarshal([]byte(conceptsJSON), &ec.Concepts); err != nil {
		return ExpandedCache{}, false, err
	}

	return ec, true, nil
}

func (s *SQLiteStore) UpsertExpandCache(ctx context.Context, valuesetURL, filter string, count, offset int, concepts []ExpandedConcept) (ExpandedCache, error) {
	valuesetURL = strings.TrimSpace(valuesetURL)
	filter = normalizeFilter(filter)
	now := time.Now().UTC().Format(time.RFC3339)

	b, err := json.Marshal(concepts)
	if err != nil {
		return ExpandedCache{}, err
	}

	_, err = s.db.ExecContext(ctx, `
INSERT INTO expand_cache(valueset_url, filter, count, offset, concepts_json, fetched_at)
VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(valueset_url, filter, count, offset) DO UPDATE SET
  concepts_json = excluded.concepts_json,
  fetched_at = excluded.fetched_at;
`, valuesetURL, filter, count, offset, string(b), now)
	if err != nil {
		return ExpandedCache{}, err
	}

	ec, _, err := s.GetExpandedCache(ctx, valuesetURL, filter, count, offset)
	return ec, err
}
