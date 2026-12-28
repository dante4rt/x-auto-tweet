package scheduler

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dantezy/x-auto-tweet/internal/buffer"
	"github.com/dantezy/x-auto-tweet/internal/history"
)

func TestRunSlotRetriesOnlyWhenNothingWasPosted(t *testing.T) {
	temporary := errors.New("gemini 503")
	tests := []struct {
		name string
		errs []error
		want int
	}{
		{"success", []error{nil}, 1},
		{"temporary failure then success", []error{temporary, nil}, 2},
		{"keeps failing", []error{temporary, temporary, temporary, temporary, temporary}, slotRetries + 1},
		{"may be posted", []error{fmt.Errorf("%w: timeout", errMayBePosted), nil}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			err := runSlot(t.Context(), time.Millisecond, func(context.Context) error {
				calls++
				return tt.errs[calls-1]
			})
			if err != nil || calls != tt.want {
				t.Fatalf("runSlot() = %v after %d calls, want %d", err, calls, tt.want)
			}
		})
	}
}

func TestRecordPost(t *testing.T) {
	refused := errors.New("limit reached")
	unknown := fmt.Errorf("%w: timeout", buffer.ErrOutcomeUnknown)
	tests := []struct {
		name         string
		publishErr   error
		brokenDisk   bool
		wantRecorded bool
		wantErr      bool
		wantNoRetry  bool
	}{
		{"published", nil, false, true, false, false},
		{"refused can be retried", refused, false, false, true, false},
		{"unknown outcome counts as posted", unknown, false, true, true, true},
		{"published but history not saved", nil, true, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sub", "history.json")
			store, err := history.NewStore(path, 10, 0.3)
			if err != nil {
				t.Fatal(err)
			}
			if tt.brokenDisk {
				if err := os.WriteFile(filepath.Join(dir, "sub"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s := &Scheduler{history: store}
			now := time.Now()
			err = s.recordPost(history.Entry{ID: "id", Text: "take", Category: categoryTake, SourceID: "src", PostedAt: now}, tt.publishErr)
			if (err != nil) != tt.wantErr || errors.Is(err, errMayBePosted) != tt.wantNoRetry {
				t.Fatalf("recordPost() = %v", err)
			}
			if store.HasSource("src") != tt.wantRecorded || (store.CountOn(now, categoryTake) == 1) != tt.wantRecorded {
				t.Errorf("recorded = %v, want %v", store.HasSource("src"), tt.wantRecorded)
			}
		})
	}
}
