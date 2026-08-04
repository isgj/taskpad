// Command taskpad runs the local TaskPad HTTP service and embedded web UI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"taskpad/internal/api"
	"taskpad/internal/httpserver"
	"taskpad/internal/profile"
	"taskpad/internal/runner"
	"taskpad/internal/webui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("taskpad stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	defaultDataDirectory, err := profile.DefaultDirectory()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("taskpad", flag.ContinueOnError)
	address := flags.String("addr", envOrDefault("TASKPAD_ADDR", "127.0.0.1:9000"), "HTTP listen address")
	publicURL := flags.String("public-url", os.Getenv("TASKPAD_PUBLIC_URL"), "trusted public HTTP origin when using a reverse proxy")
	allowRemote := flags.Bool("allow-remote", false, "allow listening on a non-loopback address")
	dataDirectory := flags.String("data-dir", envOrDefault("TASKPAD_DATA_DIR", defaultDataDirectory), "profile storage directory")
	allowSudo := flags.Bool("allow-sudo", false, "allow sudo tasks on a loopback listener")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %q", flags.Args())
	}
	if err := httpserver.ValidateListenAddress(*address, *allowRemote); err != nil {
		return err
	}
	publicOrigin, err := httpserver.ResolvePublicOrigin(*address, *publicURL)
	if err != nil {
		return err
	}
	if *allowSudo && !httpserver.IsLoopbackAddress(*address) {
		return errors.New("sudo tasks require a loopback listen address")
	}

	profiles, err := profile.NewStore(*dataDirectory)
	if err != nil {
		return err
	}
	runs, err := runner.NewPersistent(runner.Config{
		MaxHistory:       100,
		MaxLogBytes:      1024 * 1024,
		SubscriberQueue:  256,
		TerminationGrace: 2 * time.Second,
		AllowSudo:        *allowSudo,
	}, filepath.Join(*dataDirectory, "runs"))
	if err != nil {
		return err
	}
	root := http.NewServeMux()
	root.Handle("/api/", api.New(profiles, runs).Handler())
	if frontend, ok := webui.Handler(); ok {
		root.Handle("/", frontend)
	} else {
		root.HandleFunc("/", frontendNotEmbedded)
	}
	handler, err := httpserver.Middleware(root, publicOrigin)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              *address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	slog.Info("taskpad listening", "addr", *address, "public_url", publicOrigin, "data_dir", *dataDirectory)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-shutdownContext.Done():
	}

	slog.Info("taskpad shutting down")
	graceContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := runs.Shutdown(graceContext); err != nil {
		return fmt.Errorf("stop active tasks: %w", err)
	}
	if err := server.Shutdown(graceContext); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func frontendNotEmbedded(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "frontend is not embedded; run the Angular development server or build with -tags embed_frontend", http.StatusNotFound)
}
