package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/app"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/evaluation"
)

// Hash the files actually selected by config, not just the expected lockfile.
func metadata(c config.Config, rt *app.Runtime) (evaluation.Metadata, error) {
	m := evaluation.Metadata{Mode: c.RetrievalMode, Model: filepath.Base(c.GenerationModelPath), OS: runtime.GOOS, Arch: runtime.GOARCH,
		CPU: cpuName(), BuildVersion: buildVersion(), Threads: c.ModelThreads, ContextTokens: c.ModelContextSize, MaxOutputTokens: c.ModelMaxOutputTokens,
		GPULayers: c.ModelGPULayers, TopK: c.ModelTopK, TimeoutSeconds: c.RequestTimeoutSeconds, Temperature: c.ModelTemperature, RepeatPenalty: c.ModelRepeatPenalty,
		Seed: c.ModelSeed, PromptVersion: assistant.PromptVersion, PromptSHA256: assistant.PromptSHA256}
	m.FullContextCache = c.RetrievalMode == "full" && !c.DisableFullContextCache
	if kernel, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		m.OS += " " + strings.TrimSpace(string(kernel))
	}
	if rt != nil {
		m.IndexSHA256, m.EmbeddingSHA256 = rt.IndexSHA256, rt.EmbeddingSHA256
		m.ModelDescription, m.NativeVersion = rt.Generator.ModelDescription, rt.Generator.NativeVersion
	}
	if c.RetrievalMode == "semantic" {
		m.RetrievalTopK, m.EmbeddingContext = c.RetrievalTopK, c.EmbeddingContextSize
	}
	var errModel, errNative error
	m.ModelSHA256, errModel = digestFile(c.GenerationModelPath)
	m.NativeSHA256, errNative = nativeDigests(c.YZMALib)
	return m, errors.Join(errModel, errNative)
}

func cpuName() string {
	info, err := os.ReadFile("/proc/cpuinfo")
	if err == nil {
		for line := range strings.SplitSeq(string(info), "\n") {
			key, val, found := strings.Cut(line, ":")
			if found && strings.TrimSpace(key) == "model name" {
				return strings.TrimSpace(val)
			}
		}
	}
	return "unknown"
}

func buildVersion() string {
	parts := []string{runtime.Version()}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range bi.Deps {
			if dep.Path == "github.com/hybridgroup/yzma" {
				parts = append(parts, "yzma="+dep.Version)
				break
			}
		}
		for _, setting := range bi.Settings {
			if setting.Key == "vcs.revision" || setting.Key == "vcs.modified" {
				parts = append(parts, setting.Key+"="+setting.Value)
			}
		}
	}
	return strings.Join(parts, " ")
}

func nativeDigests(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	digests := make(map[string]string)
	resolved := make(map[string]string)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".so") || strings.Contains(name, ".so.")) {
			continue
		}
		path, err := filepath.EvalSymlinks(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		hash, ok := resolved[path]
		if !ok {
			hash, err = digestFile(path)
			if err != nil {
				return nil, err
			}
			resolved[path] = hash
		}
		digests[name] = hash
	}
	if len(digests) == 0 {
		return nil, fmt.Errorf("no native libraries under %s", dir)
	}
	return digests, nil
}

func digestFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
