# x-auto-tweet

Go bot that can publish one English trend post a day to X through Buffer.

## Buffer publishing

```text
Recent topic with activity > Gemini draft > format and duplicate checks > Jev > Buffer > X
```

Connect `@0xKindaSUS` to your Buffer organization. Set `BUFFER_API_KEY`,
`GEMINI_API_KEY`, and `TYPESAFE_API_KEY` in `.env`. Use
`BUFFER_HANDLE` to select a different X account. The bot looks up the handle
in a single Buffer organization.

- The bot rotates through AI, crypto, and memes. It uses Hacker News votes and comments for AI and crypto.
- For memes, it uses GeckoTerminal's six-hour Solana trending pool list. It considers Pump.fun and PumpSwap pools created in the past three days.
- Gemini writes a short English draft. The bot adds an emoji and rejects duplicate posts.
- Jev checks source support and clarity. Each score must meet `JEV_MIN_SCORE`, which defaults to `0.8`. If no draft passes, the bot skips posting.
- Buffer publishes text posts. The bot records the Buffer post ID and source when Buffer accepts the post.

```bash
go run ./cmd/bot --check-buffer # Check the connected X account
go run ./cmd/bot --preview      # Print a draft, source, and scores
go run ./cmd/bot --now          # Submit one post to Buffer
go run ./cmd/bot                # Schedule one attempt per day
```

Run `docker compose up -d --build` on an always-on host to keep the bot
running. Compose reads `.env` at runtime and stores history in a volume.
Each daily attempt fetches fresh data and sends one approved post to
Buffer for immediate delivery. The bot does not queue a month of posts.

Buffer mode requires no direct X credentials or X API credits. Gemini usage
depends on your quota. [TypeSafe bills Jev input tokens](https://help.typesafe.ai/articles/5187202169-how-much-does-jev-cost).

## Direct X publishing

When `BUFFER_API_KEY` is empty, the bot uses the direct X pipeline.

```text
Category (weighted random) → Gemini generates tweet → Humanize (strip AI artifacts)
→ Duplicate check (Jaccard similarity) → Optional GIF (Klipy) → Post to X
```

- **60%** funny/meme, **30%** technical, **10%** personal tweets
- Tweets scheduled at random times within a configurable daily window
- GIFs attached to ~40% of funny tweets
- History stored in JSON, checked for duplicates before posting

## Direct X setup

### 1. API Keys

| Service   | Get Key At                                                          |
| --------- | ------------------------------------------------------------------- |
| X/Twitter | [developer.x.com](https://developer.x.com) (OAuth 1.0a, Read+Write) |
| Gemini    | [aistudio.google.com](https://aistudio.google.com/apikey)           |
| Klipy     | [klipy.com/docs](https://klipy.com/docs)                            |

### 2. Configure

```bash
cp .env.example .env
# Fill in your API keys
```

> [!IMPORTANT]
> Your X app must have **Read and Write** permissions. After changing permissions, **regenerate** your Access Token and Secret.

### 3. Run

```bash
# Docker (recommended)
docker compose up -d

# Local
go build -o bot ./cmd/bot && ./bot
```

### Test with a single tweet

```bash
# Docker
docker compose run --rm bot --now

# Local
./bot --now
```

## Configuration

Edit `config.yaml` to tune behavior:

```yaml
schedule:
  tweets_per_day: 2
  window_start: "09:00"
  window_end: "22:00"
  timezone: "Asia/Jakarta"
  min_gap_minutes: 120

content_mix:
  funny_meme: 60
  technical: 30
  personal: 10

gif:
  attach_probability: 40
  max_size_bytes: 5242880

gemini:
  model: "gemini-2.5-flash"
  temperature: 1.2
```

> [!TIP]
> Higher `temperature` = more creative/unpredictable tweets. Lower = safer/repetitive.

## Project Structure

```text
cmd/bot/main.go          # Entry point, --now flag, signal handling
internal/
  config/                # Viper config (YAML + env vars)
  scheduler/             # Daily planning, random times, pipeline orchestration
  gemini/                # Gemini client + persona prompts + Humanize()
  twitter/               # OAuth 1.0a tweet posting + chunked GIF upload
  klipy/                 # Klipy GIF API search + download
  history/               # JSON persistence + Jaccard similarity check
```

## License

MIT
