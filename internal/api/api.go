// Package api exposes the stateless interview assistant over HTTP.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/inference"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/web"
	"github.com/go-chi/chi/v5"
)

// Asker holds its inference slot until all native work has stopped.
type Asker interface {
	Ask(context.Context, string) (assistant.Response, assistant.Trace, error)
}

const askPath = "/api/v1/ask"

type problem struct {
	code   int
	Status string `json:"status"`
	Answer string `json:"answer"`
}

var (
	invalid     = problem{400, "invalid_request", "Send one JSON object with a non-empty question string."}
	forbidden   = problem{403, "forbidden", "This request origin or host is not allowed."}
	tooLarge    = problem{413, "request_too_large", "The request is too large. Please shorten the question."}
	unsupported = problem{415, "unsupported_media_type", "Send the question as UTF-8 application/json."}
	unavailable = problem{503, "unavailable", "The interview assistant is currently unavailable."}
)

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func (p problem) send(w http.ResponseWriter) { writeJSON(w, p.code, p) }

type metadata struct {
	Model         string `json:"model"`
	RetrievalMode string `json:"retrieval_mode"`
	LatencyMS     int64  `json:"latency_ms"`
}

// New takes a validated config. current returns nil until the service is ready.
func New(cfg config.Config, current func() Asker) http.Handler {
	r := chi.NewRouter()
	r.Use(headers(isLoopback(cfg.ServerHost)))
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		problem{404, "not_found", "This endpoint does not exist."}.send(w)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		method := http.MethodGet
		if req.URL.Path == askPath {
			method = http.MethodPost
		}
		w.Header().Set("Allow", method)
		problem{405, "method_not_allowed", "This method is not supported here."}.send(w)
	})
	r.Get("/", asset("index.html", "text/html; charset=utf-8"))
	r.Get("/app.js", asset("app.js", "text/javascript; charset=utf-8"))
	r.Get("/style.css", asset("style.css", "text/css; charset=utf-8"))
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		code, status := http.StatusOK, "ready"
		if current() == nil {
			code, status = http.StatusServiceUnavailable, "unavailable"
		}
		writeJSON(w, code, struct {
			Status string `json:"status"`
		}{status})
	})

	model := filepath.Base(cfg.GenerationModelPath)
	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	r.Post(askPath, func(w http.ResponseWriter, req *http.Request) {
		start := time.Now()
		if !sameOrigin(req) {
			forbidden.send(w)
			return
		}
		if !jsonMediaType(req) {
			unsupported.send(w)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), timeout)
		defer cancel()
		question, p := readQuestion(w, req, cfg.MaxRequestBodyBytes, cfg.MaxQuestionBytes)
		if p != nil {
			p.send(w)
			return
		}
		service := current()
		if service == nil {
			unavailable.send(w)
			return
		}
		if err := ctx.Err(); err != nil {
			askFailure(err).send(w)
			return
		}
		resp, _, err := service.Ask(ctx, question)
		if cause := ctx.Err(); cause != nil {
			err = cause
		}
		if err != nil {
			askFailure(err).send(w)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			assistant.Response
			Metadata metadata `json:"metadata"`
		}{resp, metadata{model, cfg.RetrievalMode, time.Since(start).Milliseconds()}})
	})
	return r
}

func asset(name, mediaType string) http.HandlerFunc {
	data, err := web.Assets.ReadFile(name)
	if err != nil {
		panic(err) // a required embedded asset is missing from the binary
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", mediaType)
		_, _ = w.Write(data)
	}
}

func headers(loopbackOnly bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			h.Set("Referrer-Policy", "no-referrer")
			// Comparing Origin to Host alone cannot protect a loopback listener
			// from a hostile DNS alias. Do not trust proxy-supplied headers.
			if loopbackOnly && !isLoopback((&url.URL{Host: r.Host}).Hostname()) {
				forbidden.send(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isLoopback(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") || net.ParseIP(host).IsLoopback()
}

func sameOrigin(r *http.Request) bool {
	if sites := r.Header.Values("Sec-Fetch-Site"); len(sites) != 0 && (len(sites) != 1 || (sites[0] != "same-origin" && sites[0] != "none")) {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true // originless clients such as curl
	}
	scheme, port := "http://", ":80"
	if r.TLS != nil {
		scheme, port = "https://", ":443"
	}
	return len(origins) == 1 && strings.EqualFold(strings.TrimSuffix(origins[0], port), scheme+strings.TrimSuffix(r.Host, port))
}

func jsonMediaType(r *http.Request) bool {
	if len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("Content-Encoding")) != 0 {
		return false
	}
	typ, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	charset, ok := params["charset"]
	return err == nil && typ == "application/json" && (!ok || strings.EqualFold(charset, "utf-8"))
}

func readQuestion(w http.ResponseWriter, r *http.Request, maxBody, maxQuestion int) (string, *problem) {
	if r.ContentLength > int64(maxBody) {
		return "", &tooLarge
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(maxBody)))
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return "", &tooLarge
	}
	if err != nil || !utf8.Valid(body) {
		return "", &invalid
	}
	// Struct decoding alone accepts duplicate and case-insensitive fields.
	d := json.NewDecoder(bytes.NewReader(body))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return "", &invalid
	}
	if key, err := d.Token(); err != nil || key != "question" {
		return "", &invalid
	}
	var question string
	if err := d.Decode(&question); err != nil {
		return "", &invalid
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return "", &invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return "", &invalid
	}
	if len(question) > maxQuestion {
		return "", &tooLarge
	}
	for _, ch := range question {
		// The decoder replaces unpaired UTF-16 escapes with U+FFFD. Reject
		// damaged text and controls (notably NUL) rather than passing them on.
		if ch == utf8.RuneError || (unicode.IsControl(ch) && ch != '\n' && ch != '\r' && ch != '\t') {
			return "", &invalid
		}
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return "", &invalid
	}
	return question, nil
}

func askFailure(err error) problem {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return problem{504, "inference_timeout", "The interview assistant did not finish before the deadline."}
	case errors.Is(err, context.Canceled):
		return problem{408, "inference_cancelled", "The request was cancelled before an answer was ready."}
	case errors.Is(err, inference.ErrBusy):
		return unavailable
	case errors.Is(err, inference.ErrBudget):
		return problem{502, "context_limit", "The question and its evidence exceed the model's context limit."}
	default:
		return problem{502, "inference_failed", "The interview assistant could not produce a supported answer."}
	}
}
