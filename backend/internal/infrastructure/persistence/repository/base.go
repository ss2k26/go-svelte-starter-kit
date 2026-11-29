// Package repository holds the SQL repositories: BaseRepo[T] does the CRUD of one table, and each specific
// repository adds the queries that are particular to its entity. One implementation serves every dialect.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

// Page sizes of Paginate.
const (
	DefaultPerPage = 20
	MaxPerPage     = 100
)

// Page is one page of results.
type Page[T any] struct {
	Items      []*T
	Total      int64
	Page       int
	PerPage    int
	TotalPages int
}

// BaseRepo is the generic CRUD repository of the table mapped by T (a struct with `db` tags, see sqlbuild).
// Every method joins the transaction carried by ctx (database.DB.InTx).
// Errors: domain.ErrNotFound for a missing row, domain.ErrConflict for a violated unique key.
type BaseRepo[T any] struct {
	db *database.DB
	sb *sqlbuild.Builder
}

// NewBaseRepo maps T to table.
func NewBaseRepo[T any](db *database.DB, table string) (*BaseRepo[T], error) {
	meta, err := sqlbuild.ParseMeta(reflect.TypeOf((*T)(nil)).Elem())
	if err != nil {
		return nil, err
	}
	sb, err := sqlbuild.New(table, meta, db.Dialect())
	if err != nil {
		return nil, err
	}
	return &BaseRepo[T]{db: db, sb: sb}, nil
}

// MustBaseRepo is NewBaseRepo for fixed mappings: a wrong struct tag is a programming error.
func MustBaseRepo[T any](db *database.DB, table string) *BaseRepo[T] {
	r, err := NewBaseRepo[T](db, table)
	if err != nil {
		panic(err)
	}
	return r
}

// DB is the connection, for the custom queries of repositories that embed BaseRepo.
func (r *BaseRepo[T]) DB() *database.DB { return r.db }

// translate turns driver errors into domain errors (the driver error stays in the chain).
func translate(db *database.DB, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return domain.ErrNotFound
	case db.Dialect().IsDuplicate(err):
		return fmt.Errorf("%w: %w", domain.ErrConflict, err)
	}
	return err
}

// ---- create ------------------------------------------------------------------------------------

// Create inserts the row. A zero primary key tagged repo:"pk,auto" (an integer) is filled in afterwards.
// Other database-generated columns are not read back.
func (r *BaseRepo[T]) Create(ctx context.Context, e *T) error {
	if e == nil {
		return errors.New("repository: nil entity")
	}
	row := reflect.ValueOf(e).Elem()
	q, args, generated := r.sb.Insert(row)
	if !generated {
		_, err := r.db.Exec(ctx, q, args...)
		return translate(r.db, err)
	}
	var id int64
	if r.db.Dialect().UseReturning() {
		if err := r.db.Get(ctx, &id, q+" RETURNING "+r.db.Dialect().Quote(r.sb.Meta.PK.Name), args...); err != nil {
			return translate(r.db, err)
		}
	} else {
		res, err := r.db.Exec(ctx, q, args...)
		if err != nil {
			return translate(r.db, err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	return setID(row.FieldByIndex(r.sb.Meta.PK.Index), id)
}

func setID(f reflect.Value, id int64) error {
	switch {
	case f.CanInt():
		f.SetInt(id)
	case f.CanUint():
		f.SetUint(uint64(id))
	default:
		return fmt.Errorf("repository: an auto primary key must be an integer, not %s", f.Type())
	}
	return nil
}

// CreateMany inserts all rows or none. Generated ids are set on the structs even if the transaction rolls back.
func (r *BaseRepo[T]) CreateMany(ctx context.Context, list []*T) error {
	return r.db.InTx(ctx, func(ctx context.Context) error {
		for _, e := range list {
			if err := r.Create(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
}

// Upsert inserts the row, or updates the existing one with the same unique key (conflict). See sqlbuild.Builder.Upsert
// for the choice of columns. A generated primary key is not read back. On MySQL/MariaDB any unique key of the
// table can trigger the update, not only conflict.
func (r *BaseRepo[T]) Upsert(ctx context.Context, e *T, conflict []string, update ...string) error {
	if e == nil {
		return errors.New("repository: nil entity")
	}
	q, args, err := r.sb.Upsert(reflect.ValueOf(e).Elem(), conflict, update)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, q, args...)
	return translate(r.db, err)
}

// ---- read --------------------------------------------------------------------------------------

// FindByID returns the row with that primary key.
func (r *BaseRepo[T]) FindByID(ctx context.Context, id any) (*T, error) {
	return r.FindOne(ctx, sqlbuild.Eq(r.sb.Meta.PK.Name, id))
}

// FindOne returns the first row matching all conditions.
func (r *BaseRepo[T]) FindOne(ctx context.Context, where ...sqlbuild.Cond) (*T, error) {
	q, args, err := r.sb.Select(sqlbuild.ListOptions{Where: where, Limit: 1})
	if err != nil {
		return nil, err
	}
	e := new(T)
	if err := r.db.Get(ctx, e, q, args...); err != nil {
		return nil, translate(r.db, err)
	}
	return e, nil
}

// List returns the rows selected by o. With the zero value that is the whole table: set a Limit on big ones.
func (r *BaseRepo[T]) List(ctx context.Context, o sqlbuild.ListOptions) ([]*T, error) {
	q, args, err := r.sb.Select(o)
	if err != nil {
		return nil, err
	}
	var out []*T
	if err := r.db.Select(ctx, &out, q, args...); err != nil {
		return nil, translate(r.db, err)
	}
	return out, nil
}

// Paginate returns page (from 1) of the rows selected by o; o.Limit and o.Offset are ignored. Without an order the
// rows are sorted by primary key; with one, the primary key is the tie-breaker. The count and the rows are two
// queries, so concurrent writes can make Total differ slightly.
func (r *BaseRepo[T]) Paginate(ctx context.Context, page, perPage int, o sqlbuild.ListOptions) (*Page[T], error) {
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	perPage = min(perPage, MaxPerPage)
	page = max(page, 1)
	page = min(page, 1_000_000_000) // keeps the offset from overflowing
	total, err := r.Count(ctx, o.Where...)
	if err != nil {
		return nil, err
	}
	pk := r.sb.Meta.PK.Name
	order := append([]sqlbuild.Order(nil), o.OrderBy...)
	hasPK := false
	for _, t := range order {
		hasPK = hasPK || t.Column == pk
	}
	if !hasPK {
		order = append(order, sqlbuild.Asc(pk))
	}
	o.OrderBy, o.Limit, o.Offset = order, perPage, (page-1)*perPage
	items, err := r.List(ctx, o)
	if err != nil {
		return nil, err
	}
	return &Page[T]{Items: items, Total: total, Page: page, PerPage: perPage,
		TotalPages: int((total + int64(perPage) - 1) / int64(perPage))}, nil
}

// Count returns the number of rows matching all conditions.
func (r *BaseRepo[T]) Count(ctx context.Context, where ...sqlbuild.Cond) (int64, error) {
	q, args, err := r.sb.Count(where)
	if err != nil {
		return 0, err
	}
	var n int64
	err = r.db.Get(ctx, &n, q, args...)
	return n, translate(r.db, err)
}

// Exists reports whether any row matches.
func (r *BaseRepo[T]) Exists(ctx context.Context, where ...sqlbuild.Cond) (bool, error) {
	n, err := r.Count(ctx, where...)
	return n > 0, err
}

// ---- update / delete ---------------------------------------------------------------------------

// Update writes every mutable column of the row with e's primary key.
func (r *BaseRepo[T]) Update(ctx context.Context, e *T) error {
	if e == nil {
		return errors.New("repository: nil entity")
	}
	q, args, err := r.sb.Update(reflect.ValueOf(e).Elem())
	if err != nil {
		return err
	}
	return r.one(ctx, q, args)
}

// UpdateColumns writes only the given columns of one row.
func (r *BaseRepo[T]) UpdateColumns(ctx context.Context, id any, values map[string]any) error {
	q, args, err := r.sb.UpdateColumns(id, values)
	if err != nil {
		return err
	}
	return r.one(ctx, q, args)
}

// Delete removes the row with that primary key.
func (r *BaseRepo[T]) Delete(ctx context.Context, id any) error {
	q, args, err := r.sb.Delete([]sqlbuild.Cond{sqlbuild.Eq(r.sb.Meta.PK.Name, id)})
	if err != nil {
		return err
	}
	return r.one(ctx, q, args)
}

// DeleteWhere removes the matching rows and returns their number. At least one condition is required.
func (r *BaseRepo[T]) DeleteWhere(ctx context.Context, where ...sqlbuild.Cond) (int64, error) {
	q, args, err := r.sb.Delete(where)
	if err != nil {
		return 0, err
	}
	n, err := r.db.ExecAffected(ctx, q, args...)
	return n, translate(r.db, err)
}

func (r *BaseRepo[T]) one(ctx context.Context, q string, args []any) error {
	n, err := r.db.ExecAffected(ctx, q, args...)
	if err != nil {
		return translate(r.db, err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
