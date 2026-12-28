# x-auto-tweet

[![Go 1.25.6 or later](https://img.shields.io/badge/Go-1.25.6%2B-007D9C?logo=go&logoColor=white)](go.mod)
[![Publishes through Buffer](https://img.shields.io/badge/Publishing-Buffer-20252C?logo=buffer&logoColor=white)](#set-up-buffer)
[![MIT license](https://img.shields.io/badge/License-MIT-3B7252)](LICENSE)

A Go bot that submits up to one English text post per day to X through Buffer.
It covers AI, crypto, and meme coins.

## How Buffer mode works

```mermaid
flowchart TD
    Schedule["Daily schedule"] --> Trends["Find a recent trending topic"]
    Trends -->|Source-only mode| Template["Write from source data"]
    Trends -->|AI mode| Gemini["Draft with Gemini"]
    Template --> Checks["Add an emoji and check for duplicates"]
    Gemini --> Checks
    Checks -->|AI mode| Jev["Check grounding and clarity with Jev"]
    Checks -->|Source-only mode| Buffer["Submit to Buffer"]
    Jev -->|Both scores pass| Buffer
    Buffer --> X["Publish to X"]
```

The bot uses Hacker News votes and comments to find AI and crypto topics.
For meme coins, it checks GeckoTerminal’s six-hour Solana ranking for recent
Pump.fun and PumpSwap pools.

The bot picks one time per day. The default window is **09:00–22:00 Asia/Jakarta**.
If a draft passes the checks, the bot asks Buffer to publish it immediately.
If no draft passes, the bot skips the day.

## Set up Buffer

1. Connect your X account to Buffer. Use an API key that can access one Buffer organization.
2. Copy `.env.example` to `.env`.
3. Set `BUFFER_API_KEY` to your Buffer API key.
4. Set `BUFFER_HANDLE` to the X username you connected. If you rename the account, update this value and run `docker compose up -d --force-recreate`. `docker compose restart` keeps the old value.
5. Optional: set `KLIPY_API_KEY` to attach GIFs to news posts. `gif.attach_probability` in `config.yaml` sets how often, in percent. GIFs also need a Buffer API key with the `assets:read` and `assets:write` permissions. Keys created before December 3, 2026 lack them, so create a new key in [Buffer settings](https://publish.buffer.com/settings/api).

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

## Use Gemini and Jev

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
