# x-auto-tweet

A Go bot that submits up to one English text post per day to X through Buffer.
It covers AI, crypto, and meme coins.

## Set up Buffer

1. Connect your X account to Buffer. Use an API key that can access one Buffer organization.
2. Copy `.env.example` to `.env`.
3. Set `BUFFER_API_KEY` to your Buffer API key.
4. Set `BUFFER_HANDLE` to the X username you connected.

Buffer mode works with the Buffer Free plan and uses no X API credits from your account. [Buffer API](https://buffer.com/api) · [Buffer plans](https://buffer.com/pricing)

## Run the bot

For local use, install Go 1.25.6 or later. Run these commands from the repository root.

```bash
go run ./cmd/bot --check-buffer # Check the connected X account
go run ./cmd/bot --preview      # Print a draft and source without posting
go run ./cmd/bot --now          # Attempt to submit one post now
go run ./cmd/bot                # Start the daily scheduler
```

To keep the scheduler running with Docker Compose, use `docker compose up -d --build`.
Compose loads `.env` at runtime and saves post history in a volume.

## How Buffer mode works

- The scheduler picks one time per day within the window in `config.yaml`. The default window is 09:00–22:00 in `Asia/Jakarta`.
- The bot uses Hacker News votes and comments to select AI and crypto topics. For meme coins, it checks GeckoTerminal’s six-hour Solana ranking for recent Pump.fun and PumpSwap pools.
- The bot writes a short post from the source, adds an emoji, and checks the post against history. If no draft passes, it skips that day’s post.
- The bot asks Buffer to publish as soon as it accepts the post. Buffer’s scheduled posting slots do not set the time.

### Optional Gemini and Jev

Leave `TYPESAFE_API_KEY` empty to use text drawn directly from the source.
To use Gemini drafts with Jev checks, set both `GEMINI_API_KEY` and `TYPESAFE_API_KEY`.
Jev checks whether the source supports the draft and whether the draft is clear.
Each score must meet `JEV_MIN_SCORE`, which defaults to `0.8`.
TypeSafe bills for Jev input tokens. [TypeSafe pricing](https://help.typesafe.ai/articles/5187202169-how-much-does-jev-cost)

## Publish directly to X

To use the X API instead of Buffer, leave `BUFFER_API_KEY` empty. Set these values in `.env`.

| Variables | Purpose |
| --- | --- |
| `TWITTER_API_KEY`, `TWITTER_API_SECRET` | X OAuth 1.0a app credentials |
| `TWITTER_ACCESS_TOKEN`, `TWITTER_ACCESS_TOKEN_SECRET` | X user credentials with Read and Write access |
| `GEMINI_API_KEY` | Draft generation |
| `KLIPY_API_KEY` | GIF search |

In direct mode, `config.yaml` controls the daily post count, topic weights, and GIF frequency. X API charges apply. [X API pricing](https://docs.x.com/x-api/getting-started/pricing)

## License

[MIT](LICENSE)
