package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"example.com/medterm/internal/app"
	"example.com/medterm/internal/web"
)

func Run(ctx context.Context, a *app.App, args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		printHelp(out)
		return 0
	}

	switch args[0] {
	case "help", "-h", "--help":
		printHelp(out)
		return 0

	case "ping":
		return cmdPing(ctx, a, out, errOut, args[1:])

	case "expand":
		return cmdExpand(ctx, a, out, errOut, args[1:])

	case "lookup":
		return cmdLookup(ctx, a, out, errOut, args[1:])

	case "note":
		return cmdNote(ctx, a, in, out, errOut, args[1:])

	case "ref":
		return cmdRef(ctx, a, out, errOut, args[1:])

	case "serve":
		return cmdServe(ctx, a, out, errOut, args[1:])

	default:
		fmt.Fprintf(errOut, "Unknown command: %s\n\n", args[0])
		printHelp(errOut)
		return 2
	}
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `MedTerm - FHIR terminology study tool (text-first)

Usage:
  medterm ping
  medterm expand --valueset-url <canonical> [--filter <text>] [--count N] [--offset N]
  medterm lookup --system <uri> --code <code>
  medterm serve [--addr 127.0.0.1:8080]

  medterm note add  --system <uri> --code <code> [--text <note>]
  medterm note show --system <uri> --code <code>

  medterm ref add <valueset|system> <name> <url>
  medterm ref list [valueset|system]

  Shorthand:
    medterm expand <valueset-url-or-alias>
    medterm lookup <system-uri-or-alias> <code>

Config (env vars):
  MEDTERM_FHIR_BASE_URL   Base FHIR URL (default: https://tx.fhir.org/r4)
  MEDTERM_FHIR_BEARER     Optional Bearer token
  MEDTERM_DB_PATH         SQLite path (default: medterm.db)

Examples:
  medterm note add --system http://hl7.org/fhir/administrative-gender --code male --text "Used for admin sex..."
  echo "multi-line note" | medterm note add --system ... --code ...
`)
}

func cmdPing(ctx context.Context, a *app.App, out, errOut io.Writer, _ []string) int {
	cs, err := a.Client().CapabilityStatement(ctx)
	if err != nil {
		fmt.Fprintf(errOut, "ping failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "ok: fhirVersion=%s | software=%s\n", cs.FHIRVersion, cs.SoftwareName)
	return 0
}

func cmdExpand(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	fs := flag.NewFlagSet("expand", flag.ContinueOnError)
	fs.SetOutput(errOut)

	valuesetURL := fs.String("valueset-url", "", "Canonical URL of ValueSet to expand")
	filter := fs.String("filter", "", "Filter text (autocomplete-style)")
	count := fs.Int("count", 20, "Max concepts to return")
	offset := fs.Int("offset", 0, "Offset for paging")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	target := strings.TrimSpace(*valuesetURL)
	rest := fs.Args()
	if target == "" && len(rest) >= 1 {
		target = rest[0] // positional shorthand
	}
	if target == "" {
		fmt.Fprintln(errOut, "expand requires --valueset-url <url|alias> OR: medterm expand <url|alias>")
		return 2
	}

	valuesetURLResolved, err := resolveRef(ctx, a, "valueset", target)
	if err != nil {
		fmt.Fprintln(errOut, err.Error())
		return 2
	}

	exp, err := a.Client().ExpandValueSet(ctx, valuesetURLResolved, *filter, *count, *offset)
	if err != nil {
		fmt.Fprintf(errOut, "expand failed: %v\n", err)
		return 1
	}

	fmt.Fprintf(out, "ValueSet expansion: %d concepts\n", len(exp.Contains))
	for _, c := range exp.Contains {
		disp := c.Display
		if disp == "" {
			disp = "(no display)"
		}
		fmt.Fprintf(out, "- %s | %s | %s\n", c.System, c.Code, disp)
	}
	return 0
}

func cmdLookup(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	fs := flag.NewFlagSet("lookup", flag.ContinueOnError)
	fs.SetOutput(errOut)

	system := fs.String("system", "", "CodeSystem URI (or saved alias)")
	code := fs.String("code", "", "Code to look up")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	// Prefer flags, but allow positional args:
	// medterm lookup <system-or-alias> <code>
	systemTarget := strings.TrimSpace(*system)
	codeTarget := strings.TrimSpace(*code)

	rest := fs.Args()
	if systemTarget == "" && len(rest) >= 1 {
		systemTarget = rest[0] // positional system/alias
	}
	if codeTarget == "" && len(rest) >= 2 {
		codeTarget = rest[1]
	}

	if systemTarget == "" || codeTarget == "" {
		fmt.Fprintln(errOut, "lookup requires --system <uri|alias> --code <code> OR: medterm lookup <uri|alias> <code>")
		return 2
	}

	systemResolved, err := resolveRef(ctx, a, "system", systemTarget)
	if err != nil {
		fmt.Fprintln(errOut, err.Error())
		return 2
	}

	res, err := a.Client().LookupCode(ctx, systemResolved, codeTarget)
	if err != nil {
		fmt.Fprintf(errOut, "lookup failed: %v\n", err)
		return 1
	}

	fmt.Fprintf(out, "system: %s\ncode:   %s\ndisplay: %s\ndef:    %s\n",
		res.System, res.Code, blankAs(res.Display, "(none)"), blankAs(res.Definition, "(none)"),
	)
	return 0
}

func cmdNote(ctx context.Context, a *app.App, in io.Reader, out, errOut io.Writer, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "note requires a subcommand: add | show")
		return 2
	}

	switch args[0] {
	case "add":
		return cmdNoteAdd(ctx, a, in, out, errOut, args[1:])
	case "show":
		return cmdNoteShow(ctx, a, out, errOut, args[1:])
	default:
		fmt.Fprintf(errOut, "unknown note subcommand: %s\n", args[0])
		return 2
	}
}

func cmdNoteAdd(ctx context.Context, a *app.App, in io.Reader, out, errOut io.Writer, args []string) int {
	fs := flag.NewFlagSet("note add", flag.ContinueOnError)
	fs.SetOutput(errOut)

	system := fs.String("system", "", "CodeSystem URI")
	code := fs.String("code", "", "Code")
	text := fs.String("text", "", "Note text (if empty, reads from stdin)")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*system) == "" || strings.TrimSpace(*code) == "" {
		fmt.Fprintln(errOut, "note add requires --system and --code")
		return 2
	}

	noteText := strings.TrimSpace(*text)
	if noteText == "" {
		// read from stdin (supports piping)
		b, err := io.ReadAll(in)
		if err != nil {
			fmt.Fprintf(errOut, "failed to read stdin: %v\n", err)
			return 1
		}
		noteText = strings.TrimSpace(string(b))
	}
	if noteText == "" {
		fmt.Fprintln(errOut, "note add requires --text or piped stdin")
		return 2
	}

	n, err := a.Store().UpsertNote(ctx, *system, *code, noteText)
	if err != nil {
		fmt.Fprintf(errOut, "note add failed: %v\n", err)
		return 1
	}

	fmt.Fprintf(out, "saved note: %s | %s (updated %s)\n", n.System, n.Code, n.UpdatedAt)
	return 0
}

func cmdNoteShow(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	fs := flag.NewFlagSet("note show", flag.ContinueOnError)
	fs.SetOutput(errOut)

	system := fs.String("system", "", "CodeSystem URI")
	code := fs.String("code", "", "Code")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*system) == "" || strings.TrimSpace(*code) == "" {
		fmt.Fprintln(errOut, "note show requires --system and --code")
		return 2
	}

	n, ok, err := a.Store().GetNote(ctx, *system, *code)
	if err != nil {
		fmt.Fprintf(errOut, "note show failed: %v\n", err)
		return 1
	}
	if !ok {
		fmt.Fprintln(errOut, "no note found for that system/code")
		return 1
	}

	fmt.Fprintf(out, "system: %s\ncode:   %s\ncreated: %s\nupdated: %s\n\n%s\n",
		n.System, n.Code, n.CreatedAt, n.UpdatedAt, n.Text)
	return 0
}

func cmdRef(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "ref requires a subcommand: add | list")
		return 2
	}

	switch args[0] {
	case "add":
		return cmdRefAdd(ctx, a, out, errOut, args[1:])
	case "list":
		return cmdRefList(ctx, a, out, errOut, args[1:])
	default:
		fmt.Fprintf(errOut, "unknown ref subcommand: %s\n", args[0])
		return 2
	}
}

func cmdRefAdd(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	// Usage: ref add <valueset|system> <name> <url>
	if len(args) < 3 {
		fmt.Fprintf(errOut, "usage: medterm ref add <valueset|system> <name> <url>")
		return 2
	}

	kind := strings.ToLower(strings.TrimSpace(args[0]))
	name := strings.TrimSpace(args[1])
	url := strings.TrimSpace(args[2])

	if kind != "valueset" && kind != "system" {
		fmt.Fprintln(errOut, "kind must be 'valueset' or 'system'")
		return 2
	}
	if name == "" || url == "" {
		fmt.Fprintln(errOut, "name and url are required")
		return 2
	}

	r, err := a.Store().UpsertRef(ctx, kind, name, url)
	if err != nil {
		fmt.Fprintf(errOut, "ref add failed: %v\n", err)
		return 1
	}

	fmt.Fprintf(out, "saved %s ref: %s -> %s\n", r.Kind, r.Name, r.URL)
	return 0
}

func cmdRefList(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	kind := ""
	if len(args) >= 1 {
		kind = strings.ToLower(strings.TrimSpace(args[0]))
		if kind != "" && kind != "valueset" && kind != "system" {
			fmt.Fprintln(errOut, "usage: medterm ref list [valueset|system]")
			return 2
		}
	}

	refs, err := a.Store().ListRefs(ctx, kind)
	if err != nil {
		fmt.Fprintf(errOut, "ref list failed: %v\n", err)
		return 2
	}

	if len(refs) == 0 {
		fmt.Fprintln(errOut, "(no refs saved)")
		return 0
	}

	for _, r := range refs {
		fmt.Fprintf(out, "- %s %s -> %s\n", r.Kind, r.Name, r.URL)
	}
	return 0
}

func cmdServe(ctx context.Context, a *app.App, out, errOut io.Writer, args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(errOut)

	addr := fs.String("addr", "127.0.0.1:8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	s, err := web.New(a)
	if err != nil {
		fmt.Fprintf(errOut, "web init failed: %v\n", err)
		return 1
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	fmt.Fprintf(out, "Serving MedTerm at http://%s\n", *addr)

	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(errOut, "server error: %v\n", err)
		return 1
	}
	return 0
}

func looksLikeURL(s string) bool {
	return strings.Contains(s, "://")
}

func resolveRef(ctx context.Context, a *app.App, kind, input string) (string, error) {
	in := strings.TrimSpace(input)
	if in == "" {
		return "", fmt.Errorf("empty %s target", kind)
	}
	if looksLikeURL(in) {
		return in, nil
	}

	r, ok, err := a.Store().GetRef(ctx, kind, in)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("unknown %s alias: %s (try: medterm ref list %s)", kind, in, kind)
	}
	return r.URL, nil
}

func blankAs(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
