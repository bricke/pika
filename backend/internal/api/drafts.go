package api

import (
	"encoding/json"
	"net/http"

	"pika/internal/models"
)

func (a *API) listDrafts(w http.ResponseWriter, r *http.Request) {
	docID, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	rows, err := a.db.QueryContext(r.Context(),
		`SELECT id, document_id, title, file_path, created_at
		 FROM drafts WHERE document_id = ? ORDER BY created_at DESC`, docID)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	drafts := []models.Draft{}
	for rows.Next() {
		var d models.Draft
		if err := rows.Scan(&d.ID, &d.DocumentID, &d.Title, &d.FilePath, &d.CreatedAt); err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}
		drafts = append(drafts, d)
	}
	jsonOK(w, drafts)
}

func (a *API) createDraft(w http.ResponseWriter, r *http.Request) {
	docID, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var d models.Draft
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}
	d.DocumentID = docID
	if d.Title == "" {
		d.Title = "Draft"
	}

	var projectID int64
	var docFilePath string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT project_id, file_path FROM documents WHERE id = ?`, docID).
		Scan(&projectID, &docFilePath); err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}

	if d.Content == "" {
		d.Content, err = a.ws.Read(docFilePath)
		if err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}
	}

	d.FilePath = a.ws.DraftPath(projectID, docID)

	if err := a.ws.Write(d.FilePath, d.Content); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO drafts (document_id, title, file_path) VALUES (?, ?, ?)`,
		d.DocumentID, d.Title, d.FilePath)
	if err != nil {
		_ = a.ws.Delete(d.FilePath)
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	d.ID, _ = res.LastInsertId()

	w.WriteHeader(http.StatusCreated)
	jsonOK(w, d)
}

func (a *API) getDraft(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}
	var d models.Draft
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT id, document_id, title, file_path, created_at FROM drafts WHERE id = ?`, id).
		Scan(&d.ID, &d.DocumentID, &d.Title, &d.FilePath, &d.CreatedAt); err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}
	d.Content, err = a.ws.Read(d.FilePath)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	jsonOK(w, d)
}

func (a *API) deleteDraft(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var filePath string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT file_path FROM drafts WHERE id = ?`, id).Scan(&filePath); err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}

	if _, err := a.db.ExecContext(r.Context(), `DELETE FROM drafts WHERE id = ?`, id); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	_ = a.ws.Delete(filePath)
	w.WriteHeader(http.StatusNoContent)
}
