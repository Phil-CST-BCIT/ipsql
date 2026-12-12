// Package render formats query results for the terminal.
package render

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Rows writes rows to w and closes them. sql is the statement that produced
// the rows: a single-column EXPLAIN result is printed as plain plan text, and
// anything else as expanded records. emptyMessage, if set, is printed when
// there are no rows.
func Rows(w io.Writer, rows pgx.Rows, sql, emptyMessage string) error {
	defer rows.Close()

	fields := rows.FieldDescriptions()
	if len(fields) == 1 && IsExplain(sql) {
		return planText(w, rows, fields[0].Name)
	}

	nameWidth := 0
	for _, field := range fields {
		nameWidth = max(nameWidth, utf8.RuneCountInString(field.Name))
	}

	record := 0
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return err
		}

		record++
		fmt.Fprintf(w, "-[ RECORD %d ]----\n", record)

		for i, value := range values {
			cell := "NULL"
			if value != nil {
				cell = fmt.Sprint(value)
			}

			// Keep multiline values aligned under the value column.
			lines := strings.Split(cell, "\n")
			fmt.Fprintf(w, "%-*s | %s\n", nameWidth, fields[i].Name, lines[0])
			for _, line := range lines[1:] {
				fmt.Fprintf(w, "%-*s | %s\n", nameWidth, "", line)
			}
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}
	if record == 0 && emptyMessage != "" {
		fmt.Fprintln(w, emptyMessage)
	}
	return nil
}

func planText(w io.Writer, rows pgx.Rows, header string) error {
	fmt.Fprintln(w, header)
	fmt.Fprintln(w, strings.Repeat("-", utf8.RuneCountInString(header)))
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		fmt.Fprintln(w, line)
	}
	return rows.Err()
}

// IsExplain reports whether sql starts with the EXPLAIN keyword, skipping
// leading whitespace and (nested) comments.
func IsExplain(sql string) bool {
	for {
		sql = strings.TrimLeftFunc(sql, unicode.IsSpace)
		switch {
		case strings.HasPrefix(sql, "--"):
			_, rest, found := strings.Cut(sql, "\n")
			if !found {
				return false
			}
			sql = rest
		case strings.HasPrefix(sql, "/*"):
			sql = sql[2:]
			depth := 1
			for depth > 0 && len(sql) >= 2 {
				switch sql[:2] {
				case "/*":
					depth++
					sql = sql[2:]
				case "*/":
					depth--
					sql = sql[2:]
				default:
					sql = sql[1:]
				}
			}
			if depth > 0 {
				return false
			}
		default:
			const keyword = "EXPLAIN"
			if len(sql) <= len(keyword) || !strings.EqualFold(sql[:len(keyword)], keyword) {
				return false
			}
			rest := sql[len(keyword):]
			next, _ := utf8.DecodeRuneInString(rest)
			return unicode.IsSpace(next) || next == '(' ||
				strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "--")
		}
	}
}
