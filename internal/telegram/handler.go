package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"ai-job-application/internal/db"
	"ai-job-application/internal/gmail"
	"ai-job-application/internal/openai"
	"ai-job-application/internal/resume"
	"ai-job-application/internal/validator"
)

// Handler processes email requests
type Handler struct {
	resumeLoader   *resume.Loader
	openAIClient   *openai.Client
	gmailClient    *gmail.Client
	emailValidator *validator.EmailValidator
	fromName       string
	fromEmail      string
	resumePath     string
	db             *db.Store
	// Pending emails awaiting confirmation
	pendingMu    sync.Mutex
	pendingEmail map[int64]*PendingEmail
}

// PendingEmail holds email data waiting for confirmation
type PendingEmail struct {
	To            string
	Subject       string
	Body          string
	RecruiterName string
}

// NewHandler creates a new handler
func NewHandler(
	resumeLoader *resume.Loader,
	openAIClient *openai.Client,
	gmailClient *gmail.Client,
	fromName, fromEmail, resumePath string,
	dbStore *db.Store,
) *Handler {
	return &Handler{
		resumeLoader:   resumeLoader,
		openAIClient:   openAIClient,
		gmailClient:    gmailClient,
		emailValidator: validator.NewEmailValidator(),
		fromName:       fromName,
		fromEmail:      fromEmail,
		resumePath:     resumePath,
		db:             dbStore,
		pendingEmail:   make(map[int64]*PendingEmail),
	}
}

// GetWelcomeMessage returns the welcome message
func (h *Handler) GetWelcomeMessage() string {
	return "🤖 *AI Job Application Bot*\n\n" +
		"Welcome! Send me a recruiter's details and I'll:\n" +
		"1. Generate a concise, professional email based on your resume\n" +
		"2. Show it to you for confirmation\n" +
		"3. Send it with your resume attached\n\n" +
		"*Commands:*\n" +
		"/start - Show this message\n" +
		"/help - Show help\n" +
		"/count - Show daily email count report\n\n" +
		"*Usage:*\n" +
		"Any order, comma or space separated:\n" +
		"`recruiter@company.com John Smith`\n" +
		"`John Smith recruiter@company.com`\n" +
		"`hr@google.com, Jane Doe`\n" +
		"`Jane Doe, hr@google.com`\n\n" +
		"Email only (name optional):\n" +
		"`recruiter@company.com`"
}

// GetHelpMessage returns the help message
func (h *Handler) GetHelpMessage() string {
	return "*Help*\n\n" +
		"Send a recruiter's details to:\n" +
		"1. Generate a tailored email using your resume\n" +
		"2. Review and confirm before sending\n" +
		"3. Automatically send via SMTP with your resume attached\n\n" +
		"*Input Formats (any order):*\n" +
		"• Space-separated: `email name` OR `name email`\n" +
		"• Comma-separated: `email, name` OR `name, email`\n" +
		"• Email only: `recruiter@company.com`\n\n" +
		"*Examples:*\n" +
		"`recruiter@company.com John Smith`\n" +
		"`John Smith recruiter@company.com`\n" +
		"`hr@google.com, Jane Doe`\n" +
		"`Jane Doe, hr@google.com`\n" +
		"`recruiter@startup.io`\n\n" +
		"*Notes:*\n" +
		"- Only works for the authorized user\n" +
		"- Email is generated fresh each time from your resume\n" +
		"- Recruiter name is used in greeting (\"Dear John,\")\n" +
		"- Your resume is attached as PDF\n" +
		"- No data is stored"
}

// parseRecruiterInput parses input in format "email, name", "name, email", "email name", or "name email"
// Returns (email, name, error) - detects email by @ symbol
func parseRecruiterInput(input string) (string, string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", fmt.Errorf("empty input")
	}

	var parts []string

	// Try comma-separated first
	if strings.Contains(input, ",") {
		parts = strings.SplitN(input, ",", 2)
		parts[0] = strings.TrimSpace(parts[0])
		parts[1] = strings.TrimSpace(parts[1])
	} else {
		// Space-separated
		parts = strings.Fields(input)
		if len(parts) < 2 {
			// Single token - check if it's an email
			if strings.Contains(parts[0], "@") {
				return parts[0], "", nil
			}
			return "", "", fmt.Errorf("invalid input: need email and optional name")
		}
	}

	// Find which part contains @ (that's the email)
	for _, part := range parts {
		if strings.Contains(part, "@") {
			email := part
			// Name is the other part(s)
			var nameParts []string
			for _, p := range parts {
				if p != email {
					nameParts = append(nameParts, p)
				}
			}
			name := strings.Join(nameParts, " ")
			return email, name, nil
		}
	}

	// No @ found - first part might be email without @ (unlikely), or invalid
	return "", "", fmt.Errorf("invalid email: must contain @ symbol")
}

// ProcessEmailRequest processes an email address and generates email for confirmation
func (h *Handler) ProcessEmailRequest(chatID int64, input string) (string, error) {
	// Parse email and optional recruiter name.
	email, recruiterName, err := parseRecruiterInput(input)
	if err != nil {
		return "", fmt.Errorf("invalid input: %w", err)
	}

	// Validate recruiter email.
	if err := h.emailValidator.Validate(email); err != nil {
		return "", fmt.Errorf("invalid email: %w", err)
	}

	// Load resume.
	resumeText, err := h.resumeLoader.Load()
	if err != nil {
		return "", fmt.Errorf("failed to load resume: %w", err)
	}

	// Calculate years of experience from resume.
	expInfo, err := h.resumeLoader.GetExperience()
	if err != nil {
		return "", fmt.Errorf("failed to calculate experience: %w", err)
	}

	// Generate email with timeout.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		180*time.Second,
	)
	defer cancel()

	emailBody, err := h.openAIClient.GenerateEmailWithRetry(
		ctx,
		resumeText,
		expInfo.YearsOfExperience,
		recruiterName,
		2,
	)
	if err != nil {
		return "", fmt.Errorf("failed to generate email: %w", err)
	}

	// Prepare subject.
	subject := "Application for Backend Developer Opportunities - " + h.fromName

	// Store pending email.
	h.pendingMu.Lock()
	h.pendingEmail[chatID] = &PendingEmail{
		To:            email,
		Subject:       subject,
		Body:          emailBody,
		RecruiterName: recruiterName,
	}
	h.pendingMu.Unlock()

	// Show email for confirmation.
	displayName := recruiterName
	if displayName == "" {
		displayName = "(not provided)"
	}

	return fmt.Sprintf(
		"📧 *Email generated for:* `%s`\n👤 *Recruiter:* %s\n\n*Subject:* %s\n\n%s\n\n---\n✅ Click *Yes* to send, or *No* to cancel.",
		email,
		displayName,
		subject,
		emailBody,
	), nil
}

// ProcessConfirmation handles yes/no confirmation
func (h *Handler) ProcessConfirmation(chatID int64, response string) (string, error) {
	response = strings.TrimSpace(strings.ToLower(response))

	h.pendingMu.Lock()
	pending, exists := h.pendingEmail[chatID]
	h.pendingMu.Unlock()

	if !exists {
		return "❌ No pending email. Please send an email address first.", nil
	}

	if response != "yes" && response != "y" {
		// Cancel
		h.pendingMu.Lock()
		delete(h.pendingEmail, chatID)
		h.pendingMu.Unlock()
		return "❌ Email cancelled.", nil
	}

	// Send the email
	ctx := context.Background()
	err := h.gmailClient.SendEmail(ctx, pending.To, pending.Subject, pending.Body, h.resumePath)
	if err != nil {
		return "", fmt.Errorf("failed to send email: %w", err)
	}

	// Skip count increment for yatinjalshukla825@gmail.com (no DB save).
	if pending.To == "yatinjalshukla825@gmail.com" || pending.To=="navneetshukla824@gmail.com"{
	} else if h.db != nil {
		// Increment the daily mail count (best-effort: the mail was already sent).
		if incErr := h.db.IncrementDailyCount(ctx); incErr != nil {
			log.Printf("[WARN] failed to increment daily email count: %v", incErr)
		}
	}

	// Clean up
	h.pendingMu.Lock()
	delete(h.pendingEmail, chatID)
	h.pendingMu.Unlock()

	return fmt.Sprintf("✅ *Email sent successfully!*\n\n📧 To: `%s`\n📎 Resume attached", pending.To), nil
}

// GetDailyCountReport returns a formatted table of daily email counts.
func (h *Handler) GetDailyCountReport() string {
	if h.db == nil {
		return "📊 *Daily Email Count*\n\nDatabase tracking is not configured.\nSet `DATABASE_URL` or `DB_*` environment variables to enable counting."
	}

	ctx := context.Background()
	report, err := h.db.GetDailyCountReport(ctx)
	if err != nil {
		return fmt.Sprintf("❌ *Failed to fetch daily count report*\n\n%v", err)
	}

	if len(report) == 0 {
		return "📊 *Daily Email Count*\n\nNo emails sent yet."
	}

	today := db.TodayInIST()
	total := sumCounts(report)

	var sb strings.Builder
	sb.WriteString("📊 *Daily Email Count Report*\n\n")
	sb.WriteString(fmt.Sprintf("📅 *Today (%s):* %d email(s)\n", today, todayCount(report, today)))
	sb.WriteString(fmt.Sprintf("📈 *Total emails sent:* %d\n\n", total))

	// History list.
	sb.WriteString("📋 *History:*\n\n")

	for _, r := range report {
		marker := "  "
		if r.Date == today {
			marker = "▶ "
		}
		sb.WriteString(fmt.Sprintf("%s📅 %s — %d email(s)\n", marker, r.Date, r.Count))
	}

	return sb.String()
}

// todayCount returns the count for a specific date.
func todayCount(report []db.DailyCountRow, date string) int {
	for _, r := range report {
		if r.Date == date {
			return r.Count
		}
	}
	return 0
}

// sumCounts returns the sum of all counts in the report.
func sumCounts(report []db.DailyCountRow) int {
	total := 0
	for _, r := range report {
		total += r.Count
	}
	return total
}

// Errors
var (
	ErrInvalidEmail = errors.New("invalid email address")
)
