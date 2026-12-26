package planner

import (
	"slices"
	"testing"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/pg"
)

func TestNewPassesSessionConnection(t *testing.T) {
	conninfo := pg.ConnString("db.internal", "app", "alice", 6543)
	p := New("/opt/ipsql-mcp", conninfo, "s3cret")
	if !slices.Equal(p.server.Command, []string{"/opt/ipsql-mcp"}) {
		t.Fatalf("command = %q", p.server.Command)
	}
	want := []string{pg.ConnInfoEnv + "=" + conninfo, "PGPASSWORD=s3cret"}
	if !slices.Equal(p.server.Env, want) {
		t.Fatalf("env = %q; want %q", p.server.Env, want)
	}
}

func TestNewOverridesInheritedPasswordWhenEmpty(t *testing.T) {
	// An empty password must still replace any inherited PGPASSWORD, so the
	// server falls back to the password file instead of another credential.
	p := New("ipsql-mcp", pg.ConnString("localhost", "app", "alice", 5432), "")
	if !slices.Contains(p.server.Env, "PGPASSWORD=") {
		t.Fatalf("env = %q; want an empty PGPASSWORD override", p.server.Env)
	}
}
