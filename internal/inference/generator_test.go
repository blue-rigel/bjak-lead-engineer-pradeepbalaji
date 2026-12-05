package inference

import (
	"context"
	"errors"
	"testing"
)

func TestBudgetReservesEntireOutputWindow(t *testing.T) {
	if err := checkBudget(12, 4, 16+tokenMargin); err != nil {
		t.Fatalf("exact fit: %v", err)
	}
	if err := checkBudget(13, 4, 16+tokenMargin); !errors.Is(err, ErrBudget) {
		t.Fatalf("one token over: got %v", err)
	}
}

func TestCanceledOrBusyRequestDoesNotEnterNativeBackend(t *testing.T) {
	var g Generator
	g.mu.Lock()
	defer g.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		call func(context.Context) (Result, error)
	}{
		{"direct", func(ctx context.Context) (Result, error) { return g.Generate(ctx, "system", "user", "") }},
		{"records", func(ctx context.Context) (Result, error) { return g.GenerateWithRecords(ctx, "system", "records", "question", "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.call(ctx); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled request: %v", err)
			}
			if _, err := tc.call(context.Background()); !errors.Is(err, ErrBusy) {
				t.Fatalf("parallel request: %v", err)
			}
		})
	}
}
