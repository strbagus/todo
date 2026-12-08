package handlers

import (
	"html/template"
	"net/http"
	"time"
	"todo/internal/auth"
	"todo/internal/models"
	"todo/internal/repository"
)

type ViewsHandler struct {
	repo       *repository.ItemRepo
	tmpl       *template.Template
	authClient *auth.Client
}

func NewViewsHandler(repo *repository.ItemRepo, tmpl *template.Template, authClient *auth.Client) *ViewsHandler {
	return &ViewsHandler{repo: repo, tmpl: tmpl, authClient: authClient}
}

type DashboardData struct {
	TodayDate       time.Time
	Groups          models.TimelineGroups
	IsAuthenticated bool
	LoginURL        string
}

func (h *ViewsHandler) ServeDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	authed := true
	loginURL := ""
	if h.authClient != nil {
		authed = h.authClient.VerifyRequest(w, r)
		if !authed {
			loginURL = h.authClient.LoginRedirectURL(r)
		}
	}

	var groups models.TimelineGroups
	if authed {
		items, err := h.repo.List(r.Context(), "", "")
		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		groups = models.GroupItems(items, now)
	}

	data := DashboardData{
		TodayDate:       now,
		Groups:          groups,
		IsAuthenticated: authed,
		LoginURL:        loginURL,
	}
	if err := h.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		http.Error(w, "Template execution error", http.StatusInternalServerError)
	}
}
