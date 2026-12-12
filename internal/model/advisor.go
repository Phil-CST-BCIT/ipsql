package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

const planTool = "get_query_plan"

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

var planTools = json.RawMessage(`[{
	"type": "function",
	"function": {
		"name": "get_query_plan",
		"description": "Get the estimated PostgreSQL plan for the exact user-supplied SQL, including any EXPLAIN wrapper. The server uses its own EXPLAIN options.",
		"parameters": {
			"type": "object",
			"properties": {"sql": {"type": "string"}},
			"required": ["sql"],
			"additionalProperties": false
		}
	}
}]`)

// Advise gets a plan through the supplied MCP function and asks the model to interpret it.
func Advise(ctx context.Context, sql string, getPlan func(context.Context, string) (json.RawMessage, error)) (string, error) {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return advise(ctx, client, sql, getPlan)
}

func advise(ctx context.Context, client *http.Client, sql string, getPlan func(context.Context, string) (json.RawMessage, error)) (string, error) {
	baseURL := strings.TrimSpace(os.Getenv("IPSQL_MODEL_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("IPSQL_MODEL_API_KEY"))
	modelID := strings.TrimSpace(os.Getenv("IPSQL_MODEL_ID"))
	if baseURL == "" || apiKey == "" || modelID == "" {
		return "", errors.New("set IPSQL_MODEL_BASE_URL, IPSQL_MODEL_API_KEY, and IPSQL_MODEL_ID to use the advisor")
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") ||
		endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return "", errors.New("IPSQL_MODEL_BASE_URL must be an HTTP(S) API base URL without credentials, a query, or a fragment")
	}
	// The API key is sent on every request, so plaintext HTTP is only allowed
	// when the traffic never leaves this machine.
	if endpoint.Scheme == "http" && !isLoopbackHost(endpoint.Hostname()) {
		return "", errors.New("IPSQL_MODEL_BASE_URL must use https unless the host is localhost or a loopback address")
	}
	endpoint = endpoint.JoinPath("chat/completions")

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	messages := []message{
		{Role: "system", Content: "You advise on PostgreSQL SELECT performance. Call get_query_plan with the exact SQL from the user message. Use the returned estimated plan as evidence. Cite relevant plan nodes, distinguish estimates from measurements, and suggest changes for the user to review."},
		{Role: "user", Content: sql},
	}
	choice := map[string]any{"type": "function", "function": map[string]string{"name": planTool}}
	reply, err := complete(ctx, client, endpoint.String(), apiKey, modelID, messages, choice)
	if err != nil {
		return "", err
	}
	if len(reply.ToolCalls) != 1 {
		return "", errors.New("model must request exactly one get_query_plan call; check the endpoint's tool-calling configuration")
	}
	call := reply.ToolCalls[0]
	if call.ID == "" || call.Type != "function" || call.Function.Name != planTool {
		return "", errors.New("model returned an invalid get_query_plan call")
	}
	var args struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
		return "", errors.New("model returned invalid get_query_plan arguments")
	}
	if strings.TrimSpace(args.SQL) != strings.TrimSpace(sql) {
		return "", errors.New("model must request a plan for the original SQL")
	}

	plan, err := getPlan(ctx, sql)
	if err != nil {
		return "", err
	}
	evidence, err := json.Marshal(struct {
		Plan json.RawMessage `json:"plan"`
	}{Plan: plan})
	if err != nil {
		return "", fmt.Errorf("encode plan evidence: %w", err)
	}
	messages = append(messages, reply, message{Role: "tool", ToolCallID: call.ID, Content: string(evidence)})
	reply, err = complete(ctx, client, endpoint.String(), apiKey, modelID, messages, "none")
	if err != nil {
		return "", err
	}
	if len(reply.ToolCalls) != 0 || strings.TrimSpace(reply.Content) == "" {
		return "", errors.New("model returned no final advice")
	}
	return strings.TrimSpace(reply.Content), nil
}

// isLoopbackHost reports whether host is "localhost" or a literal loopback IP
// (127.0.0.0/8 or ::1). Other names are not resolved, since DNS could point
// them anywhere.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func complete(ctx context.Context, client *http.Client, endpoint, key, modelID string, messages []message, choice any) (message, error) {
	body, err := json.Marshal(struct {
		Model      string          `json:"model"`
		Messages   []message       `json:"messages"`
		Tools      json.RawMessage `json:"tools"`
		ToolChoice any             `json:"tool_choice"`
	}{modelID, messages, planTools, choice})
	if err != nil {
		return message{}, fmt.Errorf("encode model request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return message{}, errors.New("could not construct model request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := client.Do(req)
	if err != nil {
		return message{}, fmt.Errorf("model request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return message{}, fmt.Errorf("model endpoint returned HTTP %d", res.StatusCode)
	}

	var result struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&result); err != nil {
		return message{}, fmt.Errorf("decode model response: %w", err)
	}
	if len(result.Choices) == 0 || result.Choices[0].Message.Role != "assistant" {
		return message{}, errors.New("model endpoint returned no assistant message")
	}
	return result.Choices[0].Message, nil
}
