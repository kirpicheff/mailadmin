package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestClaimsHasScope(t *testing.T) {
	tests := []struct {
		name     string
		claims   *Claims
		required []string
		want     bool
	}{
		{
			name:     "nil claims",
			claims:   nil,
			required: []string{"mailboxes"},
			want:     false,
		},
		{
			name: "обычный JWT пользователь проходит проверку scope",
			claims: &Claims{
				Username:   "admin@example.com",
				SuperAdmin: false,
				IsAPIToken: false,
			},
			required: []string{"mailboxes"},
			want:     true,
		},
		{
			name: "API токен со scope all имеет доступ ко всему",
			claims: &Claims{
				Username:   "API_TOKEN",
				SuperAdmin: true,
				IsAPIToken: true,
				APIScopes:  []string{"all"},
			},
			required: []string{"domains"},
			want:     true,
		},
		{
			name: "API токен с несколькими scope проходит по совпадению",
			claims: &Claims{
				Username:   "API_TOKEN",
				SuperAdmin: true,
				IsAPIToken: true,
				APIScopes:  []string{"mailboxes", "aliases"},
			},
			required: []string{"aliases"},
			want:     true,
		},
		{
			name: "API токен с несколькими scope не проходит на чужой ресурс",
			claims: &Claims{
				Username:   "API_TOKEN",
				SuperAdmin: true,
				IsAPIToken: true,
				APIScopes:  []string{"mailboxes", "aliases"},
			},
			required: []string{"domains"},
			want:     false,
		},
		{
			name: "API токен mailbox:password проходит на смену пароля",
			claims: &Claims{
				Username:   "API_TOKEN",
				SuperAdmin: true,
				IsAPIToken: true,
				APIScopes:  []string{"mailbox:password"},
			},
			required: []string{"mailbox:password", "mailboxes"},
			want:     true,
		},
		{
			name: "API токен mailbox:password не проходит на управление ящиками",
			claims: &Claims{
				Username:   "API_TOKEN",
				SuperAdmin: true,
				IsAPIToken: true,
				APIScopes:  []string{"mailbox:password"},
			},
			required: []string{"mailboxes"},
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.claims.HasScope(tt.required...); got != tt.want {
				t.Fatalf("HasScope(%v) = %v, want %v", tt.required, got, tt.want)
			}
		})
	}
}

func TestRequireScopeMiddleware(t *testing.T) {
	e := echo.New()
	okHandler := func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	run := func(claims *Claims, required ...string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if claims != nil {
			c.Set("user", claims)
		}
		mw := RequireScope(required...)
		_ = mw(okHandler)(c)
		return rec.Code
	}

	if code := run(nil, "mailboxes"); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without user, got %d", code)
	}

	jwtUser := &Claims{Username: "admin@example.com", SuperAdmin: false, IsAPIToken: false}
	if code := run(jwtUser, "mailboxes"); code != http.StatusOK {
		t.Fatalf("expected 200 for regular JWT user, got %d", code)
	}

	limitedToken := &Claims{Username: "API_TOKEN", SuperAdmin: true, IsAPIToken: true, APIScopes: []string{"mailbox:password"}}
	if code := run(limitedToken, "mailbox:password", "mailboxes"); code != http.StatusOK {
		t.Fatalf("expected 200 for matching scope, got %d", code)
	}
	if code := run(limitedToken, "mailboxes"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-matching scope, got %d", code)
	}

	allToken := &Claims{Username: "API_TOKEN", SuperAdmin: true, IsAPIToken: true, APIScopes: []string{"all"}}
	if code := run(allToken, "domains"); code != http.StatusOK {
		t.Fatalf("expected 200 for all scope, got %d", code)
	}
}

func TestSuperAdminMiddlewareWithAPIToken(t *testing.T) {
	e := echo.New()
	okHandler := func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	run := func(claims *Claims) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if claims != nil {
			c.Set("user", claims)
		}
		_ = SuperAdminMiddleware(okHandler)(c)
		return rec.Code
	}

	// Ограниченный API-токен не должен проходить SuperAdminMiddleware
	limitedToken := &Claims{Username: "API_TOKEN", SuperAdmin: true, IsAPIToken: true, APIScopes: []string{"mailboxes"}}
	if code := run(limitedToken); code != http.StatusForbidden {
		t.Fatalf("expected 403 for limited API token, got %d", code)
	}

	// API-токен со scope "all" должен проходить
	allToken := &Claims{Username: "API_TOKEN", SuperAdmin: true, IsAPIToken: true, APIScopes: []string{"all"}}
	if code := run(allToken); code != http.StatusOK {
		t.Fatalf("expected 200 for all API token, got %d", code)
	}

	// Обычный суперадмин должен проходить
	superAdmin := &Claims{Username: "root@example.com", SuperAdmin: true, IsAPIToken: false}
	if code := run(superAdmin); code != http.StatusOK {
		t.Fatalf("expected 200 for superadmin JWT, got %d", code)
	}
}

