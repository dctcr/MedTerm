package store

import "context"

type Note struct {
	System    string
	Code      string
	Text      string
	CreatedAt string // RFC3339
	UpdatedAt string // RFC3339
}

type Ref struct {
	Kind      string // "valueset" or "system"
	Name      string // alias like "gender"
	URL       string // canonical URL or system URI
	CreatedAt string
	UpdatedAt string
}

type ConceptCache struct {
	System     string
	Code       string
	Display    string
	Definition string
	FetchedAt  string // RFC3339
}

type RecentView struct {
	System   string
	Code     string
	Display  string
	ViewedAt string // RFC3339
}

type ExpandedConcept struct {
	System  string
	Code    string
	Display string
}

type ExpandedCache struct {
	ValueSetURL string
	Filter      string
	Count       string
	Offset      string
	Concepts    []ExpandedConcept
	FetchedAt   string // RFC3339
}

type NoteStore interface {
	Init(ctx context.Context) error
	Close() error

	UpsertNote(ctx context.Context, system, code, text string) (Note, error)
	GetNote(ctx context.Context, system, code string) (Note, bool, error)

	UpsertRef(ctx context.Context, kind, name, url string) (Ref, error)
	GetRef(ctx context.Context, kind, name string) (Ref, bool, error)
	ListRefs(ctx context.Context, kind string) ([]Ref, error)

	GetConceptCache(ctx context.Context, system, code string) (ConceptCache, bool, error)
	UpsertConceptCache(ctx context.Context, system, code, display, definition string) (ConceptCache, error)

	RecordView(ctx context.Context, system, code, display string) error
	ListRecentViews(ctx context.Context, limit int) ([]RecentView, error)

	GetExpandedCache(ctx context.Context, valuesetURL, filter string, count, offset int) (ExpandedCache, bool, error)
	UpsertExpandCache(ctx context.Context, valuesetURL, filter string, count, offset int, concepts []ExpandedConcept) (ExpandedCache, error)
}
