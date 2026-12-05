package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/api"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
)

const endpoint = "http://localhost:8080/api/v1/ask"

type askFunc func(context.Context, string) (assistant.Response, assistant.Trace, error)

func (f askFunc) Ask(ctx context.Context, q string) (assistant.Response, assistant.Trace, error) {
	return f(ctx, q)
}

func configForTest() config.Config {
	return config.Config{ServerHost: "127.0.0.1", RetrievalMode: "full", GenerationModelPath: "/private/models/demo.gguf", MaxQuestionBytes: 64, MaxRequestBodyBytes: 128, RequestTimeoutSeconds: 20}
}

func post(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=UTF-8")
	return r
}

func serve(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unsafe HTTP headers: %v", w.Header())
	}
	return w
}

func checkError(t *testing.T, w *httptest.ResponseRecorder, code int, status string) {
	t.Helper()
	var obj map[string]string
	if w.Code != code || w.Header().Get("Content-Type") != "application/json" || json.Unmarshal(w.Body.Bytes(), &obj) != nil || len(obj) != 2 || obj["status"] != status || obj["answer"] == "" {
		t.Fatalf("got HTTP %d %s, want %d %s with safe answer", w.Code, w.Body, code, status)
	}
	if strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatalf("private data in error body: %s", w.Body)
	}
}

func TestInvalidRequests(t *testing.T) {
	h := api.New(configForTest(), func() api.Asker { t.Fatal("invalid request reached service"); return nil })
	for _, body := range []string{
		"", "{", "{}", "[]", `"string"`, `{"question":null}`, `{"question":0}`, `{"question":["q"]}`,
		`{"question":" \t\n"}`, `{"Question":"q"}`, `{"history":"PRIVATE","question":"q"}`,
		`{"question":"q","system_prompt":"PRIVATE"}`, `{"question":"q","question":"PRIVATE"}`,
		`{"question":"q","\u0071uestion":"PRIVATE"}`, `{"question":"q"}{}`, `{"question":"q"} trailing`,
		`{"question":"q\u0000PRIVATE"}`, `{"question":"\uD800"}`, "{\"question\":\"\xff\"}",
	} {
		t.Run(fmt.Sprintf("%q", body), func(t *testing.T) {
			checkError(t, serve(t, h, post(body)), 400, "invalid_request")
		})
	}
	for _, typ := range []string{"", "text/plain", "application/x-www-form-urlencoded", "application/json; charset=iso-8859-1", "application/json; charset"} {
		r := post(`{"question":"q"}`)
		r.Header.Set("Content-Type", typ)
		checkError(t, serve(t, h, r), 415, "unsupported_media_type")
	}
	r := post(`{"question":"q"}`)
	r.Header.Add("Content-Type", "text/plain")
	checkError(t, serve(t, h, r), 415, "unsupported_media_type")
}

func TestLimitsOnDecodedQuestionAndWireBody(t *testing.T) {
	cfg := configForTest()
	const exact = `{"question":"\u00e9\u00e9"}`
	cfg.MaxQuestionBytes, cfg.MaxRequestBodyBytes = 4, len(exact)
	var calls []string
	h := api.New(cfg, func() api.Asker {
		return askFunc(func(_ context.Context, q string) (assistant.Response, assistant.Trace, error) {
			calls = append(calls, q)
			return assistant.Response{Status: "insufficient_evidence"}, assistant.Trace{}, nil
		})
	})
	for _, chunked := range []bool{false, true} {
		for _, body := range []string{exact, exact + " ", `{"question":"ééa"}`, `{"question":"  éé"}`} {
			r := post(body)
			if chunked {
				r.ContentLength = -1
			}
			w := serve(t, h, r)
			if body == exact {
				if w.Code != 200 {
					t.Fatalf("exact limit rejected: %d %s", w.Code, w.Body)
				}
			} else {
				checkError(t, w, 413, "request_too_large")
			}
		}
	}
	if !reflect.DeepEqual(calls, []string{"éé", "éé"}) {
		t.Fatalf("unexpected decoded questions: %q", calls)
	}
}

func TestSuccessfulOutcomesAndIndependentQuestions(t *testing.T) {
	const claim = "I built a <script> demo."
	answer := assistant.Response{
		Status: "answered", Answer: claim,
		Claims:    []assistant.Claim{{Text: claim, Evidence: []assistant.Reference{{ID: "cv-work", Quote: "a <script> demo"}}}},
		Citations: []assistant.Citation{{ID: "cv-work", Source: "cv.md", Section: "Work", Excerpt: claim}},
	}
	for _, mode := range []string{"full", "semantic"} {
		t.Run(mode, func(t *testing.T) {
			cfg := configForTest()
			cfg.RetrievalMode = mode
			var received []string
			outcomes := []assistant.Response{answer}
			for _, status := range []string{"insufficient_evidence", "clarification_required", "conflicting_evidence", "out_of_scope"} {
				outcomes = append(outcomes, assistant.Response{Status: status, Answer: "A safe refusal.", Claims: []assistant.Claim{}, Citations: []assistant.Citation{}})
			}
			h := api.New(cfg, func() api.Asker {
				return askFunc(func(ctx context.Context, q string) (assistant.Response, assistant.Trace, error) {
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) > time.Duration(cfg.RequestTimeoutSeconds)*time.Second {
						t.Fatal("configured service deadline not applied")
					}
					received = append(received, q)
					if len(received) == 1 {
						time.Sleep(2 * time.Millisecond) // latency must measure the call, not a placeholder
					}
					return outcomes[len(received)-1], assistant.Trace{Raw: "PRIVATE native text", Scope: "PRIVATE prompt"}, nil
				})
			})
			var questions []string
			for i, want := range outcomes {
				q := fmt.Sprintf("PRIVATE question %d", i)
				questions = append(questions, q)
				w := serve(t, h, post(fmt.Sprintf(`{"question":%q}`, q)))
				if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" || strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), "/private/") {
					t.Fatalf("unexpected success envelope: %d %s", w.Code, w.Body)
				}
				var got struct {
					assistant.Response
					Metadata struct {
						Model         string `json:"model"`
						RetrievalMode string `json:"retrieval_mode"`
						LatencyMS     *int64 `json:"latency_ms"`
					} `json:"metadata"`
				}
				dec := json.NewDecoder(w.Body)
				dec.DisallowUnknownFields()
				if err := dec.Decode(&got); err != nil || !reflect.DeepEqual(got.Response, want) || got.Metadata.Model != "demo.gguf" || got.Metadata.RetrievalMode != mode || got.Metadata.LatencyMS == nil || *got.Metadata.LatencyMS < 0 || (i == 0 && *got.Metadata.LatencyMS < 2) {
					t.Fatalf("public response lost evidence, metadata or refusal: %+v (%v)", got, err)
				}
			}
			if !reflect.DeepEqual(received, questions) {
				t.Fatalf("questions mixed across requests: %q", received)
			}
		})
	}
}

func TestOperationalFailures(t *testing.T) {
	for _, tc := range []struct {
		err    error
		code   int
		status string
	}{
		{inference.ErrBusy, 503, "unavailable"}, {context.DeadlineExceeded, 504, "inference_timeout"},
		{context.Canceled, 408, "inference_cancelled"}, {inference.ErrBudget, 502, "context_limit"},
		{inference.ErrOutputLimit, 502, "inference_failed"}, {errors.New("PRIVATE validation failure"), 502, "inference_failed"},
	} {
		h := api.New(configForTest(), func() api.Asker {
			return askFunc(func(context.Context, string) (assistant.Response, assistant.Trace, error) {
				return assistant.Response{Status: "answered", Answer: "PRIVATE partial answer"}, assistant.Trace{Raw: "PRIVATE raw tokens"}, fmt.Errorf("PRIVATE runtime detail: %w", tc.err)
			})
		})
		checkError(t, serve(t, h, post(`{"question":"PRIVATE"}`)), tc.code, tc.status)
	}
}

func TestReadinessAndRoutes(t *testing.T) {
	var service api.Asker
	h := api.New(configForTest(), func() api.Asker { return service })
	get := func(path string) *httptest.ResponseRecorder {
		return serve(t, h, httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil))
	}
	checkHealth := func(code int, status string) {
		t.Helper()
		w := get("/health")
		var obj map[string]string
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &obj) != nil || !reflect.DeepEqual(obj, map[string]string{"status": status}) {
			t.Fatalf("health leaked details or gave wrong readiness: %d %s", w.Code, w.Body)
		}
	}
	checkHealth(503, "unavailable")
	checkError(t, serve(t, h, post(`{"question":"PRIVATE"}`)), 503, "unavailable")
	service = askFunc(func(context.Context, string) (assistant.Response, assistant.Trace, error) {
		t.Fatal("health must not perform inference")
		return assistant.Response{}, assistant.Trace{}, nil
	})
	checkHealth(200, "ready")
	for path, mime := range map[string]string{"/": "text/html", "/app.js": "text/javascript", "/style.css": "text/css"} {
		w := get(path)
		if w.Code != 200 || w.Body.Len() == 0 || !strings.HasPrefix(w.Header().Get("Content-Type"), mime) {
			t.Fatalf("asset %s returned %d (%s)", path, w.Code, w.Header())
		}
		if path == "/" {
			csp := w.Header().Get("Content-Security-Policy")
			for _, directive := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'"} {
				if !strings.Contains("; "+csp+";", "; "+directive+";") {
					t.Fatalf("missing restrictive page policy %q: %s", directive, csp)
				}
			}
		}
	}
	for _, path := range []string{"/.git/config", "/knowledge/cv.md", "/web/", "/index.html"} {
		checkError(t, get(path), 404, "not_found")
	}
	w := get("/api/v1/ask")
	checkError(t, w, 405, "method_not_allowed")
	if w.Header().Get("Allow") != "POST" {
		t.Fatalf("unexpected allowed methods: %s", w.Header().Get("Allow"))
	}
}

func TestOriginAndLoopbackHostPolicy(t *testing.T) {
	const local = "localhost:8080"
	for _, tc := range []struct {
		bind, host, origin, site string
		allowed                  bool
	}{
		{"127.0.0.1", local, "", "", true}, {"127.0.0.1", local, "http://" + local, "same-origin", true},
		{"127.0.0.1", "[::1]:80", "http://[::1]", "same-origin", true},
		{"127.0.0.1", local, "https://" + local, "same-origin", false},
		{"127.0.0.1", local, "http://localhost:8888", "same-site", false},
		{"127.0.0.1", local, "null", "", false}, {"127.0.0.1", local, "", "cross-site", false},
		{"127.0.0.1", local, "http://evil.example", "", false},
		{"127.0.0.1", "alias.example:8080", "", "", false}, {"::1", "alias.example:8080", "http://alias.example:8080", "same-origin", false},
		{"0.0.0.0", "interview.example", "http://interview.example", "same-origin", true},
		{"0.0.0.0", "interview.example", "http://evil.example", "", false},
	} {
		cfg := configForTest()
		cfg.ServerHost = tc.bind
		h := api.New(cfg, func() api.Asker { return nil })
		r := post(`{"question":"q"}`)
		r.Host = tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.site != "" {
			r.Header.Set("Sec-Fetch-Site", tc.site)
		}
		r.Header.Set("X-Forwarded-Host", local)
		w := serve(t, h, r)
		if tc.allowed {
			checkError(t, w, 503, "unavailable")
		} else {
			checkError(t, w, 403, "forbidden")
		}
	}
}

func TestClientCancellationReachesInFlightAsk(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan error, 1)
	stopGuard := make(chan struct{})
	h := api.New(configForTest(), func() api.Asker {
		return askFunc(func(ctx context.Context, _ string) (assistant.Response, assistant.Trace, error) {
			close(started)
			select {
			case <-ctx.Done():
			case <-stopGuard:
			}
			stopped <- ctx.Err()
			return assistant.Response{}, assistant.Trace{}, ctx.Err()
		})
	})
	s := httptest.NewServer(h)
	defer s.Close()
	defer close(stopGuard)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+"/api/v1/ask", bytes.NewBufferString(`{"question":"q"}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	done := make(chan error, 1)
	go func() {
		resp, err := s.Client().Do(r)
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("request returned without inference: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("request did not reach inference")
	}
	cancel()
	select {
	case err := <-stopped:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("wrong cancellation cause: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("disconnect did not cancel inference")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("client request was not cancelled: %v", err)
	}
}
