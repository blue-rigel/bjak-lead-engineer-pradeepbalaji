// Package app assembles the same local assistant for smoke, evaluation and serving.
package app

import (
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

type Runtime struct {
	Service   *assistant.Service
	Generator *inference.Generator
}

func Open(cfg config.Config, corpus knowledge.Corpus) (*Runtime, error) {
	g, err := inference.Open(cfg)
	if err != nil {
		return nil, err
	}
	return &Runtime{Service: assistant.New(assistant.FullContext{Chunks: corpus.Chunks}, g, corpus.Issues, time.Duration(cfg.RequestTimeoutSeconds)*time.Second), Generator: g}, nil
}

func (r *Runtime) Close() { r.Generator.Close() }
