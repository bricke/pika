package api

import (
	"encoding/json"
	"net/http"

	"pika/internal/models"
)

const projectColumns = `id, name, system_prompt, storyline_context,
	editor_endpoint, editor_model, chat_endpoint, chat_model, created_at, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanProject(s rowScanner) (models.Project, error) {
	var p models.Project
	err := s.Scan(&p.ID, &p.Name, &p.SystemPrompt, &p.StorylineContext,
		&p.EditorEndpoint, &p.EditorModel,
		&p.ChatEndpoint, &p.ChatModel,
		&p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(),
		`SELECT `+projectColumns+` FROM projects ORDER BY created_at DESC`)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	projects := []models.Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}
		projects = append(projects, p)
	}
	jsonOK(w, projects)
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) {
	var p models.Project
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}
	if p.Name == "" {
		p.Name = "Untitled"
	}
	if p.StorylineContext == "" {
		p.StorylineContext = "medium"
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO projects (name, system_prompt, storyline_context, editor_endpoint, editor_model, editor_api_key, chat_endpoint, chat_model, chat_api_key)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, p.SystemPrompt, p.StorylineContext,
		p.EditorEndpoint, p.EditorModel, p.EditorAPIKey,
		p.ChatEndpoint, p.ChatModel, p.ChatAPIKey)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	p.ID, _ = res.LastInsertId()
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, p)
}

func (a *API) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := mustParseID(w, r)
	if !ok { return }

	p, err := scanProject(a.db.QueryRowContext(r.Context(),
		`SELECT `+projectColumns+` FROM projects WHERE id = ?`, id))
	if err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}
	jsonOK(w, p)
}

func (a *API) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := mustParseID(w, r)
	if !ok { return }

	var p models.Project
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	_, err := a.db.ExecContext(r.Context(),
		`UPDATE projects SET
		    name = ?, system_prompt = ?, storyline_context = ?,
		    editor_endpoint = ?, editor_model = ?, editor_api_key = ?,
		    chat_endpoint = ?, chat_model = ?, chat_api_key = ?,
		    updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		p.Name, p.SystemPrompt, p.StorylineContext,
		p.EditorEndpoint, p.EditorModel, p.EditorAPIKey,
		p.ChatEndpoint, p.ChatModel, p.ChatAPIKey, id)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	p.ID = id
	jsonOK(w, p)
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, ok := mustParseID(w, r)
	if !ok { return }
	if _, err := a.db.ExecContext(r.Context(), `DELETE FROM projects WHERE id = ?`, id); err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	_ = a.ws.DeleteProject(id)
	w.WriteHeader(http.StatusNoContent)
}
