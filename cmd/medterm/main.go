package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"example.com/medterm/internal/app"
	"example.com/medterm/internal/cli"
	"example.com/medterm/internal/config"
	"example.com/medterm/internal/fhir"
	"example.com/medterm/internal/store"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg := config.Load()

	client := fhir.NewClient(fhir.ClientOptions{
		BaseURL:     cfg.FHIRBaseURL,
		BearerToken: cfg.FHIRBearerToken,
	})

	st, err := store.NewSQLiteStore(cfg.DBPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "db init error:", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.Init(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "db migrate error:", err)
		os.Exit(1)
	}

	a := app.New(app.Options{
		Config: cfg,
		Client: client,
		Store:  st,
	})

	code := cli.Run(ctx, a, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if code != 0 {
		fmt.Fprintln(os.Stderr, "")
		os.Exit(code)
	}
}
