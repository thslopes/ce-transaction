package access

import (
	"context"
	"sort"
	"strings"

	domain "ce-transactions/internal/domain/access"
)

type ListQuery struct {
	Page     int
	PageSize int
	Status   domain.UserStatus
	Profile  string
	Search   string
}

type UserPage struct {
	Users []*domain.User
	Total int
}

func (s *Service) ListUsers(ctx context.Context, actor *domain.User, q ListQuery) (UserPage, error) {
	if err := AuthorizeAdministrator(actor); err != nil {
		return UserPage{}, err
	}
	if q.Page < 1 || q.PageSize < 1 ||
		(q.Status != "" && q.Status != domain.StatusActive && q.Status != domain.StatusInactive) ||
		(q.Profile != "" && !domain.ValidProfile(q.Profile)) {
		return UserPage{}, domain.ErrValidation
	}
	users, err := s.repo.List(ctx)
	if err != nil {
		return UserPage{}, err
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	matches := make([]*domain.User, 0, len(users))
	for _, u := range users {
		if q.Status != "" && u.Status != q.Status {
			continue
		}
		if q.Profile != "" && !u.HasProfile(q.Profile) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(u.Name+" "+u.Email+" "+u.Phone), search) {
			continue
		}
		matches = append(matches, u)
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].ID < matches[j].ID })
	total := len(matches)
	if q.Page-1 > total/q.PageSize {
		return UserPage{Total: total}, nil
	}
	start := (q.Page - 1) * q.PageSize
	return UserPage{Users: matches[start : start+min(q.PageSize, total-start)], Total: total}, nil
}

func (s *Service) ChangeUser(ctx context.Context, actor *domain.User, id string, action domain.UserAction, profiles []string) (*domain.User, error) {
	if err := AuthorizeAdministrator(actor); err != nil {
		return nil, err
	}
	if action == domain.ValidateUser {
		if err := domain.ValidateProfiles(profiles); err != nil {
			return nil, err
		}
	}
	return s.repo.Update(ctx, id, func(u *domain.User) error {
		return u.Change(action, actor.ID, profiles, s.clock().UTC())
	})
}
