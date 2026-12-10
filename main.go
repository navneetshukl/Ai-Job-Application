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
	"ai-job-application/internal/db"
	"ai-job-application/internal/email"
	"ai-job-application/internal/gmail"
	"ai-job-application/internal/openai"
	"ai-job-application/internal/resume"
	"ai-job-application/internal/telegram"
)

func main() {
	// Setup logger immediately with unbuffered stdout/stderr visibility
	logger := log.New(os.Stdout, "[AI-JOB-BOT] ", log.LstdFlags|log.Lshortfile)
	logger.Println("[STEP 1/10] Starting AI Job Application Bot...")

	// Catch any panic (such as MustLoad) so it prints clearly in Cloud Run logs
	defer func() {
		if r := recover(); r != nil {
			logger.Fatalf("[PANIC RECOVERED] Application panicked: %v", r)
		}
	}()

	// Parse command line flags
	configPath := flag.String("config", "config.yaml", "Path to configuration file")
	flag.Parse()

	cwd, _ := os.Getwd()
	logger.Printf("[STEP 2/10] Working directory: %s | Config path: %s", cwd, *configPath)

	// Start minimal HTTP server immediately so Cloud Run health check passes
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	logger.Printf("[STEP 3/10] Launching health check HTTP server on :%s...", port)
	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK"))
		})
		logger.Printf("[STEP 3/10] Health check HTTP server listening on :%s", port)
		if err := http.ListenAndServe(":"+port, mux); err != nil {
			logger.Fatalf("[STEP 3/10 FAILED] HTTP server error: %v", err)
		}
	}()

	// Load configuration
	logger.Printf("[STEP 4/10] Loading configuration from %s...", *configPath)
	if _, statErr := os.Stat(*configPath); statErr != nil {
		logger.Printf("[STEP 4/10 WARNING] Config file stat check failed: %v", statErr)
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatalf("[STEP 4/10 FAILED] Failed to load config: %v", err)
	}
	logger.Println("[STEP 4/10] Config file parsed, validating fields...")

	if err := cfg.Validate(); err != nil {
		logger.Fatalf("[STEP 4/10 FAILED] Invalid configuration: %v", err)
	}
	logger.Printf("[STEP 4/10] Configuration validated (ResumePath=%q, OpenAIModel=%q, SMTPHost=%q, TelegramTokenSet=%v, AllowedChatID=%d)",
		cfg.Resume.Path,
		cfg.OpenAI.Model,
		cfg.Gmail.SMTP.Host,
		cfg.Telegram.BotToken != "",
		cfg.Telegram.AllowedChatID,
	)

	// Initialize resume loader
	logger.Printf("[STEP 5/10] Loading resume from path: %s...", cfg.Resume.Path)
	if _, statErr := os.Stat(cfg.Resume.Path); statErr != nil {
		logger.Printf("[STEP 5/10 WARNING] Resume file stat check failed: %v", statErr)
	}
	resumeLoader := resume.NewLoader(cfg.Resume.Path)
	resumeText := resumeLoader.MustLoad()
	logger.Printf("[STEP 5/10] Resume loaded successfully (%d characters)", len(resumeText))

	// Initialize OpenAI client
	logger.Println("[STEP 6/10] Initializing OpenAI client...")
	openAIClient := openai.NewClient(cfg.OpenAI.APIKey, cfg.OpenAI.Model, cfg.OpenAI.BaseURL, cfg.OpenAI.Temperature)
	logger.Println("[STEP 6/10] OpenAI client initialized")

	// Initialize SMTP client
	logger.Printf("[STEP 7/10] Initializing SMTP client (%s:%d)...", cfg.Gmail.SMTP.Host, cfg.Gmail.SMTP.Port)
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
		logger.Fatalf("[STEP 7/10 FAILED] Failed to create SMTP client: %v", err)
	}
	logger.Println("[STEP 7/10] SMTP client initialized")

	// Initialize PostgreSQL (optional - enables daily email count tracking).
	// Set DATABASE_URL or DB_* environment variables to enable. If not configured,
	// the bot runs without tracking and the daily count is not incremented.
	var dbStore *db.Store
	if dsn := cfg.DB.DSN(); dsn != "" {
		logger.Println("[STEP 7b] Connecting to PostgreSQL for daily count tracking...")
		dbStore, err = db.NewStore(dsn)
		if err != nil {
			logger.Fatalf("[STEP 7b FAILED] Failed to connect to PostgreSQL: %v", err)
		}
		defer dbStore.Close()
		if err := dbStore.EnsureSchema(context.Background()); err != nil {
			logger.Fatalf("[STEP 7b FAILED] Failed to ensure daily_count schema: %v", err)
		}
		logger.Println("[STEP 7b] Connected to PostgreSQL")
	} else {
		logger.Println("[STEP 7b] No DATABASE_URL/DB_* configured; daily email count will not be tracked")
	}

	// Initialize email builder and Telegram handler
	logger.Println("[STEP 8/10] Initializing email builder and Telegram handler...")
	emailBuilder := email.NewBuilder(cfg.Gmail.SMTP.FromName, cfg.Gmail.SMTP.FromEmail)
	handler := telegram.NewHandler(
		resumeLoader,
		openAIClient,
		gmailClient,
		emailBuilder.GetFromName(),
		emailBuilder.GetFromEmail(),
		cfg.Resume.Path,
		dbStore,
	)
	logger.Println("[STEP 8/10] Telegram handler initialized")

	// Initialize Telegram bot
	logger.Println("[STEP 9/10] Initializing Telegram bot...")
	bot, err := telegram.NewBot(cfg.Telegram.BotToken, cfg.Telegram.AllowedChatID, handler, logger)
	if err != nil {
		logger.Fatalf("[STEP 9/10 FAILED] Failed to create Telegram bot: %v", err)
	}
	logger.Println("[STEP 9/10] Telegram bot initialized")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		logger.Printf("[SHUTDOWN] Signal received: %v", sig)
		cancel()
	}()

	// Start bot
	logger.Println("[STEP 10/10] Starting bot polling loop...")
	if err := bot.Start(ctx); err != nil && err != context.Canceled {
		logger.Fatalf("[STEP 10/10 FAILED] Bot error: %v", err)
	}

	logger.Println("[SHUTDOWN] Bot stopped cleanly")
}