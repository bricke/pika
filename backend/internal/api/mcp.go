package api

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"pika/internal/models"
)

// ── HTTP client ───────────────────────────────────────────────────────────────

// mcpClient uses the system cert pool so CA certs installed on the host are trusted.
func mcpClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{},
		},
	}
}

// ── Session ───────────────────────────────────────────────────────────────────

type mcpSession struct {
	client    *http.Client
	endpoint  string
	apiKey    string
	sessionID string
	seq       int
}

func newMCPSession(endpoint, apiKey string) (*mcpSession, error) {
	s := &mcpSession{
		client:   mcpClient(),
		endpoint: endpoint,
		apiKey:   apiKey,
	}
	if err := s.initialize(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *mcpSession) initialize() error {
	resp, err := s.rpc("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "pika", "version": "1.0"},
	})
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	_ = resp

	// Acknowledge — notification has no id and expects no response body.
	return s.notify("notifications/initialized", nil)
}

func (s *mcpSession) rpc(method string, params any) (json.RawMessage, error) {
	s.seq++
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      s.seq,
		"method":  method,
	}
	if params != nil {
		req["params"] = params
	}

	body, _ := json.Marshal(req)
	httpReq, err := http.NewRequest("POST", s.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	s.setHeaders(httpReq)

	res, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http: %w", err)
	}
	defer res.Body.Close()

	// Capture session ID on the first response.
	if s.sessionID == "" {
		if id := res.Header.Get("Mcp-Session-Id"); id != "" {
			s.sessionID = id
		}
	}

	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, nil
}

func (s *mcpSession) notify(method string, params any) error {
	notif := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		notif["params"] = params
	}
	body, _ := json.Marshal(notif)
	httpReq, err := http.NewRequest("POST", s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	s.setHeaders(httpReq)
	res, err := s.client.Do(httpReq)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func (s *mcpSession) setHeaders(r *http.Request) {
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	if s.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+s.apiKey)
	}
	if s.sessionID != "" {
		r.Header.Set("Mcp-Session-Id", s.sessionID)
	}
}

// ── Handler ───────────────────────────────────────────────────────────────────

type syncDocumentRequest struct {
	DocumentID int64 `json:"document_id"`
}

func (a *API) syncDocument(w http.ResponseWriter, r *http.Request) {
	var req syncDocumentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, err, http.StatusBadRequest)
		return
	}

	s, err := a.loadSettings(r)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}
	if s.MCPEndpoint == "" {
		jsonError(w, fmt.Errorf("MCP endpoint not configured"), http.StatusBadRequest)
		return
	}

	var doc models.Document
	var projectName string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT d.id, d.project_id, d.type, d.title, d.file_path, d.position,
		        d.created_at, d.updated_at, p.name
		 FROM documents d JOIN projects p ON p.id = d.project_id
		 WHERE d.id = ?`, req.DocumentID).
		Scan(&doc.ID, &doc.ProjectID, &doc.Type, &doc.Title, &doc.FilePath,
			&doc.Position, &doc.CreatedAt, &doc.UpdatedAt, &projectName); err != nil {
		jsonError(w, fmt.Errorf("document not found"), http.StatusNotFound)
		return
	}

	content, err := a.ws.Read(doc.FilePath)
	if err != nil {
		jsonError(w, err, http.StatusInternalServerError)
		return
	}

	if strings.TrimSpace(content) == "" {
		jsonError(w, fmt.Errorf("document is empty"), http.StatusBadRequest)
		return
	}

	sess, err := newMCPSession(s.MCPEndpoint, s.MCPAPIKey)
	if err != nil {
		jsonError(w, fmt.Errorf("MCP session: %w", err), http.StatusBadGateway)
		return
	}

	result, err := sess.rpc("tools/call", map[string]any{
		"name": "store_document",
		"arguments": map[string]any{
			"namespace":   "pika_" + slugify(projectName),
			"title":       doc.Title,
			"content":     content,
			"description": fmt.Sprintf("%s document", doc.Type),
		},
	})
	if err != nil {
		jsonError(w, fmt.Errorf("MCP sync failed: %w", err), http.StatusBadGateway)
		return
	}

	jsonOK(w, map[string]any{"result": string(result)})
}

func slugify(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "_"))
}
