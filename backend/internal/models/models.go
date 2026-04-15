package models

import "time"

type Settings struct {
	EditorEndpoint     string `json:"editor_endpoint"`
	EditorModel        string `json:"editor_model"`
	EditorAPIKey       string `json:"editor_api_key,omitempty"`
	ChatEndpoint       string `json:"chat_endpoint"`
	ChatModel          string `json:"chat_model"`
	ChatAPIKey         string `json:"chat_api_key,omitempty"`
	Theme              string `json:"theme"`             // light | dark
	StorylineContext   string `json:"storyline_context"` // small | medium | large | full
	EditorSystemPrompt string `json:"editor_system_prompt"`
	CompletePrompt     string `json:"complete_prompt"`
	RewritePrompt      string `json:"rewrite_prompt"`
	ExpandPrompt       string `json:"expand_prompt"`
	SummarizePrompt    string `json:"summarize_prompt"`
	ChatSystemPrompt   string `json:"chat_system_prompt"`

	// Storyline-specific overrides — used when the active document is a storyline
	StorylineSystemPrompt    string `json:"storyline_system_prompt"`
	StorylineCompletePrompt  string `json:"storyline_complete_prompt"`
	StorylineRewritePrompt   string `json:"storyline_rewrite_prompt"`
	StorylineExpandPrompt    string `json:"storyline_expand_prompt"`
	StorylineSummarizePrompt string `json:"storyline_summarize_prompt"`

	// MCP memory integration (optional — disabled when MCPEndpoint is empty)
	MCPEndpoint string `json:"mcp_endpoint"`
	MCPAPIKey   string `json:"mcp_api_key,omitempty"`
}

type Project struct {
	ID               int64     `json:"id"`
	Name             string    `json:"name"`
	SystemPrompt     string    `json:"system_prompt"`
	StorylineContext string    `json:"storyline_context"` // small | medium | large | full
	EditorEndpoint   string    `json:"editor_endpoint"`
	EditorModel      string    `json:"editor_model"`
	EditorAPIKey     string    `json:"editor_api_key,omitempty"`
	ChatEndpoint     string    `json:"chat_endpoint"`
	ChatModel        string    `json:"chat_model"`
	ChatAPIKey       string    `json:"chat_api_key,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Document struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Type      string    `json:"type"` // chapter | storyline | character
	Title     string    `json:"title"`
	Content   string    `json:"content,omitempty"` // loaded from disk, not stored in DB
	FilePath  string    `json:"file_path,omitempty"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Draft struct {
	ID         int64     `json:"id"`
	DocumentID int64     `json:"document_id"`
	Title      string    `json:"title"`
	Content    string    `json:"content,omitempty"` // loaded from disk, not stored in DB
	FilePath   string    `json:"file_path,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}
