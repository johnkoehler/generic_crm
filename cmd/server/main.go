// Command server runs the mock CRM HTTP API.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"mockcrm/internal/httpapi"
	"mockcrm/internal/store"
	"mockcrm/internal/webhook"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	token := os.Getenv("API_TOKEN")
	if token == "" {
		token = generateToken()
		log.Printf("API_TOKEN not set; generated one-off token for this run: %s", token)
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "mockcrm.db"
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("failed to open database %s: %v", dbPath, err)
	}
	defer db.Close()
	// Rudimentary on purpose: one connection means every query is
	// serialized, so there's no SQLite locking to handle.
	db.SetMaxOpenConns(1)

	dispatcher := webhook.New(os.Getenv("WEBHOOK_URL"))
	s, err := store.Open(db, dispatcher)
	if err != nil {
		log.Fatalf("failed to initialize store: %v", err)
	}

	shutdown := make(chan struct{})
	var once sync.Once
	requestShutdown := func() { once.Do(func() { close(shutdown) }) }

	srv := httpapi.New(s, token, requestShutdown)
	httpServer := &http.Server{Addr: ":" + port, Handler: srv}

	// Ctrl+C / SIGTERM should also trigger a graceful shutdown, so the
	// process never lingers as an orphan holding the port open.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("mock-crm listening on :%s (db: %s)", port, dbPath)
		log.Printf("open http://localhost:%s/#token=%s", port, token)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	select {
	case <-ctx.Done():
		log.Println("shutdown signal received, stopping gracefully...")
	case <-shutdown:
		log.Println("shutdown requested via UI, stopping gracefully...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func generateToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("failed to generate token: %v", err)
	}
	return hex.EncodeToString(b)
}
