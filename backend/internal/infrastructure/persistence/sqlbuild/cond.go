package sqlbuild

import (
	"fmt"
	"strings"
)

// Cond is a WHERE condition. Build it with the functions below.
type Cond interface {
	build(b *Builder) (sql string, args []any, err error)
}

type compare struct {
	col, op string
	val     any
}

func (c compare) build(b *Builder) (string, []any, error) {
	q, err := b.column(c.col)
	if err != nil {
		return "", nil, err
	}
	if c.val == nil {
		return "", nil, fmt.Errorf("sqlbuild: nil value for %q (use IsNull / NotNull)", c.col)
	}
	return q + " " + c.op + " ?", []any{c.val}, nil
}

func Eq(col string, v any) Cond    { return compare{col, "=", v} }
func NotEq(col string, v any) Cond { return compare{col, "<>", v} }
func Gt(col string, v any) Cond    { return compare{col, ">", v} }
func Gte(col string, v any) Cond   { return compare{col, ">=", v} }
func Lt(col string, v any) Cond    { return compare{col, "<", v} }
func Lte(col string, v any) Cond   { return compare{col, "<=", v} }

// Like matches an SQL pattern. Case sensitivity depends on the engine and collation.
func Like(col, pattern string) Cond { return compare{col, "LIKE", pattern} }

type null struct {
	col string
	not bool
}

func (c null) build(b *Builder) (string, []any, error) {
	q, err := b.column(c.col)
	if err != nil {
		return "", nil, err
	}
	if c.not {
		return q + " IS NOT NULL", nil, nil
	}
	return q + " IS NULL", nil, nil
}

func IsNull(col string) Cond  { return null{col: col} }
func NotNull(col string) Cond { return null{col: col, not: true} }

type in struct {
	col  string
	vals []any
}

func (c in) build(b *Builder) (string, []any, error) {
	q, err := b.column(c.col)
	if err != nil {
		return "", nil, err
	}
	if len(c.vals) == 0 {
		return "1 = 0", nil, nil // "IN ()" is a syntax error; an empty set matches nothing
	}
	return q + " IN (" + placeholders(len(c.vals)) + ")", c.vals, nil
}

// In matches any of the values (none for an empty list).
func In[V any](col string, vals ...V) Cond {
	a := make([]any, len(vals))
	for i, v := range vals {
		a[i] = v
	}
	return in{col, a}
}

type group struct {
	op    string
	conds []Cond
}

func (g group) build(b *Builder) (string, []any, error) {
	if len(g.conds) == 0 {
		return "", nil, fmt.Errorf("sqlbuild: empty %s group", strings.TrimSpace(g.op))
	}
	parts := make([]string, len(g.conds))
	var args []any
	for i, c := range g.conds {
		s, a, err := c.build(b)
		if err != nil {
			return "", nil, err
		}
		parts[i], args = s, append(args, a...)
	}
	return "(" + strings.Join(parts, g.op) + ")", args, nil
}

func And(c ...Cond) Cond { return group{" AND ", c} }
func Or(c ...Cond) Cond  { return group{" OR ", c} }

// Order is one ORDER BY term.
type Order struct {
	Column     string
	Descending bool
}

func Asc(col string) Order  { return Order{Column: col} }
func Desc(col string) Order { return Order{Column: col, Descending: true} }

// ListOptions filters, sorts and limits a SELECT. The conditions in Where are combined with AND.
type ListOptions struct {
	Where         []Cond
	OrderBy       []Order
	Limit, Offset int // 0 = no limit / no offset
}
