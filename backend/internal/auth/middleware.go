package auth

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

// APITokenValidator устанавливается извне (из пакета api), чтобы избежать циклической зависимости
var APITokenValidator func(token string) (*Claims, error)

// JWTMiddleware проверяет Access Token в заголовке Authorization
func JWTMiddleware(secret string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			authHeader := c.Request().Header.Get("Authorization")
			if authHeader == "" {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "missing authorization header"})
			}

			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid authorization header format"})
			}

			tokenString := parts[1]

			var claims *Claims
			var err error

			if strings.HasPrefix(tokenString, "ma_tk_") && APITokenValidator != nil {
				claims, err = APITokenValidator(tokenString)
			} else {
				claims, err = ValidateToken(tokenString, secret)
			}

			if err != nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid or expired token"})
			}

			// Сохраняем claims в контекст
			c.Set("user", claims)
			return next(c)
		}
	}
}

// SuperAdminMiddleware разрешает доступ только суперадминам (и API-токенам со scope "all")
func SuperAdminMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, ok := c.Get("user").(*Claims)
		if !ok || user == nil || !user.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "superadmin privileges required"})
		}
		if user.IsAPIToken && !user.HasScope("all") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "insufficient api token scope"})
		}
		return next(c)
	}
}

// RequireScope проверяет, что API-токен обладает хотя бы одним из указанных scope (или "all").
// Для обычных JWT-пользователей проверка пропускается.
func RequireScope(scopes ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			user, ok := c.Get("user").(*Claims)
			if !ok || user == nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			}
			if user.IsAPIToken && !user.HasScope(scopes...) {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "insufficient api token scope"})
			}
			return next(c)
		}
	}
}
