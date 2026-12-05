// Command eval runs labelled questions through the local assistant or reports on a saved run.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/app"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/evaluation"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := command(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(1)
	}
}

func command(ctx context.Context) error {
	split := flag.String("split", "acceptance", "acceptance (disclosed regression set), held_out (archived, owner-confirmed) or development")
	dataset := flag.String("dataset", "", "label file (default: committed file for selected split)")
	out := flag.String("out", "", "immutable artifact directory (default: evaluation/results/acceptance/MODE, evaluation/results/MODE for held_out, or tmp/evaluation-dev)")
	runPath := flag.String("report", "", "report on this saved run instead of starting inference")
	review := flag.String("review", "", "completed manual review for -report")
	template := flag.String("review-template", "", "write an unfilled review for -report; do not overwrite")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected positional arguments; use -help")
	}
	if *runPath != "" {
		if *template != "" {
			if *review != "" {
				return errors.New("choose either -review or -review-template")
			}
			return evaluation.WriteReviewTemplate(*runPath, *template)
		}
		return printReport(*runPath, *review)
	}
	if *review != "" || *template != "" {
		return errors.New("manual review requires -report RUN.json")
	}
	var defaultDataset string
	switch *split {
	case "acceptance":
		defaultDataset = "evaluation/dataset.json"
	case "held_out":
		defaultDataset = "evaluation/archive/held_out.json"
	case "development":
		defaultDataset = "evaluation/dev.json"
		if *out == "" {
			*out = "tmp/evaluation-dev"
		}
	default:
		return fmt.Errorf("unknown split %q", *split)
	}
	if *dataset == "" {
		*dataset = defaultDataset
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if *out == "" {
		root := "evaluation/results"
		if *split == "acceptance" {
			root = filepath.Join(root, "acceptance")
		}
		*out = filepath.Join(root, cfg.RetrievalMode)
	}
	start := time.Now()
	corpus, err := knowledge.Load(cfg.KnowledgeDir)
	if err != nil {
		return fmt.Errorf("load corpus: %w", err)
	}
	corpusLoad := time.Since(start)
	opts := evaluation.RunOptions{DatasetPath: *dataset, Split: *split, OutputDir: filepath.Clean(*out), Corpus: corpus}
	// Reporting must not load the model or observe holdout answers before human confirmation.
	if *split == "held_out" {
		d, err := evaluation.Load(*dataset, *split, corpus)
		if err != nil {
			return err
		}
		if d.OwnerReview != "confirmed" {
			return errors.New("held-out labels are pending owner confirmation; use -split development for development runs")
		}
	}
	start = time.Now()
	rt, loadErr := app.Open(ctx, cfg, corpus)
	opts.ColdLoad = corpusLoad + time.Since(start)
	opts.Metadata, err = metadata(cfg, rt)
	opts.StartupError = errors.Join(loadErr, err)
	var service evaluation.Asker
	if rt != nil {
		defer rt.Close()
		service = rt.Service
	}
	run, path, err := evaluation.Run(ctx, service, opts)
	if err != nil {
		return err
	}
	fmt.Println("Run:", path)
	hash, err := digestFile(path)
	if err != nil {
		return err
	}
	if err := evaluation.PrintReport(os.Stdout, &evaluation.Report{RunSHA256: hash, RunRecord: run}); err != nil {
		return err
	}
	if !run.Passed {
		return errors.New("mandatory checks failed; run retained at " + path)
	}
	return nil
}

func printReport(path, review string) error {
	report, err := evaluation.ReportFile(path, review)
	if err != nil {
		return err
	}
	return evaluation.PrintReport(os.Stdout, report)
}
