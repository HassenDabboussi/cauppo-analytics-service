package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cauppo/analytics-service/internal/config"
	"github.com/cauppo/analytics-service/internal/router"
)

const serviceVersion = "0.1.0"

func main() {
	cfg, err := config.Load()
	if err != nil {
		var missingEnvErr *config.MissingEnvError
		if errors.As(err, &missingEnvErr) {
			fmt.Fprintln(os.Stderr, "missing required environment variables:")
			for _, name := range missingEnvErr.Missing {
				fmt.Fprintln(os.Stderr, "-", name)
			}
			os.Exit(1)
		}

		fmt.Fprintf(os.Stderr, "loading config: %v\n", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(cfg, serviceVersion),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Fatalf("starting HTTP server: %v", serveErr)
		}
	}()

	shutdownSignal := make(chan os.Signal, 1)
	signal.Notify(shutdownSignal, syscall.SIGINT, syscall.SIGTERM)
	<-shutdownSignal

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if shutdownErr := server.Shutdown(ctx); shutdownErr != nil {
		log.Printf("shutting down HTTP server: %v", shutdownErr)
	}
}
