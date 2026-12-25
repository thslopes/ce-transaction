package accesshttp

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdministration(t *testing.T) {
	s, tokens, _ := newTestServer(t, func(r *MemoryUserRepository) {
		r.CreateUserForTest("Sam", "sam@example.com", "123", "pass", StatusInactive, nil)
		r.CreateUserForTest("Requester", "requester@example.com", "456", "requester-password", StatusActive, []string{"requester"})
	})
	call := func(role, path, body string, want int) map[string]any {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if role != "" {
			req.Header.Set("Authorization", "Bearer "+tokens[role])
		}
		res, err := s.App().Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s got %d want %d", path, res.StatusCode, want)
		}
		var result map[string]any
		if err = json.NewDecoder(res.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	const base = "/users/usr_002/"
	const valid = `{"profiles":["approver"]}`
	for _, path := range []string{"/users", base + "validate", base + "deactivate", base + "reactivate"} {
		body := valid
		if path == "/users" {
			body = ""
		}
		call("", path, body, 401)
		call("requester", path, body, 403)
	}
	call("admin", "/users?page=0", "", 400)
	call("admin", "/users/missing/validate", valid, 404)
	call("admin", base+"reactivate", "{}", 409)
	for _, body := range []string{"{}", `{"profiles":["fake"]}`} {
		call("admin", base+"validate", body, 400)
	}
	u := call("admin", base+"validate", valid, 200)
	if u["validated_by"] != "usr_001" || u["status"] != "active" {
		t.Fatal(u)
	}
	call("admin", base+"validate", valid, 409)
	if call("admin", base+"deactivate", "{}", 200)["status"] != "inactive" {
		t.Fatal("still active")
	}
	call("admin", base+"reactivate", "{}", 200)
	page := call("admin", "/users?profile=approver&search=SAM&status=active&page_size=1", "", 200)
	if page["total"] != float64(1) || page["items"].([]any)[0].(map[string]any)["validated_by"] != "usr_001" {
		t.Fatal(page)
	}
	call("admin", "/users/usr_003/deactivate", "{}", 200)
	call("requester", "/me", "", 401)
}
