package api

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"pika/internal/models"
)

const documentColumns = `id, project_id, type, title, file_path, position, created_at, updated_at`

func scanDocument(row *sql.Row) (models.Document, error) {
	var d models.Document
	err := row.Scan(&d.ID, &d.ProjectID, &d.Type, &d.Title, &d.FilePath, &d.Position, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

func (a *API) listDocuments(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	rows, err := a.db.QueryContext(r.Context(),
		`SELECT `+documentColumns+` FROM documents WHERE project_id = ? ORDER BY type, position`, projectID)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	docs := []models.Document{}
	for rows.Next() {
		var d models.Document
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Type, &d.Title, &d.FilePath, &d.Position, &d.CreatedAt, &d.UpdatedAt); err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}
		docs = append(docs, d)
	}
	jsonOK(w, docs)
}

func (a *API) createDocument(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var d models.Document
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}
	d.ProjectID = projectID
	if d.Title == "" {
		d.Title = "Untitled"
	}

	d.FilePath = a.ws.DocumentPath(d.ProjectID, d.Type)

	if err := a.ws.Write(d.FilePath, d.Content); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO documents (project_id, type, title, file_path, position)
		 VALUES (?, ?, ?, ?, (SELECT COALESCE(MAX(position)+1, 0) FROM documents WHERE project_id = ? AND type = ?))`,
		d.ProjectID, d.Type, d.Title, d.FilePath, d.ProjectID, d.Type)
	if err != nil {
		_ = a.ws.Delete(d.FilePath)
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	d.ID, _ = res.LastInsertId()

	w.WriteHeader(http.StatusCreated)
	jsonOK(w, d)
}

func (a *API) getDocument(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	d, err := scanDocument(a.db.QueryRowContext(r.Context(),
		`SELECT `+documentColumns+` FROM documents WHERE id = ?`, id))
	if err != nil {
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

func (a *API) updateDocument(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var d models.Document
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var filePath string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT file_path FROM documents WHERE id = ?`, id).Scan(&filePath); err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}

	if err := a.ws.Write(filePath, d.Content); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		`UPDATE documents SET title = ?, position = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		d.Title, d.Position, id); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	d.ID, d.FilePath = id, filePath
	jsonOK(w, d)
}

func (a *API) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	var filePath string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT file_path FROM documents WHERE id = ?`, id).Scan(&filePath); err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}

	if _, err := a.db.ExecContext(r.Context(), `DELETE FROM documents WHERE id = ?`, id); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	_ = a.ws.Delete(filePath)
	w.WriteHeader(http.StatusNoContent)
}
