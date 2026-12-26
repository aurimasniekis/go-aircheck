// Package sqlq builds the conditions of queries whose filters are optional.
package sqlq

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Querier is a database, a read pool or a transaction.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Where collects conditions that must all hold. Conditions are SQL: never
// build one from a request, pass its values as args.
type Where struct {
	conds []string
	Args  []any
}

// Add adds a condition.
func (w *Where) Add(cond string, args ...any) {
	w.conds, w.Args = append(w.conds, cond), append(w.Args, args...)
}

// In requires column to be one of ids. nil means no condition; an empty list
// matches nothing.
func In[T any](w *Where, column string, ids []T) {
	if ids == nil {
		return
	}
	if len(ids) == 0 {
		w.Add("0")
		return
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	w.Add(column+" IN (?"+strings.Repeat(", ?", len(ids)-1)+")", args...)
}

// SQL is the WHERE clause, with a space in front, or "".
func (w *Where) SQL() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

// With returns the args followed by more.
func (w *Where) With(more ...any) []any { return append(append([]any{}, w.Args...), more...) }

//nolint:gochecknoglobals // read-only
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Like is the pattern of texts containing s, for LIKE ? ESCAPE '\'.
func Like(s string) string { return "%" + likeEscaper.Replace(s) + "%" }

// Words requires column to contain every word of s, in any order.
func (w *Where) Words(column, s string) {
	for _, word := range strings.Fields(s) {
		w.Add(column+` LIKE ? ESCAPE '\'`, Like(word))
	}
}

// JSON encodes v for a JSON column. nil slices become [].
func JSON[T any](v []T) string {
	if len(v) == 0 {
		return "[]"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "[]" // only strings and numbers are stored this way
	}
	return string(b)
}

// List decodes a JSON column.
func List[T any](s string) []T {
	out := []T{}
	_ = json.Unmarshal([]byte(s), &out) // the schema checks that it is JSON
	return out
}

// Null is nil for the zero value, which is stored as NULL.
func Null[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}
