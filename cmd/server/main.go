package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"todo/internal/auth"
	"todo/internal/database"
	"todo/internal/favicon"
	"todo/internal/handlers"
	"todo/internal/repository"
	"todo/internal/templates"
)

func main() {
	port := flag.String("port", "", "HTTP server port (overrides PORT env)")
	dbPath := flag.String("db", "", "SQLite database path (overrides DB_PATH env)")
	flag.Parse()

	if *port == "" {
		*port = os.Getenv("PORT")
		if *port == "" {
			*port = "8089"
		}
	}
	if *dbPath == "" {
		*dbPath = os.Getenv("DB_PATH")
		if *dbPath == "" {
			*dbPath = "./todo.db"
		}
	}

	authURL := os.Getenv("AUTH_URL")
	if authURL == "" {
		authURL = "https://auth.strbagus.com"
	}
	faviconDir := os.Getenv("FAVICON_DIR")
	if faviconDir == "" {
		faviconDir = filepath.Join(filepath.Dir(*dbPath), "favicons")
	}

	db, err := database.InitDB(*dbPath)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(db); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	repo := repository.NewItemRepo(db)
	linkRepo := repository.NewLinkRepo(db)
	favCache := favicon.NewCache(faviconDir)
	authClient := auth.NewClient(authURL)

	tmpl, err := templates.ParseTemplates()
	if err != nil {
		log.Fatalf("failed to parse templates: %v", err)
	}

	h := handlers.RegisterRoutes(repo, linkRepo, favCache, tmpl, authClient)
	srv := &http.Server{
		Addr:         ":" + *port,
		Handler:      h,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("Starting Todo & Catalog server on :%s (db: %s, auth: %s)", *port, *dbPath, authURL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}
	log.Println("Server exited")
}
