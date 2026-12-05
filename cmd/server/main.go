// Command server serves the local CV chat and stateless JSON API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/api"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/app"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/assistant"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/config"
	"github.com/blue-rigel/bjak-lead-engineer-pradeepbalaji/internal/knowledge"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(parent context.Context) (err error) {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(cfg.ServerHost, strconv.Itoa(cfg.ServerPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	var ready atomic.Pointer[assistant.Service]
	srv := &http.Server{
		Handler: api.New(cfg, func() api.Asker {
			if s := ready.Load(); s != nil && ctx.Err() == nil {
				return s
			}
			return nil
		}),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: time.Duration(cfg.RequestTimeoutSeconds)*time.Second + 15*time.Second,
		IdleTimeout:  time.Minute, MaxHeaderBytes: 16 << 10,
	}
	served := make(chan error, 1)
	go func() {
		served <- srv.Serve(ln)
		cancel() // also release the main goroutine if the listener fails
	}()
	var rt *app.Runtime
	defer func() {
		ready.Store(nil)
		cancel()
		// Never free native weights while a handler is finishing a native call.
		// Read deadlines bound slow clients; active inference sees cancellation.
		err = errors.Join(err, srv.Shutdown(context.Background()))
		if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		if rt != nil {
			rt.Close()
		}
	}()
	log.Printf("CV chat starting at http://%s (retrieval=%s); wait for the ready message before sending questions", ln.Addr(), cfg.RetrievalMode)
	corpus, err := knowledge.Load(cfg.KnowledgeDir)
	if err != nil {
		return fmt.Errorf("load knowledge: %w", err)
	}
	rt, err = app.Open(ctx, cfg, corpus)
	if err != nil {
		return fmt.Errorf("open CV chat runtime: %w", err)
	}
	ready.Store(rt.Service)
	log.Printf("CV chat ready at http://%s (retrieval=%s)", ln.Addr(), cfg.RetrievalMode)
	<-ctx.Done()
	return nil
}
