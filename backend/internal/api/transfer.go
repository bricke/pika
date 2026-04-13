package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"pika/internal/models"
	"pika/internal/workspace"
)

// projectBundle is the schema for project.json inside an export zip.
type projectBundle struct {
	Name             string           `json:"name"`
	SystemPrompt     string           `json:"system_prompt"`
	StorylineContext string           `json:"storyline_context"`
	EditorEndpoint   string           `json:"editor_endpoint"`
	EditorModel      string           `json:"editor_model"`
	ChatEndpoint     string           `json:"chat_endpoint"`
	ChatModel        string           `json:"chat_model"`
	Documents        []bundleDocument `json:"documents"`
}

type bundleDocument struct {
	FilePath string        `json:"file_path"` // relative to project root, e.g. "chapters/abc.md"
	Title    string        `json:"title"`
	Type     string        `json:"type"`
	Position int           `json:"position"`
	Drafts   []bundleDraft `json:"drafts"`
}

type bundleDraft struct {
	FilePath string `json:"file_path"` // relative to project root, e.g. "drafts/abc/def.md"
	Title    string `json:"title"`
}

func (a *API) exportProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	p, err := scanProject(a.db.QueryRowContext(r.Context(),
		`SELECT `+projectColumns+` FROM projects WHERE id = ?`, id))
	if err != nil {
		jsonError(w, err, http.StatusNotFound)
		return
	}

	rows, err := a.db.QueryContext(r.Context(),
		`SELECT `+documentColumns+` FROM documents WHERE project_id = ? ORDER BY type, position`, id)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	bundle := projectBundle{
		Name:             p.Name,
		SystemPrompt:     p.SystemPrompt,
		StorylineContext: p.StorylineContext,
		EditorEndpoint:   p.EditorEndpoint,
		EditorModel:      p.EditorModel,
		ChatEndpoint:     p.ChatEndpoint,
		ChatModel:        p.ChatModel,
	}

	// projectRoot is the prefix to strip from workspace paths when zipping.
	projectRoot := fmt.Sprintf("%d/", id)

	for rows.Next() {
		var d models.Document
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Type, &d.Title, &d.FilePath, &d.Position, &d.CreatedAt, &d.UpdatedAt); err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}

		bd := bundleDocument{
			FilePath: strings.TrimPrefix(d.FilePath, projectRoot),
			Title:    d.Title,
			Type:     d.Type,
			Position: d.Position,
		}

		draftRows, err := a.db.QueryContext(r.Context(),
			`SELECT id, document_id, title, file_path, created_at FROM drafts WHERE document_id = ? ORDER BY created_at DESC`, d.ID)
		if err != nil {
			jsonError(w, err, http.StatusInternalServerError)
			return
		}
		for draftRows.Next() {
			var dr models.Draft
			if err := draftRows.Scan(&dr.ID, &dr.DocumentID, &dr.Title, &dr.FilePath, &dr.CreatedAt); err != nil {
				draftRows.Close()
				jsonError(w, err, http.StatusInternalServerError)
				return
			}
			bd.Drafts = append(bd.Drafts, bundleDraft{
				FilePath: strings.TrimPrefix(dr.FilePath, projectRoot),
				Title:    dr.Title,
			})
		}
		draftRows.Close()

		bundle.Documents = append(bundle.Documents, bd)
	}

	buf, err := buildZip(a.ws, id, bundle)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	filename := sanitizeFilename(p.Name) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Write(buf)
}

func buildZip(ws *workspace.Workspace, projectID int64, bundle projectBundle) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// Write project.json
	meta, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, err
	}
	f, err := zw.Create("project.json")
	if err != nil {
		return nil, err
	}
	f.Write(meta)

	projectRoot := fmt.Sprintf("%d/", projectID)

	// Write all document and draft files
	for _, doc := range bundle.Documents {
		if err := addFileToZip(zw, ws, projectRoot+doc.FilePath, doc.FilePath); err != nil {
			return nil, err
		}
		for _, draft := range doc.Drafts {
			if err := addFileToZip(zw, ws, projectRoot+draft.FilePath, draft.FilePath); err != nil {
				return nil, err
			}
		}
	}

	return buf.Bytes(), zw.Close()
}

func addFileToZip(zw *zip.Writer, ws *workspace.Workspace, wsPath, zipPath string) error {
	content, err := ws.Read(wsPath)
	if err != nil {
		return err
	}
	f, err := zw.Create(zipPath)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(content))
	return err
}

func (a *API) importProject(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20) // 100MB limit

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	bundle, fileContents, err := readZip(zr)
	if err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	p, err := a.createProjectFromBundle(r, bundle, fileContents)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	jsonOK(w, p)
}

// readZip extracts the bundle metadata and file contents from the zip.
// If project.json is present it is used; otherwise the structure is inferred.
func readZip(zr *zip.Reader) (projectBundle, map[string]string, error) {
	fileContents := map[string]string{}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return projectBundle{}, nil, err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return projectBundle{}, nil, err
		}
		fileContents[f.Name] = string(b)
	}

	if meta, ok := fileContents["project.json"]; ok {
		var bundle projectBundle
		if err := json.Unmarshal([]byte(meta), &bundle); err != nil {
			return projectBundle{}, nil, fmt.Errorf("invalid project.json: %w", err)
		}
		delete(fileContents, "project.json")
		return bundle, fileContents, nil
	}

	return inferBundle(fileContents), fileContents, nil
}

// inferBundle builds a projectBundle from file paths alone when project.json is absent.
func inferBundle(files map[string]string) projectBundle {
	bundle := projectBundle{
		Name:             "Imported Project",
		StorylineContext: "medium",
	}

	// Map from doc file path → index in bundle.Documents (for linking drafts).
	docIndex := map[string]int{}

	for path := range files {
		parts := strings.SplitN(path, "/", 3)
		if len(parts) < 2 {
			continue
		}
		dir := parts[0]

		switch dir {
		case "chapters", "storyline", "characters":
			docType := strings.TrimSuffix(dir, "s") // chapters→chapter, characters→character
			if dir == "storyline" {
				docType = "storyline"
			}
			title := titleFromFilename(filepath.Base(path))
			idx := len(bundle.Documents)
			docIndex[path] = idx
			bundle.Documents = append(bundle.Documents, bundleDocument{
				FilePath: path,
				Title:    title,
				Type:     docType,
				Position: idx,
			})
		}
	}

	// Second pass: link drafts to their documents.
	for path := range files {
		parts := strings.SplitN(path, "/", 3)
		if len(parts) < 3 || parts[0] != "drafts" {
			continue
		}
		docFileName := parts[1]
		title := titleFromFilename(filepath.Base(path))

		// Find the matching document by filename stem.
		for docPath, idx := range docIndex {
			if strings.TrimSuffix(filepath.Base(docPath), ".md") == docFileName {
				bundle.Documents[idx].Drafts = append(bundle.Documents[idx].Drafts, bundleDraft{
					FilePath: path,
					Title:    title,
				})
				break
			}
		}
	}

	return bundle
}

func (a *API) createProjectFromBundle(r *http.Request, bundle projectBundle, files map[string]string) (models.Project, error) {
	if bundle.Name == "" {
		bundle.Name = "Untitled"
	}
	if bundle.StorylineContext == "" {
		bundle.StorylineContext = "medium"
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO projects (name, system_prompt, storyline_context, editor_endpoint, editor_model, editor_api_key, chat_endpoint, chat_model, chat_api_key)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, '')`,
		bundle.Name, bundle.SystemPrompt, bundle.StorylineContext,
		bundle.EditorEndpoint, bundle.EditorModel,
		bundle.ChatEndpoint, bundle.ChatModel)
	if err != nil {
		return models.Project{}, err
	}
	projectID, _ := res.LastInsertId()

	for _, bd := range bundle.Documents {
		wsPath := fmt.Sprintf("%d/%s", projectID, bd.FilePath)
		content := files[bd.FilePath]

		if err := a.ws.Write(wsPath, content); err != nil {
			return models.Project{}, err
		}

		docRes, err := a.db.ExecContext(r.Context(),
			`INSERT INTO documents (project_id, type, title, file_path, position) VALUES (?, ?, ?, ?, ?)`,
			projectID, bd.Type, bd.Title, wsPath, bd.Position)
		if err != nil {
			return models.Project{}, err
		}
		docID, _ := docRes.LastInsertId()

		for _, bdr := range bd.Drafts {
			draftWsPath := fmt.Sprintf("%d/%s", projectID, bdr.FilePath)
			draftContent := files[bdr.FilePath]

			if err := a.ws.Write(draftWsPath, draftContent); err != nil {
				return models.Project{}, err
			}

			if _, err := a.db.ExecContext(r.Context(),
				`INSERT INTO drafts (document_id, title, file_path) VALUES (?, ?, ?)`,
				docID, bdr.Title, draftWsPath); err != nil {
				return models.Project{}, err
			}
		}
	}

	return scanProject(a.db.QueryRowContext(r.Context(),
		`SELECT `+projectColumns+` FROM projects WHERE id = ?`, projectID))
}

func titleFromFilename(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	if name == "" {
		return "Untitled"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func sanitizeFilename(name string) string {
	r := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", `"`, "-", "<", "-", ">", "-", "|", "-")
	result := r.Replace(name)
	if result == "" {
		return "project"
	}
	return result
}
