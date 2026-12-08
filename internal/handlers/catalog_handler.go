package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"todo/internal/favicon"
	"todo/internal/models"
	"todo/internal/repository"
	"todo/web"
)

// CatalogHandler serves catalog link APIs, favicons, and the manage page.
type CatalogHandler struct {
	repo     *repository.LinkRepo
	favicons *favicon.Cache
}

func NewCatalogHandler(repo *repository.LinkRepo, favicons *favicon.Cache) *CatalogHandler {
	return &CatalogHandler{repo: repo, favicons: favicons}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *CatalogHandler) ServeManage(w http.ResponseWriter, r *http.Request) {
	data, err := web.FS.ReadFile("templates/manage.html")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (h *CatalogHandler) ServeFaviconSVG(w http.ResponseWriter, r *http.Request) {
	data, err := web.FS.ReadFile("static/img/favicon.svg")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (h *CatalogHandler) ListLinks(w http.ResponseWriter, r *http.Request) {
	links, categories, err := h.repo.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"links":      links,
		"categories": categories,
	})
}

func (h *CatalogHandler) CreateLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Link     string `json:"link"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	name, link, category, err := models.NormalizeLinkInput(req.Name, req.Link, req.Category)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	created, err := h.repo.Create(r.Context(), name, link, category)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *CatalogHandler) UpdateLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		Link     string `json:"link"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	name, link, category, err := models.NormalizeLinkInput(req.Name, req.Link, req.Category)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	updated, found, err := h.repo.Update(r.Context(), id, name, link, category)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *CatalogHandler) DeleteLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	found, err := h.repo.Delete(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *CatalogHandler) ServeFavicon(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	force := r.URL.Query().Get("refresh") == "1"
	if target == "" {
		http.Error(w, "missing url", http.StatusBadRequest)
		return
	}
	if data, ct, ok := h.favicons.Get(target, force); ok {
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
		return
	}
	svg := favicon.FallbackMonogramSVG(name, target)
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(svg)
}
