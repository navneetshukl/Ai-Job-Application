
package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	goopenai "github.com/sashabaranov/go-openai"
)

type Client struct {
	client  *goopenai.Client
	model   string
	temp    float32
	baseURL string
	apiKey  string
}

func NewClient(apiKey, model, baseURL string, temperature float32) *Client {
	config := goopenai.DefaultConfig(apiKey)

	if baseURL != "" {
		config.BaseURL = baseURL
	}

	return &Client{
		client:  goopenai.NewClientWithConfig(config),
		model:   model,
		temp:    temperature,
		baseURL: baseURL,
		apiKey:  apiKey,
	}
}

type ChatCompletionResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`

	Choices []struct {
		Index int `json:"index"`

		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`

		FinishReason string `json:"finish_reason"`
	} `json:"choices"`

	Usage goopenai.Usage `json:"usage"`
}

// GenerateEmail generates a general recruiter email.
func (c *Client) GenerateEmail(
	ctx context.Context,
	resumeText string,
	yearsOfExperience float64,
	recruiterName string,
) (string, error) {
	return c.GenerateEmailForJob(ctx, resumeText, "", yearsOfExperience, recruiterName)
}

// GenerateEmailForJob generates a personalized recruiter email.
func (c *Client) GenerateEmailForJob(
	ctx context.Context,
	resumeText string,
	jobDescription string,
	yearsOfExperience float64,
	recruiterName string,
) (string, error) {

	if strings.TrimSpace(resumeText) == "" {
		return "", ErrEmptyResume
	}

	prompt := buildPrompt(resumeText, jobDescription, yearsOfExperience, recruiterName)

	resp, err := c.generateWithReasoning(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("API error: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", ErrNoResponse
	}

	// Some models (especially reasoning models) return content in reasoning_content.
	// Try Content first, then fall back to ReasoningContent.
	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	if content == "" {
		content = strings.TrimSpace(resp.Choices[0].Message.ReasoningContent)
	}

	if content == "" {
		return "", ErrEmptyResponse
	}

	if err := validateEmailOutput(content); err != nil {
		return "", err
	}

	return content, nil
}

// generateWithReasoning sends the API request.
func (c *Client) generateWithReasoning(
	ctx context.Context,
	prompt string,
) (*ChatCompletionResponse, error) {

	reqBody := map[string]interface{}{
		"model": c.model,
		"messages": []map[string]string{
			{
				"role":    "system",
				"content": systemPrompt,
			},
			{
				"role":    "user",
				"content": prompt,
			},
		},
		"temperature": c.temp,
		"max_tokens":  1000,
	}

	reqJSON, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	baseURL := c.baseURL

	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	url := strings.TrimSuffix(baseURL, "/") + "/chat/completions"

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		url,
		strings.NewReader(string(reqJSON)),
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{
		Timeout: 120 * time.Second,
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

		return nil, fmt.Errorf(
			"API error %d: %s",
			resp.StatusCode,
			string(body),
		)
	}

	var result ChatCompletionResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &result, nil
}

// GenerateEmailWithRetry generates a general email with retries.
func (c *Client) GenerateEmailWithRetry(
	ctx context.Context,
	resumeText string,
	yearsOfExperience float64,
	recruiterName string,
	maxRetries int,
) (string, error) {
	return c.GenerateEmailForJobWithRetry(
		ctx,
		resumeText,
		"",
		yearsOfExperience,
		recruiterName,
		maxRetries,
	)
}

// GenerateEmailForJobWithRetry generates a job-specific email with retries.
func (c *Client) GenerateEmailForJobWithRetry(
	ctx context.Context,
	resumeText string,
	jobDescription string,
	yearsOfExperience float64,
	recruiterName string,
	maxRetries int,
) (string, error) {

	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {

		if err := ctx.Err(); err != nil {
			return "", err
		}

		if attempt > 0 {
			backoff := time.Second * time.Duration(1<<uint(attempt-1))

			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
		}

		email, err := c.GenerateEmailForJob(
			ctx,
			resumeText,
			jobDescription,
			yearsOfExperience,
			recruiterName,
		)

		if err == nil {
			return email, nil
		}

		lastErr = err

		if errors.Is(err, ErrEmptyResume) {
			break
		}

		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}

	return "", fmt.Errorf(
		"email generation failed after %d attempts: %w",
		maxRetries+1,
		lastErr,
	)
}

// Validate that the model returned an actual email.
func validateEmailOutput(content string) error {
	content = strings.TrimSpace(content)

	if content == "" {
		return ErrEmptyResponse
	}

	lowerContent := strings.ToLower(content)

	invalidPhrases := []string{
		"first, I need to",
		"let me calculate",
		"I should calculate",
		"the user wants",
		"here is the email",
		"my analysis",
		"resume shows:",
		"the candidate",
	}

	for _, phrase := range invalidPhrases {
		if strings.Contains(lowerContent, strings.ToLower(phrase)) {
			return ErrInvalidEmailOutput
		}
	}

	if !strings.HasPrefix(lowerContent, "dear ") {
		return ErrInvalidEmailOutput
	}

	return nil
}

const systemPrompt = `You are a professional technical recruitment email writer.

Your ONLY task is to write a ready-to-send email to a recruiter.

The email must sound natural, professional and personally written — like a real person wrote it.

EMAIL STRUCTURE:

1. Start with "Dear Recruiter,"
2. Brief introduction including the candidate's years of experience (provided in the prompt).
3. Highlight 2-3 strongest relevant technical skills from the resume.
4. Mention 1-2 relevant professional achievements or projects.
5. Express genuine interest in the opportunity.
6. Request a brief conversation to discuss fit.
7. End with "Best regards," and the candidate's actual name.

WRITING RULES:

- Write between 90 and 130 words.
- Use maximum three short paragraphs before the sign-off.
- Use clear, professional, natural English — avoid robotic/template language.
- Prioritize quality over quantity; be selective.
- Select only the strongest, most relevant skills (max 3).
- Avoid listing every technology from the resume.
- Do not exaggerate experience or skills.
- Never invent skills, achievements, or qualifications.
- Do not repeat information.
- Do not include a subject line.
- Do not include Markdown formatting.
- Do not explain your reasoning.
- Do not include analysis, notes, or comments.
- Do not write introductory phrases such as "Here is your email".
- Do not use generic filler phrases like "I am writing to express my interest".

Return ONLY the final email body.`

func buildPrompt(resumeText, jobDescription string, yearsOfExperience float64, recruiterName string) string {
	jobDescription = strings.TrimSpace(jobDescription)

	if jobDescription == "" {
		jobDescription = "No job description provided. Write a general recruiter outreach email."
	}

	expStr := ""
	if yearsOfExperience > 0 {
		if yearsOfExperience == float64(int(yearsOfExperience)) {
			expStr = fmt.Sprintf("I have %d years of professional experience.", int(yearsOfExperience))
		} else {
			expStr = fmt.Sprintf("I have %.1f years of professional experience.", yearsOfExperience)
		}
	}

	// Personalize greeting with recruiter name if provided
	greeting := "Dear Recruiter,"
	if strings.TrimSpace(recruiterName) != "" {
		greeting = fmt.Sprintf("Dear %s,", strings.TrimSpace(recruiterName))
	}

	return fmt.Sprintf(`Write a ready-to-send professional recruiter email.

Use the resume as the only source of truth.

RESUME:
---
%s
---

JOB DESCRIPTION:
---
%s
---

Candidate's Experience: %s
Recruiter Name: %s

Instructions:
- Write a natural, professional email that sounds personally written.
- Start with "%s"
- Brief introduction mentioning the candidate's experience (%s)
- Highlight 2-3 strongest relevant technical skills from the resume
- Mention 1-2 relevant professional achievements/projects
- Express genuine interest in the opportunity
- Request a brief conversation to discuss fit
- End with "Best regards," and the candidate's actual name
- Keep it between 90-130 words, max 3 short paragraphs before sign-off
- No markdown, no subject line, no explanatory text
- Do not invent skills, achievements, or qualifications
- Do not list every technology from the resume
- Be concise and impactful`,
		resumeText,
		jobDescription,
		expStr,
		recruiterName,
		greeting,
		expStr,
	)
}

var (
	ErrEmptyResume = errors.New("resume text is empty")

	ErrNoResponse = errors.New("no response from API")

	ErrEmptyResponse = errors.New("empty response from API")

	ErrInvalidEmailOutput = errors.New("model returned reasoning or invalid email content")
)
