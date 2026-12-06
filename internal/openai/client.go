package openai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

// Client wraps the OpenAI API client
type Client struct {
	client *openai.Client
	model  string
	temp   float32
}

// NewClient creates a new OpenAI client
// baseURL is optional - leave empty for official OpenAI, or set for Groq/Together/OpenRouter/etc.
func NewClient(apiKey, model, baseURL string, temperature float32) *Client {
	config := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		config.BaseURL = baseURL
	}
	return &Client{
		client: openai.NewClientWithConfig(config),
		model:  model,
		temp:   temperature,
	}
}

// GenerateEmail generates a professional email to a recruiter based on the resume
func (c *Client) GenerateEmail(ctx context.Context, resumeText string) (string, error) {
	if strings.TrimSpace(resumeText) == "" {
		return "", ErrEmptyResume
	}

	prompt := buildPrompt(resumeText)

	resp, err := c.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       c.model,
		Temperature: c.temp,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: systemPrompt,
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: prompt,
			},
		},
		MaxTokens: 500,
	})
	if err != nil {
		return "", fmt.Errorf("OpenAI API error: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", ErrNoResponse
	}

	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	if content == "" {
		return "", ErrEmptyResponse
	}

	return content, nil
}

// GenerateEmailWithRetry generates email with retry logic
func (c *Client) GenerateEmailWithRetry(ctx context.Context, resumeText string, maxRetries int) (string, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 1s, 2s, 4s...
			backoff := time.Duration(1<<attempt) * time.Second
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
		}

		email, err := c.GenerateEmail(ctx, resumeText)
		if err == nil {
			return email, nil
		}
		lastErr = err

		// Don't retry on certain errors
		if errors.Is(err, ErrEmptyResume) || errors.Is(err, ErrEmptyResponse) {
			break
		}
	}
	return "", fmt.Errorf("after %d retries: %w", maxRetries, lastErr)
}

// Prompt building
const systemPrompt = `You are a professional career assistant. Write a concise, professional email from a job seeker to a recruiter. 
The email should:
- Be brief (3-5 short paragraphs max)
- Highlight relevant experience and skills from the resume
- Express genuine interest in opportunities
- Include a clear call to action (requesting a brief chat)
- Be polite and professional
- NOT invent any experience, skills, or qualifications not in the resume
- NOT mention specific companies or roles unless in the resume
- Use the resume content as the ONLY source of truth`

func buildPrompt(resumeText string) string {
	return fmt.Sprintf(`Based on the following resume, write a short professional email to a recruiter expressing interest in job opportunities.

Resume:
---
%s
---

Write only the email body (no subject line, no greeting placeholders like [Recruiter Name]). Use "Dear Recruiter" as the greeting. Sign off with "Best regards," followed by the candidate's name from the resume (or "the candidate" if name not clear).`, resumeText)
}

// Errors
var (
	ErrEmptyResume   = errors.New("resume text is empty")
	ErrNoResponse    = errors.New("no response from OpenAI")
	ErrEmptyResponse = errors.New("empty response from OpenAI")
)