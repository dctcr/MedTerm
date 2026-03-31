package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/medterm/internal/app"
	"example.com/medterm/internal/store"
)

//go:embed templates/*.html
var templatesFS embed.FS

type Server struct {
	a   *app.App
	tpl *template.Template
	mux *http.ServeMux
}

func New(a *app.App) (*Server, error) {
	tpl, err := template.ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		return nil, err
	}

	s := &Server{
		a:   a,
		tpl: tpl,
		mux: http.NewServeMux(),
	}

	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/expand", s.handleExpand)
	s.mux.HandleFunc("/concept", s.handleConcept)
	s.mux.HandleFunc("/note", s.handleNotePost)
	s.mux.HandleFunc("/refs", s.handleRefs)
	s.mux.HandleFunc("/refs/add", s.handleRefsAddPost)

	s.mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
}

type indexData struct {
	ValueSets []store.Ref
	Recent    []store.RecentView
	Selected  string
	Filter    string
	Error     string
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	refs, err := s.a.Store().ListRefs(ctx, "valueset")
	if err != nil {
		s.render(w, "index.html", indexData{Error: err.Error()})
		return
	}

	recent, err := s.a.Store().ListRecentViews(ctx, 15)
	if err != nil {
		s.render(w, "index.html", indexData{Error: err.Error()})
		return
	}

	q := r.URL.Query()
	data := indexData{
		ValueSets: refs,
		Recent:    recent,
		Selected:  strings.TrimSpace(q.Get("vs")),
		Filter:    strings.TrimSpace(q.Get("filter")),
	}
	s.render(w, "index.html", data)
}

type expandData struct {
	Target   string
	Filter   string
	Count    int
	Offset   int
	Concepts []any // we’ll render a small struct per row
	Error    string
}

type conceptRow struct {
	System  string
	Code    string
	Display string
}

func (s *Server) handleExpand(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()

	target := strings.TrimSpace(q.Get("vs"))
	filter := strings.TrimSpace(q.Get("filter"))

	count := parseIntDefault(q.Get("count"), 50)
	offset := parseIntDefault(q.Get("offset"), 0)

	if target == "" {
		s.render(w, "expand.html", expandData{Error: "missing vs (valueset alias or URL)"})
		return
	}

	valuesetURL, err := s.resolveRef(ctx, "valueset", target)
	if err != nil {
		s.render(w, "expand.html", expandData{Target: target, Filter: filter, Count: count, Offset: offset, Error: err.Error()})
		return
	}

	const cacheTTL = 24 * time.Hour
	forceRefresh := strings.TrimSpace(q.Get("refresh")) == "1"

	// Try cache first
	cached, hasCache, err := s.a.Store().GetExpandedCache(ctx, valuesetURL, filter, count, offset)
	if err != nil {
		s.render(w, "expand.html", expandData{Target: target, Filter: filter, Count: count, Offset: offset, Error: err.Error()})
		return
	}

	useCache := false
	cacheStale := true
	if hasCache {
		if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err == nil {
			cacheStale = time.Since(t) > cacheTTL
		}
		useCache = !forceRefresh && !cacheStale
	}

	var concepts []conceptRow
	var remoteErr error

	if useCache {
		for _, c := range cached.Concepts {
			concepts = append(concepts, conceptRow{System: c.System, Code: c.Code, Display: c.Display})
		}
	} else {
		exp, err := s.a.Client().ExpandValueSet(ctx, valuesetURL, filter, count, offset)
		if err != nil {
			remoteErr = err
		} else {
			// Convert + cache
			toCache := make([]store.ExpandedConcept, 0, len(exp.Contains))
			for _, c := range exp.Contains {
				concepts = append(concepts, conceptRow{System: c.System, Code: c.Code, Display: c.Display})
				toCache = append(toCache, store.ExpandedConcept{System: c.System, Code: c.Code, Display: c.Display})
			}
			_, _ = s.a.Store().UpsertExpandCache(ctx, valuesetURL, filter, count, offset, toCache)
		}
	}

	// Remote failed: fall back to cache if possible
	if remoteErr != nil && hasCache && len(concepts) == 0 {
		for _, c := range cached.Concepts {
			concepts = append(concepts, conceptRow{System: c.System, Code: c.Code, Display: c.Display})
		}
		s.render(w, "expand.html", expandData{
			Target:   target,
			Filter:   filter,
			Count:    count,
			Offset:   offset,
			Concepts: anySlice(concepts),
			Error:    remoteErr.Error(),
		})
		return
	}

	if remoteErr != nil && len(concepts) == 0 {
		s.render(w, "expand.html", expandData{
			Target: target,
			Filter: filter,
			Count:  count,
			Offset: offset,
			Error:  remoteErr.Error(),
		})
		return
	}

	s.render(w, "expand.html", expandData{
		Target:   target,
		Filter:   filter,
		Count:    count,
		Offset:   offset,
		Concepts: anySlice(concepts),
	})
}

type conceptData struct {
	System     string
	Code       string
	Display    string
	Definition string

	HasNote   bool
	NoteText  string
	UpdatedAt string

	Error string
}

func (s *Server) handleConcept(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()

	system := strings.TrimSpace(q.Get("system"))
	code := strings.TrimSpace(q.Get("code"))

	if system == "" || code == "" {
		s.render(w, "concept.html", conceptData{Error: "missing system and/or code"})
		return
	}

	// If someone passes an alias for system, allow it.
	systemResolved, err := s.resolveRef(ctx, "system", system)
	if err == nil {
		system = systemResolved
	}

	const cacheTTL = 7 * 24 * time.Hour
	forceRefresh := strings.TrimSpace(q.Get("refresh")) == "1"

	// Try cache
	cached, hasCache, err := s.a.Store().GetConceptCache(ctx, system, code)
	if err != nil {
		s.render(w, "concept.html", conceptData{System: system, Code: code, Error: err.Error()})
		return
	}

	useCache := false
	cacheStale := true
	if hasCache {
		if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err == nil {
			cacheStale = time.Since(t) > cacheTTL
		}
		useCache = !forceRefresh && !cacheStale
	}

	display := ""
	definition := ""
	var lookupErr error

	// Remote lookup if needed
	if !useCache {
		res, err := s.a.Client().LookupCode(ctx, system, code)
		if err != nil {
			lookupErr = err
		} else {
			display = res.Display
			definition = res.Definition
			// Cache it (even if empty definition)
			_, _ = s.a.Store().UpsertConceptCache(ctx, system, code, display, definition)
		}
	}

	// Fall back to cache if remote failed
	if display == "" && hasCache {
		display = cached.Display
		definition = cached.Definition
	}

	if display == "" && lookupErr != nil && !hasCache {
		s.render(w, "concept.html", conceptData{System: system, Code: code, Error: lookupErr.Error()})
		return
	}

	// Record view (best-effort)
	_ = s.a.Store().RecordView(ctx, system, code, display)

	// Note lookup
	n, ok, err := s.a.Store().GetNote(ctx, system, code)
	if err != nil {
		s.render(w, "concept.html", conceptData{System: system, Code: code, Display: display, Definition: definition, Error: err.Error()})
		return
	}

	data := conceptData{
		System:     system,
		Code:       code,
		Display:    display,
		Definition: definition,
		HasNote:    ok,
	}
	if ok {
		data.NoteText = n.Text
		data.UpdatedAt = n.UpdatedAt
	}

	// If had to fall back to cache, show a soft warning
	if lookupErr != nil && hasCache {
		data.Error = "Using cached concept data (live lookup failed): " + lookupErr.Error()
	}

	s.render(w, "concept.html", data)
}

func (s *Server) handleNotePost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	system := strings.TrimSpace(r.FormValue("system"))
	code := strings.TrimSpace(r.FormValue("code"))
	text := strings.TrimSpace(r.FormValue("text"))

	if system == "" || code == "" {
		http.Error(w, "missing system/code", http.StatusBadRequest)
		return
	}
	if text == "" {
		http.Error(w, "note text is empty", http.StatusBadRequest)
		return
	}

	_, err := s.a.Store().UpsertNote(ctx, system, code, text)
	if err != nil {
		http.Error(w, "failed to save note: "+err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/concept?system="+url.QueryEscape(system)+"&code="+url.QueryEscape(code), http.StatusSeeOther)
}

type refsData struct {
	Refs  []store.Ref
	Error string
}

func (s *Server) handleRefs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	refs, err := s.a.Store().ListRefs(ctx, "")
	if err != nil {
		s.render(w, "refs.html", refsData{Error: err.Error()})
		return
	}
	s.render(w, "refs.html", refsData{Refs: refs})
}

func (s *Server) handleRefsAddPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	kind := strings.ToLower(strings.TrimSpace(r.FormValue("kind")))
	name := strings.TrimSpace(r.FormValue("name"))
	u := strings.TrimSpace(r.FormValue("url"))

	if kind != "valueset" && kind != "system" {
		http.Error(w, "kind must be valueset or system", http.StatusBadRequest)
		return
	}
	if name == "" || u == "" {
		http.Error(w, "name and url required", http.StatusBadRequest)
		return
	}

	if _, err := s.a.Store().UpsertRef(ctx, kind, name, u); err != nil {
		http.Error(w, "failed to save ref: "+err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/refs", http.StatusSeeOther)
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}

func looksLikeURL(s string) bool { return strings.Contains(s, "://") }

func anySlice[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for _, v := range in {
		out = append(out, v)
	}
	return out
}

func (s *Server) resolveRef(ctx context.Context, kind, input string) (string, error) {
	in := strings.TrimSpace(input)
	if in == "" {
		return "", fmt.Errorf("empty %s target", kind)
	}
	if looksLikeURL(in) {
		return in, nil
	}

	r, ok, err := s.a.Store().GetRef(ctx, kind, in)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("unknown %s alias: %s", kind, in)
	}
	return r.URL, nil
}

func parseIntDefault(s string, def int) int {
	if strings.TrimSpace(s) == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
