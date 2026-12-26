// Package planner gets query plans from the ipsql MCP server and advice from
// the configured model.
package planner

import (
	"context"
	"encoding/json"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/mcpclient"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/model"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/pg"
)

// MCP plans queries with an MCP server executable started for each request.
type MCP struct {
	server mcpclient.Server
}

// New returns an MCP planner that runs the server executable against the
// same database as ipsql: conninfo is the connection string ipsql connected
// with, and password the password it used. Both reach the server through its
// environment, never through tool arguments, so the model cannot change them.
func New(server, conninfo, password string) MCP {
	return MCP{server: mcpclient.Server{
		Command: []string{server},
		Env: []string{
			pg.ConnInfoEnv + "=" + conninfo,
			// An empty value overrides any inherited one; the server then
			// falls back to the password file, as ipsql's own lookup does.
			"PGPASSWORD=" + password,
		},
	}}
}

// Plan returns PostgreSQL's estimated JSON plan for sql.
func (p MCP) Plan(ctx context.Context, sql string) (json.RawMessage, error) {
	return mcpclient.QueryPlan(ctx, p.server, sql)
}

// Advise asks the model to interpret the plan for sql.
func (p MCP) Advise(ctx context.Context, sql string) (string, error) {
	return model.Advise(ctx, sql, p.Plan)
}
