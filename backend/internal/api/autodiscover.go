package api

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/config"
	"github.com/user/mailadmin/internal/db"
	"github.com/user/mailadmin/internal/models"
)

// Ключи настроек в таблице ma_settings
const (
	settingMailServer  = "mail_server"
	settingIMAPHost    = "imap_host"
	settingIMAPPort    = "imap_port"
	settingIMAPSocket  = "imap_socket"
	settingSMTPHost    = "smtp_host"
	settingSMTPPort    = "smtp_port"
	settingSMTPSocket  = "smtp_socket"
	settingPOP3Enabled = "pop3_enabled"
	settingPOP3Host    = "pop3_host"
	settingPOP3Port    = "pop3_port"
	settingPOP3Socket  = "pop3_socket"
)

// autoconfigStore абстрагирует доступ к БД для тестирования
type autoconfigStore interface {
	IsDomainActive(domain string) (bool, error)
	IsAccountActive(email, domain string) (bool, error)
	LoadMailSettings() (map[string]string, error)
}

type gormAutoconfigStore struct{}

func (s gormAutoconfigStore) IsDomainActive(domain string) (bool, error) {
	var count int64
	err := db.DB.Model(&models.Domain{}).
		Where("domain = ? AND active = ?", domain, true).
		Count(&count).Error
	return count > 0, err
}

func (s gormAutoconfigStore) IsAccountActive(email, domain string) (bool, error) {
	domainActive, err := s.IsDomainActive(domain)
	if err != nil || !domainActive {
		return false, err
	}

	var mailboxCount int64
	if err := db.DB.Model(&models.Mailbox{}).
		Where("username = ? AND active = ?", email, true).
		Count(&mailboxCount).Error; err != nil {
		return false, err
	}
	if mailboxCount > 0 {
		return true, nil
	}

	var aliasCount int64
	if err := db.DB.Model(&models.Alias{}).
		Where("address = ? AND active = ?", email, true).
		Count(&aliasCount).Error; err != nil {
		return false, err
	}
	return aliasCount > 0, nil
}

func (s gormAutoconfigStore) LoadMailSettings() (map[string]string, error) {
	keys := []string{
		settingMailServer,
		settingIMAPHost, settingIMAPPort, settingIMAPSocket,
		settingSMTPHost, settingSMTPPort, settingSMTPSocket,
		settingPOP3Enabled, settingPOP3Host, settingPOP3Port, settingPOP3Socket,
	}
	var rows []models.Setting
	if err := db.DB.Where("setting_key IN ?", keys).Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[string]string, len(rows))
	for _, r := range rows {
		result[r.Key] = strings.TrimSpace(r.Value)
	}
	return result, nil
}

// mailServerSettings хранит вычисленные параметры почтовых протоколов
type mailServerSettings struct {
	IMAPHost    string
	IMAPPort    int
	IMAPSocket  string
	SMTPHost    string
	SMTPPort    int
	SMTPSocket  string
	POP3Enabled bool
	POP3Host    string
	POP3Port    int
	POP3Socket  string
}

// Структуры для Mozilla Autoconfig v1.1
type autoconfigClientConfig struct {
	XMLName       xml.Name                `xml:"clientConfig"`
	Version       string                  `xml:"version,attr"`
	EmailProvider autoconfigEmailProvider `xml:"emailProvider"`
}

type autoconfigEmailProvider struct {
	ID               string             `xml:"id,attr"`
	Domain           string             `xml:"domain"`
	DisplayName      string             `xml:"displayName"`
	DisplayShortName string             `xml:"displayShortName"`
	IncomingServers  []autoconfigServer `xml:"incomingServer"`
	OutgoingServer   autoconfigServer   `xml:"outgoingServer"`
}

type autoconfigServer struct {
	Type           string `xml:"type,attr"`
	Hostname       string `xml:"hostname"`
	Port           int    `xml:"port"`
	SocketType     string `xml:"socketType"`
	Authentication string `xml:"authentication"`
	Username       string `xml:"username"`
}

// Структуры для Microsoft Outlook Autodiscover
type autodiscoverRequest struct {
	XMLName xml.Name `xml:"Autodiscover"`
	Request struct {
		EMailAddress string `xml:"EMailAddress"`
	} `xml:"Request"`
}

type autodiscoverResponseEnvelope struct {
	XMLName  xml.Name                 `xml:"Autodiscover"`
	Xmlns    string                   `xml:"xmlns,attr"`
	Response autodiscoverResponseBody `xml:"Response"`
}

type autodiscoverResponseBody struct {
	Xmlns   string               `xml:"xmlns,attr,omitempty"`
	Account *autodiscoverAccount `xml:"Account,omitempty"`
	Error   *autodiscoverError   `xml:"Error,omitempty"`
}

type autodiscoverAccount struct {
	AccountType string                 `xml:"AccountType"`
	Action      string                 `xml:"Action"`
	Protocols   []autodiscoverProtocol `xml:"Protocol"`
}

type autodiscoverProtocol struct {
	Type           string `xml:"Type"`
	Server         string `xml:"Server"`
	Port           int    `xml:"Port"`
	DomainRequired string `xml:"DomainRequired"`
	LoginName      string `xml:"LoginName"`
	SPA            string `xml:"SPA"`
	SSL            string `xml:"SSL"`
	Encryption     string `xml:"Encryption"`
	AuthRequired   string `xml:"AuthRequired"`
	UsePOPAuth     string `xml:"UsePOPAuth,omitempty"`
	SMTPLast       string `xml:"SMTPLast,omitempty"`
}

type autodiscoverError struct {
	Time      string `xml:"Time,attr"`
	ID        string `xml:"Id,attr"`
	ErrorCode int    `xml:"ErrorCode"`
	Message   string `xml:"Message"`
	DebugData string `xml:"DebugData"`
}

// RegisterAutoconfigHandlers регистрирует эндпоинты autoconfig и autodiscover в корне Echo
func RegisterAutoconfigHandlers(e *echo.Echo, cfg *config.Config) {
	registerAutoconfigRoutes(e, cfg, gormAutoconfigStore{})
}

func registerAutoconfigRoutes(e *echo.Echo, cfg *config.Config, store autoconfigStore) {
	autoconfigHandler := func(c echo.Context) error {
		return handleAutoconfig(c, cfg, store)
	}
	autodiscoverHandler := func(c echo.Context) error {
		return handleAutodiscover(c, cfg, store)
	}

	e.GET("/mail/config-v1.1.xml", autoconfigHandler)
	e.GET("/.well-known/autoconfig/mail/config-v1.1.xml", autoconfigHandler)

	e.POST("/autodiscover/autodiscover.xml", autodiscoverHandler)
	e.POST("/Autodiscover/Autodiscover.xml", autodiscoverHandler)
}

func handleAutoconfig(c echo.Context, cfg *config.Config, store autoconfigStore) error {
	email := strings.ToLower(strings.TrimSpace(c.QueryParam("emailaddress")))

	var domain string
	username := "%EMAILADDRESS%"

	if email != "" {
		parsedDomain, ok := extractDomainFromEmail(email)
		if !ok {
			return c.NoContent(http.StatusBadRequest)
		}
		domain = parsedDomain
		username = email

		active, err := store.IsAccountActive(email, domain)
		if err != nil {
			return c.NoContent(http.StatusInternalServerError)
		}
		if !active {
			return c.NoContent(http.StatusNotFound)
		}
	} else {
		// Fallback для клиентов, не передающих emailaddress (берём домен из Host)
		domain = extractDomainFromHost(c.Request().Host)
		if domain == "" {
			return c.NoContent(http.StatusBadRequest)
		}

		active, err := store.IsDomainActive(domain)
		if err != nil {
			return c.NoContent(http.StatusInternalServerError)
		}
		if !active {
			return c.NoContent(http.StatusNotFound)
		}
	}

	dbSettings, _ := store.LoadMailSettings()
	settings := resolveMailServerSettings(domain, cfg, dbSettings)

	incoming := []autoconfigServer{
		{
			Type:           "imap",
			Hostname:       settings.IMAPHost,
			Port:           settings.IMAPPort,
			SocketType:     settings.IMAPSocket,
			Authentication: "password-cleartext",
			Username:       username,
		},
	}
	if settings.POP3Enabled {
		incoming = append(incoming, autoconfigServer{
			Type:           "pop3",
			Hostname:       settings.POP3Host,
			Port:           settings.POP3Port,
			SocketType:     settings.POP3Socket,
			Authentication: "password-cleartext",
			Username:       username,
		})
	}

	payload := autoconfigClientConfig{
		Version: "1.1",
		EmailProvider: autoconfigEmailProvider{
			ID:               domain,
			Domain:           domain,
			DisplayName:      domain + " Mail",
			DisplayShortName: domain,
			IncomingServers:  incoming,
			OutgoingServer: autoconfigServer{
				Type:           "smtp",
				Hostname:       settings.SMTPHost,
				Port:           settings.SMTPPort,
				SocketType:     settings.SMTPSocket,
				Authentication: "password-cleartext",
				Username:       username,
			},
		},
	}

	return writeXMLResponse(c, http.StatusOK, "UTF-8", payload)
}

func handleAutodiscover(c echo.Context, cfg *config.Config, store autoconfigStore) error {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 64*1024))
	if err != nil {
		return writeAutodiscoverError(c, http.StatusBadRequest, 600, "Invalid request")
	}

	var req autodiscoverRequest
	if err := xml.Unmarshal(body, &req); err != nil {
		return writeAutodiscoverError(c, http.StatusBadRequest, 600, "Invalid XML request")
	}

	email := strings.ToLower(strings.TrimSpace(req.Request.EMailAddress))
	domain, ok := extractDomainFromEmail(email)
	if !ok {
		return writeAutodiscoverError(c, http.StatusOK, 500, "The email address cannot be found.")
	}

	active, err := store.IsAccountActive(email, domain)
	if err != nil {
		return writeAutodiscoverError(c, http.StatusInternalServerError, 500, "Internal server error")
	}
	if !active {
		return writeAutodiscoverError(c, http.StatusOK, 500, "The email address cannot be found.")
	}

	dbSettings, _ := store.LoadMailSettings()
	settings := resolveMailServerSettings(domain, cfg, dbSettings)

	imapSSL, imapEnc := outlookEncryption(settings.IMAPSocket)
	smtpSSL, smtpEnc := outlookEncryption(settings.SMTPSocket)

	protocols := []autodiscoverProtocol{
		{
			Type:           "IMAP",
			Server:         settings.IMAPHost,
			Port:           settings.IMAPPort,
			DomainRequired: "off",
			LoginName:      email,
			SPA:            "off",
			SSL:            imapSSL,
			Encryption:     imapEnc,
			AuthRequired:   "on",
		},
	}
	if settings.POP3Enabled {
		popSSL, popEnc := outlookEncryption(settings.POP3Socket)
		protocols = append(protocols, autodiscoverProtocol{
			Type:           "POP3",
			Server:         settings.POP3Host,
			Port:           settings.POP3Port,
			DomainRequired: "off",
			LoginName:      email,
			SPA:            "off",
			SSL:            popSSL,
			Encryption:     popEnc,
			AuthRequired:   "on",
		})
	}
	protocols = append(protocols, autodiscoverProtocol{
		Type:           "SMTP",
		Server:         settings.SMTPHost,
		Port:           settings.SMTPPort,
		DomainRequired: "off",
		LoginName:      email,
		SPA:            "off",
		SSL:            smtpSSL,
		Encryption:     smtpEnc,
		AuthRequired:   "on",
		UsePOPAuth:     "on",
		SMTPLast:       "off",
	})

	payload := autodiscoverResponseEnvelope{
		Xmlns: "http://schemas.microsoft.com/exchange/autodiscover/responseschema/2006",
		Response: autodiscoverResponseBody{
			Xmlns: "http://schemas.microsoft.com/exchange/autodiscover/outlook/responseschema/2006a",
			Account: &autodiscoverAccount{
				AccountType: "email",
				Action:      "settings",
				Protocols:   protocols,
			},
		},
	}

	return writeXMLResponse(c, http.StatusOK, "utf-8", payload)
}

func writeAutodiscoverError(c echo.Context, status int, code int, message string) error {
	now := time.Now().UTC()
	payload := autodiscoverResponseEnvelope{
		Xmlns: "http://schemas.microsoft.com/exchange/autodiscover/responseschema/2006",
		Response: autodiscoverResponseBody{
			Error: &autodiscoverError{
				Time:      now.Format("15:04:05.000000"),
				ID:        fmt.Sprintf("%d", now.UnixNano()%1000000000),
				ErrorCode: code,
				Message:   message,
			},
		},
	}
	return writeXMLResponse(c, status, "utf-8", payload)
}

func writeXMLResponse(c echo.Context, status int, encoding string, payload any) error {
	var buf bytes.Buffer
	buf.WriteString(fmt.Sprintf(`<?xml version="1.0" encoding="%s"?>`+"\n", encoding))
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.Blob(status, "application/xml; charset=utf-8", buf.Bytes())
}

// resolveMailServerSettings определяет параметры с приоритетом: env -> ma_settings -> fallback
func resolveMailServerSettings(domain string, cfg *config.Config, dbSettings map[string]string) mailServerSettings {
	if cfg == nil {
		cfg = &config.Config{}
	}
	if dbSettings == nil {
		dbSettings = map[string]string{}
	}

	fallbackHost := "mail." + domain
	baseHost := firstNonEmpty(cfg.MailServer, dbSettings[settingMailServer], fallbackHost)

	imapSocket := normalizeSocketType(firstNonEmpty(cfg.IMAPSocket, dbSettings[settingIMAPSocket], "SSL"))
	imapDefaultPort := 993
	if imapSocket == "STARTTLS" {
		imapDefaultPort = 143
	}

	smtpSocket := normalizeSocketType(firstNonEmpty(cfg.SMTPSocket, dbSettings[settingSMTPSocket], "STARTTLS"))
	smtpDefaultPort := 587
	if smtpSocket == "SSL" {
		smtpDefaultPort = 465
	}

	pop3Enabled := parseBoolSetting(firstNonEmpty(cfg.POP3Enabled, dbSettings[settingPOP3Enabled], "false"))
	pop3Socket := normalizeSocketType(firstNonEmpty(cfg.POP3Socket, dbSettings[settingPOP3Socket], "SSL"))
	pop3DefaultPort := 995
	if pop3Socket == "STARTTLS" {
		pop3DefaultPort = 110
	}

	return mailServerSettings{
		IMAPHost:    firstNonEmpty(cfg.IMAPHost, dbSettings[settingIMAPHost], baseHost),
		IMAPPort:    parsePortSetting(firstNonEmpty(cfg.IMAPPort, dbSettings[settingIMAPPort]), imapDefaultPort),
		IMAPSocket:  imapSocket,
		SMTPHost:    firstNonEmpty(cfg.SMTPHost, dbSettings[settingSMTPHost], baseHost),
		SMTPPort:    parsePortSetting(firstNonEmpty(cfg.SMTPPort, dbSettings[settingSMTPPort]), smtpDefaultPort),
		SMTPSocket:  smtpSocket,
		POP3Enabled: pop3Enabled,
		POP3Host:    firstNonEmpty(cfg.POP3Host, dbSettings[settingPOP3Host], baseHost),
		POP3Port:    parsePortSetting(firstNonEmpty(cfg.POP3Port, dbSettings[settingPOP3Port]), pop3DefaultPort),
		POP3Socket:  pop3Socket,
	}
}

func extractDomainFromEmail(email string) (string, bool) {
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") {
		return "", false
	}
	return strings.ToLower(parts[1]), true
}

func extractDomainFromHost(hostHeader string) string {
	host := strings.TrimSpace(hostHeader)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	host = strings.TrimPrefix(host, "autoconfig.")
	if host == "" || !strings.Contains(host, ".") {
		return ""
	}
	return host
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parsePortSetting(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p <= 0 || p > 65535 {
		return fallback
	}
	return p
}

func parseBoolSetting(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func normalizeSocketType(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "STARTTLS", "TLS":
		return "STARTTLS"
	case "SSL", "SSL/TLS":
		return "SSL"
	default:
		return "SSL"
	}
}

func outlookEncryption(socketType string) (sslFlag string, encryption string) {
	if socketType == "STARTTLS" {
		return "off", "TLS"
	}
	return "on", "SSL"
}

