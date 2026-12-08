package handlers

import (
	"log"
	"net/http"
	"todo/internal/repository"
)

type BackupHandler struct {
	repo *repository.ItemRepo
}

func NewBackupHandler(repo *repository.ItemRepo) *BackupHandler {
	return &BackupHandler{repo: repo}
}

// DownloadBackup streams a vacuumed copy of todo.db to the client.
func (h *BackupHandler) DownloadBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="todo.db"`)
	if err := h.repo.Backup(r.Context(), w); err != nil {
		log.Printf("Backup error: %v", err)
		http.Error(w, "Failed to generate backup: "+err.Error(), http.StatusInternalServerError)
		return
	}
}

// RestoreBackup restores items from an uploaded todo.db file.
func (h *BackupHandler) RestoreBackup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		http.Error(w, "Invalid upload: "+err.Error(), http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("dbfile")
	if err != nil {
		http.Error(w, "Database file required: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	if err := h.repo.Restore(r.Context(), file); err != nil {
		log.Printf("Restore error: %v", err)
		http.Error(w, "Failed to restore database: "+err.Error(), http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}
