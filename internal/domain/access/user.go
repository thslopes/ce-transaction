package access

import (
	"errors"
	"slices"
	"strings"
	"time"
)

type UserStatus string
type UserAction string

const (
	StatusInactive UserStatus = "inactive"
	StatusActive   UserStatus = "active"

	ValidateUser   UserAction = "validate"
	DeactivateUser UserAction = "deactivate"
	ReactivateUser UserAction = "reactivate"

	AdminProfile = "admin"
)

var (
	ErrInactiveUser    = errors.New("inactive user")
	ErrMissingProfiles = errors.New("user has no profiles")
	ErrValidation      = errors.New("validation error")
	ErrConflict        = errors.New("invalid status transition")
)

type User struct {
	ID           string
	Name         string
	Email        string
	Phone        string
	Status       UserStatus
	Profiles     []string
	CreatedAt    time.Time
	ValidatedAt  *time.Time
	ValidatedBy  string
	PasswordHash string
}

func (u User) HasProfile(profile string) bool { return slices.Contains(u.Profiles, profile) }

func (u User) AccessError() error {
	if u.Status != StatusActive {
		return ErrInactiveUser
	}
	if len(u.Profiles) == 0 {
		return ErrMissingProfiles
	}
	return nil
}

func ValidProfile(profile string) bool {
	return profile == AdminProfile || profile == "requester" || profile == "approver" || profile == "executor"
}

func ValidateProfiles(profiles []string) error {
	if len(profiles) == 0 {
		return ErrValidation
	}
	for _, profile := range profiles {
		if !ValidProfile(profile) {
			return ErrValidation
		}
	}
	return nil
}

func ValidateRegistration(name, email, phone, password, confirmation string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(email) == "" || strings.TrimSpace(phone) == "" || password == "" || password != confirmation {
		return ErrValidation
	}
	return nil
}

func (u *User) Change(action UserAction, actorID string, profiles []string, now time.Time) error {
	switch action {
	case ValidateUser:
		if err := ValidateProfiles(profiles); err != nil {
			return err
		}
		if u.Status == StatusActive {
			return ErrConflict
		}
		u.ValidatedAt = &now
		u.ValidatedBy = actorID
		u.Profiles = profiles
		u.Status = StatusActive
	case DeactivateUser:
		if u.ID == actorID {
			return ErrConflict
		}
		u.Status = StatusInactive
	case ReactivateUser:
		if len(u.Profiles) == 0 {
			return ErrConflict
		}
		u.Status = StatusActive
	default:
		return ErrValidation
	}
	return nil
}
