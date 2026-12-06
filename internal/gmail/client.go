package gmail

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"time"
)

// SMTPConfig holds SMTP server configuration
type SMTPConfig struct {
	Host     string // e.g., "smtp.gmail.com"
	Port     int    // e.g., 587
	Username string // your email
	Password string // app password (not regular password!)
	FromName string
	FromEmail string
}

// Client handles sending emails via SMTP
type Client struct {
	config *SMTPConfig
}

// NewClient creates a new SMTP client
func NewClient(config *SMTPConfig) (*Client, error) {
	if config.Host == "" {
		config.Host = "smtp.gmail.com"
	}
	if config.Port == 0 {
		config.Port = 587
	}
	return &Client{config: config}, nil
}

// SendEmail sends an email with optional attachment via SMTP
func (c *Client) SendEmail(ctx context.Context, to, subject, body, attachmentPath string) error {
	// Build MIME message
	msg, err := c.buildMessage(to, subject, body, attachmentPath)
	if err != nil {
		return err
	}

	// Send via SMTP
	return c.sendViaSMTP(to, msg)
}

// buildMessage creates a MIME message with optional attachment
func (c *Client) buildMessage(to, subject, body, attachmentPath string) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	from := formatAddress(c.config.FromName, c.config.FromEmail)

	// Headers
	headers := make(textproto.MIMEHeader)
	headers.Set("From", from)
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

	return &buf, nil
}

// sendViaSMTP sends the message via SMTP
func (c *Client) sendViaSMTP(to string, msg *bytes.Buffer) error {
	addr := fmt.Sprintf("%s:%d", c.config.Host, c.config.Port)

	// TLS config
	tlsConfig := &tls.Config{
		ServerName: c.config.Host,
	}

	// Connect to server
	conn, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("failed to connect to SMTP server: %w", err)
	}
	defer conn.Close()

	// Start TLS
	if err := conn.StartTLS(tlsConfig); err != nil {
		return fmt.Errorf("failed to start TLS: %w", err)
	}

	// Auth
	auth := smtp.PlainAuth("", c.config.Username, c.config.Password, c.config.Host)
	if err := conn.Auth(auth); err != nil {
		return fmt.Errorf("SMTP authentication failed: %w", err)
	}

	// Set sender and recipient
	if err := conn.Mail(c.config.FromEmail); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}
	if err := conn.Rcpt(to); err != nil {
		return fmt.Errorf("failed to set recipient: %w", err)
	}

	// Send message
	w, err := conn.Data()
	if err != nil {
		return fmt.Errorf("failed to start data transfer: %w", err)
	}
	_, err = msg.WriteTo(w)
	if err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}
	err = w.Close()
	if err != nil {
		return fmt.Errorf("failed to close data transfer: %w", err)
	}

	// Quit
	return conn.Quit()
}

// formatAddress formats an email address with name
func formatAddress(name, email string) string {
	if name == "" {
		return email
	}
	return fmt.Sprintf("%s <%s>", name, email)
}