package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ai-job-application/internal/gmail"
	"ai-job-application/internal/openai"
	"ai-job-application/internal/resume"
	"ai-job-application/internal/validator"
)

// Handler processes email requests
type Handler struct {
	resumeLoader *resume.Loader
	openAIClient *openai.Client
	gmailClient  *gmail.Client
	emailValidator *validator.EmailValidator
	fromName     string
	fromEmail    string
	resumePath   string
}

// NewHandler creates a new handler
func NewHandler(
	resumeLoader *resume.Loader,
	openAIClient *openai.Client,
	gmailClient *gmail.Client,
	fromName, fromEmail, resumePath string,
) *Handler {
	return &Handler{
		resumeLoader:    resumeLoader,
		openAIClient:    openAIClient,
		gmailClient:     gmailClient,
		emailValidator:  validator.NewEmailValidator(),
		fromName:        fromName,
		fromEmail:       fromEmail,
		resumePath:      resumePath,
	}
}

// GetWelcomeMessage returns the welcome message
func (h *Handler) GetWelcomeMessage() string {
	return "🤖 *AI Job Application Bot*\n\n" +
		"Welcome! Send me a recruiter's email address and I'll:\n" +
		"1. Generate a personalized email based on your resume\n" +
		"2. Send it with your resume attached\n" +
		"3. Report back the result\n\n" +
		"*Commands:*\n" +
		"/start - Show this message\n" +
		"/help - Show help\n\n" +
		"*Usage:*\n" +
		"Just send an email address like: `recruiter@company.com`"
}

// GetHelpMessage returns the help message
func (h *Handler) GetHelpMessage() string {
	return "*Help*\n\n" +
		"Send a recruiter's email address to:\n" +
		"1. Generate a tailored email using your resume\n" +
		"2. Automatically send it via Gmail with your resume attached\n" +
		"3. Receive confirmation of success or failure\n\n" +
		"*Example:*\n" +
		"`recruiter@google.com`\n\n" +
		"*Notes:*\n" +
		"- Only works for the authorized user\n" +
		"- Email is generated fresh each time from your resume\n" +
		"- Your resume is attached as PDF\n" +
		"- No data is stored"
}

// ProcessEmailRequest processes an email address and sends the application
func (h *Handler) ProcessEmailRequest(email string) (string, error) {
	// Validate email
	if err := h.emailValidator.Validate(email); err != nil {
		return "", fmt.Errorf("invalid email: %w", err)
	}

	// Load resume
	resumeText, err := h.resumeLoader.Load()
	if err != nil {
		return "", fmt.Errorf("failed to load resume: %w", err)
	}

	// Generate email via OpenAI
	ctx := context.Background()
	emailBody, err := h.openAIClient.GenerateEmailWithRetry(ctx, resumeText, 2)
	if err != nil {
		return "", fmt.Errorf("failed to generate email: %w", err)
	}

	// Send email via Gmail
	subject := "Job Application - " + h.fromName
	err = h.gmailClient.SendEmail(ctx, email, subject, emailBody, h.resumePath)
	if err != nil {
		return "", fmt.Errorf("failed to send email: %w", err)
	}

	return fmt.Sprintf("✅ *Email sent successfully!*\n\n📧 To: `%s`\n📎 Resume attached\n\n%s", email, truncateForDisplay(emailBody)), nil
}

// truncateForDisplay truncates email body for Telegram display
func truncateForDisplay(body string) string {
	const maxLen = 500
	if len(body) <= maxLen {
		return body
	}
	// Find a good break point
	truncated := body[:maxLen]
	lastNewline := strings.LastIndex(truncated, "\n")
	if lastNewline > maxLen/2 {
		truncated = truncated[:lastNewline]
	}
	return truncated + "\n\n_[truncated]_"
}

// Errors
var (
	ErrInvalidEmail = errors.New("invalid email address")
)