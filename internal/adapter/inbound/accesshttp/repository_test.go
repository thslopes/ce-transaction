package accesshttp

import (
	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type MemoryUserRepository struct {
	mu          sync.RWMutex
	usersByID   map[string]*domain.User
	usersByMail map[string]*domain.User
	nextID      int
	clock       func() time.Time
}

func newMemoryUserRepository(clock func() time.Time) *MemoryUserRepository {
	return &MemoryUserRepository{
		usersByID:   make(map[string]*domain.User),
		usersByMail: make(map[string]*domain.User),
		nextID:      1, clock: clock,
	}
}

func (r *MemoryUserRepository) InsertFirst(_ context.Context, build func() (*domain.User, error)) (bool, error) {
	if len(r.usersByID) != 0 {
		return false, nil
	}
	user, err := build()
	if err != nil {
		return false, err
	}
	return true, r.Save(context.Background(), user)
}

func cloneUser(user *domain.User) *domain.User {
	if user == nil {
		return nil
	}
	cloned := *user
	cloned.Profiles = append([]string(nil), user.Profiles...)
	return &cloned
}

func (r *MemoryUserRepository) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneUser(r.usersByMail[strings.ToLower(email)]), nil
}

func (r *MemoryUserRepository) FindByID(_ context.Context, id string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneUser(r.usersByID[id]), nil
}

func (r *MemoryUserRepository) Save(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cloned := cloneUser(user)
	r.usersByID[cloned.ID] = cloned
	r.usersByMail[strings.ToLower(cloned.Email)] = cloned
	return nil
}

func (r *MemoryUserRepository) NextID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := fmt.Sprintf("usr_%03d", r.nextID)
	r.nextID++
	return id
}

func (r *MemoryUserRepository) CreateUserForTest(name, email, phone, password string, status domain.UserStatus, profiles []string) *domain.User {
	user := &domain.User{
		ID:           r.NextID(),
		Name:         name,
		Email:        strings.ToLower(email),
		Phone:        phone,
		Status:       status,
		Profiles:     append([]string(nil), profiles...),
		CreatedAt:    r.clock().UTC(),
		PasswordHash: fixturePasswords{}.Hash(password),
	}
	_ = r.Save(context.Background(), user)
	return cloneUser(user)
}

func (r *MemoryUserRepository) List(_ context.Context) ([]*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	users := make([]*domain.User, 0, len(r.usersByID))
	for _, u := range r.usersByID {
		users = append(users, cloneUser(u))
	}
	return users, nil
}

func (r *MemoryUserRepository) Update(_ context.Context, id string, change func(*domain.User) error) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := cloneUser(r.usersByID[id])
	if u == nil {
		return nil, app.ErrUserNotFound
	}
	if err := change(u); err != nil {
		return nil, err
	}
	r.usersByID[id] = u
	r.usersByMail[u.Email] = u
	return cloneUser(u), nil
}
