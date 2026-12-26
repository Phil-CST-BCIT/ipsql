// Package planserver implements the ipsql-mcp server: an MCP tool that returns
// PostgreSQL's estimated plan for a single read-only SELECT.
package planserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/pg"
	"github.com/bytebase/pgparser/nodes"
	"github.com/bytebase/pgparser/parser"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type planInput struct {
	SQL string `json:"sql" jsonschema:"One read-only PostgreSQL SELECT statement, optionally wrapped in EXPLAIN"`
}

type planOutput struct {
	Plan []json.RawMessage `json:"plan" jsonschema:"The JSON plan returned by PostgreSQL"`
}

// Serve runs the MCP server over stdin and stdout until ctx is done or the
// client disconnects. It connects with PostgreSQL's standard environment
// variables and password file, and never prompts.
func Serve(ctx context.Context) error {
	config, err := connConfig()
	if err != nil {
		return err
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "ipsql-mcp", Version: "0.1.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_query_plan",
		Description: "Return PostgreSQL's estimated JSON plan for a single read-only SELECT, optionally wrapped in EXPLAIN. Supplied EXPLAIN options are ignored.",
		OutputSchema: json.RawMessage(`{
			"type": "object",
			"required": ["plan"],
			"properties": {"plan": {"type": "array", "items": {"type": "object"}}}
		}`),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input planInput) (*mcp.CallToolResult, planOutput, error) {
		plan, err := getQueryPlan(ctx, config, input.SQL)
		return nil, planOutput{Plan: plan}, err
	})
	return server.Run(ctx, &mcp.StdioTransport{})
}

// connConfig reads the connection ipsql passes in pg.ConnInfoEnv, so plans
// come from the database the user connected to. Its settings override PG*
// environment variables; the password comes from PGPASSWORD or the password
// file. Run standalone without it, the server uses the PG* environment alone.
// It never prompts.
func connConfig() (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig(os.Getenv(pg.ConnInfoEnv))
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	config.RuntimeParams["standard_conforming_strings"] = "on"
	config.RuntimeParams["statement_timeout"] = "10s"
	config.DefaultQueryExecMode = pgx.QueryExecModeExec
	return config, nil
}

func getQueryPlan(ctx context.Context, config *pgx.ConnConfig, sql string) ([]json.RawMessage, error) {
	statement, err := estimatedPlanSQL(sql)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, config.Copy())
	if err != nil {
		return nil, errors.New("could not connect to PostgreSQL; check the server's connection settings")
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		conn.Close(closeCtx)
	}()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin read-only transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var rawPlan []byte
	if err := tx.QueryRow(ctx, statement).Scan(&rawPlan); err != nil {
		return nil, fmt.Errorf("explain query: %w", err)
	}
	var plan []json.RawMessage
	if err := json.Unmarshal(rawPlan, &plan); err != nil {
		return nil, fmt.Errorf("decode PostgreSQL plan: %w", err)
	}
	return plan, nil
}

func estimatedPlanSQL(sql string) (string, error) {
	statements, err := parser.Parse(sql)
	if err != nil {
		return "", fmt.Errorf("parse SQL: %w", err)
	}
	if statements.Len() != 1 {
		return "", errors.New("expected one read-only SELECT statement")
	}
	statement := statements.Items[0]
	explain, wrapped := statement.(*nodes.ExplainStmt)
	if wrapped {
		statement = explain.Query
	}
	query, ok := statement.(*nodes.SelectStmt)
	if !ok || !readOnlyTree(reflect.ValueOf(query)) {
		return "", errors.New("expected one read-only SELECT statement without writes or row locks")
	}

	lexer := parser.NewLexer(sql)
	token := lexer.NextToken()
	for token.Type == ';' {
		token = lexer.NextToken()
	}
	if wrapped {
		// The parser has already validated the wrapper. Use token offsets to
		// keep the original query text, including quoted strings and subqueries.
		token = lexer.NextToken()
		if token.Type == '(' && explain.Options.Len() > 0 {
			for token.Type != ')' && token.Type != 0 && lexer.Err == nil {
				token = lexer.NextToken()
			}
			if token.Type == ')' {
				token = lexer.NextToken()
			}
		} else {
			for token.Type == parser.ANALYZE || token.Type == parser.VERBOSE {
				token = lexer.NextToken()
			}
		}
	}
	if token.Type == 0 || lexer.Err != nil {
		return "", errors.New("could not locate SELECT statement")
	}
	return "EXPLAIN (FORMAT JSON) " + sql[token.Loc:], nil
}

// Walk the parser's tree so the same checks apply inside subqueries and CTEs.
func readOnlyTree(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return true
		}
		switch node := value.Interface().(type) {
		case *nodes.SelectStmt:
			if node.IntoClause != nil || node.LockingClause.Len() != 0 {
				return false
			}
		case *nodes.CommonTableExpr:
			if _, ok := node.Ctequery.(*nodes.SelectStmt); !ok {
				return false
			}
		}
		return readOnlyTree(value.Elem())
	case reflect.Struct:
		for _, field := range value.Fields() {
			if field.CanInterface() && !readOnlyTree(field) {
				return false
			}
		}
	case reflect.Slice:
		for _, item := range value.Seq2() {
			if !readOnlyTree(item) {
				return false
			}
		}
	}
	return true
}
