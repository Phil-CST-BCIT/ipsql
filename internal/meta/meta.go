// Package meta runs SQL and backslash meta-commands such as \dt and \plan.
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/render"
	"github.com/jackc/pgx/v5"
)

// Querier runs SQL. *pgx.Conn satisfies it.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Planner gets query plans and model advice for \plan and \advise.
type Planner interface {
	Plan(ctx context.Context, sql string) (json.RawMessage, error)
	Advise(ctx context.Context, sql string) (string, error)
}

// Commands runs user input against a database and writes results to out.
type Commands struct {
	db      Querier
	planner Planner
	out     io.Writer
}

// New returns Commands that query db, plan with planner, and write to out.
func New(db Querier, planner Planner, out io.Writer) *Commands {
	return &Commands{db: db, planner: planner, out: out}
}

type handler func(c *Commands, ctx context.Context, argument string) error

var handlers = map[string]handler{
	`\advise`: (*Commands).advise,
	`\plan`:   (*Commands).plan,
	`\d`:      (*Commands).describe,
	`\dt`:     (*Commands).listTables,
	`\l`:      (*Commands).listDatabases,
}

const emptyRelations = "Did not find any relations."

const (
	describeSQL = `
        SELECT attname AS column_name,
               pg_catalog.format_type(atttypid, atttypmod) AS data_type,
               NOT attnotnull AS nullable
        FROM pg_catalog.pg_attribute
        WHERE attrelid = pg_catalog.to_regclass($1)
          AND attnum > 0
          AND NOT attisdropped
        ORDER BY attnum
    `
	// $1 limits the list to tables when true.
	listRelationsSQL = `
        SELECT n.nspname AS schema,
               c.relname AS name,
               pg_catalog.pg_get_userbyid(c.relowner) AS owner
        FROM pg_catalog.pg_class AS c
        JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
        WHERE c.relkind IN ('r', 'p', 'v', 'm', 'S')
          AND (NOT $1 OR c.relkind IN ('r', 'p'))
          AND n.nspname NOT IN ('pg_catalog', 'information_schema')
          AND pg_catalog.pg_table_is_visible(c.oid)
        ORDER BY n.nspname, c.relname
    `
	listDatabasesSQL = `
        SELECT datname AS name,
               pg_catalog.pg_get_userbyid(datdba) AS owner,
               pg_catalog.pg_encoding_to_char(encoding) AS encoding
        FROM pg_catalog.pg_database
        ORDER BY datname
    `
)

// Query runs sql and writes its result.
func (c *Commands) Query(ctx context.Context, sql string) error {
	return c.query(ctx, "", sql)
}

// Run runs a meta-command line such as `\d users`.
func (c *Commands) Run(ctx context.Context, input string) error {
	command, argument := input, ""
	if separator := strings.IndexFunc(input, unicode.IsSpace); separator >= 0 {
		command, argument = input[:separator], strings.TrimSpace(input[separator:])
	}
	run, ok := handlers[command]
	if !ok {
		return fmt.Errorf("unknown meta-command %q", command)
	}
	return run(c, ctx, argument)
}

func (c *Commands) advise(ctx context.Context, sql string) error {
	if sql == "" {
		return fmt.Errorf(`usage: \advise SELECT ...`)
	}
	ctx, stop := interruptible(ctx)
	defer stop()
	advice, err := c.planner.Advise(ctx, sql)
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, advice)
	return nil
}

func (c *Commands) plan(ctx context.Context, sql string) error {
	if sql == "" {
		return fmt.Errorf(`usage: \plan SELECT ...`)
	}
	ctx, stop := interruptible(ctx)
	defer stop()
	plan, err := c.planner.Plan(ctx, sql)
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, plan, "", "  "); err != nil {
		return fmt.Errorf("format plan: %w", err)
	}
	indented.WriteByte('\n')
	_, err = indented.WriteTo(c.out)
	return err
}

// describe lists a relation's columns, or every visible relation without an argument.
func (c *Commands) describe(ctx context.Context, relation string) error {
	if relation == "" {
		return c.query(ctx, emptyRelations, listRelationsSQL, false)
	}
	return c.query(ctx, emptyRelations, describeSQL, relation)
}

func (c *Commands) listTables(ctx context.Context, argument string) error {
	if argument != "" {
		return fmt.Errorf(`usage: \dt`)
	}
	return c.query(ctx, emptyRelations, listRelationsSQL, true)
}

func (c *Commands) listDatabases(ctx context.Context, argument string) error {
	if argument != "" {
		return fmt.Errorf(`usage: \l`)
	}
	return c.query(ctx, "", listDatabasesSQL)
}

func (c *Commands) query(ctx context.Context, emptyMessage, sql string, args ...any) error {
	rows, err := c.db.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	return render.Rows(c.out, rows, sql, emptyMessage)
}

// interruptible cancels ctx on Ctrl-C, so a slow model or MCP call can be
// abandoned without leaving the shell.
func interruptible(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt)
}
