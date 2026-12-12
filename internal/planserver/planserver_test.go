package planserver

import "testing"

func TestEstimatedPlanSQLValidation(t *testing.T) {
	tests := []struct {
		sql   string
		valid bool
	}{
		{"/* plan */ SELECT ';' AS value;", true},
		{"WITH x AS (SELECT 1) SELECT * FROM x", true},
		{"SELECT 1 UNION ALL SELECT 2", true},
		{"EXPLAIN(ANALYZE) SELECT * FROM name_basics LIMIT 1;", true},
		{"EXPLAIN (ANALYZE) UPDATE t SET x = 1", false},
		{"EXPLAIN SELECT * FROM t FOR UPDATE", false},
		{"EXPLAIN SELECT 1; SELECT 2", false},
		{"", false},
		{"SELECT (", false},
		{"SELECT 1; SELECT 2", false},
		{"UPDATE t SET x = 1", false},
		{"SELECT 1 INTO t", false},
		{"SELECT * FROM (SELECT * FROM t FOR UPDATE) AS locked", false},
		{"WITH x AS (DELETE FROM t RETURNING *) SELECT * FROM x", false},
		{"WITH x AS (INSERT INTO t VALUES (1) RETURNING *) SELECT * FROM x", false},
		{"WITH a AS (SELECT 1), b AS (UPDATE t SET x = 1 RETURNING *) SELECT * FROM a", false},
		{"SELECT * FROM t WHERE id IN (SELECT id FROM u FOR SHARE)", false},
		{"SELECT 1 UNION SELECT * FROM t FOR NO KEY UPDATE", false},
		{"SELECT * FROM t FOR KEY SHARE", false},
		{"CREATE TABLE t AS SELECT 1", false},
		{"EXPLAIN CREATE TABLE t AS SELECT 1", false},
		{"EXPLAIN ANALYZE SELECT 1 INTO t", false},
		{"EXPLAIN VERBOSE SELECT 1", true},
		{"; ; SELECT 1", true},
		{"-- comment\nSELECT 1", true},
		{"VALUES (1), (2)", true},
		// The parser does not accept the British spelling; this must keep failing closed.
		{"EXPLAIN ANALYSE SELECT 1", false},
	}
	for _, test := range tests {
		t.Run(test.sql, func(t *testing.T) {
			if _, err := estimatedPlanSQL(test.sql); (err == nil) != test.valid {
				t.Fatalf("estimatedPlanSQL() = %v, want valid = %t", err, test.valid)
			}
		})
	}
}

func TestEstimatedPlanSQLUnwrapsExplain(t *testing.T) {
	const query = "(SELECT '(' AS value);"
	for _, prefix := range []string{
		"EXPLAIN ",
		"EXPLAIN ANALYZE VERBOSE ",
		"/* tuning */ explain(analyze, format text) ",
		"EXPLAIN VERBOSE ",
		"; EXPLAIN (ANALYZE, BUFFERS, FORMAT YAML)\n",
		"/* é */ EXPLAIN /* (ignored) */ ",
	} {
		got, err := estimatedPlanSQL(prefix + query)
		if want := "EXPLAIN (FORMAT JSON) " + query; err != nil || got != want {
			t.Errorf("estimatedPlanSQL(%q) = %q, %v; want %q", prefix+query, got, err, want)
		}
	}
}
