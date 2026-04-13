package api

import (
	"encoding/json"
	"net/http"

	"pika/internal/models"
)

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	var s models.Settings
	err := a.db.QueryRowContext(r.Context(),
		`SELECT editor_endpoint, editor_model, editor_api_key,
		        chat_endpoint, chat_model, chat_api_key,
		        theme, storyline_context,
		        editor_system_prompt, complete_prompt,
		        rewrite_prompt, expand_prompt, summarize_prompt,
		        chat_system_prompt
		 FROM settings WHERE id = 1`).
		Scan(&s.EditorEndpoint, &s.EditorModel, &s.EditorAPIKey,
			&s.ChatEndpoint, &s.ChatModel, &s.ChatAPIKey,
			&s.Theme, &s.StorylineContext,
			&s.EditorSystemPrompt, &s.CompletePrompt,
			&s.RewritePrompt, &s.ExpandPrompt, &s.SummarizePrompt,
			&s.ChatSystemPrompt)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	jsonOK(w, s)
}

func (a *API) updateSettings(w http.ResponseWriter, r *http.Request) {
	var s models.Settings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	if s.Theme == "" {
		s.Theme = "light"
	}
	if s.StorylineContext == "" {
		s.StorylineContext = "medium"
	}

	_, err := a.db.ExecContext(r.Context(),
		`UPDATE settings SET
			editor_endpoint = ?, editor_model = ?, editor_api_key = ?,
			chat_endpoint = ?, chat_model = ?, chat_api_key = ?,
			theme = ?, storyline_context = ?,
			editor_system_prompt = ?, complete_prompt = ?,
			rewrite_prompt = ?, expand_prompt = ?, summarize_prompt = ?,
			chat_system_prompt = ?
		 WHERE id = 1`,
		s.EditorEndpoint, s.EditorModel, s.EditorAPIKey,
		s.ChatEndpoint, s.ChatModel, s.ChatAPIKey,
		s.Theme, s.StorylineContext,
		s.EditorSystemPrompt, s.CompletePrompt,
		s.RewritePrompt, s.ExpandPrompt, s.SummarizePrompt,
		s.ChatSystemPrompt)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	jsonOK(w, s)
}
