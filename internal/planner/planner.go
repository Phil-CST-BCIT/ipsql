// Package planner gets query plans from the ipsql MCP server and advice from
// the configured model.
package planner

import (
	"context"
	"encoding/json"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/mcpclient"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/model"
)

// MCP plans queries with an MCP server executable started for each request.
type MCP struct {
	server []string
}

// New returns an MCP planner that runs the server executable.
func New(server string) MCP {
	return MCP{server: []string{server}}
}

// Plan returns PostgreSQL's estimated JSON plan for sql.
func (p MCP) Plan(ctx context.Context, sql string) (json.RawMessage, error) {
	return mcpclient.QueryPlan(ctx, p.server, sql)
}

// Advise asks the model to interpret the plan for sql.
func (p MCP) Advise(ctx context.Context, sql string) (string, error) {
	return model.Advise(ctx, sql, p.Plan)
}
