package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeServerEnv makes the test binary act as an MCP server instead of running tests.
const fakeServerEnv = "IPSQL_TEST_FAKE_MCP_SERVER"

type fakeInput struct {
	SQL string `json:"sql"`
}

type fakePlan struct {
	Plan any `json:"plan"`
}

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeServerEnv); mode != "" {
		if err := runFakeServer(mode); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runFakeServer(mode string) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "0"}, nil)
	name := queryPlanTool
	if mode == "missing-tool" {
		name = "something_else"
	}
	mcp.AddTool(server, &mcp.Tool{Name: name}, func(_ context.Context, _ *mcp.CallToolRequest, in fakeInput) (*mcp.CallToolResult, fakePlan, error) {
		switch mode {
		case "tool-error":
			return nil, fakePlan{}, errors.New("explain query: relation \"t\" does not exist")
		case "no-plan":
			return nil, fakePlan{}, nil
		}
		_, sawKey := os.LookupEnv("IPSQL_MODEL_API_KEY")
		return nil, fakePlan{Plan: []map[string]any{{
			"sql": in.SQL, "sawKey": sawKey,
			"database": os.Getenv("PGDATABASE"), "inherited": os.Getenv("IPSQL_TEST_INHERITED"),
		}}}, nil
	})
	return server.Run(context.Background(), &mcp.StdioTransport{})
}

func fakeServer(t *testing.T, mode string) Server {
	t.Helper()
	t.Setenv(fakeServerEnv, mode)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Server{Command: []string{executable}}
}

func TestQueryPlan(t *testing.T) {
	t.Setenv("IPSQL_MODEL_API_KEY", "secret")
	t.Setenv("IPSQL_MODEL_API_KEY_HINT", "kept")
	plan, err := QueryPlan(context.Background(), fakeServer(t, "ok"), "SELECT 1")
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		SQL    string `json:"sql"`
		SawKey bool   `json:"sawKey"`
	}
	if err := json.Unmarshal(plan, &got); err != nil {
		t.Fatalf("decode plan %s: %v", plan, err)
	}
	if len(got) != 1 || got[0].SQL != "SELECT 1" {
		t.Fatalf("unexpected plan %s", plan)
	}
	if got[0].SawKey {
		t.Fatal("IPSQL_MODEL_API_KEY was passed to the MCP server process")
	}
}

func TestQueryPlanEnvOverrides(t *testing.T) {
	t.Setenv("PGDATABASE", "inherited_db")
	t.Setenv("IPSQL_TEST_INHERITED", "kept")
	t.Setenv("IPSQL_MODEL_API_KEY", "secret")
	server := fakeServer(t, "ok")
	// An override cannot reintroduce the model API key either.
	server.Env = []string{"PGDATABASE=session_db", "IPSQL_MODEL_API_KEY=secret"}
	plan, err := QueryPlan(context.Background(), server, "SELECT 1")
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Database  string `json:"database"`
		Inherited string `json:"inherited"`
		SawKey    bool   `json:"sawKey"`
	}
	if err := json.Unmarshal(plan, &got); err != nil {
		t.Fatalf("decode plan %s: %v", plan, err)
	}
	if len(got) != 1 || got[0].Database != "session_db" || got[0].Inherited != "kept" || got[0].SawKey {
		t.Fatalf("server saw %+v; want database=session_db, inherited=kept, no API key", got)
	}
}

func TestServerEnv(t *testing.T) {
	got := serverEnv(
		[]string{"PATH=/bin", "PGHOST=other", "IPSQL_MODEL_API_KEY=k", "IPSQL_MODEL_API_KEY_HINT=h", "PGPASSWORD=old"},
		[]string{"PGHOST=db", "IPSQL_MODEL_API_KEY=k2", "PGPASSWORD="},
	)
	want := []string{"PATH=/bin", "IPSQL_MODEL_API_KEY_HINT=h", "PGHOST=db", "PGPASSWORD="}
	if !slices.Equal(got, want) {
		t.Fatalf("serverEnv = %q; want %q", got, want)
	}
}

func TestWriteQueryPlanIndents(t *testing.T) {
	var out bytes.Buffer
	if err := WriteQueryPlan(context.Background(), fakeServer(t, "ok"), "SELECT 1", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "[\n  {\n") || !strings.HasSuffix(out.String(), "]\n") {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestQueryPlanErrors(t *testing.T) {
	tests := []struct {
		name    string
		server  func(t *testing.T) Server
		wantErr string
	}{
		{"no server", func(*testing.T) Server { return Server{} }, "executable is required"},
		{"empty server", func(*testing.T) Server { return Server{Command: []string{""}} }, "executable is required"},
		{"missing executable", func(*testing.T) Server { return Server{Command: []string{"/nonexistent/ipsql-mcp"}} }, "connect to MCP server"},
		{"tool not advertised", func(t *testing.T) Server { return fakeServer(t, "missing-tool") }, "does not advertise get_query_plan"},
		{"tool error", func(t *testing.T) Server { return fakeServer(t, "tool-error") }, `relation "t" does not exist`},
		{"no plan", func(t *testing.T) Server { return fakeServer(t, "no-plan") }, "returned no structured plan"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := QueryPlan(context.Background(), test.server(t), "SELECT 1")
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("QueryPlan error = %v; want it to contain %q", err, test.wantErr)
			}
		})
	}
}
