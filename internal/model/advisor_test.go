package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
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

func setModelEnv(t *testing.T) {
	t.Helper()
	t.Setenv("IPSQL_MODEL_BASE_URL", "https://model.example/v1")
	t.Setenv("IPSQL_MODEL_API_KEY", "test-key")
	t.Setenv("IPSQL_MODEL_ID", "test-model")
}

// scriptedClient answers successive model requests with the given status codes and bodies.
func scriptedClient(t *testing.T, responses ...response) (*http.Client, *int) {
	t.Helper()
	requests := 0
	return &http.Client{Transport: testTransport(func(*http.Request) (*http.Response, error) {
		if requests >= len(responses) {
			t.Fatalf("unexpected model request %d", requests+1)
		}
		response := responses[requests]
		requests++
		return &http.Response{StatusCode: response.status, Body: io.NopCloser(strings.NewReader(response.body))}, nil
	})}, &requests
}

type response = struct {
	status int
	body   string
}

func choice(message string) response {
	return response{200, `{"choices":[{"message":` + message + `}]}`}
}

const validPlanCall = `{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"get_query_plan","arguments":"{\"sql\":\"SELECT 1\"}"}}]}`

func okPlan(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[{"Plan":{"Node Type":"Result"}}]`), nil
}

func TestAdviseConfigValidation(t *testing.T) {
	tests := []struct {
		name, baseURL, key, id string
	}{
		{"missing base URL", "", "k", "m"},
		{"missing key", "https://model.example/v1", "", "m"},
		{"missing model", "https://model.example/v1", "k", " "},
		{"unsupported scheme", "ftp://model.example/v1", "k", "m"},
		{"no host", "https:///v1", "k", "m"},
		{"credentials in URL", "https://user:pass@model.example/v1", "k", "m"},
		{"query string", "https://model.example/v1?x=1", "k", "m"},
		{"fragment", "https://model.example/v1#frag", "k", "m"},
		{"unparseable", "https://model.example/%zz", "k", "m"},
		{"plain HTTP to remote host", "http://model.example/v1", "k", "m"},
		{"plain HTTP to private IP", "http://10.0.0.5:8080/v1", "k", "m"},
		{"plain HTTP to unspecified IP", "http://0.0.0.0:8080/v1", "k", "m"},
		{"plain HTTP to localhost lookalike", "http://localhost.example.com/v1", "k", "m"},
		{"plain HTTP to localhost subdomain", "http://api.localhost/v1", "k", "m"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("IPSQL_MODEL_BASE_URL", test.baseURL)
			t.Setenv("IPSQL_MODEL_API_KEY", test.key)
			t.Setenv("IPSQL_MODEL_ID", test.id)
			client, requests := scriptedClient(t)
			if _, err := advise(context.Background(), client, "SELECT 1", okPlan); err == nil {
				t.Fatal("expected a configuration error")
			}
			if *requests != 0 {
				t.Fatalf("made %d model requests with invalid configuration", *requests)
			}
		})
	}
}

func TestAdviseFirstResponseErrors(t *testing.T) {
	tests := []struct {
		name     string
		response response
	}{
		{"HTTP error", response{http.StatusUnauthorized, `{"error":"bad key"}`}},
		{"redirect status", response{http.StatusFound, ``}},
		{"invalid JSON", response{200, `not json`}},
		{"no choices", response{200, `{"choices":[]}`}},
		{"non-assistant role", choice(`{"role":"user","content":"hi"}`)},
		{"no tool call", choice(`{"role":"assistant","content":"I'll just guess."}`)},
		{"two tool calls", choice(`{"role":"assistant","tool_calls":[` +
			`{"id":"a","type":"function","function":{"name":"get_query_plan","arguments":"{\"sql\":\"SELECT 1\"}"}},` +
			`{"id":"b","type":"function","function":{"name":"get_query_plan","arguments":"{\"sql\":\"SELECT 1\"}"}}]}`)},
		{"missing call ID", choice(`{"role":"assistant","tool_calls":[{"id":"","type":"function","function":{"name":"get_query_plan","arguments":"{\"sql\":\"SELECT 1\"}"}}]}`)},
		{"wrong type", choice(`{"role":"assistant","tool_calls":[{"id":"a","type":"other","function":{"name":"get_query_plan","arguments":"{\"sql\":\"SELECT 1\"}"}}]}`)},
		{"wrong tool name", choice(`{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"run_sql","arguments":"{\"sql\":\"SELECT 1\"}"}}]}`)},
		{"malformed arguments", choice(`{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"get_query_plan","arguments":"{sql"}}]}`)},
		{"rewritten SQL", choice(`{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"get_query_plan","arguments":"{\"sql\":\"DELETE FROM t\"}"}}]}`)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setModelEnv(t)
			client, _ := scriptedClient(t, test.response)
			planCalls := 0
			_, err := advise(context.Background(), client, "SELECT 1", func(ctx context.Context, sql string) (json.RawMessage, error) {
				planCalls++
				return okPlan(ctx, sql)
			})
			if err == nil {
				t.Fatal("expected an error")
			}
			if planCalls != 0 {
				t.Fatal("plan tool must not run when the model's first reply is rejected")
			}
		})
	}
}

func TestAdviseToleratesSurroundingWhitespace(t *testing.T) {
	setModelEnv(t)
	client, requests := scriptedClient(t, choice(validPlanCall), choice(`{"role":"assistant","content":"  Looks fine.\n"}`))
	advice, err := advise(context.Background(), client, "\n SELECT 1 \n", okPlan)
	if err != nil || advice != "Looks fine." || *requests != 2 {
		t.Fatalf("advise = %q, %v after %d requests", advice, err, *requests)
	}
}

func TestAdvisePlanError(t *testing.T) {
	setModelEnv(t)
	client, requests := scriptedClient(t, choice(validPlanCall))
	planErr := errors.New("could not connect to PostgreSQL")
	_, err := advise(context.Background(), client, "SELECT 1", func(context.Context, string) (json.RawMessage, error) {
		return nil, planErr
	})
	if !errors.Is(err, planErr) || *requests != 1 {
		t.Fatalf("advise error = %v after %d requests; want plan error after 1 request", err, *requests)
	}
}

func TestAdviseInvalidPlanJSON(t *testing.T) {
	setModelEnv(t)
	client, requests := scriptedClient(t, choice(validPlanCall))
	_, err := advise(context.Background(), client, "SELECT 1", func(context.Context, string) (json.RawMessage, error) {
		return json.RawMessage(`{not json`), nil
	})
	if err == nil || *requests != 1 {
		t.Fatalf("advise error = %v after %d requests; want encode error before the follow-up", err, *requests)
	}
}

func TestAdviseFinalResponseErrors(t *testing.T) {
	tests := []struct {
		name     string
		response response
	}{
		{"HTTP error", response{http.StatusInternalServerError, ``}},
		{"empty advice", choice(`{"role":"assistant","content":"   "}`)},
		{"another tool call", choice(validPlanCall)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setModelEnv(t)
			client, _ := scriptedClient(t, choice(validPlanCall), test.response)
			if advice, err := advise(context.Background(), client, "SELECT 1", okPlan); err == nil {
				t.Fatalf("expected an error, got advice %q", advice)
			}
		})
	}
}

func TestAdviseDoesNotFollowRedirects(t *testing.T) {
	setModelEnv(t)
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected = true }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	t.Setenv("IPSQL_MODEL_BASE_URL", origin.URL+"/v1")

	if _, err := Advise(context.Background(), "SELECT 1", okPlan); err == nil {
		t.Fatal("expected the redirect to be reported as an error")
	}
	if redirected {
		t.Fatal("Advise followed a redirect and could leak the API key to another host")
	}
}

func TestAdviseAllowedBaseURLs(t *testing.T) {
	for _, baseURL := range []string{
		"https://model.example/v1",
		"https://10.0.0.5:8443/v1",
		"http://localhost:11434/v1",
		"http://LOCALHOST/v1",
		"http://127.0.0.1:8080/v1",
		"http://127.1.2.3/v1",
		"http://[::1]:8080/v1",
		"http://[::ffff:127.0.0.1]:8080/v1",
	} {
		t.Run(baseURL, func(t *testing.T) {
			setModelEnv(t)
			t.Setenv("IPSQL_MODEL_BASE_URL", baseURL)
			client, requests := scriptedClient(t, choice(validPlanCall), choice(`{"role":"assistant","content":"ok"}`))
			if advice, err := advise(context.Background(), client, "SELECT 1", okPlan); err != nil || advice != "ok" || *requests != 2 {
				t.Fatalf("advise = %q, %v after %d requests", advice, err, *requests)
			}
		})
	}
}
