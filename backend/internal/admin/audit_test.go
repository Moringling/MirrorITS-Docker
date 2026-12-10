package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"hub.itstudio.club/backend/internal/store"
)

func TestAdminAuditLog(t *testing.T) {
	_, handler := testServer(t)
	session, cookie := loginForTest(t, handler)

	// A failed login should be recorded without creating a session.
	denied := call(handler, http.MethodPost, "/api/v1/admin/login", map[string]string{
		"username": "admin", "password": "wrong password",
	}, nil, "")
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("denied login: %d %s", denied.Code, denied.Body.String())
	}

	update := call(handler, http.MethodPut, "/api/v1/admin/repositories/library/nginx", map[string]any{
		"description": "fast web server",
		"readme":      "# Nginx",
		"category":    "docker",
		"website":     "https://nginx.org/",
		"visible":     true,
	}, cookie, session.CSRF)
	if update.Code != http.StatusOK {
		t.Fatalf("update repository: %d %s", update.Code, update.Body.String())
	}

	if unauth := call(handler, http.MethodGet, "/api/v1/admin/audit?page=1", nil, nil, ""); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("audit without a session should be unauthorized: %d", unauth.Code)
	}
	if invalid := call(handler, http.MethodGet, "/api/v1/admin/audit?page=0", nil, cookie, ""); invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid audit page should be rejected: %d", invalid.Code)
	}

	response := call(handler, http.MethodGet, "/api/v1/admin/audit?page=1", nil, cookie, "")
	if response.Code != http.StatusOK {
		t.Fatalf("read audit: %d %s", response.Code, response.Body.String())
	}
	var page store.AuditPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || page.Page != 1 || page.PageSize != auditPageSize || page.TotalPages != 1 {
		t.Fatalf("unexpected audit page: %+v", page)
	}
	expected := map[string]string{
		"login":             "denied",
		"repository_update": "success",
	}
	for _, entry := range page.Items {
		if entry.Username != "admin" {
			t.Fatalf("unexpected audit actor: %+v", entry)
		}
		if want, ok := expected[entry.Action]; ok {
			if entry.Result != want {
				t.Fatalf("unexpected audit result for %s: %+v", entry.Action, entry)
			}
			delete(expected, entry.Action)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing audit entries: %+v (entries: %+v)", expected, page.Items)
	}
	foundTarget := false
	for _, entry := range page.Items {
		if entry.Action == "repository_update" && entry.Target == "docker~library/nginx" {
			foundTarget = true
		}
	}
	if !foundTarget || !strings.Contains(response.Body.String(), `"total":3`) {
		t.Fatalf("repository audit target missing: %s", response.Body.String())
	}
}
