// package main

// import (
// 	"context"
// 	"flag"
// 	"log"
// 	"os"
// 	"os/signal"
// 	"syscall"

// 	"ai-job-application/internal/config"
// 	"ai-job-application/internal/email"
// 	"ai-job-application/internal/gmail"
// 	"ai-job-application/internal/openai"
// 	"ai-job-application/internal/resume"
// 	"ai-job-application/internal/telegram"
// )

// func main() {
// 	// Parse command line flags
// 	configPath := flag.String("config", "config.yaml", "Path to configuration file")
// 	flag.Parse()

// 	// Setup logger
// 	logger := log.New(os.Stdout, "[AI-JOB-BOT] ", log.LstdFlags|log.Lshortfile)

// 	logger.Println("Starting AI Job Application Bot...")

// 	// Load configuration
// 	cfg, err := config.Load(*configPath)
// 	if err != nil {
// 		logger.Fatalf("Failed to load config: %v", err)
// 	}

// 	if err := cfg.Validate(); err != nil {
// 		logger.Fatalf("Invalid configuration: %v", err)
// 	}

// 	logger.Println("Configuration loaded successfully")

// 	// Initialize resume loader
// 	resumeLoader := resume.NewLoader(cfg.Resume.Path)
// 	resumeText := resumeLoader.MustLoad()
// 	logger.Printf("Resume loaded (%d characters)", len(resumeText))

// 	// Initialize OpenAI client
// 	openAIClient := openai.NewClient(cfg.OpenAI.APIKey, cfg.OpenAI.Model, cfg.OpenAI.BaseURL, cfg.OpenAI.Temperature)
// 	logger.Println("OpenAI client initialized")

// 	// Initialize SMTP client
// 	smtpConfig := &gmail.SMTPConfig{
// 		Host:      cfg.Gmail.SMTP.Host,
// 		Port:      cfg.Gmail.SMTP.Port,
// 		Username:  cfg.Gmail.SMTP.Username,
// 		Password:  cfg.Gmail.SMTP.Password,
// 		FromName:  cfg.Gmail.SMTP.FromName,
// 		FromEmail: cfg.Gmail.SMTP.FromEmail,
// 	}
// 	gmailClient, err := gmail.NewClient(smtpConfig)
// 	if err != nil {
// 		logger.Fatalf("Failed to create SMTP client: %v", err)
// 	}
// 	logger.Println("SMTP client initialized")

// 	// Initialize email builder with configured sender info
// 	emailBuilder := email.NewBuilder(cfg.Gmail.SMTP.FromName, cfg.Gmail.SMTP.FromEmail)

// 	// Initialize Telegram handler
// 	handler := telegram.NewHandler(
// 		resumeLoader,
// 		openAIClient,
// 		gmailClient,
// 		emailBuilder.GetFromName(),
// 		emailBuilder.GetFromEmail(),
// 		cfg.Resume.Path,
// 	)
// 	logger.Println("Telegram handler initialized")

// 	// Initialize Telegram bot
// 	bot, err := telegram.NewBot(cfg.Telegram.BotToken, cfg.Telegram.AllowedChatID, handler, logger)
// 	if err != nil {
// 		logger.Fatalf("Failed to create Telegram bot: %v", err)
// 	}
// 	logger.Println("Telegram bot initialized")

// 	// Create context for graceful shutdown
// 	ctx, cancel := context.WithCancel(context.Background())
// 	defer cancel()

// 	// Handle shutdown signals
// 	sigChan := make(chan os.Signal, 1)
// 	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
// 	go func() {
// 		<-sigChan
// 		logger.Println("Shutdown signal received")
// 		cancel()
// 	}()

// 	// Start bot
// 	logger.Println("Bot is running. Press Ctrl+C to stop.")
// 	if err := bot.Start(ctx); err != nil && err != context.Canceled {
// 		logger.Fatalf("Bot error: %v", err)
// 	}

// 	logger.Println("Bot stopped")
// }




package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"ai-job-application/internal/config"
	"ai-job-application/internal/email"
	"ai-job-application/internal/gmail"
	"ai-job-application/internal/openai"
	"ai-job-application/internal/resume"
	"ai-job-application/internal/telegram"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "config.yaml", "Path to configuration file")
	flag.Parse()

	// Setup logger
	logger := log.New(os.Stdout, "[AI-JOB-BOT] ", log.LstdFlags|log.Lshortfile)

	logger.Println("Starting AI Job Application Bot...")

	// Start minimal HTTP server immediately so Cloud Run health check passes
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK"))
		})
		logger.Printf("Health check HTTP server listening on :%s", port)
		if err := http.ListenAndServe(":"+port, mux); err != nil {
			logger.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatalf("Failed to load config: %v", err)
	}

	if err := cfg.Validate(); err != nil {
		logger.Fatalf("Invalid configuration: %v", err)
	}

	logger.Println("Configuration loaded successfully")

	// Initialize resume loader
	resumeLoader := resume.NewLoader(cfg.Resume.Path)
	resumeText := resumeLoader.MustLoad()
	logger.Printf("Resume loaded (%d characters)", len(resumeText))

	// Initialize OpenAI client
	openAIClient := openai.NewClient(cfg.OpenAI.APIKey, cfg.OpenAI.Model, cfg.OpenAI.BaseURL, cfg.OpenAI.Temperature)
	logger.Println("OpenAI client initialized")

	// Initialize SMTP client
	smtpConfig := &gmail.SMTPConfig{
		Host:      cfg.Gmail.SMTP.Host,
		Port:      cfg.Gmail.SMTP.Port,
		Username:  cfg.Gmail.SMTP.Username,
		Password:  cfg.Gmail.SMTP.Password,
		FromName:  cfg.Gmail.SMTP.FromName,
		FromEmail: cfg.Gmail.SMTP.FromEmail,
	}
	gmailClient, err := gmail.NewClient(smtpConfig)
	if err != nil {
		logger.Fatalf("Failed to create SMTP client: %v", err)
	}
	logger.Println("SMTP client initialized")

	// Initialize email builder with configured sender info
	emailBuilder := email.NewBuilder(cfg.Gmail.SMTP.FromName, cfg.Gmail.SMTP.FromEmail)

	// Initialize Telegram handler
	handler := telegram.NewHandler(
		resumeLoader,
		openAIClient,
		gmailClient,
		emailBuilder.GetFromName(),
		emailBuilder.GetFromEmail(),
		cfg.Resume.Path,
	)
	logger.Println("Telegram handler initialized")

	// Initialize Telegram bot
	bot, err := telegram.NewBot(cfg.Telegram.BotToken, cfg.Telegram.AllowedChatID, handler, logger)
	if err != nil {
		logger.Fatalf("Failed to create Telegram bot: %v", err)
	}
	logger.Println("Telegram bot initialized")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		logger.Println("Shutdown signal received")
		cancel()
	}()

	// Start bot
	logger.Println("Bot is running. Press Ctrl+C to stop.")
	if err := bot.Start(ctx); err != nil && err != context.Canceled {
		logger.Fatalf("Bot error: %v", err)
	}

	logger.Println("Bot stopped")
}