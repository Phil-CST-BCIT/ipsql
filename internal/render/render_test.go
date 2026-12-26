package render

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/pgtest"
)

func TestRowsExpandedRecords(t *testing.T) {
	rows := pgtest.NewRows([]string{"id", "description", "note"},
		[]any{int32(1), "first line\nsecond line", nil},
		[]any{int32(2), "short", "ok"},
	)
	var out bytes.Buffer
	if err := Rows(&out, rows, "SELECT * FROM t", "ignored"); err != nil {
		t.Fatal(err)
	}
	const want = `-[ RECORD 1 ]----
id          | 1
description | first line
            | second line
note        | NULL
-[ RECORD 2 ]----
id          | 2
description | short
note        | ok
`
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	if !rows.Closed {
		t.Fatal("Rows did not close the result set")
	}
}

func TestRowsAlignsUnicodeColumnNames(t *testing.T) {
	var out bytes.Buffer
	rows := pgtest.NewRows([]string{"é", "ab"}, []any{"x", "y"})
	if err := Rows(&out, rows, "SELECT 1", ""); err != nil {
		t.Fatal(err)
	}
	if want := "-[ RECORD 1 ]----\né  | x\nab | y\n"; out.String() != want {
		t.Fatalf("got %q; want %q", out.String(), want)
	}
}

func TestRowsEmpty(t *testing.T) {
	tests := []struct {
		name, emptyMessage, want string
	}{
		{"with message", "Did not find any relations.", "Did not find any relations.\n"},
		{"without message", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := Rows(&out, pgtest.NewRows([]string{"name"}), "SELECT name FROM t", test.emptyMessage); err != nil {
				t.Fatal(err)
			}
			if out.String() != test.want {
				t.Fatalf("got %q; want %q", out.String(), test.want)
			}
		})
	}
}

func TestRowsExplainPrintsPlanText(t *testing.T) {
	rows := pgtest.NewRows([]string{"QUERY PLAN"},
		[]any{"Seq Scan on t  (cost=0.00..35.50 rows=2550 width=4)"},
		[]any{"  Filter: (id > 1)"},
	)
	var out bytes.Buffer
	if err := Rows(&out, rows, "/* hint */ explain SELECT * FROM t WHERE id > 1", ""); err != nil {
		t.Fatal(err)
	}
	const want = "QUERY PLAN\n----------\nSeq Scan on t  (cost=0.00..35.50 rows=2550 width=4)\n  Filter: (id > 1)\n"
	if out.String() != want {
		t.Fatalf("got %q; want %q", out.String(), want)
	}
}

func TestRowsMultiColumnExplainUsesRecords(t *testing.T) {
	// Only a single-column EXPLAIN result is treated as plan text.
	var out bytes.Buffer
	rows := pgtest.NewRows([]string{"a", "b"}, []any{"1", "2"})
	if err := Rows(&out, rows, "EXPLAIN SELECT 1", ""); err != nil {
		t.Fatal(err)
	}
	if want := "-[ RECORD 1 ]----\na | 1\nb | 2\n"; out.String() != want {
		t.Fatalf("got %q; want %q", out.String(), want)
	}
}

func TestRowsReturnsIterationError(t *testing.T) {
	iterErr := errors.New("connection reset")
	for _, sql := range []string{"SELECT 1", "EXPLAIN SELECT 1"} {
		rows := pgtest.NewRows([]string{"QUERY PLAN"}, []any{"x"})
		rows.IterErr = iterErr
		if err := Rows(&bytes.Buffer{}, rows, sql, "empty"); !errors.Is(err, iterErr) {
			t.Fatalf("Rows(%q) error = %v; want %v", sql, err, iterErr)
		}
		if !rows.Closed {
			t.Fatalf("Rows(%q) did not close the result set on error", sql)
		}
	}
}

func TestIsExplain(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{"EXPLAIN SELECT 1", true},
		{"explain(analyze) select 1", true},
		{"\t\n  Explain\nSELECT 1", true},
		{"EXPLAIN/* c */SELECT 1", true},
		{"EXPLAIN-- c\nSELECT 1", true},
		{"-- leading comment\nEXPLAIN SELECT 1", true},
		{"/* outer /* nested */ still outer */ EXPLAIN SELECT 1", true},
		{"/**/EXPLAIN SELECT 1", true},
		{"", false},
		{"EXPLAIN", false},
		{"EXPLAINED SELECT 1", false},
		{"SELECT 'EXPLAIN SELECT 1'", false},
		{"-- EXPLAIN SELECT 1", false},
		{"/* EXPLAIN SELECT 1", false},
		{"/* outer /* nested */ EXPLAIN SELECT 1", false},
		{"WITH x AS (SELECT 1) SELECT * FROM x", false},
	}
	for _, test := range tests {
		t.Run(test.sql, func(t *testing.T) {
			if got := IsExplain(test.sql); got != test.want {
				t.Fatalf("IsExplain(%q) = %t; want %t", test.sql, got, test.want)
			}
		})
	}
}
