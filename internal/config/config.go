package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"

	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
)

type ScheduleConfig struct {
	TweetsPerDay  int    `mapstructure:"tweets_per_day"`
	WindowStart   string `mapstructure:"window_start"`
	WindowEnd     string `mapstructure:"window_end"`
	Timezone      string `mapstructure:"timezone"`
	MinGapMinutes int    `mapstructure:"min_gap_minutes"`
}

type ContentMixConfig struct {
	FunnyMeme int `mapstructure:"funny_meme"`
	Technical int `mapstructure:"technical"`
	Personal  int `mapstructure:"personal"`
}

type GIFConfig struct {
	AttachProbability int   `mapstructure:"attach_probability"`
	MaxSizeBytes      int64 `mapstructure:"max_size_bytes"`
}

type GeminiConfig struct {
	Model       string  `mapstructure:"model"`
	Temperature float32 `mapstructure:"temperature"`
}

// NewsConfig turns fresh posts from chosen X accounts into Buffer posts.
// RSSFeed is a news feed used when X posts cannot be read.
type RSSFeed struct {
	Name string `mapstructure:"name"`
	URL  string `mapstructure:"url"`
}

type NewsConfig struct {
	Accounts     []string  `mapstructure:"accounts"`
	MaxAgeHours  int       `mapstructure:"max_age_hours"`
	PostsPerDay  int       `mapstructure:"posts_per_day"`
	QuotesPerDay int       `mapstructure:"quotes_per_day"`
	SaveAsDraft  bool      `mapstructure:"save_as_draft"`
	RSSFeeds     []RSSFeed `mapstructure:"rss_feeds"`
}

type HistoryConfig struct {
	MaxEntries          int     `mapstructure:"max_entries"`
	SimilarityThreshold float64 `mapstructure:"similarity_threshold"`
}

type TwitterConfig struct {
	APIKey            string `mapstructure:"api_key"`
	APISecret         string `mapstructure:"api_secret"`
	AccessToken       string `mapstructure:"access_token"`
	AccessTokenSecret string `mapstructure:"access_token_secret"`
}

type Config struct {
	Schedule     ScheduleConfig   `mapstructure:"schedule"`
	ContentMix   ContentMixConfig `mapstructure:"content_mix"`
	GIF          GIFConfig        `mapstructure:"gif"`
	Gemini       GeminiConfig     `mapstructure:"gemini"`
	History      HistoryConfig    `mapstructure:"history"`
	News         NewsConfig       `mapstructure:"news"`
	Twitter      TwitterConfig    `mapstructure:"twitter"`
	GeminiAPIKey string           `mapstructure:"gemini_api_key"`
	KlipyAPIKey  string           `mapstructure:"klipy_api_key"`
	BufferAPIKey string           `mapstructure:"buffer_api_key"`
	BufferHandle string           `mapstructure:"buffer_handle"`
	TypeSafeKey  string           `mapstructure:"typesafe_api_key"`
	JevMinScore  float64          `mapstructure:"jev_min_score"`
}

func Load() (*Config, error) {
	if err := gotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("cannot load .env")
	}
	v := viper.New()

	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("/app")

	// Bind environment variables for secrets
	envBindings := map[string]string{
		"twitter.api_key":             "TWITTER_API_KEY",
		"twitter.api_secret":          "TWITTER_API_SECRET",
		"twitter.access_token":        "TWITTER_ACCESS_TOKEN",
		"twitter.access_token_secret": "TWITTER_ACCESS_TOKEN_SECRET",
		"gemini_api_key":              "GEMINI_API_KEY",
		"klipy_api_key":               "KLIPY_API_KEY",
		"buffer_api_key":              "BUFFER_API_KEY",
		"buffer_handle":               "BUFFER_HANDLE",
		"typesafe_api_key":            "TYPESAFE_API_KEY",
		"jev_min_score":               "JEV_MIN_SCORE",
	}

	for key, env := range envBindings {
		if err := v.BindEnv(key, env); err != nil {
			return nil, fmt.Errorf("binding env var %s: %w", env, err)
		}
	}

	// Set defaults
	v.SetDefault("schedule.tweets_per_day", 2)
	v.SetDefault("schedule.window_start", "09:00")
	v.SetDefault("schedule.window_end", "22:00")
	v.SetDefault("schedule.timezone", "Asia/Jakarta")
	v.SetDefault("schedule.min_gap_minutes", 120)

	v.SetDefault("content_mix.funny_meme", 60)
	v.SetDefault("content_mix.technical", 30)
	v.SetDefault("content_mix.personal", 10)

	v.SetDefault("gif.attach_probability", 40)
	v.SetDefault("gif.max_size_bytes", int64(5242880))

	v.SetDefault("gemini.model", "gemini-2.5-flash")
	v.SetDefault("gemini.temperature", float32(1.2))

	v.SetDefault("history.max_entries", 500)
	v.SetDefault("history.similarity_threshold", 0.3)
	v.SetDefault("jev_min_score", 0.8)
	v.SetDefault("news.max_age_hours", 6)
	v.SetDefault("news.posts_per_day", 3)
	v.SetDefault("news.quotes_per_day", 1)
	v.SetDefault("news.save_as_draft", true)

	// Read config file
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return nil, fmt.Errorf("reading config file: %w", err)
		}
		slog.Info("no config file found, using defaults and env vars")
	} else {
		slog.Info("loaded config file", "path", v.ConfigFileUsed())
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

func validate(cfg *Config) error {
	var missing []string

	if cfg.BufferAPIKey != "" {
		if cfg.TypeSafeKey != "" && cfg.GeminiAPIKey == "" {
			return errors.New("GEMINI_API_KEY is required when TYPESAFE_API_KEY is set")
		}
		if cfg.TypeSafeKey != "" && (math.IsNaN(cfg.JevMinScore) || cfg.JevMinScore <= 0 || cfg.JevMinScore > 1) {
			return errors.New("JEV_MIN_SCORE must be greater than 0 and at most 1")
		}
		if strings.TrimSpace(strings.TrimPrefix(cfg.BufferHandle, "@")) == "" {
			return errors.New("BUFFER_HANDLE must contain an X username")
		}
		if len(cfg.News.Accounts) > 0 {
			if cfg.GeminiAPIKey == "" {
				return errors.New("GEMINI_API_KEY is required when news.accounts is set; the free Gemini tier is enough")
			}
			if cfg.News.PostsPerDay < 1 || cfg.News.MaxAgeHours < 1 || cfg.News.QuotesPerDay < 0 {
				return errors.New("news.posts_per_day and news.max_age_hours must be at least 1, news.quotes_per_day at least 0")
			}
			cfg.Schedule.TweetsPerDay = cfg.News.PostsPerDay
			return nil
		}
		// One daily slot also fits configurations made before Buffer support.
		cfg.Schedule.TweetsPerDay = 1
		return nil
	}

	if cfg.Twitter.APIKey == "" {
		missing = append(missing, "TWITTER_API_KEY")
	}
	if cfg.Twitter.APISecret == "" {
		missing = append(missing, "TWITTER_API_SECRET")
	}
	if cfg.Twitter.AccessToken == "" {
		missing = append(missing, "TWITTER_ACCESS_TOKEN")
	}
	if cfg.Twitter.AccessTokenSecret == "" {
		missing = append(missing, "TWITTER_ACCESS_TOKEN_SECRET")
	}
	if cfg.GeminiAPIKey == "" {
		missing = append(missing, "GEMINI_API_KEY")
	}
	if cfg.KlipyAPIKey == "" {
		missing = append(missing, "KLIPY_API_KEY")
	}

	if len(missing) > 0 {
		return fmt.Errorf("required env vars not set: %s", strings.Join(missing, ", "))
	}

	return nil
}
