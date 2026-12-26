package config

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	flag "github.com/spf13/pflag"
)

func TestParseValid(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want PgCfg
	}{
		{
			name: "defaults",
			args: []string{"-d", "app", "-U", "bob"},
			want: PgCfg{Host: "localhost", Port: 5432, Dbname: "app", Username: "bob", MCPServer: "ipsql-mcp"},
		},
		{
			name: "short flags override -h as host",
			args: []string{"-h", "db.internal", "-p", "6543", "-d", "app", "-U", "bob"},
			want: PgCfg{Host: "db.internal", Port: 6543, Dbname: "app", Username: "bob", MCPServer: "ipsql-mcp"},
		},
		{
			name: "long flags",
			args: []string{"--host=db", "--port=1", "--dbname=app", "--username=bob", "--mcp-server", "/opt/mcp"},
			want: PgCfg{Host: "db", Port: 1, Dbname: "app", Username: "bob", MCPServer: "/opt/mcp"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := parse("ipsql", test.args, &out)
			if err != nil || got != test.want {
				t.Fatalf("parse(%q) = %+v, %v; want %+v (output %q)", test.args, got, err, test.want, out.String())
			}
			if out.Len() != 0 {
				t.Fatalf("unexpected output: %q", out.String())
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantOutput string
	}{
		{"missing dbname", []string{"-U", "bob"}, "--dbname flag is required"},
		{"missing username", []string{"-d", "app"}, "--username flag is required"},
		{"-h without value", []string{"-d", "app", "-U", "bob", "-h"}, "flag needs an argument"},
		{"non-numeric port", []string{"-d", "app", "-U", "bob", "-p", "abc"}, "invalid argument"},
		{"unknown flag", []string{"-d", "app", "-U", "bob", "--nope"}, "unknown flag"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if _, err := parse("ipsql", test.args, &out); err == nil || errors.Is(err, flag.ErrHelp) {
				t.Fatalf("parse(%q) error = %v; want a usage error", test.args, err)
			}
			if !strings.Contains(out.String(), test.wantOutput) {
				t.Fatalf("output %q does not contain %q", out.String(), test.wantOutput)
			}
		})
	}
}

func TestParseHelp(t *testing.T) {
	var out bytes.Buffer
	_, err := parse("ipsql", []string{"--help"}, &out)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parse(--help) error = %v; want flag.ErrHelp", err)
	}
	if !strings.HasPrefix(out.String(), "Usage of ipsql:\n") || !strings.Contains(out.String(), "--dbname") {
		t.Fatalf("unexpected help output: %q", out.String())
	}
}
