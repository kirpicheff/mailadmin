package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/auth"
	"github.com/user/mailadmin/internal/db"
	"github.com/user/mailadmin/internal/models"
)

// ValidAPIScopes содержит допустимые значения scope для API-токенов
var ValidAPIScopes = map[string]bool{
	"mailbox:password": true,
	"mailboxes":        true,
	"aliases":          true,
	"domains":          true,
	"all":              true,
}

// parseScopes разбирает строку scope (через запятую) в срез без пустых элементов и дубликатов
func parseScopes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	res := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		res = append(res, s)
	}
	return res
}

// normalizeAndValidateScopes объединяет scope из строки и/или массива, валидирует и нормализует их
func normalizeAndValidateScopes(scopeStr string, scopesArr []string) (string, error) {
	var rawList []string
	if len(scopesArr) > 0 {
		for _, item := range scopesArr {
			rawList = append(rawList, parseScopes(item)...)
		}
	}
	if strings.TrimSpace(scopeStr) != "" {
		rawList = append(rawList, parseScopes(scopeStr)...)
	}

	if len(rawList) == 0 {
		return "", fmt.Errorf("at least one scope is required")
	}

	seen := make(map[string]bool, len(rawList))
	unique := make([]string, 0, len(rawList))
	for _, s := range rawList {
		if !ValidAPIScopes[s] {
			return "", fmt.Errorf("invalid scope: %s", s)
		}
		if s == "all" {
			return "all", nil
		}
		if !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}

	return strings.Join(unique, ","), nil
}

func init() {
	// Инициализация валидатора API токенов
	auth.APITokenValidator = func(tokenString string) (*auth.Claims, error) {
		var token models.APIToken
		if err := db.DB.Where("token = ? AND active = ?", tokenString, true).First(&token).Error; err != nil {
			return nil, fmt.Errorf("invalid or inactive api token")
		}

		if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
			return nil, fmt.Errorf("api token expired")
		}

		// Если токен найден и активен, возвращаем Claims.
		// Для API токенов SuperAdmin = true, но права ограничиваются через APIScopes и RequireScope.
		return &auth.Claims{
			Username:   "API_TOKEN",
			SuperAdmin: true,
			IsAPIToken: true,
			APIScopes:  parseScopes(token.Scope),
		}, nil
	}
}

// RegisterTokenHandlers регистрирует маршруты для управления API токенами
func RegisterTokenHandlers(g *echo.Group, secret string) {
	tokensGroup := g.Group("/system/api-tokens")
	tokensGroup.Use(auth.JWTMiddleware(secret))
	tokensGroup.Use(auth.SuperAdminMiddleware)

	// Список всех токенов
	tokensGroup.GET("", func(c echo.Context) error {
		var tokens []models.APIToken
		if err := db.DB.Order("id desc").Find(&tokens).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch tokens: " + err.Error()})
		}
		// Никогда не отдаем сами токены целиком при листинге в целях безопасности
		// В идеале мы отдаем только их часть или вообще не отдаем.
		for i := range tokens {
			if len(tokens[i].Token) > 10 {
				tokens[i].Token = tokens[i].Token[:10] + "..."
			}
		}
		return c.JSON(http.StatusOK, tokens)
	})

	// Создание токена
	tokensGroup.POST("", func(c echo.Context) error {
		type CreateRequest struct {
			Description string   `json:"description"`
			Scope       string   `json:"scope"`
			Scopes      []string `json:"scopes"`
		}

		var req CreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		req.Description = strings.TrimSpace(req.Description)
		if req.Description == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "description is required"})
		}

		normalizedScope, err := normalizeAndValidateScopes(req.Scope, req.Scopes)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		// Генерация безопасного токена
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to generate token"})
		}
		tokenString := "ma_tk_" + hex.EncodeToString(b)

		token := models.APIToken{
			Token:       tokenString,
			Description: req.Description,
			Scope:       normalizedScope,
			CreatedAt:   time.Now(),
			Active:      true,
		}

		if err := db.DB.Create(&token).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to save token"})
		}

		// Отдаем полный токен только при создании
		return c.JSON(http.StatusOK, token)
	})

	// Удаление токена (или отключение)
	tokensGroup.DELETE("/:id", func(c echo.Context) error {
		id := c.Param("id")
		if err := db.DB.Where("id = ?", id).Delete(&models.APIToken{}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete token"})
		}
		return c.JSON(http.StatusOK, map[string]string{"message": "token deleted"})
	})
}
