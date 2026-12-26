package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const queryPlanTool = "get_query_plan"

// Server describes how to start a local MCP server.
type Server struct {
	// Command is the executable and its arguments.
	Command []string
	// Env holds KEY=value pairs that replace or add to the inherited environment.
	Env []string
}

// WriteQueryPlan starts a local MCP server, retrieves a query plan, and writes it as JSON.
func WriteQueryPlan(ctx context.Context, server Server, sql string, output io.Writer) error {
	plan, err := QueryPlan(ctx, server, sql)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(plan)
}

// QueryPlan retrieves a structured query plan over a local MCP session.
func QueryPlan(ctx context.Context, server Server, sql string) (_ json.RawMessage, err error) {
	if len(server.Command) == 0 || server.Command[0] == "" {
		return nil, errors.New("MCP server executable is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.Command(server.Command[0], server.Command[1:]...)
	cmd.Stderr = os.Stderr
	cmd.Env = serverEnv(os.Environ(), server.Env)
	client := mcp.NewClient(&mcp.Implementation{Name: "ipsql-mcp-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to MCP server: %w", err)
	}
	defer func() {
		if closeErr := session.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close MCP session: %w", closeErr))
		}
	}()

	if err := discoverQueryPlanTool(ctx, session); err != nil {
		return nil, err
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      queryPlanTool,
		Arguments: map[string]string{"sql": sql},
	})
	if err != nil {
		return nil, fmt.Errorf("call %s: %w", queryPlanTool, err)
	}
	if result.IsError {
		for _, content := range result.Content {
			if message, ok := content.(*mcp.TextContent); ok {
				return nil, fmt.Errorf("%s failed: %s", queryPlanTool, message.Text)
			}
		}
		return nil, fmt.Errorf("%s failed", queryPlanTool)
	}

	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("encode %s result: %w", queryPlanTool, err)
	}
	var response struct {
		Plan json.RawMessage `json:"plan"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode %s result: %w", queryPlanTool, err)
	}
	if len(response.Plan) == 0 || bytes.Equal(response.Plan, []byte("null")) {
		return nil, fmt.Errorf("%s returned no structured plan", queryPlanTool)
	}

	return response.Plan, nil
}

func discoverQueryPlanTool(ctx context.Context, session *mcp.ClientSession) error {
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list MCP tools: %w", err)
		}
		if tool.Name == queryPlanTool {
			return nil
		}
	}
	return fmt.Errorf("MCP server does not advertise %s", queryPlanTool)
}

// modelAPIKeyEnv is never passed on: the server does not need the model's key.
const modelAPIKeyEnv = "IPSQL_MODEL_API_KEY"

// serverEnv returns inherited with overrides applied, without the model API key.
func serverEnv(inherited, overrides []string) []string {
	replaced := map[string]bool{modelAPIKeyEnv: true}
	for _, variable := range overrides {
		key, _, _ := strings.Cut(variable, "=")
		replaced[key] = true
	}
	env := make([]string, 0, len(inherited)+len(overrides))
	for _, variable := range inherited {
		if key, _, _ := strings.Cut(variable, "="); !replaced[key] {
			env = append(env, variable)
		}
	}
	for _, variable := range overrides {
		if key, _, _ := strings.Cut(variable, "="); key != modelAPIKeyEnv {
			env = append(env, variable)
		}
	}
	return env
}
