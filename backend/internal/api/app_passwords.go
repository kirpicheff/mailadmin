package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/audit"
	"github.com/user/mailadmin/internal/auth"
	"github.com/user/mailadmin/internal/db"
	"github.com/user/mailadmin/internal/models"
	"gorm.io/gorm"
)

// AppPasswordItemResponse описывает один дополнительный пароль приложения (без хэша пароля)
type AppPasswordItemResponse struct {
	ID        uint      `json:"id"`
	Label     string    `json:"label"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RegisterAppPasswordHandlers регистрирует маршруты управления дополнительными паролями приложений для ящиков
func RegisterAppPasswordHandlers(mailboxesManage *echo.Group) {
	// Получение списка дополнительных паролей ящика
	mailboxesManage.GET("/:username/app-passwords", func(c echo.Context) error {
		box, _, errResp := getAuthorizedMailbox(c)
		if errResp != nil {
			return errResp
		}

		var records []models.MailboxAppPassword
		if err := db.DB.
			Where("username = ?", box.Username).
			Order("created_at DESC, id DESC").
			Find(&records).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch app passwords"})
		}

		items := make([]AppPasswordItemResponse, 0, len(records))
		for i := range records {
			items = append(items, buildAppPasswordItem(&records[i]))
		}

		return c.JSON(http.StatusOK, items)
	})

	// Создание нового дополнительного пароля приложения для ящика
	mailboxesManage.POST("/:username/app-passwords", func(c echo.Context) error {
		box, claims, errResp := getAuthorizedMailbox(c)
		if errResp != nil {
			return errResp
		}

		type CreateAppPasswordRequest struct {
			Password string `json:"password"`
			Label    string `json:"label"`
			Active   *bool  `json:"active"`
		}

		var req CreateAppPasswordRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		// Пустой пароль запрещён
		if strings.TrimSpace(req.Password) == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "password cannot be empty"})
		}

		label := truncateRunes(strings.TrimSpace(req.Label), 100)
		active := true
		if req.Active != nil {
			active = *req.Active
		}

		// Хэширование строго в чистом виде SHA512-CRYPT ($6$...) без префикса {SHA512-CRYPT}
		hash, err := auth.GenerateHash(req.Password)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to hash password"})
		}
		hash = strings.TrimPrefix(hash, "{SHA512-CRYPT}")
		if !strings.HasPrefix(hash, "$6$") {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "invalid password hash format"})
		}

		now := time.Now()
		rec := models.MailboxAppPassword{
			Username:  box.Username,
			Password:  hash,
			Label:     label,
			Active:    active,
			CreatedAt: now,
			UpdatedAt: now,
		}

		if err := db.DB.Create(&rec).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create app password"})
		}

		audit.Log(db.DB, claims.Username, box.Domain, "create app password", fmt.Sprintf("%s (id=%d, label=%s)", box.Username, rec.ID, rec.Label))
		return c.JSON(http.StatusCreated, buildAppPasswordItem(&rec))
	})

	// Переключение статуса активности конкретного дополнительного пароля по id без смены пароля
	mailboxesManage.PATCH("/:username/app-passwords/:id/status", func(c echo.Context) error {
		box, claims, errResp := getAuthorizedMailbox(c)
		if errResp != nil {
			return errResp
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid app password id"})
		}

		type ToggleStatusRequest struct {
			Active *bool `json:"active"`
		}

		var req ToggleStatusRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if req.Active == nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "active field is required"})
		}

		var rec models.MailboxAppPassword
		if err := db.DB.Where("id = ? AND username = ?", id, box.Username).First(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "app password not found"})
			}
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch app password"})
		}

		now := time.Now()
		if err := db.DB.Model(&rec).Updates(map[string]interface{}{
			"active":     *req.Active,
			"updated_at": now,
		}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to update app password status"})
		}

		rec.Active = *req.Active
		rec.UpdatedAt = now

		audit.Log(db.DB, claims.Username, box.Domain, "toggle app password status", fmt.Sprintf("%s (id=%d) -> %v", box.Username, rec.ID, *req.Active))
		return c.JSON(http.StatusOK, buildAppPasswordItem(&rec))
	})

	// Удаление конкретного дополнительного пароля по id
	mailboxesManage.DELETE("/:username/app-passwords/:id", func(c echo.Context) error {
		box, claims, errResp := getAuthorizedMailbox(c)
		if errResp != nil {
			return errResp
		}

		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid app password id"})
		}

		if err := db.DB.Where("id = ? AND username = ?", id, box.Username).Delete(&models.MailboxAppPassword{}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete app password"})
		}

		audit.Log(db.DB, claims.Username, box.Domain, "delete app password", fmt.Sprintf("%s (id=%d)", box.Username, id))
		return c.NoContent(http.StatusNoContent)
	})
}

// getAuthorizedMailbox проверяет существование почтового ящика и права администратора на его домен
func getAuthorizedMailbox(c echo.Context) (*models.Mailbox, *auth.Claims, error) {
	username := strings.TrimSpace(c.Param("username"))
	if username == "" {
		return nil, nil, c.JSON(http.StatusBadRequest, map[string]string{"error": "username is required"})
	}

	var box models.Mailbox
	if err := db.DB.Select("username, domain").Where("username = ?", username).First(&box).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, c.JSON(http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		}
		return nil, nil, c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch mailbox"})
	}

	claims := c.Get("user").(*auth.Claims)
	if !hasDomainAccess(claims, box.Domain) {
		return nil, nil, c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
	}

	return &box, claims, nil
}

// buildAppPasswordItem формирует безопасный объект ответа без хэша пароля
func buildAppPasswordItem(rec *models.MailboxAppPassword) AppPasswordItemResponse {
	return AppPasswordItemResponse{
		ID:        rec.ID,
		Label:     rec.Label,
		Active:    rec.Active,
		CreatedAt: rec.CreatedAt,
		UpdatedAt: rec.UpdatedAt,
	}
}

// truncateRunes безопасно обрезает строку по количеству символов (рун), не повреждая UTF-8
func truncateRunes(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxLen])
}
