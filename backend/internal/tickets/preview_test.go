package tickets

import (
	"flag"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

var update = flag.Bool("update", false, "write testdata/ticket.pdf and testdata/ticket.png for review")

func sample() Doc {
	dhaka, _ := time.LoadLocation("Asia/Dhaka")
	return Doc{Organizer: "Kachim Comms", EventTitle: "Kuasha Bondi Shohor",
		StartsAt:  time.Date(2026, 12, 11, 18, 0, 0, 0, dhaka),
		GatesOpen: time.Date(2026, 12, 11, 14, 0, 0, 0, dhaka), GatesClose: time.Date(2026, 12, 11, 18, 0, 0, 0, dhaka),
		TimeZone: "Asia/Dhaka", VenueName: "Zilla Stadium", VenueCity: "Khulna",
		Lineup:     []string{"Level Five", "Karnival", "Meghdol", "Indalo", "Firoze Jong"},
		TicketType: "General admission", PriceMinor: 62000, Currency: "BDT", Ordinal: 1, Of: 2, OrderRef: "AB12C-DE34F",
		HolderName: "Ayesha Rahman", HolderAge: 23, HolderPhone: "+8801700000000", HolderEmail: "ayesha@example.com",
		FallbackCode: "7K2Q-HM9X-4DAB-T0RE-Q", QRContent: "https://gate.kachim.example/scan#" + NewCredential()}
}

// TestRenderGolden writes the sample ticket for a human to look at:
// go test ./internal/tickets -run TestRenderGolden -update
func TestRenderGolden(t *testing.T) {
	if !*update {
		t.Skip("run with -update to write the preview")
	}
	pdf, err := Render(sample())
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll("testdata", 0o755)
	_ = os.WriteFile("testdata/ticket.pdf", pdf, 0o644)
	c, _ := layout(sample())
	f, _ := os.Create("testdata/ticket.png")
	defer f.Close()
	_ = png.Encode(f, rasterizer.Draw(c, canvas.DPMM(150/25.4), canvas.DefaultColorSpace))
	t.Logf("pdf %d bytes", len(pdf))
}
