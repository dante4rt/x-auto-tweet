package scheduler

import (
	"strings"
	"testing"
)

func TestFormatTrendPost(t *testing.T) {
	tests := []struct {
		name, raw, want string
	}{
		{"rank and exchange", "MIM / SOL ranks #1 on Pump.fun.", "MIM / SOL ranks #1 on Pump.fun. 👀"},
		{"mention", "Read @someone", ""},
		{"link", "Look at https://example.com", ""},
		{"hashtag", "Read about #Solana", ""},
		{"too long", strings.Repeat("a", 136), ""},
		{"empty", "  ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatTrendPost(tt.raw, "👀"); got != tt.want {
				t.Errorf("formatTrendPost() = %q, want %q", got, tt.want)
			}
		})
	}
}
