package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds all application configuration
type Config struct {
	Telegram TelegramConfig `yaml:"telegram"`
	OpenAI   OpenAIConfig   `yaml:"openai"`
	Gmail    GmailConfig    `yaml:"gmail"`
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

type ResumeConfig struct {
	Path string `yaml:"path"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

// Load reads configuration from file and environment variables.
// Environment variables take precedence over config file.
func Load(configPath string) (*Config, error) {
	// Default config path
	if configPath == "" {
		configPath = "config.yaml"
	}

	// Read config file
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

	// Override with environment variables
	overrideFromEnv(&cfg)

	// Resolve relative paths to absolute paths based on config file location
	configDir := filepath.Dir(configPath)
	if configDir == "." {
		configDir, _ = os.Getwd()
	}

	cfg.Resume.Path = resolvePath(configDir, cfg.Resume.Path)

	return &cfg, nil
}

func overrideFromEnv(cfg *Config) {
	if v := os.Getenv("TELEGRAM_BOT_TOKEN"); v != "" {
		cfg.Telegram.BotToken = v
	}
	if v := os.Getenv("TELEGRAM_ALLOWED_CHAT_ID"); v != "" {
		// Parse int64 from string
		var id int64
		_, _ = fmt.Sscanf(v, "%d", &id)
		cfg.Telegram.AllowedChatID = id
	}
	if v := os.Getenv("OPENAI_API_KEY"); v != "" {
		cfg.OpenAI.APIKey = v
	}
	if v := os.Getenv("OPENAI_MODEL"); v != "" {
		cfg.OpenAI.Model = v
	}
	if v := os.Getenv("OPENAI_TEMPERATURE"); v != "" {
		var temp float32
		_, _ = fmt.Sscanf(v, "%f", &temp)
		cfg.OpenAI.Temperature = temp
	}
	if v := os.Getenv("OPENAI_BASE_URL"); v != "" {
		cfg.OpenAI.BaseURL = v
	}
	if v := os.Getenv("SMTP_HOST"); v != "" {
		cfg.Gmail.SMTP.Host = v
	}
	if v := os.Getenv("SMTP_PORT"); v != "" {
		var port int
		_, _ = fmt.Sscanf(v, "%d", &port)
		cfg.Gmail.SMTP.Port = port
	}
	if v := os.Getenv("SMTP_USERNAME"); v != "" {
		cfg.Gmail.SMTP.Username = v
	}
	if v := os.Getenv("SMTP_PASSWORD"); v != "" {
		cfg.Gmail.SMTP.Password = v
	}
	if v := os.Getenv("SMTP_FROM_NAME"); v != "" {
		cfg.Gmail.SMTP.FromName = v
	}
	if v := os.Getenv("SMTP_FROM_EMAIL"); v != "" {
		cfg.Gmail.SMTP.FromEmail = v
	}
	if v := os.Getenv("RESUME_PATH"); v != "" {
		cfg.Resume.Path = v
	}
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