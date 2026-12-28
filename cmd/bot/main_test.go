package main

import (
	"testing"

	"github.com/dantezy/x-auto-tweet/internal/config"
)

func TestNewKlipyClientDependsOnlyOnItsKey(t *testing.T) {
	// Buffer mode once skipped the client, so news posts never had GIFs.
	if newKlipyClient(&config.Config{BufferAPIKey: "buffer", KlipyAPIKey: "klipy"}) == nil {
		t.Error("Buffer mode with a Klipy key has no Klipy client")
	}
	if newKlipyClient(&config.Config{KlipyAPIKey: "klipy"}) == nil {
		t.Error("direct mode with a Klipy key has no Klipy client")
	}
	if newKlipyClient(&config.Config{BufferAPIKey: "buffer"}) != nil {
		t.Error("a missing Klipy key must leave GIFs off")
	}
}
