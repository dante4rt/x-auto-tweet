package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/dantezy/x-auto-tweet/internal/buffer"
	"github.com/dantezy/x-auto-tweet/internal/config"
	"github.com/dantezy/x-auto-tweet/internal/gemini"
	"github.com/dantezy/x-auto-tweet/internal/history"
	"github.com/dantezy/x-auto-tweet/internal/klipy"
	"github.com/dantezy/x-auto-tweet/internal/scheduler"
	"github.com/dantezy/x-auto-tweet/internal/twitter"
)

func main() {
	postNow := flag.Bool("now", false, "post one tweet immediately and exit")
	preview := flag.Bool("preview", false, "generate and score a Buffer post without publishing")
	checkBuffer := flag.Bool("check-buffer", false, "check the configured X channel in Buffer")
	flag.Parse()

	logLevel := slog.LevelInfo
	if *preview {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel})))

	slog.Info("starting x-auto-tweet bot")

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if *checkBuffer {
		if cfg.BufferAPIKey == "" {
			slog.Error("--check-buffer requires BUFFER_API_KEY")
			os.Exit(1)
		}
		if _, err := buffer.NewClient(cfg.BufferAPIKey).FindChannel(ctx, cfg.BufferHandle); err != nil {
			slog.Error("Buffer channel check failed", "error", err)
			os.Exit(1)
		}
		slog.Info("Buffer X channel ready", "handle", cfg.BufferHandle)
		return
	}

	var geminiClient *gemini.Client
	if cfg.BufferAPIKey == "" || cfg.TypeSafeKey != "" || len(cfg.News.Accounts) > 0 {
		geminiClient, err = gemini.NewClient(cfg.GeminiAPIKey, cfg.Gemini.Model)
		if err != nil {
			slog.Error("failed to create gemini client", "error", err)
			os.Exit(1)
		}
		defer geminiClient.Close()
	}

	var twitterClient *twitter.Client
	if cfg.BufferAPIKey == "" {
		twitterClient = twitter.NewClient(cfg.Twitter.APIKey, cfg.Twitter.APISecret,
			cfg.Twitter.AccessToken, cfg.Twitter.AccessTokenSecret)
	}
	klipyClient := newKlipyClient(cfg)
	if klipyClient == nil {
		slog.Warn("GIFs are off: set KLIPY_API_KEY to attach them")
	}

	historyStore, err := history.NewStore(
		"data/tweet_history.json",
		cfg.History.MaxEntries,
		cfg.History.SimilarityThreshold,
	)
	if err != nil {
		slog.Error("failed to create history store", "error", err)
		os.Exit(1)
	}

	sched, err := scheduler.New(cfg, geminiClient, twitterClient, klipyClient, historyStore)
	if err != nil {
		slog.Error("failed to create scheduler", "error", err)
		os.Exit(1)
	}

	if *preview {
		if err := sched.Preview(ctx); err != nil {
			slog.Error("preview failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if *postNow {
		slog.Info("posting one tweet immediately (--now)")
		if err := sched.PostNow(ctx); err != nil {
			slog.Error("tweet failed", "error", err)
			os.Exit(1)
		}
		return
	}

	slog.Info("bot initialized, starting scheduler")

	if err := sched.Run(ctx); err != nil {
		if ctx.Err() != nil {
			slog.Info("bot shut down gracefully")
			return
		}
		slog.Error("scheduler exited with error", "error", err)
		os.Exit(1)
	}
}

// newKlipyClient returns nil, which turns GIFs off, when no Klipy key is set.
func newKlipyClient(cfg *config.Config) *klipy.Client {
	if cfg.KlipyAPIKey == "" {
		return nil
	}
	return klipy.NewClient(cfg.KlipyAPIKey)
}
