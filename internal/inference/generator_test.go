package inference

import (
	"context"
	"errors"
	"testing"
)

func TestBudgetReservesEntireOutputWindow(t *testing.T) {
	if err := checkBudget(12, 4, 16); err != nil {
		t.Fatalf("exact fit: %v", err)
	}
	if err := checkBudget(13, 4, 16); !errors.Is(err, ErrBudget) {
		t.Fatalf("one token over: got %v", err)
	}
}

func TestCanceledOrBusyRequestDoesNotEnterNativeBackend(t *testing.T) {
	var g Generator
	g.mu.Lock()
	defer g.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.Generate(ctx, "system", "user", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request: %v", err)
	}
	if _, err := g.Generate(context.Background(), "system", "user", ""); !errors.Is(err, ErrBusy) {
		t.Fatalf("parallel request: %v", err)
	}
}
