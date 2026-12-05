package main

import (
	"context"
	"fmt"
	"math"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
)

func smokeEmbeddings(ctx context.Context, cfg config.Config) error {
	e, err := inference.OpenEmbedder(cfg)
	if err != nil {
		return err
	}
	defer e.Close()
	const q = "How can I bake a loaf of bread?"
	bread, err := e.Document(ctx, "Baking", "Mix flour, water and yeast. Let the dough rise and bake the loaf in the oven.")
	if err != nil {
		return err
	}
	rail, err := e.Document(ctx, "Trains", "The station publishes railway timetables for passengers planning their journey.")
	if err != nil {
		return err
	}
	breadQ, err := e.Query(ctx, q)
	if err != nil {
		return err
	}
	railQ, err := e.Query(ctx, "Where can I find the train departure schedule?")
	if err != nil {
		return err
	}
	again, err := e.Query(ctx, q)
	if err != nil {
		return err
	}
	dot := func(a, b []float32) float64 {
		var s float64
		for i, x := range a {
			s += float64(x) * float64(b[i])
		}
		return s
	}
	for _, v := range [][]float32{bread, rail, breadQ, railQ, again} {
		if len(v) != 768 || !(math.Abs(dot(v, v)-1) < 1e-4) {
			return fmt.Errorf("bad pooled vector: dimension %d or nonunit norm", len(v))
		}
	}
	b1, b2, r1, r2, repeat := dot(breadQ, bread), dot(breadQ, rail), dot(railQ, rail), dot(railQ, bread), dot(breadQ, again)
	fmt.Printf("embedding model=%s dimensions=768 bread=%.5f unrelated=%.5f train=%.5f unrelated=%.5f repeat_cosine=%.8f\n", e.ModelSHA256, b1, b2, r1, r2, repeat)
	if !(b1 > b2 && r1 > r2 && repeat > 0.99999) {
		return fmt.Errorf("embedding relevance or independent reuse check failed")
	}
	return nil
}
