// Package pgtest provides in-memory stand-ins for pgx types, for tests.
package pgtest

import (
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Rows is an in-memory pgx.Rows. Methods the renderer does not use panic.
type Rows struct {
	pgx.Rows // nil; satisfies the methods not overridden below

	Columns []string
	Data    [][]any
	// IterErr, if set, is returned from Err once iteration ends.
	IterErr error
	// Closed reports whether Close was called.
	Closed bool

	next int
}

// NewRows returns Rows with the given column names and data.
func NewRows(columns []string, data ...[]any) *Rows {
	return &Rows{Columns: columns, Data: data}
}

func (r *Rows) FieldDescriptions() []pgconn.FieldDescription {
	fields := make([]pgconn.FieldDescription, len(r.Columns))
	for i, name := range r.Columns {
		fields[i].Name = name
	}
	return fields
}

func (r *Rows) Next() bool {
	if r.Closed || r.next >= len(r.Data) {
		return false
	}
	r.next++
	return true
}

func (r *Rows) Values() ([]any, error) {
	return r.Data[r.next-1], nil
}

func (r *Rows) Scan(dest ...any) error {
	row := r.Data[r.next-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan: %d destinations for %d columns", len(dest), len(row))
	}
	for i, value := range row {
		target, ok := dest[i].(*string)
		text, isText := value.(string)
		if !ok || !isText {
			return fmt.Errorf("scan: column %d is %T, destination is %T", i, value, dest[i])
		}
		*target = text
	}
	return nil
}

func (r *Rows) Err() error {
	if r.next >= len(r.Data) {
		return r.IterErr
	}
	return nil
}

func (r *Rows) Close() { r.Closed = true }
