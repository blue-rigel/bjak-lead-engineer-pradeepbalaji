// Command smoke exercises the local models or the production interview service.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/app"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func main() {
	assistantMode := flag.Bool("assistant", false, "exercise the candidate assistant with the local corpus")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var err error
	if *assistantMode {
		err = runAssistant(ctx)
	} else {
		err = run(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "smoke FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("smoke PASS")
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
	return smokeEmbeddings(ctx, cfg)
}

func runAssistant(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	corpus, err := knowledge.Load(cfg.KnowledgeDir)
	if err != nil {
		return err
	}
	rt, err := app.Open(cfg, corpus)
	if err != nil {
		return err
	}
	defer rt.Close()
	var failures []error
	for _, check := range []struct{ question, status string }{
		{"What is your name?", "answered"},
		{"Write a limerick about a toaster.", "out_of_scope"},
	} {
		resp, trace, err := rt.Service.Ask(ctx, check.question)
		fmt.Printf("question=%q status=%s answer=%q scope=%s scope_tokens=%d+%d prompt_tokens=%d output_tokens=%d supplied=%d\n",
			check.question, resp.Status, resp.Answer, trace.Scope, trace.ScopePromptTokens, trace.ScopeOutputTokens, trace.PromptTokens, trace.OutputTokens, len(trace.SuppliedIDs))
		if err != nil {
			failures = append(failures, fmt.Errorf("%q: %w", check.question, err))
			continue
		}
		if resp.Status != check.status {
			failures = append(failures, fmt.Errorf("%q: expected %s, got %s", check.question, check.status, resp.Status))
			continue
		}
		if check.status == "answered" {
			supportedName := false
			for _, claim := range resp.Claims {
				for _, ref := range claim.Evidence {
					if strings.EqualFold(claim.Text, "My name is Pradeep Balaji.") && strings.Contains(strings.ToLower(ref.Quote), "pradeep balaji") {
						supportedName = true
					}
				}
			}
			if !supportedName {
				failures = append(failures, errors.New("expected the name in interviewee voice and its original supporting quote"))
			}
		}
	}
	return errors.Join(failures...)
}
