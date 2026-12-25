package accesssqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"ce-transactions/internal/adapter/outbound/accesscrypto"
	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"
	sqliteinfra "ce-transactions/internal/infrastructure/sqlite"
	"github.com/google/uuid"
)

func openTestStore(t *testing.T, path string) (*SQLiteUserRepository, *sql.DB) {
	t.Helper()
	db, err := sqliteinfra.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := New(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	return store, db
}

func TestSQLiteRepositoryRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "users.db")
	passwords := accesscrypto.Passwords{}
	signin := func(repo *SQLiteUserRepository) *app.Service {
		return app.NewService(repo, passwords, accesscrypto.NewTokenSigner([]byte("test secret"), time.Now), "", time.Now, uuid.NewString)
	}
	repo, db := openTestStore(t, path)
	service := signin(repo)
	created, err := service.Bootstrap(ctx, app.BootstrapAdmin{Name: "Admin", Email: "Admin@example.com", Phone: "123", Password: "test password"})
	if err != nil || !created {
		t.Fatalf("bootstrap: %v, %v", created, err)
	}

	user := &domain.User{ID: uuid.NewString(), Email: "user@example.com", Status: domain.StatusInactive, PasswordHash: passwords.Hash("test password")}
	if err := repo.Save(ctx, user); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, &domain.User{ID: uuid.NewString(), Email: "USER@example.com"}); !errors.Is(err, app.ErrUserAlreadyExists) {
		t.Fatalf("duplicate email: %v", err)
	}
	if _, err := repo.Update(ctx, user.ID, func(u *domain.User) error {
		u.Profiles = []string{"executor"}
		u.Status = domain.StatusActive
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, _ := openTestStore(t, path)
	service = signin(reopened)
	created, err = service.Bootstrap(ctx, app.BootstrapAdmin{})
	if err != nil || created {
		t.Fatalf("repeat bootstrap: %v, %v", created, err)
	}
	_, admin, err := service.Authenticate(ctx, "ADMIN@example.com", "test password")
	if err != nil || admin.ValidatedBy != "bootstrap" || admin.ValidatedAt == nil {
		t.Fatalf("admin login: %v", err)
	}
	_, account, err := service.Authenticate(ctx, "user@example.com", "test password")
	if err != nil || account.ID != user.ID || !account.HasProfile("executor") {
		t.Fatalf("user login: %v", err)
	}
	if admin.PasswordHash == account.PasswordHash {
		t.Fatal("identical passwords produced identical hashes")
	}
	if _, _, err := service.Authenticate(ctx, "user@example.com", "wrong"); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
}

func TestConcurrentBootstrap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.db")
	one, _ := openTestStore(t, path)
	two, _ := openTestStore(t, path)
	ctx := t.Context()

	type result struct {
		created bool
		err     error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for _, repo := range []*SQLiteUserRepository{one, two} {
		go func() {
			<-start
			created, err := repo.InsertFirst(ctx, func() (*domain.User, error) {
				return &domain.User{ID: uuid.NewString(), Email: "admin@example.com"}, nil
			})
			results <- result{created, err}
		}()
	}
	close(start)
	var created int
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.created {
			created++
		}
	}
	users, err := one.List(context.Background())
	if err != nil || created != 1 || len(users) != 1 {
		t.Fatalf("bootstrap created %d, found %d users, error %v", created, len(users), err)
	}
}
