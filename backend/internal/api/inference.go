package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"pika/internal/inference"
	"pika/internal/models"
)

// completeRequest is sent by the frontend for cursor continuation.
type completeRequest struct {
	ProjectID int64  `json:"project_id"`
	DocType   string `json:"doc_type"` // chapter | storyline | character
	Before    string `json:"before"`   // text before cursor (already windowed by frontend)
	After     string `json:"after"`    // text after cursor
}

// actionRequest is sent by the frontend for selection-based actions.
type actionRequest struct {
	ProjectID int64  `json:"project_id"`
	DocType   string `json:"doc_type"` // chapter | storyline | character
	Action    string `json:"action"`   // rewrite | expand | summarize
	Selection string `json:"selection"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

// chatRequest is sent by the frontend for the research chat panel.
type chatRequest struct {
	ProjectID int64                `json:"project_id"`
	Messages  []inference.Message  `json:"messages"`
	Context   string               `json:"context,omitempty"` // optional injected selection/document
}

func (a *API) complete(w http.ResponseWriter, r *http.Request) {
	var req completeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	cfg, s, projectSystemPrompt, err := a.resolveEditorConfig(r, req.ProjectID)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	messages := buildCompleteMessages(s, projectSystemPrompt, req.DocType, req.Before, req.After)
	inference.Stream(cfg, messages, w, nil)
}

func (a *API) action(w http.ResponseWriter, r *http.Request) {
	var req actionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	cfg, s, projectSystemPrompt, err := a.resolveEditorConfig(r, req.ProjectID)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	messages := buildActionMessages(s, projectSystemPrompt, req.DocType, req.Action, req.Selection, req.Before, req.After)
	inference.Stream(cfg, messages, w, nil)
}

func (a *API) chat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	cfg, s, err := a.resolveChatConfig(r, req.ProjectID)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	messages := req.Messages
	systemPrompt := orDefault(s.ChatSystemPrompt, "You are a helpful research assistant.")
	if req.Context != "" {
		systemPrompt += "\n\nThe user has provided the following text for reference:\n\n" + req.Context
	}
	messages = append([]inference.Message{{Role: "system", Content: systemPrompt}}, messages...)

	inference.Stream(cfg, messages, w, nil)
}

// resolveEditorConfig returns the model config, global settings (for prompts),
// and project system prompt, falling back to global settings when the project has no override.
func (a *API) resolveEditorConfig(r *http.Request, projectID int64) (inference.ModelConfig, models.Settings, string, error) {
	global, err := a.loadSettings(r)
	if err != nil {
		return inference.ModelConfig{}, models.Settings{}, "", err
	}

	cfg := inference.ModelConfig{
		Endpoint: global.EditorEndpoint,
		Model:    global.EditorModel,
		APIKey:   global.EditorAPIKey,
	}
	projectSystemPrompt := ""

	if projectID > 0 {
		var p models.Project
		err := a.db.QueryRowContext(r.Context(),
			`SELECT system_prompt, editor_endpoint, editor_model, editor_api_key FROM projects WHERE id = ?`, projectID).
			Scan(&p.SystemPrompt, &p.EditorEndpoint, &p.EditorModel, &p.EditorAPIKey)
		if err == nil {
			projectSystemPrompt = p.SystemPrompt
			if p.EditorEndpoint != "" {
				cfg = inference.ModelConfig{Endpoint: p.EditorEndpoint, Model: p.EditorModel, APIKey: p.EditorAPIKey}
			}
		}
	}

	return cfg, global, projectSystemPrompt, nil
}

// resolveChatConfig returns the chat model config and global settings for a project,
// falling back to global settings when the project has no override.
func (a *API) resolveChatConfig(r *http.Request, projectID int64) (inference.ModelConfig, models.Settings, error) {
	global, err := a.loadSettings(r)
	if err != nil {
		return inference.ModelConfig{}, models.Settings{}, err
	}

	cfg := inference.ModelConfig{
		Endpoint: global.ChatEndpoint,
		Model:    global.ChatModel,
		APIKey:   global.ChatAPIKey,
	}

	if projectID > 0 {
		var p models.Project
		err := a.db.QueryRowContext(r.Context(),
			`SELECT chat_endpoint, chat_model, chat_api_key FROM projects WHERE id = ?`, projectID).
			Scan(&p.ChatEndpoint, &p.ChatModel, &p.ChatAPIKey)
		if err == nil && p.ChatEndpoint != "" {
			cfg = inference.ModelConfig{Endpoint: p.ChatEndpoint, Model: p.ChatModel, APIKey: p.ChatAPIKey}
		}
	}

	return cfg, global, nil
}

func (a *API) loadSettings(r *http.Request) (models.Settings, error) {
	var s models.Settings
	err := a.db.QueryRowContext(r.Context(),
		`SELECT editor_endpoint, editor_model, editor_api_key,
		        chat_endpoint, chat_model, chat_api_key,
		        theme, storyline_context,
		        editor_system_prompt, complete_prompt,
		        rewrite_prompt, expand_prompt, summarize_prompt,
		        chat_system_prompt,
		        storyline_system_prompt, storyline_complete_prompt,
		        storyline_rewrite_prompt, storyline_expand_prompt,
		        storyline_summarize_prompt,
		        mcp_endpoint, mcp_api_key
		 FROM settings WHERE id = 1`).
		Scan(&s.EditorEndpoint, &s.EditorModel, &s.EditorAPIKey,
			&s.ChatEndpoint, &s.ChatModel, &s.ChatAPIKey,
			&s.Theme, &s.StorylineContext,
			&s.EditorSystemPrompt, &s.CompletePrompt,
			&s.RewritePrompt, &s.ExpandPrompt, &s.SummarizePrompt,
			&s.ChatSystemPrompt,
			&s.StorylineSystemPrompt, &s.StorylineCompletePrompt,
			&s.StorylineRewritePrompt, &s.StorylineExpandPrompt,
			&s.StorylineSummarizePrompt,
			&s.MCPEndpoint, &s.MCPAPIKey)
	return s, err
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// pickPrompt returns the storyline-specific prompt when docType is "storyline",
// falling back to the chapter prompt, then the built-in default.
func pickPrompt(docType, storylineVal, chapterVal, def string) string {
	if docType == "storyline" {
		return orDefault(storylineVal, orDefault(chapterVal, def))
	}
	return orDefault(chapterVal, def)
}

// resolveSystemPrompt builds the final system prompt: project prompt prepended to the base,
// selecting the storyline variant when docType is "storyline".
func resolveSystemPrompt(s models.Settings, docType, projectSystemPrompt, defaultPrompt string) string {
	base := pickPrompt(docType, s.StorylineSystemPrompt, s.EditorSystemPrompt, defaultPrompt)
	if projectSystemPrompt != "" {
		return projectSystemPrompt + "\n\n" + base
	}
	return base
}

// applyTemplate substitutes {{variable}} placeholders in a prompt.
// If no placeholders are present the original string is returned unchanged.
func applyTemplate(tmpl string, vars map[string]string) string {
	result := tmpl
	for k, v := range vars {
		result = strings.ReplaceAll(result, "{{"+k+"}}", v)
	}
	return result
}

func hasTemplate(s string) bool {
	return strings.Contains(s, "{{")
}

func buildCompleteMessages(s models.Settings, projectSystemPrompt, docType, before, after string) []inference.Message {
	system := resolveSystemPrompt(s, docType, projectSystemPrompt,
		"You are a creative writing assistant. Continue the text naturally, matching the existing style and voice. Output only the continuation, no explanations.")
	instruction := pickPrompt(docType, s.StorylineCompletePrompt, s.CompletePrompt, "")
	var userContent string
	if instruction != "" && hasTemplate(instruction) {
		userContent = applyTemplate(instruction, map[string]string{
			"before": before,
			"after":  after,
		})
	} else {
		prefix := orDefault(instruction, "Continue from exactly where this text ends:")
		userContent = prefix + "\n\n" + before
		if after != "" {
			userContent += "\n\n[The following text comes after your continuation — do not repeat it]:\n" + after
		}
	}

	return []inference.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: userContent},
	}
}

func buildActionMessages(s models.Settings, projectSystemPrompt, docType, action, selection, before, after string) []inference.Message {
	system := resolveSystemPrompt(s, docType, projectSystemPrompt,
		"You are a creative writing assistant. Output only the revised text, no explanations or preamble.")

	var rawInstruction string
	switch action {
	case "expand":
		rawInstruction = pickPrompt(docType, s.StorylineExpandPrompt, s.ExpandPrompt,
			"Expand the following passage with more detail, sensory description, or depth, matching the existing style:")
	case "summarize":
		rawInstruction = pickPrompt(docType, s.StorylineSummarizePrompt, s.SummarizePrompt,
			"Summarize the following passage concisely, preserving its key points and voice:")
	default: // rewrite
		rawInstruction = pickPrompt(docType, s.StorylineRewritePrompt, s.RewritePrompt,
			"Rewrite the following passage, improving clarity and flow while preserving its meaning and style:")
	}

	var userContent string
	if hasTemplate(rawInstruction) {
		userContent = applyTemplate(rawInstruction, map[string]string{
			"selection": selection,
			"before":    before,
			"after":     after,
		})
	} else {
		userContent = rawInstruction + "\n\n" + selection
		if before != "" || after != "" {
			userContent += "\n\n[Surrounding context — do not include in output]\nBefore: " + before + "\nAfter: " + after
		}
	}

	return []inference.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: userContent},
	}
}
