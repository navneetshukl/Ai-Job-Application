package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Bot wraps the Telegram bot API
type Bot struct {
	api            *tgbotapi.BotAPI
	allowedChatID  int64
	handler        *Handler
	logger         *log.Logger
}

// NewBot creates a new Telegram bot
func NewBot(token string, allowedChatID int64, handler *Handler, logger *log.Logger) (*Bot, error) {
	if token == "" {
		return nil, errors.New("bot token is required")
	}
	if allowedChatID == 0 {
		return nil, errors.New("allowed chat ID is required")
	}

	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot API: %w", err)
	}

	api.Debug = false // Set to true for debugging

	bot := &Bot{
		api:           api,
		allowedChatID: allowedChatID,
		handler:       handler,
		logger:        logger,
	}

	return bot, nil
}

// Start starts the bot with long polling
func (b *Bot) Start(ctx context.Context) error {
	b.logger.Printf("Bot started as @%s", b.api.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := b.api.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			b.logger.Println("Bot stopping...")
			return ctx.Err()
		case update := <-updates:
			if update.CallbackQuery != nil {
				b.handleCallbackQuery(update.CallbackQuery)
				continue
			}
			if update.Message == nil {
				continue
			}
			b.handleUpdate(update)
		}
	}
}

// handleUpdate processes an incoming update
func (b *Bot) handleUpdate(update tgbotapi.Update) {
	msg := update.Message

	// Check chat ID restriction
	if msg.Chat.ID != b.allowedChatID {
		b.logger.Printf("Ignoring message from unauthorized chat ID: %d", msg.Chat.ID)
		b.sendMessage(msg.Chat.ID, "❌ Unauthorized: This bot is restricted to a specific user.")
		return
	}

	// Handle commands
	if msg.IsCommand() {
		b.handleCommand(msg)
		return
	}

	// Handle regular messages (email addresses)
	b.handleMessage(msg)
}

// handleCommand processes bot commands
func (b *Bot) handleCommand(msg *tgbotapi.Message) {
	switch msg.Command() {
	case "start":
		b.sendMessage(msg.Chat.ID, b.handler.GetWelcomeMessage())
	case "help":
		b.sendMessage(msg.Chat.ID, b.handler.GetHelpMessage())
	case "count":
		b.sendMessage(msg.Chat.ID, b.handler.GetDailyCountReport())
	default:
		b.sendMessage(msg.Chat.ID, "Unknown command. Use /help for available commands.")
	}
}

// handleMessage processes regular messages (expects email address or confirmation)
func (b *Bot) handleMessage(msg *tgbotapi.Message) {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	lowerText := strings.ToLower(text)

	// Check if it's a confirmation response
	if lowerText == "yes" || lowerText == "y" || lowerText == "no" || lowerText == "n" {
		b.logger.Printf("Received confirmation: %s", text)
		result, err := b.handler.ProcessConfirmation(msg.Chat.ID, text)
		if err != nil {
			b.logger.Printf("Error processing confirmation: %v", err)
			b.sendMessage(msg.Chat.ID, fmt.Sprintf("❌ Error: %v", err))
			return
		}
		b.sendMessage(msg.Chat.ID, result)
		return
	}

	// Otherwise treat as email address
	b.logger.Printf("Received email address: %s", text)

	// Acknowledge receipt
	b.sendMessage(msg.Chat.ID, "📧 Generating email...")

	// Process through handler
	result, err := b.handler.ProcessEmailRequest(msg.Chat.ID, text)
	if err != nil {
		b.logger.Printf("Error processing request: %v", err)
		b.sendMessage(msg.Chat.ID, fmt.Sprintf("❌ Error: %v", err))
		return
	}

	b.sendConfirmationMessage(msg.Chat.ID, result)
}

// handleCallbackQuery processes inline keyboard button callbacks (Yes/No confirmation)
func (b *Bot) handleCallbackQuery(query *tgbotapi.CallbackQuery) {
	// Answer the callback query to remove the loading state on the button
	cb := tgbotapi.NewCallback(query.ID, "")
	if _, err := b.api.Request(cb); err != nil {
		b.logger.Printf("Failed to answer callback query: %v", err)
	}

	chatID := query.Message.Chat.ID
	data := query.Data

	var response string
	switch data {
	case "confirm_yes":
		response = "yes"
	case "confirm_no":
		response = "no"
	default:
		b.logger.Printf("Unknown callback data: %s", data)
		return
	}

	result, err := b.handler.ProcessConfirmation(chatID, response)
	if err != nil {
		b.logger.Printf("Error processing confirmation: %v", err)
		b.sendMessage(chatID, fmt.Sprintf("❌ Error: %v", err))
		return
	}
	b.sendMessage(chatID, result)
}

// sendConfirmationMessage sends the email preview with Yes/No inline buttons
func (b *Bot) sendConfirmationMessage(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdown

	row := tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅ Yes", "confirm_yes"),
		tgbotapi.NewInlineKeyboardButtonData("❌ No", "confirm_no"),
	)
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(row)

	if _, err := b.api.Send(msg); err != nil {
		b.logger.Printf("Failed to send confirmation message: %v", err)
	}
}

// sendMessage sends a message to a chat
func (b *Bot) sendMessage(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdown
	if _, err := b.api.Send(msg); err != nil {
		b.logger.Printf("Failed to send message: %v", err)
	}
}