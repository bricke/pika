package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultPath = "~/pika/projects"

type Workspace struct {
	Root string
}

func New(root string) (*Workspace, error) {
	expanded, err := expand(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(expanded, 0755); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	return &Workspace{Root: expanded}, nil
}

func (w *Workspace) DocumentPath(projectID int64, docType string) string {
	switch docType {
	case "storyline":
		return fmt.Sprintf("%d/storyline/%s.md", projectID, newID())
	case "character":
		return fmt.Sprintf("%d/characters/%s.md", projectID, newID())
	default:
		return fmt.Sprintf("%d/chapters/%s.md", projectID, newID())
	}
}

func (w *Workspace) DraftPath(projectID, docID int64) string {
	return fmt.Sprintf("%d/drafts/%d/%s.md", projectID, docID, newID())
}

func (w *Workspace) Read(relPath string) (string, error) {
	data, err := os.ReadFile(w.abs(relPath))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read file: %w", err)
	}
	return string(data), nil
}

func (w *Workspace) Write(relPath, content string) error {
	abs := w.abs(relPath)
	if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
		return fmt.Errorf("create dirs: %w", err)
	}
	if err := os.WriteFile(abs, []byte(content), 0644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

func (w *Workspace) Delete(relPath string) error {
	err := os.Remove(w.abs(relPath))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

func (w *Workspace) DeleteProject(projectID int64) error {
	dir := filepath.Join(w.Root, fmt.Sprintf("%d", projectID))
	err := os.RemoveAll(dir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete project dir: %w", err)
	}
	return nil
}

func (w *Workspace) abs(relPath string) string {
	return filepath.Join(w.Root, relPath)
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func expand(path string) (string, error) {
	if len(path) == 0 || path[0] != '~' {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, path[1:]), nil
}
