package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/audit"
	"github.com/user/mailadmin/internal/auth"
	"github.com/user/mailadmin/internal/db"
	"github.com/user/mailadmin/internal/models"
)

// RegisterAliasHandlers регистрирует маршруты управления алиасами
func RegisterAliasHandlers(g *echo.Group, secret string) {
	aliasGroup := g.Group("/aliases")
	aliasGroup.Use(auth.JWTMiddleware(secret))
	aliasGroup.Use(auth.RequireScope("aliases"))

	// Список алиасов
	aliasGroup.GET("", func(c echo.Context) error {
		domain := c.QueryParam("domain")
		search := c.QueryParam("search")
		page, _ := strconv.Atoi(c.QueryParam("page"))
		limit, _ := strconv.Atoi(c.QueryParam("limit"))

		if page <= 0 {
			page = 1
		}
		if limit <= 0 {
			limit = 50
		}
		offset := (page - 1) * limit

		claims := c.Get("user").(*auth.Claims)
		dbQuery := db.DB.Model(&models.Alias{}).Where("address != goto")

		if !claims.SuperAdmin {
			dbQuery = dbQuery.Where("domain IN (?)", db.DB.Table("domain_admins").Select("domain").Where("username = ?", claims.Username))
		}

		if search != "" {
			s := "%" + strings.ToLower(search) + "%"
			dbQuery = dbQuery.Where("LOWER(address) LIKE ? OR LOWER(goto) LIKE ?", s, s)
		} else if domain != "" {
			dbQuery = dbQuery.Where("domain = ?", domain)
		} else {
			return c.JSON(http.StatusOK, []models.Alias{})
		}

		// Фильтр по первой букве (алфавитная пагинация)
		if letter := c.QueryParam("letter"); letter != "" {
			dbQuery = dbQuery.Where("address LIKE ?", letter+"%")
		}

		// Фильтр по статусу
		if active := c.QueryParam("active"); active != "" {
			dbQuery = dbQuery.Where("active = ?", active == "true")
		}

		var total int64
		dbQuery.Count(&total)

		var aliases []models.Alias
		if err := dbQuery.Offset(offset).Limit(limit).Order("address ASC").Find(&aliases).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch aliases"})
		}

		c.Response().Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
		return c.JSON(http.StatusOK, aliases)
	})

	// Создание алиаса
	aliasGroup.POST("", func(c echo.Context) error {
		type CreateRequest struct {
			Address string `json:"address" validate:"required,email_or_catchall"`
			Goto    string `json:"goto" validate:"required"` // Может быть списком через запятую
			Domain  string `json:"domain" validate:"required,fqdn"`
			Active  bool   `json:"active"`
		}
		var req CreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		// Защита от случайного ввода полного email с повтором домена
		req.Address = strings.ToLower(strings.TrimSpace(req.Address))
		req.Domain = strings.ToLower(strings.TrimSpace(req.Domain))
		if atCount := strings.Count(req.Address, "@"); atCount > 1 {
			firstAt := strings.Index(req.Address, "@")
			lastAt := strings.LastIndex(req.Address, "@")
			req.Address = req.Address[:firstAt] + "@" + req.Address[lastAt+1:]
		}

		if err := c.Validate(&req); err != nil {
			return err
		}

		// Проверяем, что домен в адресе совпадает с указанным доменом
		parts := strings.Split(req.Address, "@")
		if len(parts) != 2 || parts[1] != req.Domain {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "address domain must match request domain"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, req.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		if req.Goto == "[ALL_MAILBOXES]" && !claims.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "only superadmins can manage global aliases"})
		}

		alias := models.Alias{
			Address:  req.Address,
			Goto:     req.Goto,
			Domain:   req.Domain,
			Active:   req.Active,
			Created:  time.Now(),
			Modified: time.Now(),
		}

		if err := db.DB.Create(&alias).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create alias"})
		}

		audit.Log(db.DB, claims.Username, alias.Domain, "create alias", alias.Address)

		return c.JSON(http.StatusCreated, alias)
	})

	// Обновление алиаса
	aliasGroup.PUT("/:address", func(c echo.Context) error {
		address := c.Param("address")
		var existing models.Alias
		if err := db.DB.Where("address = ?", address).First(&existing).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "alias not found"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, existing.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		type UpdateRequest struct {
			Goto   string `json:"goto" validate:"required"`
			Active bool   `json:"active"`
		}
		var req UpdateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if err := c.Validate(&req); err != nil {
			return err
		}

		if (existing.Goto == "[ALL_MAILBOXES]" || req.Goto == "[ALL_MAILBOXES]") && !claims.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "only superadmins can manage global aliases"})
		}

		updates := map[string]interface{}{
			"goto":     req.Goto,
			"active":   req.Active,
			"modified": time.Now(),
		}

		if err := db.DB.Model(&existing).Updates(updates).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to update alias"})
		}

		audit.Log(db.DB, claims.Username, existing.Domain, "update alias", existing.Address)

		return c.JSON(http.StatusOK, existing)
	})

	// Удаление алиаса
	aliasGroup.DELETE("/:address", func(c echo.Context) error {
		address := c.Param("address")
		var existing models.Alias
		if err := db.DB.Where("address = ?", address).First(&existing).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "alias not found"})
		}

		claims := c.Get("user").(*auth.Claims)
		if existing.Goto == "[ALL_MAILBOXES]" && !claims.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "only superadmins can manage global aliases"})
		}

		if !hasDomainAccess(claims, existing.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		if err := db.DB.Where("address = ?", address).Delete(&models.Alias{}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete alias"})
		}

		audit.Log(db.DB, claims.Username, existing.Domain, "delete alias", address)

		return c.NoContent(http.StatusNoContent)
	})

	// Массовый импорт рассылок (алиасов) из CSV
	aliasGroup.POST("/batch/import", func(c echo.Context) error {
		type ImportAliasItem struct {
			Address string   `json:"address"`
			Goto    []string `json:"goto"`
			Active  *bool    `json:"active"`
		}
		type BatchImportRequest struct {
			DefaultDomain string            `json:"default_domain"`
			DefaultActive bool              `json:"default_active"`
			ExistingMode  string            `json:"existing_mode"` // skip, merge, replace
			Items         []ImportAliasItem `json:"items"`
		}
		type ImportAliasResult struct {
			Address    string `json:"address"`
			Recipients int    `json:"recipients"`
			Status     string `json:"status"`
			Message    string `json:"message,omitempty"`
		}

		var req BatchImportRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if len(req.Items) == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "items list is empty"})
		}

		existingMode := strings.ToLower(strings.TrimSpace(req.ExistingMode))
		if existingMode != "skip" && existingMode != "merge" && existingMode != "replace" {
			existingMode = "skip"
		}

		claims := c.Get("user").(*auth.Claims)
		defaultDomain := strings.ToLower(strings.TrimSpace(req.DefaultDomain))

		// Кэш проверки доменов, прав доступа и лимитов на время запроса
		domainAccessCache := make(map[string]bool)
		domainCache := make(map[string]*models.Domain)
		domainAliasCount := make(map[string]int64)

		isValidEmail := func(addr string) bool {
			parts := strings.Split(addr, "@")
			return len(parts) == 2 && parts[0] != "" && parts[1] != "" &&
				!strings.ContainsAny(addr, " \t\r\n,;") && strings.Contains(parts[1], ".")
		}

		createdCount, updatedCount, skippedCount, failedCount := 0, 0, 0, 0
		results := make([]ImportAliasResult, 0, len(req.Items))

		for _, item := range req.Items {
			address := strings.ToLower(strings.TrimSpace(item.Address))
			if address == "" {
				failedCount++
				results = append(results, ImportAliasResult{
					Address: item.Address,
					Status:  "error",
					Message: "empty address",
				})
				continue
			}

			if !strings.Contains(address, "@") && defaultDomain != "" {
				address = address + "@" + defaultDomain
			}

			if !isValidEmail(address) {
				failedCount++
				results = append(results, ImportAliasResult{
					Address: address,
					Status:  "error",
					Message: "invalid address format",
				})
				continue
			}

			// Очистка, валидация и дедупликация списка получателей
			seen := make(map[string]bool, len(item.Goto))
			cleanGoto := make([]string, 0, len(item.Goto))
			invalidRcpts := 0
			for _, raw := range item.Goto {
				rcpt := strings.ToLower(strings.TrimSpace(raw))
				if rcpt == "" {
					continue
				}
				if !isValidEmail(rcpt) {
					invalidRcpts++
					continue
				}
				if !seen[rcpt] {
					seen[rcpt] = true
					cleanGoto = append(cleanGoto, rcpt)
				}
			}

			if len(cleanGoto) == 0 {
				failedCount++
				msg := "empty recipients list"
				if invalidRcpts > 0 {
					msg = "no valid recipients"
				}
				results = append(results, ImportAliasResult{
					Address: address,
					Status:  "error",
					Message: msg,
				})
				continue
			}

			domain := strings.Split(address, "@")[1]

			// Проверка прав доступа к домену
			allowed, ok := domainAccessCache[domain]
			if !ok {
				allowed = hasDomainAccess(claims, domain)
				domainAccessCache[domain] = allowed
			}
			if !allowed {
				failedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(cleanGoto),
					Status:     "error",
					Message:    "access denied to domain",
				})
				continue
			}

			// Проверка существования домена и подсчёт текущих алиасов
			domainRec, exists := domainCache[domain]
			if !exists {
				var rec models.Domain
				if err := db.DB.Where("domain = ?", domain).First(&rec).Error; err == nil {
					domainRec = &rec
					var count int64
					db.DB.Model(&models.Alias{}).Where("domain = ? AND address != goto", domain).Count(&count)
					domainAliasCount[domain] = count
				}
				domainCache[domain] = domainRec
			}
			if domainRec == nil {
				failedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(cleanGoto),
					Status:     "error",
					Message:    "domain not found",
				})
				continue
			}

			// Защита от перезаписи существующего почтового ящика
			var mailboxCount int64
			db.DB.Model(&models.Mailbox{}).Where("username = ?", address).Count(&mailboxCount)
			if mailboxCount > 0 {
				failedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(cleanGoto),
					Status:     "error",
					Message:    "mailbox with this address already exists",
				})
				continue
			}

			// Проверка существования алиаса
			var existing models.Alias
			err := db.DB.Where("address = ?", address).First(&existing).Error
			if err == nil {
				if existing.Goto == "[ALL_MAILBOXES]" && !claims.SuperAdmin {
					failedCount++
					results = append(results, ImportAliasResult{
						Address:    address,
						Recipients: len(cleanGoto),
						Status:     "error",
						Message:    "only superadmins can manage global aliases",
					})
					continue
				}

				if existingMode == "skip" {
					skippedCount++
					results = append(results, ImportAliasResult{
						Address:    address,
						Recipients: len(cleanGoto),
						Status:     "skipped",
						Message:    "already exists",
					})
					continue
				}

				var finalGoto []string
				detailMsg := ""
				if existingMode == "merge" {
					if existing.Goto == "[ALL_MAILBOXES]" {
						failedCount++
						results = append(results, ImportAliasResult{
							Address:    address,
							Recipients: len(cleanGoto),
							Status:     "error",
							Message:    "cannot merge with global alias",
						})
						continue
					}
					mergedSeen := make(map[string]bool)
					for _, part := range strings.Split(existing.Goto, ",") {
						p := strings.ToLower(strings.TrimSpace(part))
						if p != "" && !mergedSeen[p] {
							mergedSeen[p] = true
							finalGoto = append(finalGoto, p)
						}
					}
					added := 0
					for _, rcpt := range cleanGoto {
						if !mergedSeen[rcpt] {
							mergedSeen[rcpt] = true
							finalGoto = append(finalGoto, rcpt)
							added++
						}
					}
					if added == 0 {
						skippedCount++
						results = append(results, ImportAliasResult{
							Address:    address,
							Recipients: len(finalGoto),
							Status:     "skipped",
							Message:    "no new recipients",
						})
						continue
					}
					detailMsg = fmt.Sprintf("+%d", added)
				} else {
					// replace
					finalGoto = cleanGoto
				}

				updates := map[string]interface{}{
					"goto":     strings.Join(finalGoto, ","),
					"modified": time.Now(),
				}
				if item.Active != nil {
					updates["active"] = *item.Active
				}

				if err := db.DB.Model(&models.Alias{}).Where("address = ?", address).Updates(updates).Error; err != nil {
					failedCount++
					results = append(results, ImportAliasResult{
						Address:    address,
						Recipients: len(finalGoto),
						Status:     "error",
						Message:    err.Error(),
					})
					continue
				}

				updatedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(finalGoto),
					Status:     "updated",
					Message:    detailMsg,
				})
				continue
			}

			// Проверка лимита алиасов в домене
			if domainRec.Aliases > 0 && domainAliasCount[domain] >= int64(domainRec.Aliases) {
				failedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(cleanGoto),
					Status:     "error",
					Message:    "domain alias limit reached",
				})
				continue
			}

			active := req.DefaultActive
			if item.Active != nil {
				active = *item.Active
			}

			now := time.Now()
			alias := models.Alias{
				Address:  address,
				Goto:     strings.Join(cleanGoto, ","),
				Domain:   domain,
				Active:   active,
				Created:  now,
				Modified: now,
			}

			if err := db.DB.Create(&alias).Error; err != nil {
				failedCount++
				results = append(results, ImportAliasResult{
					Address:    address,
					Recipients: len(cleanGoto),
					Status:     "error",
					Message:    err.Error(),
				})
				continue
			}

			domainAliasCount[domain]++
			createdCount++
			results = append(results, ImportAliasResult{
				Address:    address,
				Recipients: len(cleanGoto),
				Status:     "created",
			})
		}

		auditTarget := defaultDomain
		if auditTarget == "" {
			auditTarget = "multiple"
		}
		audit.Log(db.DB, claims.Username, auditTarget, "batch import aliases",
			fmt.Sprintf("created=%d, updated=%d, skipped=%d, failed=%d", createdCount, updatedCount, skippedCount, failedCount))

		return c.JSON(http.StatusOK, map[string]interface{}{
			"created": createdCount,
			"updated": updatedCount,
			"skipped": skippedCount,
			"failed":  failedCount,
			"results": results,
		})
	})

	// --- Алиасы доменов ---

	domainAliasGroup := aliasGroup.Group("/domain-aliases")

	domainAliasGroup.GET("", func(c echo.Context) error {
		domain := c.QueryParam("domain")
		search := c.QueryParam("search")

		claims := c.Get("user").(*auth.Claims)
		dbQuery := db.DB.Model(&models.AliasDomain{})

		if !claims.SuperAdmin {
			dbQuery = dbQuery.Where("target_domain IN (?)", db.DB.Table("domain_admins").Select("domain").Where("username = ?", claims.Username))
		}

		if search != "" {
			s := "%" + strings.ToLower(search) + "%"
			dbQuery = dbQuery.Where("LOWER(alias_domain) LIKE ? OR LOWER(target_domain) LIKE ?", s, s)
		} else if domain != "" {
			dbQuery = dbQuery.Where("target_domain = ?", domain)
		} else {
			return c.JSON(http.StatusOK, []models.AliasDomain{})
		}

		// Фильтр по первой букве (алфавитная пагинация)
		if letter := c.QueryParam("letter"); letter != "" {
			dbQuery = dbQuery.Where("alias_domain LIKE ?", letter+"%")
		}

		var aliases []models.AliasDomain
		if err := dbQuery.Find(&aliases).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to fetch domain aliases"})
		}
		return c.JSON(http.StatusOK, aliases)
	})

	domainAliasGroup.POST("", func(c echo.Context) error {
		var alias models.AliasDomain
		if err := c.Bind(&alias); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !claims.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "only superadmins can create domain aliases"})
		}

		alias.Created = time.Now()
		alias.Modified = time.Now()
		if err := db.DB.Create(&alias).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create domain alias"})
		}

		audit.Log(db.DB, claims.Username, alias.TargetDomain, "create domain alias", alias.AliasDomain)

		return c.JSON(http.StatusCreated, alias)
	})

	domainAliasGroup.DELETE("/:alias_domain", func(c echo.Context) error {
		aliasDomain := c.Param("alias_domain")
		var existing models.AliasDomain
		db.DB.Select("target_domain").Where("alias_domain = ?", aliasDomain).First(&existing)

		claims := c.Get("user").(*auth.Claims)
		if !claims.SuperAdmin {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "only superadmins can delete domain aliases"})
		}

		if err := db.DB.Where("alias_domain = ?", aliasDomain).Delete(&models.AliasDomain{}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete domain alias"})
		}

		audit.Log(db.DB, claims.Username, existing.TargetDomain, "delete domain alias", aliasDomain)

		return c.NoContent(http.StatusNoContent)
	})
}
