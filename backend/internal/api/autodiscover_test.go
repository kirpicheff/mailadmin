package api

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/user/mailadmin/internal/config"
)

type mockAutoconfigStore struct {
	domains  map[string]bool
	accounts map[string]bool
	settings map[string]string
}

func (m mockAutoconfigStore) IsDomainActive(domain string) (bool, error) {
	return m.domains[domain], nil
}

func (m mockAutoconfigStore) IsAccountActive(email, domain string) (bool, error) {
	if !m.domains[domain] {
		return false, nil
	}
	return m.accounts[email], nil
}

func (m mockAutoconfigStore) LoadMailSettings() (map[string]string, error) {
	return m.settings, nil
}

func setupAutoconfigTestEcho(cfg *config.Config, store autoconfigStore) *echo.Echo {
	e := echo.New()
	registerAutoconfigRoutes(e, cfg, store)
	return e
}

func TestAutoconfig_WithEmail_EnvOverridesDB(t *testing.T) {
	store := mockAutoconfigStore{
		domains:  map[string]bool{"example.com": true},
		accounts: map[string]bool{"user@example.com": true},
		settings: map[string]string{
			"mail_server": "db-mail.example.com",
			"imap_port":   "143",
			"imap_socket": "STARTTLS",
		},
	}
	cfg := &config.Config{
		MailServer: "mx.example.com",
		IMAPHost:   "imap.example.com",
		IMAPPort:   "993",
		IMAPSocket: "SSL",
	}

	e := setupAutoconfigTestEcho(cfg, store)

	for _, path := range []string{
		"/mail/config-v1.1.xml?emailaddress=user@example.com",
		"/.well-known/autoconfig/mail/config-v1.1.xml?emailaddress=user@example.com",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.Contains(ct, "application/xml") {
			t.Fatalf("%s: expected application/xml, got %s", path, ct)
		}

		var parsed autoconfigClientConfig
		if err := xml.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatalf("%s: invalid XML: %v", path, err)
		}
		if parsed.EmailProvider.ID != "example.com" {
			t.Fatalf("expected domain example.com, got %s", parsed.EmailProvider.ID)
		}
		if len(parsed.EmailProvider.IncomingServers) != 1 {
			t.Fatalf("expected 1 incoming server, got %d", len(parsed.EmailProvider.IncomingServers))
		}
		imap := parsed.EmailProvider.IncomingServers[0]
		if imap.Hostname != "imap.example.com" || imap.Port != 993 || imap.SocketType != "SSL" || imap.Username != "user@example.com" {
			t.Fatalf("unexpected IMAP config: %+v", imap)
		}
		smtp := parsed.EmailProvider.OutgoingServer
		if smtp.Hostname != "mx.example.com" || smtp.Port != 587 || smtp.SocketType != "STARTTLS" {
			t.Fatalf("unexpected SMTP config: %+v", smtp)
		}
	}
}

func TestAutoconfig_WithoutEmail_FallbackToHost(t *testing.T) {
	store := mockAutoconfigStore{
		domains: map[string]bool{"example.com": true},
		settings: map[string]string{
			"pop3_enabled": "true",
		},
	}
	e := setupAutoconfigTestEcho(&config.Config{}, store)

	req := httptest.NewRequest(http.MethodGet, "/mail/config-v1.1.xml", nil)
	req.Host = "autoconfig.example.com:8080"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var parsed autoconfigClientConfig
	if err := xml.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid XML: %v", err)
	}
	if len(parsed.EmailProvider.IncomingServers) != 2 {
		t.Fatalf("expected IMAP + POP3, got %d", len(parsed.EmailProvider.IncomingServers))
	}
	imap := parsed.EmailProvider.IncomingServers[0]
	if imap.Hostname != "mail.example.com" || imap.Username != "%EMAILADDRESS%" {
		t.Fatalf("unexpected IMAP fallback: %+v", imap)
	}
	pop := parsed.EmailProvider.IncomingServers[1]
	if pop.Type != "pop3" || pop.Port != 995 || pop.SocketType != "SSL" {
		t.Fatalf("unexpected POP3 fallback: %+v", pop)
	}
}

func TestAutoconfig_UnknownDomainOrAccount_Returns404(t *testing.T) {
	store := mockAutoconfigStore{
		domains:  map[string]bool{"example.com": true},
		accounts: map[string]bool{"exists@example.com": true},
	}
	e := setupAutoconfigTestEcho(&config.Config{}, store)

	// Неизвестный ящик
	req := httptest.NewRequest(http.MethodGet, "/mail/config-v1.1.xml?emailaddress=missing@example.com", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown mailbox, got %d", rec.Code)
	}

	// Неизвестный домен без emailaddress
	req2 := httptest.NewRequest(http.MethodGet, "/mail/config-v1.1.xml", nil)
	req2.Host = "autoconfig.unknown.org"
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown domain, got %d", rec2.Code)
	}
}

func TestAutodiscover_SuccessAndError(t *testing.T) {
	store := mockAutoconfigStore{
		domains:  map[string]bool{"example.com": true},
		accounts: map[string]bool{"user@example.com": true},
		settings: map[string]string{
			"mail_server": "mail.example.com",
			"smtp_socket": "SSL",
			"smtp_port":   "465",
		},
	}
	e := setupAutoconfigTestEcho(&config.Config{}, store)

	reqBody := `<?xml version="1.0" encoding="utf-8"?>
<Autodiscover xmlns="http://schemas.microsoft.com/exchange/autodiscover/outlook/requestschema/2006">
  <Request>
    <EMailAddress>user@example.com</EMailAddress>
  </Request>
</Autodiscover>`

	for _, path := range []string{"/autodiscover/autodiscover.xml", "/Autodiscover/Autodiscover.xml"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(reqBody))
		req.Header.Set(echo.HeaderContentType, "application/xml")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}

		var resp autodiscoverResponseEnvelope
		if err := xml.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s: invalid XML: %v", path, err)
		}
		if resp.Response.Account == nil || len(resp.Response.Account.Protocols) != 2 {
			t.Fatalf("%s: expected 2 protocols, got %+v", path, resp.Response.Account)
		}
		imap := resp.Response.Account.Protocols[0]
		if imap.Type != "IMAP" || imap.Server != "mail.example.com" || imap.Port != 993 || imap.SSL != "on" || imap.Encryption != "SSL" {
			t.Fatalf("unexpected IMAP protocol: %+v", imap)
		}
		smtp := resp.Response.Account.Protocols[1]
		if smtp.Type != "SMTP" || smtp.Port != 465 || smtp.SSL != "on" || smtp.Encryption != "SSL" {
			t.Fatalf("unexpected SMTP protocol: %+v", smtp)
		}
	}

	// Неизвестный адрес -> XML ErrorCode 500
	missingBody := `<Autodiscover><Request><EMailAddress>none@unknown.com</EMailAddress></Request></Autodiscover>`
	req := httptest.NewRequest(http.MethodPost, "/Autodiscover/Autodiscover.xml", strings.NewReader(missingBody))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var errResp autodiscoverResponseEnvelope
	if err := xml.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("invalid error XML: %v", err)
	}
	if errResp.Response.Error == nil || errResp.Response.Error.ErrorCode != 500 {
		t.Fatalf("expected autodiscover ErrorCode 500, got %+v", errResp.Response.Error)
	}
}

