package access

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domain "ce-transactions/internal/domain/access"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrInvalidToken       = errors.New("invalid token")
	ErrExpiredToken       = errors.New("expired token")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrUserNotFound       = errors.New("user not found")
	ErrBootstrapConfig    = errors.New("initial administrator name, email, phone and password are required")
)

type Service struct {
	repo      UserRepository
	passwords Passwords
	tokens    Tokens
	clock     func() time.Time
	newUserID func() string
	baseURL   string
}

func NewService(repo UserRepository, passwords Passwords, tokens Tokens, baseURL string, clock func() time.Time, newUserID func() string) *Service {
	return &Service{repo: repo, passwords: passwords, tokens: tokens, clock: clock, newUserID: newUserID, baseURL: strings.TrimRight(baseURL, "/")}
}

func (s *Service) Authenticate(ctx context.Context, email, password string) (string, *domain.User, error) {
	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		return "", nil, err
	}
	if user == nil {
		s.passwords.VerifyUnknown(password)
		return "", nil, ErrInvalidCredentials
	}
	if !s.passwords.Verify(user.PasswordHash, password) {
		return "", nil, ErrInvalidCredentials
	}
	if err := user.AccessError(); err != nil {
		return "", nil, err
	}
	token, err := s.tokens.Sign(TokenClaims{Subject: user.ID, Expiry: s.clock().UTC().Add(24 * time.Hour), Purpose: "auth"})
	if err != nil {
		return "", nil, err
	}
	return token, user, nil
}

func (s *Service) AuthenticateToken(ctx context.Context, token string) (*domain.User, error) {
	claims, err := s.tokens.Verify(token)
	if err != nil || claims.Purpose != "auth" {
		return nil, ErrUnauthorized
	}
	user, err := s.repo.FindByID(ctx, claims.Subject)
	if err != nil {
		return nil, err
	}
	if user == nil || user.AccessError() != nil {
		return nil, ErrUnauthorized
	}
	return user, nil
}

func AuthorizeAdministrator(user *domain.User) error {
	if user == nil {
		return ErrUnauthorized
	}
	if user.Status != domain.StatusActive || !user.HasProfile(domain.AdminProfile) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) GenerateRegistrationLink(user *domain.User) (string, time.Time, error) {
	if err := AuthorizeAdministrator(user); err != nil {
		return "", time.Time{}, err
	}
	expires := s.clock().UTC().Add(10 * time.Minute)
	token, err := s.tokens.Sign(TokenClaims{Subject: user.ID, Expiry: expires, Purpose: "signup"})
	if err != nil {
		return "", time.Time{}, err
	}
	return fmt.Sprintf("%s/signup?token=%s", s.baseURL, token), expires, nil
}

type Registration struct {
	Token                string
	Name                 string
	Email                string
	Phone                string
	Password             string
	PasswordConfirmation string
}

func (s *Service) RegisterUser(ctx context.Context, input Registration) (*domain.User, error) {
	claims, err := s.tokens.Verify(input.Token)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "signup" {
		return nil, ErrInvalidToken
	}
	if err := domain.ValidateRegistration(input.Name, input.Email, input.Phone, input.Password, input.PasswordConfirmation); err != nil {
		return nil, err
	}
	existing, err := s.repo.FindByEmail(ctx, input.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrUserAlreadyExists
	}

	user := &domain.User{
		ID: s.newUserID(), Name: input.Name, Email: strings.ToLower(input.Email), Phone: input.Phone,
		Status: domain.StatusInactive, Profiles: []string{}, CreatedAt: s.clock().UTC(), PasswordHash: s.passwords.Hash(input.Password),
	}
	if err := s.repo.Save(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

type BootstrapAdmin struct {
	Name     string
	Email    string
	Phone    string
	Password string
}

func (s *Service) Bootstrap(ctx context.Context, input BootstrapAdmin) (bool, error) {
	return s.repo.InsertFirst(ctx, func() (*domain.User, error) {
		if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Email) == "" ||
			strings.TrimSpace(input.Phone) == "" || strings.TrimSpace(input.Password) == "" {
			return nil, ErrBootstrapConfig
		}
		now := s.clock().UTC()
		return &domain.User{
			ID: s.newUserID(), Name: input.Name, Email: strings.ToLower(input.Email), Phone: input.Phone,
			Status: domain.StatusActive, Profiles: []string{domain.AdminProfile}, CreatedAt: now, ValidatedAt: &now,
			ValidatedBy: "bootstrap", PasswordHash: s.passwords.Hash(input.Password),
		}, nil
	})
}
