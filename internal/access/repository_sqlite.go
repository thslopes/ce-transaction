package access

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type SQLiteUserRepository struct {
	db *sql.DB
}

func OpenSQLiteUserRepository(path string) (*SQLiteUserRepository, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(absolutePath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	location := url.URL{Scheme: "file", Path: absolutePath, RawQuery: "_pragma=busy_timeout(5000)&_txlock=immediate"}
	db, err := sql.Open("sqlite", location.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS users (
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
		db.Close()
		return nil, err
	}
	return &SQLiteUserRepository{db: db}, nil
}

func (r *SQLiteUserRepository) Close() error { return r.db.Close() }

func (r *SQLiteUserRepository) NextID() string { return "usr_" + uuid.NewString() }

// Bootstrap only creates an administrator when the database has no users.
func (r *SQLiteUserRepository) Bootstrap(config BootstrapAdmin) (bool, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var hasUsers bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM users)").Scan(&hasUsers); err != nil || hasUsers {
		return false, err
	}
	if strings.TrimSpace(config.Name) == "" || strings.TrimSpace(config.Email) == "" ||
		strings.TrimSpace(config.Phone) == "" || strings.TrimSpace(config.Password) == "" {
		return false, errors.New("set ADMIN_NAME, ADMIN_EMAIL, ADMIN_PHONE and ADMIN_PASSWORD to initialize an empty database")
	}
	if err := insertUser(tx, newBootstrapAdmin(r.NextID(), config, time.Now().UTC())); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

const userColumns = "id, email, name, phone, status, profiles, created_at, validated_at, validated_by, password_hash"

type userScanner interface{ Scan(...any) error }

func scanUser(row userScanner) (*User, error) {
	var user User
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

func (r *SQLiteUserRepository) FindByEmail(email string) (*User, error) {
	return scanUser(r.db.QueryRow("SELECT "+userColumns+" FROM users WHERE email = ?", strings.ToLower(email)))
}

func (r *SQLiteUserRepository) FindByID(id string) (*User, error) {
	return scanUser(r.db.QueryRow("SELECT "+userColumns+" FROM users WHERE id = ?", id))
}

func (r *SQLiteUserRepository) List() ([]*User, error) {
	rows, err := r.db.Query("SELECT " + userColumns + " FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []*User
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
	Exec(string, ...any) (sql.Result, error)
}

func insertUser(db userInserter, user *User) error {
	profiles, err := json.Marshal(user.Profiles)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO users ("+userColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		user.ID, strings.ToLower(user.Email), user.Name, user.Phone, user.Status, string(profiles),
		user.CreatedAt, user.ValidatedAt, user.ValidatedBy, user.PasswordHash)
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrUserAlreadyExists
	}
	return err
}

func (r *SQLiteUserRepository) Save(user *User) error { return insertUser(r.db, user) }

func (r *SQLiteUserRepository) Update(id string, change func(*User) error) (*User, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	user, err := scanUser(tx.QueryRow("SELECT "+userColumns+" FROM users WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errNotFound
	}
	if err := change(user); err != nil {
		return nil, err
	}
	profiles, err := json.Marshal(user.Profiles)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE users SET status = ?, profiles = ?, validated_at = ?, validated_by = ? WHERE id = ?",
		user.Status, string(profiles), user.ValidatedAt, user.ValidatedBy, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return user, nil
}
