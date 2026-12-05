package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ServerHost    string
	ServerPort    int
	RetrievalMode string
	KnowledgeDir  string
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
	if mode != "full" {
		return Config{}, fmt.Errorf("RETRIEVAL_MODE must be full; semantic retrieval is not implemented")
	}
	dir := setting("KNOWLEDGE_DIR", "./knowledge")
	if strings.TrimSpace(dir) == "" {
		return Config{}, fmt.Errorf("KNOWLEDGE_DIR must not be blank")
	}
	return Config{ServerHost: host, ServerPort: port, RetrievalMode: mode, KnowledgeDir: dir}, nil
}
