package config

import "testing"

func TestLoad(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want Config
	}{
		{"defaults", nil, Config{"127.0.0.1", 8080, "full", "./knowledge"}},
		{"overrides", map[string]string{"SERVER_HOST": "::1", "SERVER_PORT": "65535", "KNOWLEDGE_DIR": "/reviewed"}, Config{"::1", 65535, "full", "/reviewed"}},
		{"blank knowledge directory", map[string]string{"KNOWLEDGE_DIR": " "}, Config{}},
		{"blank host", map[string]string{"SERVER_HOST": " "}, Config{}},
		{"blank port", map[string]string{"SERVER_PORT": ""}, Config{}},
		{"zero port", map[string]string{"SERVER_PORT": "0"}, Config{}},
		{"port overflow", map[string]string{"SERVER_PORT": "65536"}, Config{}},
		{"semantic unavailable", map[string]string{"RETRIEVAL_MODE": "semantic"}, Config{}},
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
