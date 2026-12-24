package access

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

var errNotFound = errors.New("user not found")
var errConflict = errors.New("invalid status transition")

func requireAdmin(c *fiber.Ctx) error {
	if !hasProfile(c.Locals("user").(*User).Profiles, AdminProfile) {
		return writeError(c, 403, "forbidden", "Administrator required")
	}
	return c.Next()
}

func validProfile(p string) bool {
	return p == AdminProfile || p == "approver" || p == "requester" || p == "executor"
}

func (s *Server) listUsers(c *fiber.Ctx) error {
	page, e1 := strconv.Atoi(c.Query("page", "1"))
	size, e2 := strconv.Atoi(c.Query("page_size", "20"))
	status := UserStatus(c.Query("status"))
	profile := c.Query("profile")
	search := strings.ToLower(strings.TrimSpace(c.Query("search")))
	if e1 != nil || e2 != nil || page < 1 || size < 1 ||
		(status != "" && status != StatusActive && status != StatusInactive) || (profile != "" && !validProfile(profile)) {
		return writeError(c, 400, "validation_error", "Invalid filters or pagination")
	}
	users, err := s.service.repo.List()
	if err != nil {
		return writeError(c, 500, "internal_error", "Cannot list users")
	}
	matches := users[:0]
	for _, u := range users {
		if status != "" && u.Status != status {
			continue
		}
		if profile != "" && !hasProfile(u.Profiles, profile) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(u.Name+" "+u.Email+" "+u.Phone), search) {
			continue
		}
		matches = append(matches, u)
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].ID < matches[j].ID })
	total := len(matches)
	items := []fiber.Map{}
	if page-1 <= total/size {
		start := (page - 1) * size
		for _, u := range matches[start : start+min(size, total-start)] {
			item := userResponse(u)
			if u.Profiles == nil {
				item["profiles"] = []string{}
			}
			if u.ValidatedAt == nil {
				item["validated_at"] = nil
				item["validated_by"] = nil
			}
			items = append(items, item)
		}
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "page_size": size})
}

func (s *Service) changeUser(actor *User, id, action string, profiles []string) (*User, error) {
	if action == "validate" {
		if len(profiles) == 0 {
			return nil, ErrValidation
		}
		for _, p := range profiles {
			if !validProfile(p) {
				return nil, ErrValidation
			}
		}
	}
	return s.repo.Update(id, func(u *User) error {
		switch action {
		case "validate":
			if u.Status == StatusActive {
				return errConflict
			}
			now := s.clock().UTC()
			u.ValidatedAt = &now
			u.ValidatedBy = actor.ID
			u.Profiles = profiles
			u.Status = StatusActive
		case "deactivate":
			if u.ID == actor.ID {
				return errConflict
			}
			u.Status = StatusInactive
		case "reactivate":
			if len(u.Profiles) == 0 {
				return errConflict
			}
			u.Status = StatusActive
		default:
			return ErrValidation
		}
		return nil
	})
}

func (s *Server) changeUser(action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var body struct {
			Profiles []string `json:"profiles"`
		}
		if action == "validate" && c.BodyParser(&body) != nil {
			return writeError(c, 400, "validation_error", "Invalid request")
		}
		u, err := s.service.changeUser(c.Locals("user").(*User), c.Params("id"), action, body.Profiles)
		switch {
		case errors.Is(err, ErrValidation):
			return writeError(c, 400, "validation_error", "Valid profiles required")
		case errors.Is(err, errNotFound):
			return writeError(c, 404, "not_found", "User not found")
		case errors.Is(err, errConflict):
			return writeError(c, 409, "conflict", "Invalid status transition")
		case err != nil:
			return writeError(c, 500, "internal_error", "Cannot update user")
		}
		result := fiber.Map{"id": u.ID, "status": u.Status}
		if action != "deactivate" {
			result["profiles"] = u.Profiles
		}
		if action == "validate" {
			result["validated_at"] = u.ValidatedAt
			result["validated_by"] = u.ValidatedBy
		}
		return c.JSON(result)
	}
}
