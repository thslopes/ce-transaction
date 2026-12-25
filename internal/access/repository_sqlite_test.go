package access

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSQLiteRepositoryRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.db")
	repo, err := OpenSQLiteUserRepository(path)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	created, err := repo.Bootstrap(BootstrapAdmin{Name: "Admin", Email: "Admin@example.com", Phone: "123", Password: "test password"})
	if err != nil || !created {
		t.Fatalf("bootstrap: %v, %v", created, err)
	}
	user := &User{ID: repo.NextID(), Email: "user@example.com", Status: StatusInactive, PasswordHash: hashPassword("test password")}
	if err := repo.Save(user); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(&User{ID: repo.NextID(), Email: "USER@example.com"}); !errors.Is(err, ErrUserAlreadyExists) {
		t.Fatalf("duplicate email: %v", err)
	}
	if _, err := repo.Update(user.ID, func(u *User) error { u.Profiles = []string{"executor"}; u.Status = StatusActive; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenSQLiteUserRepository(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	created, err = reopened.Bootstrap(BootstrapAdmin{})
	if err != nil || created {
		t.Fatalf("repeat bootstrap: %v, %v", created, err)
	}
	service := NewService(reopened, NewTokenSigner([]byte("test secret"), nil), "", nil)
	_, admin, err := service.Authenticate("ADMIN@example.com", "test password")
	if err != nil || admin.ValidatedBy != "bootstrap" || admin.ValidatedAt == nil {
		t.Fatalf("admin login: %v", err)
	}
	_, account, err := service.Authenticate("user@example.com", "test password")
	if err != nil || account.ID != user.ID || !hasProfile(account.Profiles, "executor") {
		t.Fatalf("user login: %v", err)
	}
	if admin.PasswordHash == account.PasswordHash {
		t.Fatal("identical passwords produced identical hashes")
	}
	if _, _, err := service.Authenticate("user@example.com", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
}
