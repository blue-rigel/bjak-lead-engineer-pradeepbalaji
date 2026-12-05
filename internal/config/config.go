package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ServerHost                                           string
	ServerPort                                           int
	MaxQuestionBytes, MaxRequestBodyBytes                int
	RetrievalMode                                        string
	DisableFullContextCache                              bool
	KnowledgeDir                                         string
	YZMALib, GenerationModelPath                         string
	EmbeddingModelPath, KnowledgeIndexPath               string
	EmbeddingContextSize, RetrievalTopK                  int
	ModelContextSize, ModelMaxOutputTokens, ModelThreads int
	ModelGPULayers, ModelTopK, RequestTimeoutSeconds     int
	ModelTemperature, ModelRepeatPenalty                 float64
	ModelSeed                                            uint32
}

func Load() (Config, error) {
	return load(os.LookupEnv)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	setting := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	host := strings.TrimSpace(setting("SERVER_HOST", "127.0.0.1"))
	if host == "" {
		return Config{}, fmt.Errorf("SERVER_HOST must not be blank")
	}
	port, err := strconv.Atoi(setting("SERVER_PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("SERVER_PORT must be an integer from 1 to 65535")
	}
	mode := setting("RETRIEVAL_MODE", "full")
	if mode != "full" && mode != "semantic" {
		return Config{}, fmt.Errorf("RETRIEVAL_MODE must be full or semantic")
	}
	cache, err := strconv.ParseBool(setting("FULL_CONTEXT_CACHE", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("FULL_CONTEXT_CACHE: %w", err)
	}
	dir := setting("KNOWLEDGE_DIR", "./knowledge")
	if strings.TrimSpace(dir) == "" {
		return Config{}, fmt.Errorf("KNOWLEDGE_DIR must not be blank")
	}
	c := Config{ServerHost: host, ServerPort: port, RetrievalMode: mode, KnowledgeDir: dir,
		DisableFullContextCache: !cache,
		EmbeddingModelPath:      setting("EMBEDDING_MODEL_PATH", "./models/embeddinggemma-2-Q8_0.gguf"),
		KnowledgeIndexPath:      setting("KNOWLEDGE_INDEX_PATH", "./data/knowledge-index.json"),
		YZMALib:                 setting("YZMA_LIB", "./lib"),
		GenerationModelPath:     setting("GENERATION_MODEL_PATH", "./models/LFM2.5-1.2B-Instruct-Q4_K_M.gguf")}
	if strings.TrimSpace(c.YZMALib) == "" || strings.TrimSpace(c.GenerationModelPath) == "" {
		return Config{}, fmt.Errorf("YZMA_LIB and GENERATION_MODEL_PATH must not be blank")
	}
	if mode == "semantic" && (strings.TrimSpace(c.EmbeddingModelPath) == "" || strings.TrimSpace(c.KnowledgeIndexPath) == "") {
		return Config{}, fmt.Errorf("semantic mode requires EMBEDDING_MODEL_PATH and KNOWLEDGE_INDEX_PATH")
	}
	for _, opt := range []struct {
		key, fallback string
		min, max      int
		dst           *int
	}{
		{"MAX_QUESTION_BYTES", "4096", 1, 1 << 20, &c.MaxQuestionBytes},
		{"MAX_REQUEST_BODY_BYTES", "16384", 1, 1 << 20, &c.MaxRequestBodyBytes},
		{"EMBEDDING_CONTEXT_SIZE", "1024", 2, 8192, &c.EmbeddingContextSize},
		{"RETRIEVAL_TOP_K", "5", 1, math.MaxInt32, &c.RetrievalTopK},
		{"MODEL_CONTEXT_SIZE", "12288", 2, 32768, &c.ModelContextSize},
		{"MODEL_MAX_OUTPUT_TOKENS", "384", 1, 32767, &c.ModelMaxOutputTokens},
		{"MODEL_THREADS", "2", 1, 1024, &c.ModelThreads},
		{"MODEL_GPU_LAYERS", "0", 0, 0, &c.ModelGPULayers},
		{"MODEL_TOP_K", "50", 1, math.MaxInt32, &c.ModelTopK},
		{"REQUEST_TIMEOUT_SECONDS", "180", 1, math.MaxInt32, &c.RequestTimeoutSeconds},
	} {
		n, err := strconv.Atoi(setting(opt.key, opt.fallback))
		if err != nil || n < opt.min || n > opt.max {
			return Config{}, fmt.Errorf("%s must be an integer in [%d, %d]", opt.key, opt.min, opt.max)
		}
		*opt.dst = n
	}
	if c.MaxRequestBodyBytes-c.MaxQuestionBytes < len(`{"question":""}`) {
		return Config{}, fmt.Errorf("MAX_REQUEST_BODY_BYTES must fit MAX_QUESTION_BYTES and the JSON envelope")
	}
	if c.ModelMaxOutputTokens >= c.ModelContextSize {
		return Config{}, fmt.Errorf("MODEL_MAX_OUTPUT_TOKENS must leave room for a prompt in MODEL_CONTEXT_SIZE")
	}
	for _, opt := range []struct {
		key, fallback string
		dst           *float64
	}{
		{"MODEL_TEMPERATURE", "0.1", &c.ModelTemperature},
		{"MODEL_REPEAT_PENALTY", "1.05", &c.ModelRepeatPenalty},
	} {
		v, err := strconv.ParseFloat(setting(opt.key, opt.fallback), 32)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || (opt.key == "MODEL_REPEAT_PENALTY" && v == 0) {
			return Config{}, fmt.Errorf("invalid %s: expected a finite sampling parameter", opt.key)
		}
		*opt.dst = v
	}
	seed, err := strconv.ParseUint(setting("MODEL_SEED", "42"), 10, 32)
	if err != nil {
		return Config{}, fmt.Errorf("MODEL_SEED: %w", err)
	}
	c.ModelSeed = uint32(seed)
	return c, nil
}
