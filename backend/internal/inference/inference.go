package inference

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type ModelConfig struct {
	Endpoint string
	Model    string
	APIKey   string
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model            string    `json:"model"`
	Messages         []Message `json:"messages"`
	Stream           bool      `json:"stream"`
	FrequencyPenalty float64   `json:"frequency_penalty,omitempty"`
}

// Stream sends messages to an OpenAI-compatible endpoint and pipes the SSE
// response to dst. Calls onToken for each text chunk received.
func Stream(cfg ModelConfig, messages []Message, dst http.ResponseWriter, onToken func(string)) error {
	body, err := json.Marshal(request{
		Model:            cfg.Model,
		Messages:         messages,
		Stream:           true,
		FrequencyPenalty: 0.1,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(cfg.Endpoint, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("model request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("model error %d: %s", resp.StatusCode, string(b))
	}

	dst.Header().Set("Content-Type", "text/event-stream")
	dst.Header().Set("Cache-Control", "no-cache")
	dst.Header().Set("X-Accel-Buffering", "no")
	flusher, canFlush := dst.(http.Flusher)

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		if payload == "[DONE]" {
			fmt.Fprintf(dst, "data: [DONE]\n\n")
			if canFlush {
				flusher.Flush()
			}
			break
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		token := chunk.Choices[0].Delta.Content
		if token == "" {
			continue
		}

		if onToken != nil {
			onToken(token)
		}

		fmt.Fprintf(dst, "data: %s\n\n", jsonToken(token))
		if canFlush {
			flusher.Flush()
		}
	}

	return scanner.Err()
}

func jsonToken(token string) string {
	b, _ := json.Marshal(map[string]string{"token": token})
	return string(b)
}
