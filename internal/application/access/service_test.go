package access

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "ce-transactions/internal/domain/access"
)

type userRepositoryStub struct {
	user  *domain.User
	users []*domain.User
}

func (s userRepositoryStub) List(context.Context) ([]*domain.User, error) { return s.users, nil }
func (s userRepositoryStub) Update(_ context.Context, _ string, change func(*domain.User) error) (*domain.User, error) {
	if s.user == nil {
		return nil, ErrUserNotFound
	}
	return s.user, change(s.user)
}
func (s userRepositoryStub) FindByEmail(context.Context, string) (*domain.User, error) {
	return s.user, nil
}
func (s userRepositoryStub) FindByID(context.Context, string) (*domain.User, error) {
	return s.user, nil
}
func (userRepositoryStub) Save(context.Context, *domain.User) error { return nil }
func (s userRepositoryStub) InsertFirst(_ context.Context, build func() (*domain.User, error)) (bool, error) {
	if s.user != nil {
		return false, nil
	}
	_, err := build()
	return err == nil, err
}

type passwordStub struct {
	unknown bool
}

func (*passwordStub) Hash(password string) string       { return password }
func (*passwordStub) Verify(hash, password string) bool { return hash == password }
func (s *passwordStub) VerifyUnknown(string)            { s.unknown = true }

type tokenStub struct {
	signed TokenClaims
}

func (s *tokenStub) Sign(claims TokenClaims) (string, error) { s.signed = claims; return "token", nil }
func (s *tokenStub) Verify(string) (TokenClaims, error)      { return s.signed, nil }

func TestAuthenticate(t *testing.T) {
	for _, tt := range []struct {
		name string
		user *domain.User
		pass string
		want error
	}{
		{"unknown account", nil, "pass", ErrInvalidCredentials},
		{"wrong password", &domain.User{PasswordHash: "pass"}, "other", ErrInvalidCredentials},
		{"inactive account", &domain.User{PasswordHash: "pass", Status: domain.StatusInactive}, "pass", domain.ErrInactiveUser},
		{"missing profile", &domain.User{PasswordHash: "pass", Status: domain.StatusActive}, "pass", domain.ErrMissingProfiles},
		{"active requester", &domain.User{ID: "requester", PasswordHash: "pass", Status: domain.StatusActive, Profiles: []string{"requester"}}, "pass", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			passwords, tokens := &passwordStub{}, &tokenStub{}
			service := NewService(userRepositoryStub{user: tt.user}, passwords, tokens, "", func() time.Time { return now }, func() string { return "id" })
			token, _, err := service.Authenticate(t.Context(), "user@example.test", tt.pass)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if passwords.unknown != (tt.user == nil) {
				t.Fatalf("unexpected unknown-account verification: %t", passwords.unknown)
			}
			if tt.want == nil {
				if token != "token" || tokens.signed != (TokenClaims{Subject: "requester", Expiry: now.Add(24 * time.Hour), Purpose: "auth"}) {
					t.Fatalf("unexpected token claims: %+v", tokens.signed)
				}
			} else if token != "" {
				t.Fatal("failed login returned a token")
			}
		})
	}
}

func TestListUsers(t *testing.T) {
	admin := &domain.User{Status: domain.StatusActive, Profiles: []string{domain.AdminProfile}}
	users := []*domain.User{
		{ID: "3", Name: "Sam Third", Status: domain.StatusActive, Profiles: []string{"requester"}},
		{ID: "2", Name: "Sam Second", Status: domain.StatusInactive, Profiles: []string{"requester"}},
		{ID: "1", Name: "Sam First", Status: domain.StatusActive, Profiles: []string{"requester"}},
	}
	for _, tt := range []struct {
		name      string
		actor     *domain.User
		query     ListQuery
		wantID    string
		wantTotal int
		wantErr   error
	}{
		{"filters and normalizes search", admin, ListQuery{Page: 1, PageSize: 1, Status: domain.StatusActive, Profile: "requester", Search: " SAM "}, "1", 2, nil},
		{"sorts and paginates", admin, ListQuery{Page: 2, PageSize: 1}, "2", 3, nil},
		{"returns empty page with total", admin, ListQuery{Page: 4, PageSize: 1}, "", 3, nil},
		{"invalid page", admin, ListQuery{Page: 0, PageSize: 1}, "", 0, domain.ErrValidation},
		{"requires administrator", &domain.User{Status: domain.StatusActive, Profiles: []string{"requester"}}, ListQuery{Page: 1, PageSize: 1}, "", 0, ErrForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(userRepositoryStub{users: users}, &passwordStub{}, &tokenStub{}, "", time.Now, func() string { return "id" })
			page, err := service.ListUsers(t.Context(), tt.actor, tt.query)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if page.Total != tt.wantTotal {
				t.Fatalf("got total %d, want %d", page.Total, tt.wantTotal)
			}
			if tt.wantID == "" {
				if len(page.Users) != 0 {
					t.Fatalf("expected no users, got %+v", page.Users)
				}
			} else if len(page.Users) != 1 || page.Users[0].ID != tt.wantID {
				t.Fatalf("wanted %s, got %+v", tt.wantID, page.Users)
			}
		})
	}
}
