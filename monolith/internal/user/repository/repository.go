package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/model"
	"github.com/jmoiron/sqlx"
)

type UserRepository interface {
	Create(ctx context.Context, u *model.User) error
	FindById(ctx context.Context, id string) (*model.User, error)
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	FindIDByEmailTx(ctx context.Context, tx *sqlx.Tx, email string) (string, error)
	Update(ctx context.Context, u *model.User) error
	CreateTx(ctx context.Context, tx *sqlx.Tx, u *model.User) error
}

type pgUserRepository struct {
	db *sqlx.DB
}

func NewPgRepository(db *sqlx.DB) UserRepository {
	return &pgUserRepository{db: db}
}

func (r *pgUserRepository) Create(ctx context.Context, u *model.User) error {
	query := `INSERT INTO users (full_name, email, password_hash) VALUES ($1, $2, $3) RETURNING id`
	return r.db.QueryRowContext(ctx, query, u.FullName, u.Email, u.PasswordHash).Scan(&u.ID)

}

func (r *pgUserRepository) FindById(ctx context.Context, id string) (*model.User, error) {
	var user model.User
	query := `SELECT * FROM users WHERE id=$1 AND deleted_at IS NULL`

	err := r.db.GetContext(ctx, &user, query, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("User not found")
		}
		return nil, err
	}
	return &user, nil

}

func (r *pgUserRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var user model.User
	query := `SELECT * FROM users WHERE email=$1 AND deleted_at IS NULL`
	err := r.db.GetContext(ctx, &user, query, strings.ToLower(email))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("User not found")
		}
		return nil, err
	}
	return &user, nil
}

func (r *pgUserRepository) FindIDByEmailTx(ctx context.Context, tx *sqlx.Tx, email string) (string, error) {
	var id string
	err := tx.GetContext(ctx, &id, `SELECT id FROM users WHERE lower(email) = $1 AND deleted_at IS NULL`, email)
	return id, err
}

func (r *pgUserRepository) Update(ctx context.Context, u *model.User) error {
	query := `UPDATE users SET full_name=$1 WHERE id=$2`
	_, err := r.db.ExecContext(ctx, query, u.FullName, u.ID)
	return err
}

func (r *pgUserRepository) CreateTx(ctx context.Context, tx *sqlx.Tx, u *model.User) error {
	query := `INSERT INTO users (full_name, email, password_hash) VALUES ($1, $2, $3) RETURNING id`
	return tx.QueryRowContext(ctx, query, u.FullName, u.Email, u.PasswordHash).Scan(&u.ID)
}
