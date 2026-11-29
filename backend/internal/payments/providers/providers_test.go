package providers

import (
	"testing"

	"kachim/backend/internal/config"
	"kachim/backend/internal/payments/bkash"
	"kachim/backend/internal/payments/fakegw"
	"kachim/backend/internal/payments/paystation"
)

func TestNew(t *testing.T) {
	if g, ok := New(config.Payment{Provider: "bkash", BkashBaseURL: "https://b"}, nil, "").(*bkash.Gateway); !ok || g.Provider() != "bkash" {
		t.Fatal("bkash")
	}
	if g, ok := New(config.Payment{Provider: "paystation"}, nil, "").(*paystation.Gateway); !ok || g.Provider() != "paystation" {
		t.Fatal("paystation")
	}
	if g, ok := New(config.Payment{Provider: "fake"}, nil, "http://localhost:8088").(*fakegw.Gateway); !ok || g.BaseURL != "http://localhost:8088" {
		t.Fatal("fake")
	}
}
