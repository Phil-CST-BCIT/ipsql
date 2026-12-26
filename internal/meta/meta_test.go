package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/pgtest"
	"github.com/jackc/pgx/v5"
)

type queryCall struct {
	sql  string
	args []any
}

type fakeDB struct {
	calls []queryCall
	rows  *pgtest.Rows
	err   error
}

func (db *fakeDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	db.calls = append(db.calls, queryCall{sql, args})
	if db.err != nil {
		return nil, db.err
	}
	if db.rows == nil {
		return pgtest.NewRows([]string{"name"}), nil
	}
	return db.rows, nil
}

type fakePlanner struct {
	plan   json.RawMessage
	advice string
	err    error
	calls  []string
}

func (p *fakePlanner) Plan(_ context.Context, sql string) (json.RawMessage, error) {
	p.calls = append(p.calls, "plan:"+sql)
	return p.plan, p.err
}

func (p *fakePlanner) Advise(_ context.Context, sql string) (string, error) {
	p.calls = append(p.calls, "advise:"+sql)
	return p.advice, p.err
}

func newCommands(db *fakeDB, planner *fakePlanner) (*Commands, *bytes.Buffer) {
	var out bytes.Buffer
	return New(db, planner, &out), &out
}

func TestRunUsageErrors(t *testing.T) {
	tests := []struct {
		input, wantErr string
	}{
		{`\advise`, `usage: \advise`},
		{"\\advise   \t", `usage: \advise`},
		{`\plan`, `usage: \plan`},
		{`\dt users`, `usage: \dt`},
		{`\l postgres`, `usage: \l`},
		{`\x`, `unknown meta-command "\\x"`},
		{`\planx SELECT 1`, `unknown meta-command "\\planx"`},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			db, planner := &fakeDB{}, &fakePlanner{}
			commands, _ := newCommands(db, planner)
			err := commands.Run(context.Background(), test.input)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("Run(%q) = %v; want error containing %q", test.input, err, test.wantErr)
			}
			if len(db.calls) != 0 || len(planner.calls) != 0 {
				t.Fatalf("Run(%q) used the database or planner on a usage error", test.input)
			}
		})
	}
}

func TestRunCatalogCommands(t *testing.T) {
	tests := []struct {
		input    string
		wantSQL  string
		wantArgs []any
	}{
		{`\dt`, listRelationsSQL, []any{true}},
		{`\d`, listRelationsSQL, []any{false}},
		{`\d   public.users `, describeSQL, []any{"public.users"}},
		{`\l`, listDatabasesSQL, nil},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			db := &fakeDB{}
			commands, _ := newCommands(db, &fakePlanner{})
			if err := commands.Run(context.Background(), test.input); err != nil {
				t.Fatal(err)
			}
			if len(db.calls) != 1 || db.calls[0].sql != test.wantSQL || !slices.Equal(db.calls[0].args, test.wantArgs) {
				t.Fatalf("Run(%q) queried %+v; want args %v", test.input, db.calls, test.wantArgs)
			}
		})
	}
}

func TestEmptyRelationMessage(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{`\dt`, emptyRelations + "\n"},
		{`\d`, emptyRelations + "\n"},
		{`\d missing`, emptyRelations + "\n"},
		{`\l`, ""},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			commands, out := newCommands(&fakeDB{}, &fakePlanner{})
			if err := commands.Run(context.Background(), test.input); err != nil {
				t.Fatal(err)
			}
			if out.String() != test.want {
				t.Fatalf("output %q; want %q", out.String(), test.want)
			}
		})
	}
}

func TestQueryRendersRows(t *testing.T) {
	db := &fakeDB{rows: pgtest.NewRows([]string{"n"}, []any{int64(7)})}
	commands, out := newCommands(db, &fakePlanner{})
	if err := commands.Query(context.Background(), "SELECT 7 AS n;"); err != nil {
		t.Fatal(err)
	}
	if want := "-[ RECORD 1 ]----\nn | 7\n"; out.String() != want {
		t.Fatalf("output %q; want %q", out.String(), want)
	}
	if len(db.calls) != 1 || db.calls[0].sql != "SELECT 7 AS n;" || len(db.calls[0].args) != 0 {
		t.Fatalf("unexpected queries %+v", db.calls)
	}
}

func TestQueryError(t *testing.T) {
	queryErr := errors.New(`relation "t" does not exist`)
	commands, out := newCommands(&fakeDB{err: queryErr}, &fakePlanner{})
	if err := commands.Query(context.Background(), "SELECT * FROM t"); !errors.Is(err, queryErr) {
		t.Fatalf("Query error = %v; want %v", err, queryErr)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestPlanIndentsJSON(t *testing.T) {
	planner := &fakePlanner{plan: json.RawMessage(`[{"Plan":{"Node Type":"Result"}}]`)}
	commands, out := newCommands(&fakeDB{}, planner)
	if err := commands.Run(context.Background(), `\plan  SELECT 1`); err != nil {
		t.Fatal(err)
	}
	const want = "[\n  {\n    \"Plan\": {\n      \"Node Type\": \"Result\"\n    }\n  }\n]\n"
	if out.String() != want {
		t.Fatalf("output %q; want %q", out.String(), want)
	}
	if !slices.Equal(planner.calls, []string{"plan:SELECT 1"}) {
		t.Fatalf("planner calls %v", planner.calls)
	}
}

func TestPlanRejectsInvalidJSON(t *testing.T) {
	commands, out := newCommands(&fakeDB{}, &fakePlanner{plan: json.RawMessage(`{oops`)})
	if err := commands.Run(context.Background(), `\plan SELECT 1`); err == nil {
		t.Fatal("expected a format error")
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output %q", out.String())
	}
}

func TestAdvise(t *testing.T) {
	planner := &fakePlanner{advice: "Add an index on t(id)."}
	commands, out := newCommands(&fakeDB{}, planner)
	if err := commands.Run(context.Background(), "\\advise\tSELECT * FROM t WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Add an index on t(id).\n" {
		t.Fatalf("output %q", out.String())
	}
	if !slices.Equal(planner.calls, []string{"advise:SELECT * FROM t WHERE id = 1"}) {
		t.Fatalf("planner calls %v", planner.calls)
	}
}

func TestPlannerErrors(t *testing.T) {
	planErr := errors.New("MCP server does not advertise get_query_plan")
	for _, input := range []string{`\plan SELECT 1`, `\advise SELECT 1`} {
		commands, out := newCommands(&fakeDB{}, &fakePlanner{err: planErr})
		if err := commands.Run(context.Background(), input); !errors.Is(err, planErr) {
			t.Fatalf("Run(%q) error = %v; want %v", input, err, planErr)
		}
		if out.Len() != 0 {
			t.Fatalf("Run(%q) wrote %q on error", input, out.String())
		}
	}
}
