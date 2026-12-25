package access

import (
	"context"
	"time"

	domain "ce-transactions/internal/domain/access"
)

type UserRepository interface {
	List(context.Context) ([]*domain.User, error)
	Update(context.Context, string, func(*domain.User) error) (*domain.User, error)
	FindByEmail(context.Context, string) (*domain.User, error)
	FindByID(context.Context, string) (*domain.User, error)
	Save(context.Context, *domain.User) error
	// InsertFirst creates a user only when the repository is empty. The check and
	// insert share a transaction, and build is only called when a user is needed.
	InsertFirst(context.Context, func() (*domain.User, error)) (bool, error)
}

type Passwords interface {
	Hash(password string) string
	Verify(stored, password string) bool
	VerifyUnknown(password string)
}

type TokenClaims struct {
	Subject string
	Expiry  time.Time
	Purpose string
}

type Tokens interface {
	Sign(TokenClaims) (string, error)
	Verify(string) (TokenClaims, error)
}
