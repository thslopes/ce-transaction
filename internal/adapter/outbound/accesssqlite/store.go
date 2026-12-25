package accesssqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type SQLiteUserRepository struct {
	db *sql.DB
}

func New(ctx context.Context, db *sql.DB) (*SQLiteUserRepository, error) {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS users (
   id TEXT PRIMARY KEY NOT NULL,
   email TEXT NOT NULL UNIQUE,
   name TEXT NOT NULL,
   phone TEXT NOT NULL,
   status TEXT NOT NULL,
   profiles TEXT NOT NULL,
   created_at DATETIME NOT NULL,
   validated_at DATETIME,
   validated_by TEXT NOT NULL,
   password_hash TEXT NOT NULL
 )`); err != nil {
		return nil, err
	}
	return &SQLiteUserRepository{db: db}, nil
}

func (r *SQLiteUserRepository) InsertFirst(ctx context.Context, build func() (*domain.User, error)) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var hasUsers bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&hasUsers); err != nil || hasUsers {
		return false, err
	}
	user, err := build()
	if err != nil {
		return false, err
	}
	if err := insertUser(ctx, tx, user); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

const userColumns = "id, email, name, phone, status, profiles, created_at, validated_at, validated_by, password_hash"

type userScanner interface{ Scan(...any) error }

func scanUser(row userScanner) (*domain.User, error) {
	var user domain.User
	var profiles string
	err := row.Scan(&user.ID, &user.Email, &user.Name, &user.Phone, &user.Status, &profiles, &user.CreatedAt, &user.ValidatedAt, &user.ValidatedBy, &user.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(profiles), &user.Profiles); err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *SQLiteUserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(r.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE email = ?", strings.ToLower(email)))
}

func (r *SQLiteUserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return scanUser(r.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = ?", id))
}

func (r *SQLiteUserRepository) List(ctx context.Context) ([]*domain.User, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []*domain.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

type userInserter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func insertUser(ctx context.Context, db userInserter, user *domain.User) error {
	profiles, err := json.Marshal(user.Profiles)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO users ("+userColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		user.ID, strings.ToLower(user.Email), user.Name, user.Phone, user.Status, string(profiles),
		user.CreatedAt, user.ValidatedAt, user.ValidatedBy, user.PasswordHash)
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return app.ErrUserAlreadyExists
	}
	return err
}

func (r *SQLiteUserRepository) Save(ctx context.Context, user *domain.User) error {
	return insertUser(ctx, r.db, user)
}

func (r *SQLiteUserRepository) Update(ctx context.Context, id string, change func(*domain.User) error) (*domain.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	user, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, app.ErrUserNotFound
	}
	if err := change(user); err != nil {
		return nil, err
	}
	profiles, err := json.Marshal(user.Profiles)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET status = ?, profiles = ?, validated_at = ?, validated_by = ? WHERE id = ?",
		user.Status, string(profiles), user.ValidatedAt, user.ValidatedBy, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return user, nil
}
