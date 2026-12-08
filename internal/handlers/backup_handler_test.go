package handlers_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"todo/internal/database"
	"todo/internal/handlers"
	"todo/internal/models"
	"todo/internal/repository"
	"todo/internal/templates"
)

func TestBackupRestore_HTTP(t *testing.T) {
	db, err := database.InitDB(":memory:")
	if err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(db); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	repo := repository.NewItemRepo(db)
	tmpl, err := templates.ParseTemplates()
	if err != nil {
		t.Fatalf("ParseTemplates failed: %v", err)
	}

	mux := handlers.RegisterRoutes(repo, nil, nil, tmpl, nil)

	// Add item
	_ = repo.Create(context.Background(), &models.Item{
		Title:    "HTTP Backup Task",
		Type:     models.TypeTask,
		StartAt:  time.Now(),
		Priority: models.PriorityMedium,
	})

	// 1. GET /backup
	req := httptest.NewRequest(http.MethodGet, "/backup", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /backup, got %d", rr.Code)
	}
	if cd := rr.Header().Get("Content-Disposition"); cd != `attachment; filename="todo.db"` {
		t.Fatalf("unexpected Content-Disposition: %s", cd)
	}

	backupBytes := rr.Body.Bytes()
	if len(backupBytes) == 0 {
		t.Fatalf("expected non-empty backup body")
	}

	// 2. POST /restore
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("dbfile", "todo.db")
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(backupBytes)); err != nil {
		t.Fatalf("failed to write form file: %v", err)
	}
	_ = writer.Close()

	reqRestore := httptest.NewRequest(http.MethodPost, "/restore", &body)
	reqRestore.Header.Set("Content-Type", writer.FormDataContentType())
	rrRestore := httptest.NewRecorder()
	mux.ServeHTTP(rrRestore, reqRestore)

	if rrRestore.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 See Other from /restore, got %d", rrRestore.Code)
	}
}
