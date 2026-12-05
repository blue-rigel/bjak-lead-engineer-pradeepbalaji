// Command index embeds approved passages offline; it never opens the generator.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/semantic"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "index:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	corpus, err := knowledge.Load(cfg.KnowledgeDir)
	if err != nil {
		return err
	}
	e, err := inference.OpenEmbedder(cfg)
	if err != nil {
		return err
	}
	defer e.Close()
	idx, err := semantic.Build(ctx, corpus, e.ModelSHA256, e.NativeVersion, e.Document)
	if err != nil {
		return err
	}
	if err := idx.Save(cfg.KnowledgeIndexPath); err != nil {
		return err
	}
	fmt.Printf("Index: %s (%d approved passages, 768 dimensions, model %s)\n", cfg.KnowledgeIndexPath, len(corpus.Chunks), e.ModelSHA256)
	return nil
}
