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
			// Handle callback queries (inline button presses)
			if update.CallbackQuery != nil {
				b.handleCallbackQuery(update)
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

// handleCallbackQuery processes inline keyboard button presses
func (b *Bot) handleCallbackQuery(update tgbotapi.Update) {
	cb := update.CallbackQuery
	if cb == nil {
		return
	}

	chatID := cb.Message.Chat.ID
	msgID := cb.Message.MessageID
	data := cb.Data

	// Check chat ID restriction
	if chatID != b.allowedChatID {
		b.logger.Printf("Ignoring callback from unauthorized chat ID: %d", chatID)
		b.answerCallbackQuery(cb.ID, "❌ Unauthorized")
		return
	}

	// Answer the callback query to stop the button loading state
	b.answerCallbackQuery(cb.ID, "")

	// Map callback data to yes/no response
	var response string
	switch data {
	case "confirm_yes":
		response = "yes"
	case "confirm_no":
		response = "no"
	default:
		b.editMessage(chatID, msgID, "❌ Unknown action.")
		return
	}

	// Process the confirmation
	result, err := b.handler.ProcessConfirmation(chatID, response)
	if err != nil {
		b.logger.Printf("Error processing confirmation: %v", err)
		b.editMessage(chatID, msgID, fmt.Sprintf("❌ Error: %v", err))
		return
	}

	// Edit the original message to show the result (removes the buttons)
	b.editMessage(chatID, msgID, result)
}

// answerCallbackQuery answers a callback query to stop the loading state on the button
func (b *Bot) answerCallbackQuery(callbackID, text string) {
	cb := tgbotapi.NewCallback(callbackID, text)
	if _, err := b.api.Request(cb); err != nil {
		b.logger.Printf("Failed to answer callback query: %v", err)
	}
}

// editMessage edits an existing message (used to remove inline buttons after click)
func (b *Bot) editMessage(chatID int64, messageID int, text string) {
	msg := tgbotapi.NewEditMessageText(chatID, messageID, text)
	msg.ParseMode = tgbotapi.ModeMarkdown
	if _, err := b.api.Send(msg); err != nil {
		b.logger.Printf("Failed to edit message: %v", err)
	}
}

// sendMessageWithButtons sends a message with Yes/No inline keyboard buttons
func (b *Bot) sendMessageWithButtons(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeMarkdown

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Yes", "confirm_yes"),
			tgbotapi.NewInlineKeyboardButtonData("❌ No", "confirm_no"),
		),
	)
	msg.ReplyMarkup = keyboard

	if _, err := b.api.Send(msg); err != nil {
		b.logger.Printf("Failed to send message: %v", err)
	}
}

// handleCommand processes bot commands
func (b *Bot) handleCommand(msg *tgbotapi.Message) {
	switch msg.Command() {
	case "start":
		b.sendMessage(msg.Chat.ID, b.handler.GetWelcomeMessage())
	case "help":
		b.sendMessage(msg.Chat.ID, b.handler.GetHelpMessage())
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

	// Send with Yes/No buttons if confirmation is needed, otherwise plain message
	if result.NeedsConfirm {
		b.sendMessageWithButtons(msg.Chat.ID, result.Message)
	} else {
		b.sendMessage(msg.Chat.ID, result.Message)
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