package config

import "testing"

func TestLoad(t *testing.T) {
	defaults := Config{ServerHost: "127.0.0.1", ServerPort: 8080, RetrievalMode: "full", KnowledgeDir: "./knowledge",
		MaxQuestionBytes: 4096, MaxRequestBodyBytes: 16384,
		YZMALib: "./lib", GenerationModelPath: "./models/LFM2.5-1.2B-Instruct-Q4_K_M.gguf",
		EmbeddingModelPath: "./models/embeddinggemma-2-Q8_0.gguf", KnowledgeIndexPath: "./data/knowledge-index.json", EmbeddingContextSize: 1024, RetrievalTopK: 5,
		ModelContextSize: 12288, ModelMaxOutputTokens: 384, ModelThreads: 2, ModelTopK: 50,
		RequestTimeoutSeconds: 180, ModelTemperature: float64(float32(0.1)), ModelRepeatPenalty: float64(float32(1.05)), ModelSeed: 42}
	override := defaults
	override.ServerHost, override.ServerPort, override.KnowledgeDir, override.ModelThreads = "::1", 65535, "/reviewed", 4
	uncached := defaults
	uncached.DisableFullContextCache = true
	semantic := defaults
	semantic.RetrievalMode = "semantic"
	for _, tc := range []struct {
		name string
		env  map[string]string
		want Config
	}{
		{"defaults", nil, defaults},
		{"uncached full context", map[string]string{"FULL_CONTEXT_CACHE": "false"}, uncached},
		{"invalid cache setting", map[string]string{"FULL_CONTEXT_CACHE": "auto"}, Config{}},
		{"overrides", map[string]string{"SERVER_HOST": "::1", "SERVER_PORT": "65535", "KNOWLEDGE_DIR": "/reviewed", "MODEL_THREADS": "4"}, override},
		{"empty library path", map[string]string{"YZMA_LIB": ""}, Config{}},
		{"zero embedding context", map[string]string{"EMBEDDING_CONTEXT_SIZE": "0"}, Config{}},
		{"embedding beyond model limit", map[string]string{"EMBEDDING_CONTEXT_SIZE": "8193"}, Config{}},
		{"no retrieval slots", map[string]string{"RETRIEVAL_TOP_K": "0"}, Config{}},
		{"non-CPU runtime", map[string]string{"MODEL_GPU_LAYERS": "1"}, Config{}},
		{"unbounded request", map[string]string{"REQUEST_TIMEOUT_SECONDS": "0"}, Config{}},
		{"no prompt space", map[string]string{"MODEL_CONTEXT_SIZE": "384"}, Config{}},
		{"invalid seed", map[string]string{"MODEL_SEED": "-1"}, Config{}},
		{"nonfinite temperature", map[string]string{"MODEL_TEMPERATURE": "NaN"}, Config{}},
		{"invalid penalty", map[string]string{"MODEL_REPEAT_PENALTY": "0"}, Config{}},
		{"blank knowledge directory", map[string]string{"KNOWLEDGE_DIR": " "}, Config{}},
		{"blank host", map[string]string{"SERVER_HOST": " "}, Config{}},
		{"blank port", map[string]string{"SERVER_PORT": ""}, Config{}},
		{"zero question limit", map[string]string{"MAX_QUESTION_BYTES": "0"}, Config{}},
		{"insufficient request envelope", map[string]string{"MAX_REQUEST_BODY_BYTES": "4100"}, Config{}},
		{"zero port", map[string]string{"SERVER_PORT": "0"}, Config{}},
		{"port overflow", map[string]string{"SERVER_PORT": "65536"}, Config{}},
		{"semantic", map[string]string{"RETRIEVAL_MODE": "semantic"}, semantic},
		{"missing semantic index", map[string]string{"RETRIEVAL_MODE": "semantic", "KNOWLEDGE_INDEX_PATH": ""}, Config{}},
		{"unknown retrieval mode", map[string]string{"RETRIEVAL_MODE": "automatic"}, Config{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := load(func(key string) (string, bool) {
				v, ok := tc.env[key]
				return v, ok
			})
			if tc.want == (Config{}) {
				if err == nil {
					t.Fatal("accepted invalid configuration")
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("load() = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}
