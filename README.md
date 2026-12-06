# AI Job Application Bot

A personal AI recruiter email bot built with Go. Send a recruiter's email address via Telegram, and the bot will generate a personalized application email using your resume and send it via Gmail with your resume attached.

## Features

- 🤖 **AI-Powered**: Uses OpenAI to generate professional, tailored emails based on your resume
- 📧 **Gmail Integration**: Sends emails via Gmail API with OAuth2 authentication
- 📎 **Auto-Attachment**: Automatically attaches your resume PDF
- 🔒 **Secure**: Restricted to your Telegram chat ID only
- ✅ **Validated**: Email address validation (RFC 5322 compliant)
- 📱 **Telegram Interface**: Simple chat-based interaction
- 🚫 **No Database**: Stateless, all config in local files

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│  Telegram   │────▶│   Handler   │────▶│  OpenAI     │
│  (User)     │     │             │     │  (Generate  │
└─────────────┘     └──────┬──────┘     │   Email)    │
                           │            └──────┬──────┘
                           │                   │
                    ┌──────▼──────┐     ┌──────▼──────┐
                    │   Resume    │     │   Gmail     │
                    │  (PDF Text) │     │  (Send +    │
                    └─────────────┘     │  Attach)    │
                                        └─────────────┘
```

## Prerequisites

- Go 1.22+
- Telegram Bot Token (from [@BotFather](https://t.me/BotFather))
- Your Telegram Chat ID (numeric, get from [@userinfobot](https://t.me/userinfobot))
- OpenAI API Key
- Google Cloud Project with Gmail API enabled
- OAuth2 Client Credentials (Desktop App type)

## Setup

### 1. Clone and Build

```bash
cd /path/to/Ai-Job-Application
go mod tidy
go build -o ai-job-bot ./cmd/bot
```

### 2. Prepare Resume

Place your resume PDF at:
```
documents/resume.pdf
```

### 3. Google OAuth2 Setup

1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Create a new project or select existing
3. Enable **Gmail API**
4. Create **OAuth 2.0 Client ID** (Application type: **Desktop App**)
5. Download credentials as `credentials.json`
6. Place at: `configs/credentials.json`

### 4. Configure

Copy the example config and fill in your values:

```bash
cp configs/config.yaml.example config.yaml
```

Edit `config.yaml`:

```yaml
telegram:
  bot_token: "YOUR_BOT_TOKEN_FROM_BOTFATHER"
  allowed_chat_id: 123456789  # Your numeric chat ID

openai:
  api_key: "sk-YOUR_OPENAI_KEY"
  model: "gpt-4o-mini"
  temperature: 0.3

gmail:
  credentials_file: "configs/credentials.json"
  token_file: "configs/token.json"

resume:
  path: "documents/resume.pdf"
```

**Alternatively**, use environment variables (take precedence over config file):

```bash
export TELEGRAM_BOT_TOKEN="your_token"
export TELEGRAM_ALLOWED_CHAT_ID="123456789"
export OPENAI_API_KEY="sk-..."
export GMAIL_CREDENTIALS_FILE="configs/credentials.json"
export GMAIL_TOKEN_FILE="configs/token.json"
export RESUME_PATH="documents/resume.pdf"
```

### 5. First Run - OAuth2 Authentication

Run the bot:

```bash
./ai-job-bot
```

On first run, you'll see a URL and code. Visit the URL in a browser, enter the code, and authorize the app. The token will be saved to `configs/token.json` for future runs.

### 6. Test via Telegram

1. Open Telegram and message your bot
2. Send `/start` to see welcome message
3. Send a recruiter email: `recruiter@company.com`
4. Bot will generate email, send via Gmail with resume attached, and confirm

## Usage

### Commands

| Command | Description |
|---------|-------------|
| `/start` | Show welcome message |
| `/help` | Show help message |

### Sending Applications

Simply send any valid email address as a message:

```
recruiter@google.com
hiring@startup.io
jobs@example.com
```

The bot will:
1. Validate the email format
2. Load your resume
3. Generate a tailored email via OpenAI
4. Send via Gmail with your resume PDF attached
5. Report success/failure

## Project Structure

```
.
├── cmd/bot/main.go           # Entry point
├── internal/
│   ├── config/               # Configuration loading
│   ├── resume/               # PDF text extraction
│   ├── validator/            # Email validation
│   ├── openai/               # OpenAI API client
│   ├── gmail/                # Gmail API + OAuth2
│   ├── email/                # MIME message builder
│   └── telegram/             # Telegram bot
├── configs/
│   ├── config.yaml.example   # Config template
│   ├── credentials.json      # Google OAuth2 credentials (you provide)
│   └── token.json            # OAuth2 token (auto-generated)
├── documents/
│   └── resume.pdf            # Your resume (you provide)
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Development

### Run Tests

```bash
# Unit tests
go test ./...

# With coverage
go test -cover ./...
```

### Build

```bash
make build
# or
go build -o ai-job-bot ./cmd/bot
```

### Run

```bash
make run
# or
./ai-job-bot -config config.yaml
```

## Security Notes

- **Never commit** `config.yaml`, `configs/credentials.json`, `configs/token.json`, or `documents/resume.pdf`
- These are in `.gitignore`
- Bot only responds to your configured `allowed_chat_id`
- OAuth2 tokens stored locally with restricted permissions (0600)
- OpenAI prompt explicitly forbids inventing experience

## Troubleshooting

### "Unauthorized" error
- Check `allowed_chat_id` in config matches your Telegram chat ID exactly
- Get your ID from [@userinfobot](https://t.me/userinfobot)

### "Failed to load resume"
- Ensure `documents/resume.pdf` exists and is a valid PDF
- Check file permissions

### "OAuth2 token not found"
- Run the bot once to trigger authentication flow
- Follow the URL and enter the code

### "OpenAI API error"
- Verify API key is valid and has credits
- Check model name in config

### "Failed to send email"
- Ensure Gmail API is enabled in Google Cloud
- Check OAuth2 credentials are for "Desktop App"
- Verify token.json has valid refresh token

## License

MIT License - Feel free to use and modify for personal use.