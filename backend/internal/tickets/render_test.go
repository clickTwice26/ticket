package tickets

import (
	"bytes"
	"compress/zlib"
	"image"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/makiuchi-d/gozxing"
	gozxingqr "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

func TestRenderProducesOneA4Page(t *testing.T) {
	d := sample()
	pdf, err := Render(d)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(regexp.MustCompile(`/Type/Page[^s]`).FindAll(pdf, -1)) != 1 {
		t.Fatal("not a one-page PDF")
	}
	if !bytes.Contains(pdf, []byte("/MediaBox[0 0 595.27559 841.88976]")) {
		t.Fatal("page is not A4")
	}
	// Small enough to email several at once.
	if len(pdf) > 900_000 {
		t.Fatalf("pdf is %d bytes", len(pdf))
	}
	// Latin and Bangla fonts are embedded (subset), so every reader shows
	// the same shaped text.
	for _, font := range []string{"SpecialElite", "NotoSerifBengali"} {
		if !bytes.Contains(pdf, []byte(font)) {
			t.Errorf("%s not embedded", font)
		}
	}
	if n := textOps(t, pdf); n < 300 {
		t.Fatalf("only %d text drawing operations", n)
	}
	if d.FileName() != "ticket-1-of-2.pdf" {
		t.Fatal(d.FileName())
	}
}

// The QR printed on the page, read back from a 200 dpi rendering of the
// page itself, is exactly the staff URL for this ticket.
func TestQRDecodesFromThePage(t *testing.T) {
	d := sample()
	c, err := layout(d)
	if err != nil {
		t.Fatal(err)
	}
	const dpi = 200.0
	img := rasterizer.Draw(c, canvas.DPMM(dpi/25.4), canvas.DefaultColorSpace)
	px := func(v float64) int { return int(v * dpi / 96) }
	plate := img.SubImage(image.Rect(px(590), px(915), px(718), px(1036)))
	bmp, _ := gozxing.NewBinaryBitmapFromImage(plate)
	hints := map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_TRY_HARDER: true}
	res, err := gozxingqr.NewQRCodeReader().Decode(bmp, hints)
	if err != nil || res.GetText() != d.QRContent {
		t.Fatalf("decoded %v %v", res, err)
	}
}

func TestLayoutVariants(t *testing.T) {
	d := sample()
	// Long holder details shrink, then shorten, inside their fields.
	d.HolderName = strings.Repeat("Mohammad Abdullah Al Mamun ", 4)
	d.HolderEmail = strings.Repeat("very.long.address", 5) + "@example.com"
	// Bands without artwork get an initials tile; more bands than the
	// design shrink to fit.
	d.Lineup = append(d.Lineup, "New Band", "Another Act")
	// No Bangla venue line for an unknown venue; other currencies print
	// their code; a window that crosses noon prints both halves.
	d.VenueName, d.VenueCity = "Bangabandhu National Stadium Main Arena", "Dhaka"
	d.Currency, d.PriceMinor = "USD", 1250
	d.GatesOpen = d.GatesOpen.Add(-4 * time.Hour)
	if _, err := Render(d); err != nil {
		t.Fatal(err)
	}
	d.Lineup = nil
	d.HolderName = "নুসরাত জাহান"
	if _, err := Render(d); err != nil {
		t.Fatal(err)
	}
}

func TestFit(t *testing.T) {
	a, _ := loadedArt()
	p := &page{a: a}
	if size, s := p.fit("AB", 12, 6, 0, 1000); size != 12 || s != "AB" {
		t.Fatal("short text was changed", size, s)
	}
	w := p.trackedWidth(p.latin(6, ink), "WIDE TEXT", 0)
	if size, s := p.fit("WIDE TEXT", 6.1, 6, 0, w); size != 6 || s != "WIDE TEXT" {
		t.Fatal("text that fits at the minimum size was shortened", size, s)
	}
	if size, s := p.fit("WIDE TEXT", 12, 6, 0, w/2); size != 6 || !strings.HasSuffix(s, "...") || len(s) >= len("WIDE TEXT...") {
		t.Fatal("text was not shortened", size, s)
	}
}

func TestWrapKeepsHighlightsWithTheirPunctuation(t *testing.T) {
	a, _ := loadedArt()
	p := &page{a: a}
	lines := p.wrap([]run{plain("Each ticket is valid for "), hi("one person only"), plain(". Valid ticket.")}, 11.2, 60)
	for _, line := range lines {
		for i, w := range line {
			if w.s == "." || strings.HasPrefix(w.s, ".") {
				if i == 0 {
					t.Fatalf("punctuation starts a line: %+v", lines)
				}
			}
		}
	}
	if len(lines) < 3 {
		t.Fatalf("did not wrap: %+v", lines)
	}
}

func TestWording(t *testing.T) {
	items := terms("2:00 PM", "6:00 PM")
	if len(items) != 14 {
		t.Fatalf("%d terms", len(items))
	}
	text := func(rs []run) string {
		var b strings.Builder
		for _, r := range rs {
			b.WriteString(r.text)
		}
		return b.String()
	}
	if got := text(items[2]); got != "Gates open at 2:00 PM and close strictly at 6:00 PM. No entry will be allowed after 6:00 PM under any circumstances." {
		t.Fatal(got)
	}
	if got := text(items[13]); got != "One-time entry only. Once scanned and admitted into the venue, re-entry is strictly prohibited." {
		t.Fatal(got)
	}
	for day, want := range map[int]string{1: "ST", 2: "ND", 3: "RD", 4: "TH", 11: "TH", 12: "TH", 13: "TH", 21: "ST", 22: "ND", 23: "RD", 30: "TH"} {
		if ordinal(day) != want {
			t.Errorf("day %d: %s", day, ordinal(day))
		}
	}
	dhaka, _ := time.LoadLocation("Asia/Dhaka")
	at := func(h, m int) time.Time { return time.Date(2026, 12, 11, h, m, 0, 0, dhaka) }
	if g := gates(at(14, 0), at(18, 0)); g != "2:00 – 6:00 PM" {
		t.Error(g)
	}
	if g := gates(at(11, 30), at(18, 0)); g != "11:30 AM – 6:00 PM" {
		t.Error(g)
	}
	if b := banglaDate(at(12, 0)); b != "১১ ডিসেম্বর, শুক্রবার" {
		t.Error(b)
	}
	if amount(62000) != "620" || amount(62050) != "620.50" {
		t.Error("amount")
	}
	if initials("FIROZE JONG") != "FJ" || initials("মেঘদল ব্যান্ড") != "মব" {
		t.Error("initials")
	}
}

func TestInsideFrame(t *testing.T) {
	for _, c := range []struct {
		x, y float64
		in   bool
	}{
		{300, 950, true},
		{10, 950, false},                // left of the ticket
		{frameX + 1, frameY + 1, false}, // the rounded corner
		{notchX, frameY + 2, false},     // the top notch
		{notchX, frameY + frameH - 2, false},
	} {
		if insideFrame(c.x, c.y) != c.in {
			t.Errorf("(%v, %v)", c.x, c.y)
		}
	}
}

func TestRenderErrors(t *testing.T) {
	bad := sample()
	bad.TimeZone = "Mars/Olympus"
	if _, err := Render(bad); err == nil {
		t.Error("bad zone rendered")
	}
	huge := sample()
	huge.QRContent = strings.Repeat("x", 5000)
	if _, err := Render(huge); err == nil {
		t.Error("oversized QR rendered")
	}

	origFS := assetFS
	defer func() { assetFS, artOnce = origFS, sync.Once{} }()
	assetFS, artOnce = fstest.MapFS{}, sync.Once{}
	if _, err := Render(sample()); err == nil {
		t.Error("rendered without artwork")
	}
}

// Every broken or missing asset is reported, not drawn as garbage.
func TestLoadArtErrors(t *testing.T) {
	good := fstest.MapFS{}
	_ = fs.WalkDir(embedded, ".", func(path string, e fs.DirEntry, _ error) error {
		if !e.IsDir() {
			b, _ := fs.ReadFile(embedded, path)
			good[path] = &fstest.MapFile{Data: b}
		}
		return nil
	})
	if _, err := loadArt(good); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"fonts/NotoSerifBengali-Regular.ttf": "",
		"fonts/SpecialElite-Regular.ttf":     "not a font",
		"art/sense-it.svg":                   "",
		"art/kachim-comms.svg":               "not an svg",
		"art/lets-vibe.svg":                  "",
		"art/paper-terms.path":               "",
		"art/paper-square.path":              "0 0 812\nM0 0Z",
		"art/paper-wide.path":                "0 0 x 1\nM0 0Z",
		"art/band-meghdol.png":               "",
		"art/band-indalo.png":                "not a png",
		"art/title.png":                      "",
		"art/line-art-mask.png":              "",
	} {
		broken := fstest.MapFS{}
		for k, v := range good {
			broken[k] = v
		}
		if data == "" {
			delete(broken, name)
		} else {
			broken[name] = &fstest.MapFile{Data: []byte(data)}
		}
		if _, err := loadArt(broken); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	for _, d := range []string{"0 0 1 1\nnot a path", "0 0 1 1\n"} {
		if _, err := readPaper(fstest.MapFS{"p": {Data: []byte(d)}}, "p"); err == nil {
			t.Errorf("%q: loaded", d)
		}
	}
}

// textOps inflates the PDF's content streams and counts text objects.
func textOps(t *testing.T, pdf []byte) int {
	t.Helper()
	n := 0
	for _, part := range regexp.MustCompile(`>>\s*stream\r?\n`).Split(string(pdf), -1)[1:] {
		end := strings.Index(part, "endstream")
		if end < 0 {
			continue
		}
		r, err := zlib.NewReader(strings.NewReader(part[:end]))
		if err != nil {
			continue // not a Flate stream
		}
		content, _ := io.ReadAll(r)
		n += bytes.Count(content, []byte(" BT"))
	}
	return n
}

func BenchmarkRender(b *testing.B) {
	d := sample()
	_, _ = loadedArt()
	for b.Loop() {
		if _, err := Render(d); err != nil {
			b.Fatal(err)
		}
	}
}
