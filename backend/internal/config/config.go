package config

import (
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DBDSN            string
	JWTSecret        string
	ListenAddr       string
	CORSOrigins      []string
	MailRoot         string
	SieveRoot        string
	LogPath          string
	DovecotConfigDir string
	DNSServers       []string

	// Параметры почтового сервера для autoconfig / autodiscover
	MailServer  string
	IMAPHost    string
	IMAPPort    string
	IMAPSocket  string
	SMTPHost    string
	SMTPPort    string
	SMTPSocket  string
	POP3Enabled string
	POP3Host    string
	POP3Port    string
	POP3Socket  string
}

func LoadConfig() *Config {
	// ... (loading .env)
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on system environment variables")
	}

	dsn := os.Getenv("DB_DSN")
	// ... (dsn logic)
	if dsn == "" {
		dsn = "user:password@tcp(127.0.0.1:3306)/mailadmin?charset=utf8&parseTime=True&loc=Local"
	}

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "change-me-in-production-min-32-bytes!!"
	}

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	// Получаем пути к почте и sieve
	mailRoot := os.Getenv("MAIL_ROOT")
	if mailRoot == "" {
		mailRoot = "/data/mail"
	}
	sieveRoot := os.Getenv("SIEVE_ROOT")
	if sieveRoot == "" {
		sieveRoot = "/data/sieve"
	}
	logPath := os.Getenv("LOG_PATH")
	if logPath == "" {
		logPath = "/var/log/mail.log"
	}
	dovecotConfigDir := os.Getenv("DOVECOT_CONFIG_DIR")
	if dovecotConfigDir == "" {
		dovecotConfigDir = "/etc/dovecot"
	}

	// ... (cors logic)
	corsRaw := os.Getenv("CORS_ORIGIN")
	var origins []string
	if corsRaw != "" {
		parts := strings.Split(corsRaw, ",")
		for _, p := range parts {
			trimmed := strings.TrimSpace(p)
			if trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	// Дефолт, если ничего не указано
	if len(origins) == 0 {
		origins = []string{"http://localhost:5173"}
	}

	// Настройка DNS-серверов для проверки почтовых записей (MX, SPF, DKIM, DMARC, RBL)
	dnsRaw := strings.TrimSpace(os.Getenv("DNS_SERVERS"))
	var dnsServers []string
	if strings.EqualFold(dnsRaw, "system") {
		dnsServers = nil
	} else if dnsRaw != "" {
		for _, s := range strings.Split(dnsRaw, ",") {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				dnsServers = append(dnsServers, trimmed)
			}
		}
	} else {
		// По умолчанию используем Яндекс DNS и Google DNS
		dnsServers = []string{"77.88.8.8:53", "8.8.8.8:53"}
	}

	// В production (не localhost) секреты обязаны быть заданы через env
	if addr != ":8080" && addr != "127.0.0.1:8080" {
		if os.Getenv("JWT_SECRET") == "" {
			log.Fatal("SECURITY: JWT_SECRET must be set via environment variable in production")
		}
		if os.Getenv("DB_DSN") == "" {
			log.Fatal("SECURITY: DB_DSN must be set via environment variable in production")
		}
		if os.Getenv("CORS_ORIGIN") == "" {
			log.Println("WARNING: CORS_ORIGIN not set, using default:", origins)
		}
	}

	return &Config{
		DBDSN:            dsn,
		JWTSecret:        secret,
		ListenAddr:       addr,
		CORSOrigins:      origins,
		MailRoot:         mailRoot,
		SieveRoot:        sieveRoot,
		LogPath:          logPath,
		DovecotConfigDir: dovecotConfigDir,
		DNSServers:       dnsServers,
		MailServer:       strings.TrimSpace(os.Getenv("MAIL_SERVER")),
		IMAPHost:         strings.TrimSpace(os.Getenv("IMAP_HOST")),
		IMAPPort:         strings.TrimSpace(os.Getenv("IMAP_PORT")),
		IMAPSocket:       strings.TrimSpace(os.Getenv("IMAP_SOCKET")),
		SMTPHost:         strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:         strings.TrimSpace(os.Getenv("SMTP_PORT")),
		SMTPSocket:       strings.TrimSpace(os.Getenv("SMTP_SOCKET")),
		POP3Enabled:      strings.TrimSpace(os.Getenv("POP3_ENABLED")),
		POP3Host:         strings.TrimSpace(os.Getenv("POP3_HOST")),
		POP3Port:         strings.TrimSpace(os.Getenv("POP3_PORT")),
		POP3Socket:       strings.TrimSpace(os.Getenv("POP3_SOCKET")),
	}
}
