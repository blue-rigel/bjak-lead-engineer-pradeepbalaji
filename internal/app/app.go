// Package app assembles the same local assistant for smoke, evaluation and serving.
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/semantic"
)

type Runtime struct {
	Service                      *assistant.Service
	Generator                    *inference.Generator
	embedder                     *inference.Embedder
	IndexSHA256, EmbeddingSHA256 string
}

func Open(ctx context.Context, cfg config.Config, corpus knowledge.Corpus) (*Runtime, error) {
	var rt Runtime
	retriever, err := rt.loadRetriever(cfg, corpus)
	if err != nil {
		rt.Close()
		return nil, err
	}
	g, err := inference.Open(cfg)
	if err != nil {
		rt.Close()
		return nil, err
	}
	rt.Generator = g
	rt.Service = assistant.New(retriever, g, corpus.Issues, time.Duration(cfg.RequestTimeoutSeconds)*time.Second)
	if !cfg.DisableFullContextCache {
		if err := rt.Service.WarmFullContext(ctx, g.WarmRecords); err != nil {
			rt.Close()
			return nil, fmt.Errorf("warm full-context cache: %w", err)
		}
	}
	return &rt, nil
}

// Full-context mode does not read the embedding weights, lock or index.
func (r *Runtime) loadRetriever(cfg config.Config, corpus knowledge.Corpus) (assistant.Retriever, error) {
	if cfg.RetrievalMode == "full" {
		return assistant.FullContext{Chunks: corpus.Chunks}, nil
	}
	if cfg.RetrievalMode != "semantic" {
		return nil, fmt.Errorf("unknown retrieval mode %q", cfg.RetrievalMode)
	}
	e, err := inference.OpenEmbedder(cfg)
	if err != nil {
		return nil, fmt.Errorf("open semantic embedder: %w", err)
	}
	r.embedder = e
	idx, err := semantic.Load(cfg.KnowledgeIndexPath, corpus, e.ModelSHA256, e.NativeVersion)
	if err != nil {
		return nil, fmt.Errorf("load semantic index (make index): %w", err)
	}
	r.IndexSHA256, r.EmbeddingSHA256 = idx.FileSHA256, e.ModelSHA256
	return semantic.NewRetriever(idx, corpus, cfg.RetrievalTopK, e.Query)
}

func (r *Runtime) Close() {
	if r.Generator != nil {
		r.Generator.Close()
	}
	if r.embedder != nil {
		r.embedder.Close()
	}
}
