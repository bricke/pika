# Pika

Minimalistic AI-assisted editor for creative writing. Locally run, web-based, single-user.

The AI assists — it never drives. You stay in control of your text at all times.

![Pika screenshot](assets/pika-screen.png)

## Features

- **Plain editor** — distraction-free `contenteditable`, no heavy editor framework
- **Chapters, storylines, characters** — organise your project with multiple documents of each type
- **Inline AI continuation** — Ctrl+Enter streams text directly at the cursor
- **Selection actions** — select any text to Rewrite, Expand, or Summarize via a floating toolbar; results appear in a non-destructive panel before you accept or discard
- **Research chat** — independent chat panel at the bottom, won't touch your document
- **Auto-save** — content saved to disk automatically as you type
- **Drafts** — manual snapshots you can name and restore
- **Import / Export** — zip-based, works with or without metadata
- **Editable prompts** — tune every AI instruction from settings, with `{{variable}}` template support
- **OpenAI-compatible** — works with llama-server, Ollama, LM Studio, OpenAI, Anthropic, or any compatible endpoint

## Stack

- **Backend**: Go, standard library HTTP, SQLite
- **Frontend**: SvelteKit
- **Storage**: SQLite for metadata, `.md` files on disk for content

## Getting Started

```bash
./start.sh
```

Then open [http://localhost:5173](http://localhost:5173). Ctrl+C stops both processes.

Backend flags pass through:

```bash
./start.sh -addr :9090 -workspace ~/writing
```

| Flag | Default | Description |
|---|---|---|
| `-addr` | `:8080` | Listen address |
| `-db` | `pika.db` | SQLite database path |
| `-workspace` | `~/pika/projects` | Directory for `.md` files |

### Manual start

```bash
# Backend
cd backend && go run ./cmd/pika

# Frontend (separate terminal)
cd frontend && npm install && npm run dev
```

## Configuration

Open **Global Settings** from the left panel to configure:

- **Editor model** — endpoint, model name, and optional API key used for inline AI actions
- **Chat model** — separate endpoint/model for the research chat panel
- **Storyline context** — how much surrounding text is sent with each AI request (Small 1k / Medium 2k / Large 4k / Full)
- **AI prompts** — override the system prompt and per-action instructions; use `{{before}}`, `{{after}}`, `{{selection}}` as template variables

Project-level overrides (name, system prompt, model) are set per project and take precedence over global defaults.
