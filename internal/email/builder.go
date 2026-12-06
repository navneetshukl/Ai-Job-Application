package email

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"time"
)

// Builder constructs email messages with attachments
type Builder struct {
	fromName  string
	fromEmail string
}

// NewBuilder creates a new email builder
func NewBuilder(fromName, fromEmail string) *Builder {
	return &Builder{
		fromName:  fromName,
		fromEmail: fromEmail,
	}
}

// GetFromName returns the sender name
func (b *Builder) GetFromName() string {
	return b.fromName
}

// GetFromEmail returns the sender email
func (b *Builder) GetFromEmail() string {
	return b.fromEmail
}

// SetFrom updates the sender info
func (b *Builder) SetFrom(name, email string) {
	b.fromName = name
	b.fromEmail = email
}

// Message represents a built email message
type Message struct {
	To          string
	Subject     string
	Body        string
	Attachment  string // path to attachment
	RawMessage  []byte // base64 encoded raw message
}

// Build creates a MIME message with optional attachment
func (b *Builder) Build(to, subject, body, attachmentPath string) (*Message, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// Headers
	headers := make(textproto.MIMEHeader)
	headers.Set("From", formatAddress(b.fromName, b.fromEmail))
	headers.Set("To", to)
	headers.Set("Subject", subject)
	headers.Set("MIME-Version", "1.0")
	headers.Set("Content-Type", fmt.Sprintf("multipart/mixed; boundary=%s", writer.Boundary()))
	headers.Set("Date", time.Now().Format(time.RFC1123Z))

	// Write headers
	for k, v := range headers {
		for _, vv := range v {
			buf.WriteString(k + ": " + vv + "\r\n")
		}
	}
	buf.WriteString("\r\n")

	// Text part
	textWriter, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return nil, err
	}
	_, err = textWriter.Write([]byte(body))
	if err != nil {
		return nil, err
	}

	// Attachment part (if provided)
	if attachmentPath != "" {
		attachedData, err := os.ReadFile(attachmentPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read attachment: %w", err)
		}

		// Determine MIME type
		mimeType := mime.TypeByExtension(filepath.Ext(attachmentPath))
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}

		partHeader := textproto.MIMEHeader{
			"Content-Type":              {mimeType},
			"Content-Transfer-Encoding": {"base64"},
			"Content-Disposition":       {fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(attachmentPath))},
		}
		attWriter, err := writer.CreatePart(partHeader)
		if err != nil {
			return nil, err
		}
		encoder := base64.NewEncoder(base64.StdEncoding, attWriter)
		_, err = encoder.Write(attachedData)
		if err != nil {
			return nil, err
		}
		encoder.Close()
	}

	// Close multipart writer
	if err := writer.Close(); err != nil {
		return nil, err
	}

	// Encode for Gmail API
	rawMsg := base64.URLEncoding.EncodeToString(buf.Bytes())

	return &Message{
		To:         to,
		Subject:    subject,
		Body:       body,
		Attachment: attachmentPath,
		RawMessage: []byte(rawMsg),
	}, nil
}

// formatAddress formats an email address with name
func formatAddress(name, email string) string {
	if name == "" {
		return email
	}
	return fmt.Sprintf("%s <%s>", name, email)
}

// Validate checks that the message has required fields
func (m *Message) Validate() error {
	if m.To == "" {
		return ErrMissingRecipient
	}
	if m.Subject == "" {
		return ErrMissingSubject
	}
	if m.Body == "" {
		return ErrMissingBody
	}
	if len(m.RawMessage) == 0 {
		return ErrEmptyMessage
	}
	return nil
}

// Errors
var (
	ErrMissingRecipient = &BuildError{Field: "to", Message: "recipient email is required"}
	ErrMissingSubject   = &BuildError{Field: "subject", Message: "subject is required"}
	ErrMissingBody      = &BuildError{Field: "body", Message: "email body is required"}
	ErrEmptyMessage     = &BuildError{Field: "raw", Message: "message is empty"}
)

type BuildError struct {
	Field   string
	Message string
}

func (e *BuildError) Error() string {
	return "email build error: " + e.Field + ": " + e.Message
}