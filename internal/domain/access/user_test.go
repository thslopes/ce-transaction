package access

import (
	"errors"
	"testing"
	"time"
)

func TestUserChange(t *testing.T) {
	for _, tt := range []struct {
		name     string
		status   UserStatus
		action   UserAction
		actor    string
		profiles []string
		want     UserStatus
		wantErr  error
	}{
		{"validate inactive", StatusInactive, ValidateUser, "admin", []string{"requester"}, StatusActive, nil},
		{"invalid profiles", StatusInactive, ValidateUser, "admin", []string{"unknown"}, StatusInactive, ErrValidation},
		{"validate active", StatusActive, ValidateUser, "admin", []string{"requester"}, StatusActive, ErrConflict},
		{"deactivate", StatusActive, DeactivateUser, "admin", []string{"requester"}, StatusInactive, nil},
		{"self deactivation", StatusActive, DeactivateUser, "user", []string{AdminProfile}, StatusActive, ErrConflict},
		{"reactivate", StatusInactive, ReactivateUser, "admin", []string{"requester"}, StatusActive, nil},
		{"reactivate without profile", StatusInactive, ReactivateUser, "admin", nil, StatusInactive, ErrConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := User{ID: "user", Status: tt.status, Profiles: tt.profiles}
			now := time.Unix(1, 0).UTC()
			err := user.Change(tt.action, tt.actor, tt.profiles, now)
			if !errors.Is(err, tt.wantErr) || user.Status != tt.want {
				t.Fatalf("got status %s and %v, want %s and %v", user.Status, err, tt.want, tt.wantErr)
			}
			if err == nil && tt.action == ValidateUser && (user.ValidatedBy != tt.actor || user.ValidatedAt == nil || !user.ValidatedAt.Equal(now)) {
				t.Fatalf("missing validation metadata: %+v", user)
			}
		})
	}
}
