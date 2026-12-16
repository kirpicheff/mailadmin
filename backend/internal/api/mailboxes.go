package api

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "github.com/GehirnInc/crypt/sha512_crypt"
	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/audit"
	"github.com/user/mailadmin/internal/auth"
	"github.com/user/mailadmin/internal/db"
	"github.com/user/mailadmin/internal/mail"
	"github.com/user/mailadmin/internal/models"
)

// RegisterMailboxHandlers регистрирует маршруты управления почтовыми ящиками
func RegisterMailboxHandlers(g *echo.Group, secret string) {
	mailboxes := g.Group("/mailboxes")
	mailboxes.Use(auth.JWTMiddleware(secret))

	// Группа маршрутов управления ящиками (для API-токенов требуется scope "mailboxes" или "all")
	mailboxesManage := mailboxes.Group("", auth.RequireScope("mailboxes"))

	// Список ящиков (с фильтром по домену)
	mailboxesManage.GET("", func(c echo.Context) error {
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
		dbQuery := db.DB.Model(&models.Mailbox{})

		// Фильтр по правам админа
		if !claims.SuperAdmin {
			dbQuery = dbQuery.Where("mailbox.domain IN (?)", db.DB.Table("domain_admins").Select("domain").Where("username = ?", claims.Username))
		}

		// Если есть поиск - ищем по всем доступным доменам
		if search != "" {
			s := "%" + strings.ToLower(search) + "%"
			dbQuery = dbQuery.Where("(LOWER(mailbox.username) LIKE ? OR LOWER(mailbox.name) LIKE ?)", s, s)
		} else if domain != "" {
			dbQuery = dbQuery.Where("mailbox.domain = ?", domain)
		} else {
			// Если домен не указан и поиска нет - ничего не возвращаем или первый домен
			return c.JSON(http.StatusOK, []models.Mailbox{})
		}

		// Фильтр по первой букве (алфавитная пагинация)
		if letter := c.QueryParam("letter"); letter != "" {
			dbQuery = dbQuery.Where("mailbox.username LIKE ?", letter+"%")
		}

		// Фильтр по статусу
		if active := c.QueryParam("active"); active != "" {
			dbQuery = dbQuery.Where("mailbox.active = ?", active == "true")
		}

		var total int64
		dbQuery.Count(&total)

		type MailboxWithQuota struct {
			models.Mailbox
			QuotaUsed         int64 `json:"quota_used"`
			Messages          int   `json:"messages"`
			AppPasswordCount  int   `json:"app_password_count"`
			AppPasswordExists bool  `json:"app_password_exists"`
			AppPasswordActive bool  `json:"app_password_active"`
		}

		var mailboxes []MailboxWithQuota

		// Используем алиасы m и q для ясности
		err := dbQuery.
			Select("mailbox.*, COALESCE(quota2.bytes, 0) as quota_used, COALESCE(quota2.messages, 0) as messages, COALESCE(app_pw.app_password_count, 0) as app_password_count, (COALESCE(app_pw.app_password_count, 0) > 0) as app_password_exists, COALESCE(app_pw.app_password_active, 0) as app_password_active").
			Joins("LEFT JOIN quota2 ON quota2.username = mailbox.username").
			Joins("LEFT JOIN (SELECT username, COUNT(*) AS app_password_count, MAX(active) AS app_password_active FROM ma_mailbox_app_passwords GROUP BY username) app_pw ON app_pw.username = mailbox.username").
			Offset(offset).Limit(limit).
			Order("mailbox.username ASC").
			Scan(&mailboxes).Error

		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch mailboxes: "+err.Error())
		}

		c.Response().Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
		return c.JSON(http.StatusOK, mailboxes)
	})

	// Создание ящика
	mailboxesManage.POST("", func(c echo.Context) error {
		type CreateRequest struct {
			Username   string `json:"username" validate:"required,email"`
			Password   string `json:"password" validate:"required,min=8"`
			Name       string `json:"name"`
			Quota      int64  `json:"quota" validate:"min=0"`
			Active     bool   `json:"active"`
			Phone      string `json:"phone"`
			EmailOther string `json:"email_other" validate:"omitempty,email"`
		}
		var req CreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		// Защита от случайного ввода полного email с повтором домена
		req.Username = strings.ToLower(strings.TrimSpace(req.Username))
		if atCount := strings.Count(req.Username, "@"); atCount > 1 {
			firstAt := strings.Index(req.Username, "@")
			lastAt := strings.LastIndex(req.Username, "@")
			req.Username = req.Username[:firstAt] + "@" + req.Username[lastAt+1:]
		}

		if err := c.Validate(&req); err != nil {
			return err
		}

		// Валидация username (должен быть email) - мы уже проверили тегом email,
		// но нам нужны части для maildir
		parts := strings.Split(req.Username, "@")
		localPart := strings.ToLower(strings.TrimSpace(parts[0]))
		domain := strings.ToLower(strings.TrimSpace(parts[1]))

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		// Проверка лимита ящиков на домене
		var domainRec models.Domain
		if err := db.DB.Where("domain = ?", domain).First(&domainRec).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "domain not found"})
		}

		if domainRec.Mailboxes > 0 {
			var count int64
			db.DB.Model(&models.Mailbox{}).Where("domain = ?", domain).Count(&count)
			if count >= int64(domainRec.Mailboxes) {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "domain mailbox limit reached"})
			}
		}

		// Хеширование пароля
		hash, err := auth.GenerateHash(req.Password)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "hashing failed"})
		}

		box := models.Mailbox{
			Username:   req.Username,
			Password:   hash,
			Name:       req.Name,
			Quota:      req.Quota,
			LocalPart:  localPart,
			Domain:     domain,
			Maildir:    fmt.Sprintf("%s/%s/", domain, localPart),
			Active:     req.Active,
			Phone:      req.Phone,
			EmailOther: req.EmailOther,
			Created:    time.Now(),
			Modified:   time.Now(),
		}

		// Транзакция: создание ящика + алиаса
		tx := db.DB.Begin()

		if err := tx.Create(&box).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create mailbox: " + err.Error()})
		}

		// Создаем зеркальный алиас (как делает PostfixAdmin)
		alias := models.Alias{
			Address:  box.Username,
			Goto:     box.Username,
			Domain:   box.Domain,
			Created:  time.Now(),
			Modified: time.Now(),
			Active:   true,
		}

		if err := tx.Where("address = ?", box.Username).FirstOrCreate(&alias).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create associated alias: " + err.Error()})
		}

		tx.Commit()

		// Извлекаем URL веб-клиента из хоста запроса (или домена ящика)
		webmailURL := getWebmailURL(c.Request().Host, box.Domain)

		// Асинхронная отправка уведомлений
		go func(username, rawPassword, name, domainName, webmail string) {
			// 1. Рассылка суперадминам (с логином и паролем)
			var superAdmins []models.Admin
			if err := db.DB.Where("superadmin = ? AND active = ?", true, true).Find(&superAdmins).Error; err == nil {
				for _, admin := range superAdmins {
					// Проверяем, не отключил ли данный суперадмин рассылку паролей
					var opt models.Setting
					if err := db.DB.Where("setting_key = ?", "disable_pass_notif:"+admin.Username).First(&opt).Error; err == nil {
						if opt.Value == "true" {
							continue
						}
					}

					to := []string{admin.Username}
					if admin.EmailOther != "" {
						to = append(to, admin.EmailOther)
					}

					ownerLine := ""
					if trimmedName := strings.TrimSpace(name); trimmedName != "" {
						ownerLine = fmt.Sprintf("Владелец: %s\r\n", trimmedName)
					}

					subject := fmt.Sprintf("Создан новый почтовый ящик: %s", username)
					body := fmt.Sprintf(
						"Здравствуйте!\r\n\r\nВ домене %s был создан новый почтовый ящик:\r\n"+
							"Адрес: %s\r\n"+
							"Пароль: %s\r\n"+
							"%s"+
							"Веб-клиент: %s\r\n\r\n"+
							"Сообщение создано автоматически почтовой панелью управления.",
						domainName, username, rawPassword, ownerLine, webmail,
					)

					encodedBody := base64.StdEncoding.EncodeToString([]byte(body))

					_ = mail.SendEmail(&mail.EmailMessage{
						From:    "noreply@" + domainName,
						To:      to,
						Subject: subject,
						Body:    encodedBody,
						IsHTML:  false,
					})
				}
			}

			// 2. Рассылка по правилам уведомлений (без пароля)
			var rules []models.NotificationRule
			if err := db.DB.Where("(domain = ? OR domain = ?) AND active = ?", domainName, "ALL", true).Find(&rules).Error; err == nil {
				emails := make(map[string]bool)
				for _, r := range rules {
					emails[r.Email] = true
				}

				for email := range emails {
					subject := fmt.Sprintf("Создан новый почтовый ящик: %s", username)
					body := fmt.Sprintf(
						"Здравствуйте!\r\n\r\nУведомляем вас о создании нового почтового ящика в домене %s:\r\n"+
							"Адрес: %s\r\n"+
							"Владелец: %s\r\n\r\n"+
							"Сообщение создано автоматически почтовой панелью управления.",
						domainName, username, name,
					)

					encodedBody := base64.StdEncoding.EncodeToString([]byte(body))

					_ = mail.SendEmail(&mail.EmailMessage{
						From:    "noreply@" + domainName,
						To:      []string{email},
						Subject: subject,
						Body:    encodedBody,
						IsHTML:  false,
					})
				}
			}
		}(box.Username, req.Password, box.Name, box.Domain, webmailURL)

		audit.Log(db.DB, claims.Username, box.Domain, "create mailbox", box.Username)

		return c.JSON(http.StatusCreated, box)
	})

	// Обновление ящика
	mailboxesManage.PUT("/:username", func(c echo.Context) error {
		username := c.Param("username")
		var existing models.Mailbox
		if err := db.DB.Where("username = ?", username).First(&existing).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, existing.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		type UpdateRequest struct {
			Password   string `json:"password" validate:"omitempty,min=8"`
			Name       string `json:"name"`
			Quota      int64  `json:"quota" validate:"min=0"`
			Active     bool   `json:"active"`
			Phone      string `json:"phone"`
			EmailOther string `json:"email_other" validate:"omitempty,email"`
		}
		var req UpdateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if err := c.Validate(&req); err != nil {
			return err
		}

		updates := map[string]interface{}{
			"name":        req.Name,
			"quota":       req.Quota,
			"active":      req.Active,
			"phone":       req.Phone,
			"email_other": req.EmailOther,
			"modified":    time.Now(),
		}

		// Если пароль передан - хешируем безопасной случайной солью
		if req.Password != "" {
			hash, err := auth.GenerateHash(req.Password)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": "hashing failed"})
			}
			updates["password"] = hash
		}

		// Используем Updates с map или структурой, чтобы избежать затирания полей
		if err := db.DB.Model(&existing).Updates(updates).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to update mailbox"})
		}

		// Если пароль изменен, асинхронно отправляем уведомление глобальным администраторам
		if req.Password != "" {
			webmailURL := getWebmailURL(c.Request().Host, existing.Domain)
			go func(username, rawPassword, name, domainName, webmail string) {
				var superAdmins []models.Admin
				if err := db.DB.Where("superadmin = ? AND active = ?", true, true).Find(&superAdmins).Error; err == nil {
					for _, admin := range superAdmins {
						var opt models.Setting
						if err := db.DB.Where("setting_key = ?", "disable_pass_notif:"+admin.Username).First(&opt).Error; err == nil {
							if opt.Value == "true" {
								continue
							}
						}

						to := []string{admin.Username}
						if admin.EmailOther != "" {
							to = append(to, admin.EmailOther)
						}

						ownerLine := ""
						if trimmedName := strings.TrimSpace(name); trimmedName != "" {
							ownerLine = fmt.Sprintf("Владелец: %s\r\n", trimmedName)
						}

						subject := fmt.Sprintf("Изменен пароль почтового ящика: %s", username)
						body := fmt.Sprintf(
							"Здравствуйте!\r\n\r\nВ домене %s был изменен пароль для почтового ящика:\r\n"+
								"Адрес: %s\r\n"+
								"Новый пароль: %s\r\n"+
								"%s"+
								"Веб-клиент: %s\r\n\r\n"+
								"Сообщение создано автоматически почтовой панелью управления.",
							domainName, username, rawPassword, ownerLine, webmail,
						)

						encodedBody := base64.StdEncoding.EncodeToString([]byte(body))

						_ = mail.SendEmail(&mail.EmailMessage{
							From:    "noreply@" + domainName,
							To:      to,
							Subject: subject,
							Body:    encodedBody,
							IsHTML:  false,
						})
					}
				}
			}(existing.Username, req.Password, req.Name, existing.Domain, webmailURL)
		}

		audit.Log(db.DB, claims.Username, existing.Domain, "update mailbox", existing.Username)

		return c.JSON(http.StatusOK, existing)
	})

	// Удаление ящика
	mailboxesManage.DELETE("/:username", func(c echo.Context) error {
		username := c.Param("username")
		// Получаем домен для лога перед удалением
		var box models.Mailbox
		if err := db.DB.Select("domain").Where("username = ?", username).First(&box).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, box.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied to this domain"})
		}

		tx := db.DB.Begin()

		if err := tx.Where("username = ?", username).Delete(&models.Mailbox{}).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete mailbox"})
		}

		// Бережно удаляем и связанный алиас
		if err := tx.Where("address = ?", username).Delete(&models.Alias{}).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete associated alias"})
		}

		// Удаляем автоответчик, если есть
		if err := tx.Where("email = ?", username).Delete(&models.Vacation{}).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete associated vacation"})
		}

		// Удаляем дополнительный пароль приложения, если есть
		if err := tx.Where("username = ?", username).Delete(&models.MailboxAppPassword{}).Error; err != nil {
			tx.Rollback()
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete associated app password"})
		}

		tx.Commit()

		audit.Log(db.DB, claims.Username, box.Domain, "delete mailbox", username)

		return c.NoContent(http.StatusNoContent)
	})

	// Массовое создание ящиков
	mailboxesManage.POST("/batch/create", func(c echo.Context) error {
		type BatchCreateRequest struct {
			Domain   string   `json:"domain" validate:"required,fqdn"`
			Prefixes []string `json:"prefixes" validate:"required,min=1"`
			Password string   `json:"password" validate:"required,min=8"`
			Quota    int64    `json:"quota" validate:"min=0"`
			Active   bool     `json:"active"`
		}
		var req BatchCreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		claims := c.Get("user").(*auth.Claims)
		if !hasDomainAccess(claims, req.Domain) {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied"})
		}

		hash, _ := auth.GenerateHash(req.Password)
		tx := db.DB.Begin()

		createdCount := 0
		for _, prefix := range req.Prefixes {
			prefix = strings.ToLower(strings.TrimSpace(prefix))
			if strings.Contains(prefix, "@") {
				prefix = strings.Split(prefix, "@")[0]
			}
			if prefix == "" {
				continue
			}
			username := prefix + "@" + strings.ToLower(strings.TrimSpace(req.Domain))
			box := models.Mailbox{
				Username:  username,
				Password:  hash,
				Name:      prefix,
				Quota:     req.Quota,
				LocalPart: prefix,
				Domain:    req.Domain,
				Maildir:   fmt.Sprintf("%s/%s/", req.Domain, prefix),
				Active:    req.Active,
				Created:   time.Now(),
				Modified:  time.Now(),
			}

			if err := tx.Create(&box).Error; err != nil {
				continue
			}

			alias := models.Alias{
				Address:  username,
				Goto:     username,
				Domain:   req.Domain,
				Created:  time.Now(),
				Modified: time.Now(),
				Active:   true,
			}
			tx.FirstOrCreate(&alias, models.Alias{Address: username})
			createdCount++
		}

		tx.Commit()
		audit.Log(db.DB, claims.Username, req.Domain, "batch create mailboxes", fmt.Sprintf("%d items", createdCount))
		return c.JSON(http.StatusCreated, map[string]interface{}{"created": createdCount})
	})

	// Импорт ящиков (из CSV/Excel с индивидуальными именами, паролями и квотами)
	mailboxesManage.POST("/batch/import", func(c echo.Context) error {
		type ImportMailboxItem struct {
			Email    string `json:"email"`
			Name     string `json:"name"`
			Password string `json:"password"`
			Quota    *int64 `json:"quota"`
			Active   *bool  `json:"active"`
		}
		type BatchImportRequest struct {
			DefaultDomain string              `json:"default_domain"`
			DefaultQuota  int64               `json:"default_quota"`
			DefaultActive bool                `json:"default_active"`
			SkipExisting  bool                `json:"skip_existing"`
			Items         []ImportMailboxItem `json:"items"`
		}
		type ImportItemResult struct {
			Email             string `json:"email"`
			Name              string `json:"name"`
			Status            string `json:"status"`
			Message           string `json:"message,omitempty"`
			GeneratedPassword string `json:"generated_password,omitempty"`
		}

		var req BatchImportRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}
		if len(req.Items) == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "items list is empty"})
		}
		if req.DefaultQuota < 0 {
			req.DefaultQuota = 0
		}

		claims := c.Get("user").(*auth.Claims)
		defaultDomain := strings.ToLower(strings.TrimSpace(req.DefaultDomain))

		// Кэш проверки доменов, прав доступа и текущих лимитов на время запроса
		domainAccessCache := make(map[string]bool)
		domainCache := make(map[string]*models.Domain)
		domainBoxCount := make(map[string]int64)

		createdCount, updatedCount, skippedCount, failedCount := 0, 0, 0, 0
		results := make([]ImportItemResult, 0, len(req.Items))

		for _, item := range req.Items {
			email := strings.ToLower(strings.TrimSpace(item.Email))
			if email == "" {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   item.Email,
					Name:    strings.TrimSpace(item.Name),
					Status:  "error",
					Message: "empty email",
				})
				continue
			}

			if !strings.Contains(email, "@") && defaultDomain != "" {
				email = email + "@" + defaultDomain
			}

			parts := strings.Split(email, "@")
			if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.ContainsAny(email, " \t\r\n") || !strings.Contains(parts[1], ".") {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    strings.TrimSpace(item.Name),
					Status:  "error",
					Message: "invalid email format",
				})
				continue
			}

			localPart := parts[0]
			domain := parts[1]
			displayName := strings.TrimSpace(item.Name)
			if displayName == "" {
				displayName = localPart
			}

			// Проверка прав доступа к домену
			allowed, ok := domainAccessCache[domain]
			if !ok {
				allowed = hasDomainAccess(claims, domain)
				domainAccessCache[domain] = allowed
			}
			if !allowed {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: "access denied to domain",
				})
				continue
			}

			// Проверка существования домена
			domainRec, exists := domainCache[domain]
			if !exists {
				var rec models.Domain
				if err := db.DB.Where("domain = ?", domain).First(&rec).Error; err == nil {
					domainRec = &rec
					var count int64
					db.DB.Model(&models.Mailbox{}).Where("domain = ?", domain).Count(&count)
					domainBoxCount[domain] = count
				}
				domainCache[domain] = domainRec
			}
			if domainRec == nil {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: "domain not found",
				})
				continue
			}

			// Проверка существования ящика
			var existing models.Mailbox
			err := db.DB.Where("username = ?", email).First(&existing).Error
			if err == nil {
				if req.SkipExisting {
					skippedCount++
					results = append(results, ImportItemResult{
						Email:   email,
						Name:    displayName,
						Status:  "skipped",
						Message: "already exists",
					})
					continue
				}

				// Обновление существующего ящика
				updates := map[string]interface{}{
					"modified": time.Now(),
				}
				if strings.TrimSpace(item.Name) != "" {
					updates["name"] = displayName
				}
				if item.Quota != nil && *item.Quota >= 0 {
					updates["quota"] = *item.Quota
				}
				if item.Active != nil {
					updates["active"] = *item.Active
				}
				if item.Password != "" {
					hash, hashErr := auth.GenerateHash(item.Password)
					if hashErr != nil {
						failedCount++
						results = append(results, ImportItemResult{
							Email:   email,
							Name:    displayName,
							Status:  "error",
							Message: "password hashing failed",
						})
						continue
					}
					updates["password"] = hash
				}

				if err := db.DB.Model(&models.Mailbox{}).Where("username = ?", email).Updates(updates).Error; err != nil {
					failedCount++
					results = append(results, ImportItemResult{
						Email:   email,
						Name:    displayName,
						Status:  "error",
						Message: err.Error(),
					})
					continue
				}

				updatedCount++
				results = append(results, ImportItemResult{
					Email:  email,
					Name:   displayName,
					Status: "updated",
				})
				continue
			}

			// Проверка лимита ящиков в домене
			if domainRec.Mailboxes > 0 && domainBoxCount[domain] >= int64(domainRec.Mailboxes) {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: "domain mailbox limit reached",
				})
				continue
			}

			rawPass := item.Password
			generatedPass := ""
			if strings.TrimSpace(rawPass) == "" {
				var genErr error
				rawPass, genErr = generateImportPassword(12)
				if genErr != nil {
					failedCount++
					results = append(results, ImportItemResult{
						Email:   email,
						Name:    displayName,
						Status:  "error",
						Message: "password generation failed",
					})
					continue
				}
				generatedPass = rawPass
			}

			hash, hashErr := auth.GenerateHash(rawPass)
			if hashErr != nil {
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: "password hashing failed",
				})
				continue
			}

			quota := req.DefaultQuota
			if item.Quota != nil && *item.Quota >= 0 {
				quota = *item.Quota
			}
			active := req.DefaultActive
			if item.Active != nil {
				active = *item.Active
			}

			now := time.Now()
			box := models.Mailbox{
				Username:  email,
				Password:  hash,
				Name:      displayName,
				Quota:     quota,
				LocalPart: localPart,
				Domain:    domain,
				Maildir:   fmt.Sprintf("%s/%s/", domain, localPart),
				Active:    active,
				Created:   now,
				Modified:  now,
			}

			// Отдельная транзакция на каждый ящик, чтобы ошибка одного не откатила остальные
			tx := db.DB.Begin()
			if err := tx.Create(&box).Error; err != nil {
				tx.Rollback()
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: err.Error(),
				})
				continue
			}

			alias := models.Alias{
				Address:  email,
				Goto:     email,
				Domain:   domain,
				Created:  now,
				Modified: now,
				Active:   true,
			}
			if err := tx.Where("address = ?", email).FirstOrCreate(&alias).Error; err != nil {
				tx.Rollback()
				failedCount++
				results = append(results, ImportItemResult{
					Email:   email,
					Name:    displayName,
					Status:  "error",
					Message: "failed to create alias: " + err.Error(),
				})
				continue
			}
			tx.Commit()

			domainBoxCount[domain]++
			createdCount++
			results = append(results, ImportItemResult{
				Email:             email,
				Name:              displayName,
				Status:            "created",
				GeneratedPassword: generatedPass,
			})
		}

		auditTarget := defaultDomain
		if auditTarget == "" {
			auditTarget = "multiple"
		}
		audit.Log(db.DB, claims.Username, auditTarget, "batch import mailboxes",
			fmt.Sprintf("created=%d, updated=%d, skipped=%d, failed=%d", createdCount, updatedCount, skippedCount, failedCount))

		return c.JSON(http.StatusOK, map[string]interface{}{
			"created": createdCount,
			"updated": updatedCount,
			"skipped": skippedCount,
			"failed":  failedCount,
			"results": results,
		})
	})

	// Массовое удаление ящиков
	mailboxesManage.POST("/batch/delete", func(c echo.Context) error {
		type BatchRequest struct {
			Usernames []string `json:"usernames" validate:"required,min=1"`
		}
		var req BatchRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		claims := c.Get("user").(*auth.Claims)
		tx := db.DB.Begin()

		for _, username := range req.Usernames {
			var box models.Mailbox
			if err := db.DB.Select("domain").Where("username = ?", username).First(&box).Error; err != nil {
				continue
			}
			if !hasDomainAccess(claims, box.Domain) {
				continue
			}

			tx.Where("username = ?", username).Delete(&models.Mailbox{})
			tx.Where("address = ?", username).Delete(&models.Alias{})
			tx.Where("email = ?", username).Delete(&models.Vacation{})
			tx.Where("username = ?", username).Delete(&models.MailboxAppPassword{})
		}

		tx.Commit()
		audit.Log(db.DB, claims.Username, "multiple", "batch delete mailboxes", fmt.Sprintf("%d items", len(req.Usernames)))
		return c.NoContent(http.StatusNoContent)
	})

	// Массовое изменение статуса
	mailboxesManage.POST("/batch/status", func(c echo.Context) error {
		type BatchStatusRequest struct {
			Usernames []string `json:"usernames" validate:"required,min=1"`
			Active    bool     `json:"active"`
		}
		var req BatchStatusRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		claims := c.Get("user").(*auth.Claims)
		tx := db.DB.Begin()

		for _, username := range req.Usernames {
			var box models.Mailbox
			if err := db.DB.Select("domain").Where("username = ?", username).First(&box).Error; err != nil {
				continue
			}
			if !hasDomainAccess(claims, box.Domain) {
				continue
			}
			tx.Model(&models.Mailbox{}).Where("username = ?", username).Update("active", req.Active)
		}

		tx.Commit()
		audit.Log(db.DB, claims.Username, "multiple", "batch status update", fmt.Sprintf("%d items to %v", len(req.Usernames), req.Active))
		return c.NoContent(http.StatusNoContent)
	})

	// Специальный эндпоинт для смены пароля (для API токенов и плагинов)
	mailboxes.PATCH("/:username/password", func(c echo.Context) error {
		username := c.Param("username")
		type PasswordRequest struct {
			Password string `json:"password" validate:"required,min=8"`
		}

		var req PasswordRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request"})
		}

		claims := c.Get("user").(*auth.Claims)

		// Проверяем права: для API-токенов scope уже проверен в middleware RequireScope
		hasAccess := claims.SuperAdmin
		if !claims.IsAPIToken && !claims.SuperAdmin {
			// Для доменных админов проверяем доступ к домену ящика
			var box models.Mailbox
			if err := db.DB.Select("domain").Where("username = ?", username).First(&box).Error; err == nil {
				hasAccess = hasDomainAccess(claims, box.Domain)
			}
		}

		if !hasAccess {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "access denied"})
		}

		var existing models.Mailbox
		if err := db.DB.Where("username = ?", username).First(&existing).Error; err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		}

		hash, err := auth.GenerateHash(req.Password)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to hash password"})
		}

		if err := db.DB.Model(&existing).Updates(map[string]interface{}{
			"password":        hash,
			"password_expiry": time.Now().AddDate(-1, 0, 0),
		}).Error; err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to update password"})
		}

		audit.Log(db.DB, claims.Username, existing.Domain, "change mailbox password via patch", username)
		return c.JSON(http.StatusOK, map[string]string{"message": "password updated"})
	}, auth.RequireScope("mailbox:password", "mailboxes"))

	// Маршруты управления дополнительными паролями приложений для почтовых ящиков
	RegisterAppPasswordHandlers(mailboxesManage)
}

// getWebmailURL формирует адрес веб-почты на основе хоста MailAdmin или домена ящика
func getWebmailURL(requestHost, mailboxDomain string) string {
	host := requestHost
	if h, _, err := net.SplitHostPort(requestHost); err == nil {
		host = h
	}

	// Если хост отсутствует, либо localhost/IP — используем домен почтового ящика
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return fmt.Sprintf("https://webmail.%s/", mailboxDomain)
	}

	parts := strings.Split(host, ".")
	// Если хост состоит из 3+ частей (например, mail.domain.ru или admin.domain.com),
	// выделяем базовый домен (последние 2 части) и подставляем субдомен webmail
	if len(parts) >= 3 {
		baseDomain := strings.Join(parts[len(parts)-2:], ".")
		return fmt.Sprintf("https://webmail.%s/", baseDomain)
	}

	// Если хост вида domain.ru, добавляем webmail.
	return fmt.Sprintf("https://webmail.%s/", host)
}

// generateImportPassword генерирует случайный пароль заданной длины для импорта ящиков без пароля
func generateImportPassword(length int) (string, error) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz34679#$@!%&*"
	result := make([]byte, length)
	max := big.NewInt(int64(len(charset)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		result[i] = charset[n.Int64()]
	}
	return string(result), nil
}

