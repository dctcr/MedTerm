package app

import (
	"example.com/medterm/internal/config"
	"example.com/medterm/internal/fhir"
	"example.com/medterm/internal/store"
)

type Options struct {
	Config config.Config
	Client *fhir.Client
	Store  store.NoteStore
}

type App struct {
	cfg    config.Config
	client *fhir.Client
	store  store.NoteStore
}

func New(o Options) *App {
	return &App{cfg: o.Config, client: o.Client, store: o.Store}
}

func (a *App) Config() config.Config  { return a.cfg }
func (a *App) Client() *fhir.Client   { return a.client }
func (a *App) Store() store.NoteStore { return a.store }
