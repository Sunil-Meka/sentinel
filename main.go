// Sentinel is a loopback-only checkout reliability lab.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"sentinel/internal/console"
	"sentinel/internal/incident"
	"sentinel/internal/investigate"
	"sentinel/internal/runner"
)

//go:embed web/static benchmarks/*.json
var embedded embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("sentinel stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	port := flag.Int("port", 7474, "local console port")
	dir := flag.String("data", ".sentinel/state", "checkpoint directory")
	model := flag.String("model", "", "installed local Ollama model")
	ollama := flag.Int("ollama-port", 11434, "local Ollama port")
	temporal := flag.Int("temporal-port", 0, "local Temporal dev server port, zero for in-process workflows")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	assets, _ := fs.Sub(embedded, "web/static/app")
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return errors.New("console not built, run ./start first")
	}
	var results []json.RawMessage
	files, err := embedded.ReadDir("benchmarks")
	if err != nil {
		return err
	}
	for _, file := range files {
		b, err := embedded.ReadFile("benchmarks/" + file.Name())
		if err != nil || !json.Valid(b) {
			return errors.New("invalid benchmark capture")
		}
		results = append(results, json.RawMessage(b))
	}

	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.MkdirAll(*dir, 0700); err != nil {
		return err
	}
	guard, err := os.OpenFile(filepath.Join(*dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("cannot lock the lab directory (already running?): %w", err)
	}

	// Register the process after taking the exclusive state lock. The local
	// stop script also checks the absolute binary and data paths before use.
	pidFile := filepath.Join(*dir, "console.pid")
	if err := os.WriteFile(pidFile, []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
		return err
	}
	defer os.Remove(pidFile)

	var analyst investigate.Analyst
	if *model != "" {
		m, err := investigate.LocalModel(ctx, *ollama, *model)
		if err != nil {
			slog.Warn("using evidence engine, local model unavailable", "reason", err)
		} else {
			analyst = m
		}
	}
	engine, err := incident.New(*dir, analyst, 100*time.Millisecond)
	if err != nil {
		return err
	}
	defer engine.Close()
	var driver runner.Driver
	if *temporal != 0 {
		driver, err = runner.Temporal(ctx, engine, *temporal)
		if err != nil {
			return fmt.Errorf("connect Temporal: %w", err)
		}
	} else {
		driver = runner.Local(ctx, engine)
	}
	defer driver.Close()

	c := console.Console{Engine: engine, Runner: driver, Assets: assets, Results: results}
	srv := &http.Server{
		Handler: c.Handler(listener.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	driveDone := make(chan struct{})
	go func() { defer close(driveDone); engine.Drive(ctx) }()
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	fmt.Printf("\nSentinel   http://%s\nWorkflow   %s\n", listener.Addr(), driver.Name())
	if engine.Model() == "" {
		fmt.Println("Analysis   Evidence engine")
	} else {
		fmt.Printf("Analysis   %s + evidence engine\n", engine.Model())
	}
	fmt.Println("Press Ctrl+C to stop.")
	select {
	case <-ctx.Done():
	case err = <-stopped:
		cancel()
	}
	shutdown, done := context.WithTimeout(context.Background(), 4*time.Second)
	defer done()
	if closeErr := srv.Shutdown(shutdown); closeErr != nil {
		_ = srv.Close()
	}
	<-driveDone
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
