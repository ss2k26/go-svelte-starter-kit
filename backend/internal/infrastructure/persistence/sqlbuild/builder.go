package sqlbuild

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Syntax is the part of a dialect the builder needs.
type Syntax interface {
	Quote(ident string) string
	UpsertClause(conflict, update []string) string
}

// ErrUnfiltered protects against "DELETE FROM table" by accident.
var ErrUnfiltered = errors.New("sqlbuild: refusing to delete without a condition")

// Builder builds the statements of one table.
type Builder struct {
	Table  string
	Meta   *Meta
	syntax Syntax
}

func New(table string, meta *Meta, s Syntax) (*Builder, error) {
	if !validIdent(table) {
		return nil, fmt.Errorf("sqlbuild: invalid table name %q", table)
	}
	return &Builder{Table: table, Meta: meta, syntax: s}, nil
}

func (b *Builder) column(name string) (string, error) {
	if _, ok := b.Meta.Column(name); !ok {
		return "", fmt.Errorf("sqlbuild: unknown column %q of table %s", name, b.Table)
	}
	return b.syntax.Quote(name), nil
}

func (b *Builder) table() string { return b.syntax.Quote(b.Table) }

func (b *Builder) quoted(cols []Column) string {
	s := make([]string, len(cols))
	for i, c := range cols {
		s[i] = b.syntax.Quote(c.Name)
	}
	return strings.Join(s, ", ")
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func (b *Builder) where(conds []Cond) (string, []any, error) {
	if len(conds) == 0 {
		return "", nil, nil
	}
	parts := make([]string, len(conds))
	var args []any
	for i, c := range conds {
		if c == nil {
			return "", nil, errors.New("sqlbuild: nil condition")
		}
		s, a, err := c.build(b)
		if err != nil {
			return "", nil, err
		}
		parts[i], args = s, append(args, a...)
	}
	return " WHERE " + strings.Join(parts, " AND "), args, nil
}

// Select builds a query returning all mapped columns.
func (b *Builder) Select(o ListOptions) (string, []any, error) {
	if o.Limit < 0 || o.Offset < 0 {
		return "", nil, errors.New("sqlbuild: negative limit or offset")
	}
	w, args, err := b.where(o.Where)
	if err != nil {
		return "", nil, err
	}
	q := "SELECT " + b.quoted(b.Meta.Columns) + " FROM " + b.table() + w
	if len(o.OrderBy) > 0 {
		terms := make([]string, len(o.OrderBy))
		for i, t := range o.OrderBy {
			col, err := b.column(t.Column)
			if err != nil {
				return "", nil, err
			}
			if t.Descending {
				col += " DESC"
			}
			terms[i] = col
		}
		q += " ORDER BY " + strings.Join(terms, ", ")
	}
	limit := int64(o.Limit)
	if limit == 0 && o.Offset > 0 {
		limit = math.MaxInt64 // MySQL and SQLite accept OFFSET only after LIMIT
	}
	if limit > 0 {
		q += " LIMIT " + strconv.FormatInt(limit, 10)
	}
	if o.Offset > 0 {
		q += " OFFSET " + strconv.Itoa(o.Offset)
	}
	return q, args, nil
}

// Count builds SELECT COUNT(*).
func (b *Builder) Count(conds []Cond) (string, []any, error) {
	w, args, err := b.where(conds)
	if err != nil {
		return "", nil, err
	}
	return "SELECT COUNT(*) FROM " + b.table() + w, args, nil
}

// Insert builds the INSERT for row (a struct value). Auto columns that are zero are left to the database;
// generated reports that this happened to the primary key.
func (b *Builder) Insert(row reflect.Value) (q string, args []any, generated bool) {
	cols := make([]Column, 0, len(b.Meta.Columns))
	for _, c := range b.Meta.Columns {
		v := row.FieldByIndex(c.Index)
		if c.Auto && v.IsZero() {
			generated = generated || c.PK
			continue
		}
		cols = append(cols, c)
		args = append(args, v.Interface())
	}
	return "INSERT INTO " + b.table() + " (" + b.quoted(cols) + ") VALUES (" + placeholders(len(cols)) + ")", args, generated
}

// Update builds an UPDATE of every mutable column of row, selected by primary key.
func (b *Builder) Update(row reflect.Value) (string, []any, error) {
	values := map[string]any{}
	for _, c := range b.Meta.Columns {
		if !c.PK && !c.Immutable {
			values[c.Name] = row.FieldByIndex(c.Index).Interface()
		}
	}
	return b.UpdateColumns(row.FieldByIndex(b.Meta.PK.Index).Interface(), values)
}

// UpdateColumns builds an UPDATE of the given columns of one row. The primary key and immutable columns are refused.
func (b *Builder) UpdateColumns(id any, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		return "", nil, errors.New("sqlbuild: nothing to update")
	}
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names) // stable SQL
	set := make([]string, len(names))
	args := make([]any, 0, len(names)+1)
	for i, n := range names {
		c, ok := b.Meta.Column(n)
		if !ok || c.PK || c.Immutable {
			return "", nil, fmt.Errorf("sqlbuild: column %q of table %s cannot be updated", n, b.Table)
		}
		set[i] = b.syntax.Quote(n) + " = ?"
		args = append(args, values[n])
	}
	return "UPDATE " + b.table() + " SET " + strings.Join(set, ", ") + " WHERE " + b.syntax.Quote(b.Meta.PK.Name) + " = ?",
		append(args, id), nil
}

// Delete builds a DELETE. At least one condition is required.
func (b *Builder) Delete(conds []Cond) (string, []any, error) {
	if len(conds) == 0 {
		return "", nil, ErrUnfiltered
	}
	w, args, err := b.where(conds)
	if err != nil {
		return "", nil, err
	}
	return "DELETE FROM " + b.table() + w, args, nil
}

// Upsert builds an insert-or-update. conflict names the columns of a unique key. Without update, every mutable
// column outside the key is overwritten; if there is none, the existing row is kept.
func (b *Builder) Upsert(row reflect.Value, conflict, update []string) (string, []any, error) {
	if len(conflict) == 0 {
		return "", nil, errors.New("sqlbuild: upsert needs the columns of a unique key")
	}
	key := map[string]bool{}
	for _, n := range conflict {
		if _, err := b.column(n); err != nil {
			return "", nil, err
		}
		key[n] = true
	}
	if len(update) == 0 {
		for _, c := range b.Meta.Columns {
			if !c.PK && !c.Immutable && !key[c.Name] {
				update = append(update, c.Name)
			}
		}
	} else {
		for _, n := range update {
			c, ok := b.Meta.Column(n)
			if !ok || c.PK || c.Immutable || key[n] {
				return "", nil, fmt.Errorf("sqlbuild: column %q cannot be updated by an upsert", n)
			}
		}
	}
	q, args, _ := b.Insert(row)
	return q + b.syntax.UpsertClause(conflict, update), args, nil
}
