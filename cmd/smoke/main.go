// Command smoke exercises the generation model only. No network or corpus needed.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "generation smoke FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("generation smoke PASS")
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	g, err := inference.Open(cfg)
	if err != nil {
		return err
	}
	defer g.Close()
	version := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/hybridgroup/yzma" {
				version = dep.Version
				break
			}
		}
	}
	fmt.Printf("platform=%s/%s go=%s yzma=%s llama.cpp=%s model=%q threads=%d seed=%d\n",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), version, g.NativeVersion, g.ModelDescription, cfg.ModelThreads, cfg.ModelSeed)
	const system = "Follow the user's instruction. Be concise."
	const grammar = `root ::= "{\"color\":\"" ("red" | "blue") "\"}"`
	for _, test := range []struct{ name, prompt, gbnf, want, exclude string }{
		{"text-a", "Reply with just the word violet.", "", "violet", ""},
		{"text-b", "Reply with just the word amber.", "", "amber", "violet"},
		{"json", `Return a JSON object with a single field "color". Use blue, not red.`, grammar, "blue", ""},
	} {
		r, err := g.Generate(ctx, system, test.prompt, test.gbnf)
		if err != nil {
			return fmt.Errorf("%s: %w", test.name, err)
		}
		fmt.Printf("%s prompt_tokens=%d output_tokens_including_eog=%d response=%q\n", test.name, r.PromptTokens, r.OutputTokens, r.Text)
		if test.gbnf != "" {
			var obj map[string]string
			if err := json.Unmarshal([]byte(r.Text), &obj); err != nil || len(obj) != 1 || obj["color"] != test.want {
				return fmt.Errorf("%s: incorrect structured response", test.name)
			}
		} else {
			text := strings.ToLower(r.Text)
			if !strings.Contains(text, test.want) || (test.exclude != "" && strings.Contains(text, test.exclude)) {
				return fmt.Errorf("%s: response did not match the independent request", test.name)
			}
		}
	}
	return nil
}
