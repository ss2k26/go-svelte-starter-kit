package repository

import (
	"context"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

// UserRepo implements usecase.UserRepository. Plain CRUD only, so everything goes through BaseRepo.
type UserRepo struct{ crud *BaseRepo[userRow] }

func NewUserRepo(db *database.DB) *UserRepo { return &UserRepo{MustBaseRepo[userRow](db, "users")} }

func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	return r.crud.Create(ctx, newUserRow(u))
}

func (r *UserRepo) Update(ctx context.Context, u *domain.User) error {
	return r.crud.Update(ctx, newUserRow(u))
}

func (r *UserRepo) ByID(ctx context.Context, id string) (*domain.User, error) {
	return r.one(ctx, sqlbuild.Eq("id", id))
}

func (r *UserRepo) ByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.one(ctx, sqlbuild.Eq("email", email))
}

func (r *UserRepo) ByUsername(ctx context.Context, username string) (*domain.User, error) {
	return r.one(ctx, sqlbuild.Eq("username", username))
}

func (r *UserRepo) one(ctx context.Context, c sqlbuild.Cond) (*domain.User, error) {
	row, err := r.crud.FindOne(ctx, c)
	if err != nil {
		return nil, err
	}
	return row.entity(), nil
}
