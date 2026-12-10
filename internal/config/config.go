package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// Config holds all application configuration
type Config struct {
	Telegram TelegramConfig `yaml:"telegram"`
	OpenAI   OpenAIConfig   `yaml:"openai"`
	Gmail    GmailConfig    `yaml:"gmail"`
	DB       DBConfig       `yaml:"db"`
	Resume   ResumeConfig   `yaml:"resume"`
	Server   ServerConfig   `yaml:"server"`
}

type TelegramConfig struct {
	BotToken       string `yaml:"bot_token"`
	AllowedChatID  int64  `yaml:"allowed_chat_id"`
}

type OpenAIConfig struct {
	APIKey      string  `yaml:"api_key"`
	Model       string  `yaml:"model"`
	Temperature float32 `yaml:"temperature"`
	BaseURL     string  `yaml:"base_url"`     // Optional: for Groq, Together AI, OpenRouter, etc.
}

type SMTPConfig struct {
	Host     string `yaml:"host"`     // e.g., smtp.gmail.com
	Port     int    `yaml:"port"`     // e.g., 587
	Username string `yaml:"username"` // your email
	Password string `yaml:"password"` // app password (NOT your regular password!)
	FromName string `yaml:"from_name"`
	FromEmail string `yaml:"from_email"`
}

type GmailConfig struct {
	SMTP SMTPConfig `yaml:"smtp"`
}

type DBConfig struct {
	Host     string `yaml:"host"`     // e.g., localhost or Cloud SQL instance IP
	Port     int    `yaml:"port"`     // e.g., 5432
	User     string `yaml:"user"`     // e.g., postgres
	Password string `yaml:"password"` // user password
	Name     string `yaml:"name"`     // database name (e.g. job_email)
	SSLMode  string `yaml:"ssl_mode"` // disable, require, verify-full, etc.
}

// DSN returns a lib/pq-compatible connection string.
// A full DATABASE_URL environment variable takes precedence over individual fields.
func (c DBConfig) DSN() string {
	if v := getEnv("DATABASE_URL", ""); v != "" {
		return v
	}
	if c.Host == "" {
		return ""
	}
	port := c.Port
	if port == 0 {
		port = 5432
	}
	sslMode := c.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host, port, c.User, c.Password, c.Name, sslMode)
}

type ResumeConfig struct {
	Path string `yaml:"path"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

// Load reads configuration from file and environment variables.
// Environment variables take precedence over config file.
// Supports Google Cloud Run, Cloud Build, and Secret Manager.
// Also loads .env file if present.
func Load(configPath string) (*Config, error) {
	// Load .env file if it exists (before reading config file)
	_ = godotenv.Load(".env")

	// Default config path
	if configPath == "" {
		configPath = "config.yaml"
	}

	// Read config file (optional - can be fully env-driven)
	data, err := os.ReadFile(configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		// Config file doesn't exist, use empty config (will be overridden by env vars)
		data = []byte{}
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	// Override with environment variables (standard + Google Cloud style)
	overrideFromEnv(&cfg)

	// Resolve relative paths to absolute paths based on current working directory
	// This allows the resume path to be relative to where the binary is run from
	cwd, _ := os.Getwd()
	cfg.Resume.Path = resolvePath(cwd, cfg.Resume.Path)

	return &cfg, nil
}

func overrideFromEnv(cfg *Config) {
	// Telegram
	if v := getEnv("TELEGRAM_BOT_TOKEN", "TELEGRAM_BOT_TOKEN_FILE"); v != "" {
		cfg.Telegram.BotToken = v
	}
	if v := getEnv("TELEGRAM_ALLOWED_CHAT_ID", "TELEGRAM_ALLOWED_CHAT_ID_FILE"); v != "" {
		var id int64
		_, _ = fmt.Sscanf(v, "%d", &id)
		cfg.Telegram.AllowedChatID = id
	}

	// OpenAI / LLM
	if v := getEnv("OPENAI_API_KEY", "OPENAI_API_KEY_FILE"); v != "" {
		cfg.OpenAI.APIKey = v
	}
	if v := getEnv("OPENAI_MODEL", "OPENAI_MODEL_FILE"); v != "" {
		cfg.OpenAI.Model = v
	}
	if v := getEnv("OPENAI_TEMPERATURE", "OPENAI_TEMPERATURE_FILE"); v != "" {
		var temp float32
		_, _ = fmt.Sscanf(v, "%f", &temp)
		cfg.OpenAI.Temperature = temp
	}
	if v := getEnv("OPENAI_BASE_URL", "OPENAI_BASE_URL_FILE"); v != "" {
		cfg.OpenAI.BaseURL = v
	}

	// Gmail SMTP
	if v := getEnv("GMAIL_SMTP_HOST", "GMAIL_SMTP_HOST_FILE"); v != "" {
		cfg.Gmail.SMTP.Host = v
	}
	if v := getEnv("GMAIL_SMTP_PORT", "GMAIL_SMTP_PORT_FILE"); v != "" {
		var port int
		_, _ = fmt.Sscanf(v, "%d", &port)
		cfg.Gmail.SMTP.Port = port
	}
	if v := getEnv("GMAIL_SMTP_USERNAME", "GMAIL_SMTP_USERNAME_FILE"); v != "" {
		cfg.Gmail.SMTP.Username = v
	}
	if v := getEnv("GMAIL_SMTP_PASSWORD", "GMAIL_SMTP_PASSWORD_FILE"); v != "" {
		cfg.Gmail.SMTP.Password = v
	}
	if v := getEnv("GMAIL_FROM_NAME", "GMAIL_FROM_NAME_FILE"); v != "" {
		cfg.Gmail.SMTP.FromName = v
	}
	if v := getEnv("GMAIL_FROM_EMAIL", "GMAIL_FROM_EMAIL_FILE"); v != "" {
		cfg.Gmail.SMTP.FromEmail = v
	}

	// Resume
	if v := getEnv("RESUME_PATH", "RESUME_PATH_FILE"); v != "" {
		cfg.Resume.Path = v
	}

	// Database (optional - enables daily email count tracking)
	if v := getEnv("DATABASE_URL", ""); v != "" {
		// Handled in DBConfig.DSN(); stored here only for explicit override visibility
		_ = v
	}
	if v := getEnv("DB_HOST", "DB_HOST_FILE"); v != "" {
		cfg.DB.Host = v
	}
	if v := getEnv("DB_PORT", "DB_PORT_FILE"); v != "" {
		var port int
		_, _ = fmt.Sscanf(v, "%d", &port)
		cfg.DB.Port = port
	}
	if v := getEnv("DB_USER", "DB_USER_FILE"); v != "" {
		cfg.DB.User = v
	}
	if v := getEnv("DB_PASSWORD", "DB_PASSWORD_FILE"); v != "" {
		cfg.DB.Password = v
	}
	if v := getEnv("DB_NAME", "DB_NAME_FILE"); v != "" {
		cfg.DB.Name = v
	}
	if v := getEnv("DB_SSL_MODE", "DB_SSL_MODE_FILE"); v != "" {
		cfg.DB.SSLMode = v
	}

	// Server
	if v := getEnv("SERVER_PORT", "SERVER_PORT_FILE"); v != "" {
		var port int
		_, _ = fmt.Sscanf(v, "%d", &port)
		cfg.Server.Port = port
	}
}

// getEnv checks both standard env var and _FILE variant (for Secret Manager)
// The _FILE variant reads the secret from a file path (e.g., /secrets/xxx)
func getEnv(key, fileKey string) string {
	// First check standard env var
	if v := os.Getenv(key); v != "" {
		return v
	}
	// Then check _FILE variant (for Docker secrets / Secret Manager)
	if filePath := os.Getenv(fileKey); filePath != "" {
		data, err := os.ReadFile(filePath)
		if err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func resolvePath(base, path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

// Validate checks that all required configuration is present
func (c *Config) Validate() error {
	if c.Telegram.BotToken == "" {
		return ErrMissingConfig("telegram.bot_token")
	}
	if c.Telegram.AllowedChatID == 0 {
		return ErrMissingConfig("telegram.allowed_chat_id")
	}
	if c.OpenAI.APIKey == "" {
		return ErrMissingConfig("openai.api_key")
	}
	if c.Gmail.SMTP.Host == "" {
		return ErrMissingConfig("gmail.smtp.host")
	}
	if c.Gmail.SMTP.Port == 0 {
		return ErrMissingConfig("gmail.smtp.port")
	}
	if c.Gmail.SMTP.Username == "" {
		return ErrMissingConfig("gmail.smtp.username")
	}
	if c.Gmail.SMTP.Password == "" {
		return ErrMissingConfig("gmail.smtp.password")
	}
	if c.Gmail.SMTP.FromEmail == "" {
		return ErrMissingConfig("gmail.smtp.from_email")
	}
	if c.Resume.Path == "" {
		return ErrMissingConfig("resume.path")
	}
	return nil
}

type ErrMissingConfig string

func (e ErrMissingConfig) Error() string {
	return "missing required configuration: " + string(e)
}