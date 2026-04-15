package api

import (
	"database/sql"
	"net/http"

	"pika/internal/workspace"
)

type API struct {
	db *sql.DB
	ws *workspace.Workspace
}

func New(db *sql.DB, ws *workspace.Workspace) *API {
	return &API{db: db, ws: ws}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/projects", a.listProjects)
	mux.HandleFunc("POST /api/projects", a.createProject)
	mux.HandleFunc("GET /api/projects/{id}", a.getProject)
	mux.HandleFunc("PUT /api/projects/{id}", a.updateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", a.deleteProject)

	mux.HandleFunc("GET /api/projects/{id}/documents", a.listDocuments)
	mux.HandleFunc("POST /api/projects/{id}/documents", a.createDocument)
	mux.HandleFunc("GET /api/documents/{id}", a.getDocument)
	mux.HandleFunc("PUT /api/documents/{id}", a.updateDocument)
	mux.HandleFunc("DELETE /api/documents/{id}", a.deleteDocument)

	mux.HandleFunc("GET /api/documents/{id}/drafts", a.listDrafts)
	mux.HandleFunc("POST /api/documents/{id}/drafts", a.createDraft)
	mux.HandleFunc("GET /api/drafts/{id}", a.getDraft)
	mux.HandleFunc("DELETE /api/drafts/{id}", a.deleteDraft)

	mux.HandleFunc("GET /api/projects/{id}/export", a.exportProject)
	mux.HandleFunc("POST /api/projects/import", a.importProject)

	mux.HandleFunc("GET /api/settings", a.getSettings)
	mux.HandleFunc("PUT /api/settings", a.updateSettings)

	mux.HandleFunc("POST /api/inference/complete", a.complete)
	mux.HandleFunc("POST /api/inference/action", a.action)
	mux.HandleFunc("POST /api/inference/chat", a.chat)

	mux.HandleFunc("POST /api/mcp/sync", a.syncDocument)

	return cors(mux)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
