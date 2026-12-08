package handlers

import (
	"html/template"
	"io/fs"
	"net/http"
	"todo/internal/auth"
	"todo/internal/favicon"
	"todo/internal/repository"
	"todo/web"
)

// RegisterRoutes registers all public and UniAuth-protected routes.
func RegisterRoutes(repo *repository.ItemRepo, linkRepo *repository.LinkRepo, favicons *favicon.Cache, tmpl *template.Template, authClient *auth.Client) http.Handler {
	mux := http.NewServeMux()

	viewsHandler := NewViewsHandler(repo, tmpl, authClient)
	itemHandler := NewItemHandler(repo, tmpl)
	backupHandler := NewBackupHandler(repo)
	catalogHandler := NewCatalogHandler(linkRepo, favicons)

	wrapPage := func(h http.HandlerFunc) http.HandlerFunc {
		if authClient == nil {
			return h
		}
		return authClient.RequirePage(h)
	}
	wrapHTMX := func(h http.HandlerFunc) http.HandlerFunc {
		if authClient == nil {
			return h
		}
		return authClient.RequireHTMX(h)
	}
	wrapAPI := func(h http.HandlerFunc) http.HandlerFunc {
		if authClient == nil {
			return h
		}
		return authClient.RequireAPI(h)
	}

	// Public dashboard & catalog read endpoints
	mux.HandleFunc("GET /", viewsHandler.ServeDashboard)
	mux.HandleFunc("GET /favicon.svg", catalogHandler.ServeFaviconSVG)
	mux.HandleFunc("GET /api/links", catalogHandler.ListLinks)
	mux.HandleFunc("GET /api/favicon", catalogHandler.ServeFavicon)

	// Protected catalog management
	mux.HandleFunc("GET /manage", wrapPage(catalogHandler.ServeManage))
	mux.HandleFunc("POST /api/links", wrapAPI(catalogHandler.CreateLink))
	mux.HandleFunc("PUT /api/links/{id}", wrapAPI(catalogHandler.UpdateLink))
	mux.HandleFunc("DELETE /api/links/{id}", wrapAPI(catalogHandler.DeleteLink))

	// Protected HTMX todo interactions
	mux.HandleFunc("GET /items/filter", wrapHTMX(itemHandler.FilterItems))
	mux.HandleFunc("POST /items", wrapHTMX(itemHandler.CreateItem))
	mux.HandleFunc("POST /items/{id}/toggle", wrapHTMX(itemHandler.ToggleItem))
	mux.HandleFunc("GET /items/{id}/edit", wrapHTMX(itemHandler.GetEditModal))
	mux.HandleFunc("PUT /items/{id}", wrapHTMX(itemHandler.UpdateItem))
	mux.HandleFunc("DELETE /items/{id}", wrapHTMX(itemHandler.DeleteItem))

	// Protected Backup & Restore
	mux.HandleFunc("GET /backup", wrapPage(backupHandler.DownloadBackup))
	mux.HandleFunc("POST /restore", wrapHTMX(backupHandler.RestoreBackup))

	// Static file serving from embedded filesystem
	staticSub, err := fs.Sub(web.FS, "static")
	if err == nil {
		mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))
	}

	return mux
}
