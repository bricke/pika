package api

import (
	"encoding/json"
	"net/http"

	"pika/internal/models"
)

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	s, err := a.loadSettings(r)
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
			chat_system_prompt = ?,
			storyline_system_prompt = ?, storyline_complete_prompt = ?,
			storyline_rewrite_prompt = ?, storyline_expand_prompt = ?,
			storyline_summarize_prompt = ?,
			mcp_endpoint = ?, mcp_api_key = ?
		 WHERE id = 1`,
		s.EditorEndpoint, s.EditorModel, s.EditorAPIKey,
		s.ChatEndpoint, s.ChatModel, s.ChatAPIKey,
		s.Theme, s.StorylineContext,
		s.EditorSystemPrompt, s.CompletePrompt,
		s.RewritePrompt, s.ExpandPrompt, s.SummarizePrompt,
		s.ChatSystemPrompt,
		s.StorylineSystemPrompt, s.StorylineCompletePrompt,
		s.StorylineRewritePrompt, s.StorylineExpandPrompt,
		s.StorylineSummarizePrompt,
		s.MCPEndpoint, s.MCPAPIKey)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	jsonOK(w, s)
}
