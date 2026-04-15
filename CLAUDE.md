# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What is Pika

Minimalistic AI-assisted editor for creative writing. Web-based, locally run, single-user (v1). The user is always in control — AI assists, never drives.

## Stack

- **Backend**: Go
- **Frontend**: Svelte
- **Editor**: Plain `contenteditable` — no TipTap, no ProseMirror
- **Database**: SQLite
- **Inference**: OpenAI-compatible API (llama-server, Ollama, LM Studio, OpenAI, Anthropic)

## Data Model

```
Project (name, system_prompt, model overrides)
└── Document (type: chapter | storyline | character) — auto-saved continuously
    └── Draft (manual snapshot — name, timestamp, content)
```

Drafts are explicit user saves, not automatic versioning. Storyline and character documents are reference docs that open in the same editor viewport as chapters. The schema includes a user layer for future multi-user support.

## UI Layout

- **Main editor**: single viewport, one document at a time, plain `contenteditable`
  - Editor element always in the DOM (`display:none` when not active) to preserve content across view switches
  - Auto-saves 1.5s after last keystroke
- **Left panel** (collapsible): unified list with sections — Storyline, Chapters, Characters, Settings
  - All document types support create / delete (with confirmation) / switch
  - Multiple storylines supported (list with `+`, same as chapters/characters)
  - Character documents auto-rename from the first non-empty line of content
- **Right panel** (collapsible): draft management per document — save named drafts, restore, delete; auto-loads when switching documents; collapses when opening settings
- **Bottom chat panel** (collapsible): independent AI chat, ephemeral history; resizable via drag handle at top
  - **Doc injection**: `{{chapter_N}}`, `{{storyline_N}}`, or `{{character_name}}` (slug: title lowercased, spaces→underscores) — resolved to full content before sending to AI, displayed as-is in chat bubble
- **Floating toolbar**: appears on text selection → Rewrite, Expand, Summarize
  - AI results shown in a non-destructive suggestion panel (Accept / Discard), aligned to editor column width; grows up to 18 lines, capped by available viewport space; autoscrolls while streaming
  - `savedRange` is stored outside Svelte `$state` — DOM `Range` objects break when proxied
- **Continuation**: Ctrl+Enter only, streams inline at cursor
- **Theme**: light / dark

## Settings Hierarchy

Global settings (instance-wide defaults) are inherited by projects. Projects only store explicit overrides.

| Setting | Global | Per-project |
|---|---|---|
| Editor model (endpoint, model, API key) | ✓ | override |
| Chat model (endpoint, model, API key) | ✓ | override |
| Storyline context (Small 1k / Medium 2k / Large 4k / Full) | ✓ | override |
| UI theme | ✓ | — |
| Project name | — | ✓ |
| System prompt | — | ✓ |
| AI prompts — chapter set (editor system, continue, rewrite, expand, summarize, chat system) | ✓ | — |
| AI prompts — storyline set (same fields, fall back to chapter set if empty) | ✓ | — |

## AI Prompts

All prompts editable from Global Settings. Empty field = built-in default is used.

Two prompt sets: **Chapter prompts** (default) and **Storyline prompts** (used when active doc is a storyline, falls back to chapter prompts if empty). Each set has: editor system, continue, rewrite, expand, summarize. The backend picks the right set via `pickPrompt(docType, storylineVal, chapterVal, default)` and `resolveSystemPrompt` helpers in `inference.go`. `doc_type` is sent with every complete/action request from the frontend.

Template variables — when any `{{…}}` placeholder is present, only the template is sent (nothing appended automatically):
- **Continue**: `{{before}}`, `{{after}}`
- **Actions**: `{{selection}}`, `{{before}}`, `{{after}}`

`frequency_penalty: 0.1` is set on all requests to reduce repetition loops common with local quantized models.

## AI Context

Windowed context around cursor/selection. Sizes: Small (1k tokens) / Medium (2k tokens) / Large (4k tokens) / Full document. Default: Medium. Project system prompt prepends to (does not replace) the global editor system prompt.

## Storage

Document content lives on disk as `.md` files under `~/pika/projects/` (configurable via `-workspace` flag). SQLite holds metadata only — titles, types, positions, file paths, project settings. File paths use random UUIDs to avoid collisions.

Workspace layout:
```
~/pika/projects/
└── {project_id}/
    ├── chapters/{uuid}.md
    ├── storyline/{uuid}.md
    ├── characters/{uuid}.md
    └── drafts/{doc_id}/{uuid}.md
```

## Import / Export

**Export** (`GET /api/projects/{id}/export`): streams a zip containing `project.json` (full metadata, no API keys) and all `.md` files. Downloaded as `{project-name}.zip`.

**Import** (`POST /api/projects/import`, multipart field `file`): accepts two zip formats:
- **With `project.json`**: full restore — titles, types, positions, system prompt, model config
- **Without `project.json`**: infers from folder structure — `chapters/`, `storyline/`, `characters/`, drafts linked by matching folder name to document filename stem

## Backend Structure

```
backend/
├── cmd/pika/main.go                  — entry point (-addr, -db, -workspace flags)
└── internal/
    ├── models/models.go              — Project, Document, Draft, Settings structs
    ├── db/db.go                      — SQLite open + migrations (additive ALTER TABLE pattern for new columns)
    ├── workspace/workspace.go        — file I/O, UUID path generation
    ├── inference/inference.go        — OpenAI-compatible SSE streaming (frequency_penalty: 0.1)
    └── api/
        ├── api.go                    — router, CORS
        ├── projects.go               — project CRUD
        ├── documents.go              — document CRUD
        ├── drafts.go                 — draft CRUD (list, create, getDraft, delete; getDraft reads content from disk)
        ├── transfer.go               — import/export
        ├── settings.go               — global settings CRUD
        ├── inference.go              — complete/action/chat handlers, prompt builders, template vars; `pickPrompt` and `resolveSystemPrompt` helpers for doc-type dispatch
        └── helpers.go                — parseID, jsonOK, jsonError
```

## Design Principles

- If a feature is not absolutely necessary for creative writing, it does not belong in v1
- No dependency should be added without justification — prefer native browser APIs
- Minimalistic applies to both the UI and the codebase
- Follow DRY and KISS principles
