package validator

import (
	"regexp"
	"strings"
)

// EmailValidator validates email addresses
type EmailValidator struct {
	// RFC 5322 compliant regex (simplified but practical)
	// This regex covers most common email formats
	pattern *regexp.Regexp
}

// NewEmailValidator creates a new email validator
func NewEmailValidator() *EmailValidator {
	// RFC 5322 official regex is extremely complex.
	// This simplified version covers 99% of real-world emails.
	// Pattern breakdown:
	// - Local part: alphanumeric + special chars (dots, underscores, hyphens, plus)
	// - Domain: alphanumeric + hyphens, separated by dots, TLD at least 2 chars
	pattern := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	return &EmailValidator{pattern: pattern}
}

// Validate checks if the email address is valid
func (v *EmailValidator) Validate(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return ErrEmptyEmail
	}

	if len(email) > 254 {
		return ErrEmailTooLong
	}

	if !v.pattern.MatchString(email) {
		return ErrInvalidEmailFormat
	}

	// Additional checks
	localPart, domain, _ := strings.Cut(email, "@")
	
	// Local part cannot start or end with dot
	if strings.HasPrefix(localPart, ".") || strings.HasSuffix(localPart, ".") {
		return ErrInvalidEmailFormat
	}
	
	// No consecutive dots in local part
	if strings.Contains(localPart, "..") {
		return ErrInvalidEmailFormat
	}
	
	// Domain checks
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return ErrInvalidEmailFormat
	}
	if strings.Contains(domain, "..") {
		return ErrInvalidEmailFormat
	}
	
	// Domain must have at least one dot
	if !strings.Contains(domain, ".") {
		return ErrInvalidEmailFormat
	}

	return nil
}

// IsValid returns true if email is valid (convenience method)
func (v *EmailValidator) IsValid(email string) bool {
	return v.Validate(email) == nil
}

// Errors
var (
	ErrEmptyEmail         = &ValidationError{Field: "email", Message: "email address is required"}
	ErrEmailTooLong       = &ValidationError{Field: "email", Message: "email address exceeds 254 characters"}
	ErrInvalidEmailFormat = &ValidationError{Field: "email", Message: "invalid email address format"}
)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// ValidationErrorFrom wraps an error as ValidationError if possible
func ValidationErrorFrom(err error) *ValidationError {
	if ve, ok := err.(*ValidationError); ok {
		return ve
	}
	return &ValidationError{Field: "email", Message: err.Error()}
}