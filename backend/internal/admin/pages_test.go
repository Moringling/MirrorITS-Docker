package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"hub.itstudio.club/backend/internal/store"
)

func TestHelpPage(t *testing.T) {
	_, handler := testServer(t)
	initial := call(handler, http.MethodGet, "/api/v1/pages/help", nil, nil, "")
	if initial.Code != http.StatusOK {
		t.Fatalf("public help page: %d %s", initial.Code, initial.Body.String())
	}
	var page store.SitePage
	if err := json.Unmarshal(initial.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Slug != "help" || page.Content != "" {
		t.Fatalf("help page should start empty: %+v", page)
	}

	session, cookie := loginForTest(t, handler)
	update := call(handler, http.MethodPut, "/api/v1/admin/pages/help", map[string]string{
		"content": "# 使用帮助\n\n这是帮助内容。",
	}, cookie, session.CSRF)
	if update.Code != http.StatusOK {
		t.Fatalf("update help page: %d %s", update.Code, update.Body.String())
	}
	if !strings.Contains(update.Body.String(), "使用帮助") {
		t.Fatalf("unexpected help page response: %s", update.Body.String())
	}
	after := call(handler, http.MethodGet, "/api/v1/pages/help", nil, nil, "")
	if !strings.Contains(after.Body.String(), "这是帮助内容") {
		t.Fatalf("public help page was not updated: %s", after.Body.String())
	}
	audit := call(handler, http.MethodGet, "/api/v1/admin/audit?page=1", nil, cookie, "")
	if !strings.Contains(audit.Body.String(), "page_update") {
		t.Fatalf("help update was not audited: %s", audit.Body.String())
	}
}
