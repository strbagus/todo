package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"todo/internal/database"
	"todo/internal/handlers"
	"todo/internal/models"
	"todo/internal/repository"
	"todo/internal/templates"
)

func TestViewsHandler_ServeDashboard(t *testing.T) {
	db, err := database.InitDB(":memory:")
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	repo := repository.NewItemRepo(db)
	tmpl, err := templates.ParseTemplates()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	if err := repo.Create(context.Background(), &models.Item{Title: "Finish MVP", Type: models.TypeTask, StartAt: time.Now(), Priority: models.PriorityMedium}); err != nil {
		t.Fatalf("create item 1: %v", err)
	}
	if err := repo.Create(context.Background(), &models.Item{Title: "Project Due", Type: models.TypeEvent, StartAt: time.Now().Add(24 * time.Hour), Priority: models.PriorityHigh}); err != nil {
		t.Fatalf("create item 2: %v", err)
	}

	h := handlers.NewViewsHandler(repo, tmpl, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeDashboard(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Finish MVP") || !strings.Contains(body, "Project Due") {
		t.Errorf("expected items in dashboard response")
	}
	if !strings.Contains(body, "catalog-search") {
		t.Errorf("expected catalog-search in dashboard response")
	}
}
