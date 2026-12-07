package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestAdviseToolRoundTrip(t *testing.T) {
	t.Setenv("IPSQL_MODEL_BASE_URL", "https://model.example/v1/")
	t.Setenv("IPSQL_MODEL_API_KEY", "test-key")
	t.Setenv("IPSQL_MODEL_ID", "test-model")

	for _, rewrite := range []bool{false, true} {
		t.Run(fmt.Sprintf("rewrite=%t", rewrite), func(t *testing.T) {
			const sql = "SELECT 1;"
			var requests, planCalls int
			client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if req.Method != http.MethodPost || req.URL.Path != "/v1/chat/completions" ||
					req.Header.Get("Authorization") != "Bearer test-key" {
					t.Fatal("unexpected model request")
				}
				var input struct {
					Model      string
					Messages   []message
					Tools      json.RawMessage
					ToolChoice json.RawMessage `json:"tool_choice"`
				}
				if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
					t.Fatal(err)
				}
				if input.Model != "test-model" || !strings.Contains(string(input.Tools), planTool) {
					t.Fatal("missing model or tool")
				}
				var reply string
				switch requests {
				case 1:
					if len(input.Messages) != 2 || input.Messages[1].Content != sql ||
						!strings.Contains(string(input.ToolChoice), planTool) {
						t.Fatal("first request must offer the plan tool for the user's SQL")
					}
					toolSQL := sql
					if rewrite {
						toolSQL = "SELECT 2;"
					}
					args, err := json.Marshal(map[string]string{"sql": toolSQL})
					if err != nil {
						t.Fatal(err)
					}
					reply = fmt.Sprintf(`{"role":"assistant","content":null,"tool_calls":[{"id":"plan-1","type":"function","function":{"name":"get_query_plan","arguments":%q}}]}`, args)
				case 2:
					if len(input.Messages) != 4 || len(input.Messages[2].ToolCalls) != 1 ||
						input.Messages[3].Role != "tool" || input.Messages[3].ToolCallID != "plan-1" ||
						!strings.Contains(input.Messages[3].Content, `"Node Type":"Result"`) ||
						string(input.ToolChoice) != `"none"` {
						t.Fatal("follow-up request must link plan evidence to the model's tool call")
					}
					reply = `{"role":"assistant","content":"The estimated plan uses a Result node."}`
				default:
					t.Fatal("unexpected additional model request")
				}
				body := `{"choices":[{"message":` + reply + `}]}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			advice, err := advise(context.Background(), client, sql, func(_ context.Context, received string) (json.RawMessage, error) {
				planCalls++
				if received != sql {
					t.Fatalf("plan called with %q", received)
				}
				return json.RawMessage(`[{"Plan":{"Node Type":"Result"}}]`), nil
			})
			if rewrite {
				if err == nil || planCalls != 0 || requests != 1 {
					t.Fatalf("rewritten SQL was not rejected: calls=%d requests=%d err=%v", planCalls, requests, err)
				}
				return
			}
			if err != nil || advice != "The estimated plan uses a Result node." || planCalls != 1 || requests != 2 {
				t.Fatalf("unexpected result: advice=%q calls=%d requests=%d err=%v", advice, planCalls, requests, err)
			}
		})
	}
}
