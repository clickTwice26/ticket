package tickets

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8" // event time zones must not depend on the host's zoneinfo

	"github.com/skip2/go-qrcode"
	"github.com/tdewolff/canvas"
	cimage "github.com/tdewolff/canvas/image"
	"github.com/tdewolff/canvas/renderers/pdf"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

// Doc is everything printed on one ticket.
type Doc struct {
	Organizer  string
	EventTitle string
	StartsAt   time.Time
	// GatesOpen and GatesClose are the admission window the scanner enforces.
	GatesOpen  time.Time
	GatesClose time.Time
	TimeZone   string
	VenueName  string // e.g. "Zilla Stadium"
	VenueCity  string // e.g. "Khulna"
	Lineup     []string
	TicketType string
	PriceMinor int64
	Currency   string
	Ordinal    int
	Of         int
	OrderRef   string

	// The buyer, printed in the ticket holder box for the photo ID check.
	HolderName  string
	HolderAge   int
	HolderPhone string
	HolderEmail string

	FallbackCode string
	// QRContent is the staff scanner URL with the credential in its fragment.
	QRContent string
}

// FileName is the attachment name, e.g. "ticket-2-of-3.pdf".
func (d Doc) FileName() string { return fmt.Sprintf("ticket-%d-of-%d.pdf", d.Ordinal, d.Of) }

// The layout is measured in design px: the organizer's A4 artboard is
// 794 × 1123 px at 96 dpi. Block positions come from that artboard; text is
// measured and placed here, never at fixed x offsets, so nothing can overlap.
const (
	pageW, pageH = 210.0, 297.0 // A4 in mm
	k            = pageW / 794  // mm per design px

	frameX, frameY, frameW, frameH = 48.0, 832.0, 698.0, 269.0
	frameR                         = 11.97
	notchX, notchR                 = 562.53, 11.3

	titleW = 199.08 // the page title's printed width
)

var (
	offWhite = canvas.Hex("#f4f2ec")
	ink      = canvas.Hex("#121212")
	gold     = canvas.Hex("#f2b824")
	cardFill = canvas.Hex("#212120")
	cardEdge = canvas.Hex("#4c4c49")
)

func mm(px float64) float64 { return px * k }

// Render draws one ticket as a single A4 page: the event poster with the
// terms, and the tear-off ticket with the holder, lineup, price and a QR
// code unique to this ticket.
func Render(d Doc) ([]byte, error) {
	c, err := layout(d)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := pdf.New(&buf, pageW, pageH, &pdf.Options{Compress: true, SubsetFonts: true, ImageEncoding: cimage.Lossy})
	w.SetInfo(d.EventTitle+" ticket "+fmt.Sprint(d.Ordinal), "", "", d.Organizer, "Kachim Comms")
	c.RenderTo(w)
	err = w.Close()
	return buf.Bytes(), err
}

// layout draws the page onto a canvas, which tests can also rasterize.
func layout(d Doc) (*canvas.Canvas, error) {
	loc, err := time.LoadLocation(d.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("tickets: time zone %q: %w", d.TimeZone, err)
	}
	// Level H (30%) survives creases, smudges and a dim phone screen. The
	// quiet zone is drawn as part of the plate.
	qr, err := qrcode.New(d.QRContent, qrcode.High)
	if err != nil {
		return nil, fmt.Errorf("tickets: qr: %w", err)
	}
	qr.DisableBorder = true
	a, err := loadedArt()
	if err != nil {
		return nil, err
	}

	c := canvas.New(pageW, pageH)
	p := &page{ctx: canvas.NewContext(c), a: a}
	p.ctx.SetCoordSystem(canvas.CartesianIV) // y grows downward, like the artboard
	d.StartsAt, d.GatesOpen, d.GatesClose = d.StartsAt.In(loc), d.GatesOpen.In(loc), d.GatesClose.In(loc)

	p.image(a.backdrop, 0, 0, 794)
	p.header(d)
	p.dateCard(d)
	p.venueCard(d)
	p.eventBy(d)
	p.terms(d)
	p.cutLine()
	p.ticket(d, qr.Bitmap())
	return c, nil
}

// ---------- page blocks ----------

// backdrop paints everything that is the same on every ticket and needs no
// sharp edges: the page and ticket gradients, the city line art and every
// drop shadow. It is rasterized once at 150 dpi into one opaque image, which
// keeps each PDF small; all text, logos, cards and the QR stay vector on top.
func backdrop(a *art) image.Image {
	c := canvas.New(pageW, pageH)
	p := &page{ctx: canvas.NewContext(c), a: a}
	p.ctx.SetCoordSystem(canvas.CartesianIV)
	p.ctx.SetFillGradient(radial(397, 269.5, 626))
	p.ctx.DrawPath(0, 0, canvas.Rectangle(pageW, pageH))
	p.image(a.pageArt, pageArtX, pageArtY, pageArtW)
	for _, t := range []titleSpot{pageTitle, ticketTitle} {
		s := t.w / titleW
		p.rotated(-1.5, t.x+t.w/2, t.y+t.w*titleAspect(a)/2, func() {
			p.image(a.titleShadow, t.x-36*s, t.y-36*s+t.dy, float64(a.titleShadow.Bounds().Dx())*s)
		})
	}
	p.ctx.SetFillGradient(radial(frameX+265.24, frameY+112.18, 488.6))
	p.ctx.DrawPath(mm(frameX), mm(frameY), framePath().Transform(canvas.Identity.Scale(k, k)))
	p.image(a.ticketArt, frameX, frameY, frameW)
	for _, s := range []spot{dateCard, venueCard, termsCard, holderCard, lineupCard, stubCard} {
		p.cardShadow(s)
	}
	return rasterizer.Draw(c, canvas.DPMM(150/25.4), canvas.DefaultColorSpace)
}

// radial is the design's dark radial gradient centred on (x, y) px.
func radial(x, y, r float64) *canvas.RadialGradient {
	g := canvas.NewRadialGradient(canvas.Point{X: mm(x), Y: mm(y)}, 0, canvas.Point{X: mm(x), Y: mm(y)}, mm(r))
	g.Add(0, canvas.Hex("#1f1f1e"))
	g.Add(0.6, canvas.Hex("#151515"))
	g.Add(1, canvas.Hex("#0c0c0c"))
	return g
}

// Where the cards and the two title copies sit, in design px.
var (
	dateCard   = spot{"square", 48, 132, 204, 222, false}
	venueCard  = spot{"square", 542, 132, 204, 222, true}
	termsCard  = spot{"terms", 36, 414, 722, 392, false}
	holderCard = spot{"wide", 252.75, 893, 299.14, 84, false}
	lineupCard = spot{"wide", 252.75, 983, 299.14, 104, false}
	stubCard   = spot{"square", 573.16, 847.95, 160.87, 237.4, false}

	pageTitle   = titleSpot{297.46, 108, titleW, 16}
	ticketTitle = titleSpot{59, 853, 172, 12}
)

func (p *page) header(d Doc) {
	p.logo(p.a.senseIt, 309.45, 26, 159.11)
	p.text(p.latin(9.5, offWhite), "BY", 474.55, 62.5, canvas.Left)
	p.image(p.a.letsVibe, 492.16, 47, 38.17)
	p.tracked(p.latin(15, offWhite), "PRESENTS", 4.5, 397, 103, canvas.Center)
	p.title(pageTitle)
}

func (p *page) dateCard(d Doc) {
	p.card(dateCard)
	p.tracked(p.latin(10, gold), "DATE", 2.8, 68, 162, canvas.Left)
	day := fmt.Sprint(d.StartsAt.Day())
	big := p.latin(35, offWhite)
	x := 68 + p.tracked(big, day, 0.35, 68, 201, canvas.Left) + 1.5
	x += p.tracked(p.latin(14, offWhite), ordinal(d.StartsAt.Day()), 0.35, x, 185, canvas.Left) + 5
	p.tracked(big, strings.ToUpper(d.StartsAt.Format("Jan")), 0.35, x, 201, canvas.Left)
	p.tracked(p.latin(13, offWhite), strings.ToUpper(d.StartsAt.Format("Monday · 2006")), 0.78, 68, 219, canvas.Left)
	p.text(p.bangla(15, gold, true), banglaDate(d.StartsAt), 68, 240, canvas.Left)

	p.priceTag(d, 68, 292, 79.66, 42, -2, 26, 322, false)
	p.text(p.latin(11.5, offWhite), "GATES", 156.66, 312.66, canvas.Left)
	g := gates(d.GatesOpen, d.GatesClose)
	size, g := p.fit(g, 11.5, 7, 0, 240-156.66)
	p.text(p.latin(size, offWhite), g, 156.66, 329.33, canvas.Left)
}

func (p *page) venueCard(d Doc) {
	const right, width = 726.0, 164.0
	p.card(venueCard)
	w := p.tracked(p.latin(10, gold), "VENUE", 2.8, right, 162.5, canvas.Right)
	p.pin(right-w-14, 153.5)
	city := strings.ToUpper(d.VenueCity)
	size, city := p.fit(city, 35, 18, 0.35, width)
	p.tracked(p.faceFor(city, size, offWhite), city, 0.35, right, 202, canvas.Right)
	name := strings.ToUpper(d.VenueName)
	size, name = p.fit(name, 13, 8, 0.78, width)
	p.tracked(p.faceFor(name, size, offWhite), name, 0.78, right, 220, canvas.Right)
	if bn, ok := venueBangla[city+"|"+strings.ToUpper(d.VenueName)]; ok {
		p.text(p.bangla(15, gold, true), bn, right, 241, canvas.Right)
	}
}

// eventBy draws "AN EVENT BY [logo] ORGANIZER" centred under the title.
func (p *page) eventBy(d Doc) {
	const x, logoY = 397.0, 374.0
	org := strings.ToUpper(d.Organizer)
	label, name := p.latin(10, offWhite), p.faceFor(org, 16, gold)
	lw := p.trackedWidth(label, "AN EVENT BY", 2.4)
	nw := p.trackedWidth(name, org, 0.96)
	start := x - (lw+10+36+10+nw)/2
	p.tracked(label, "AN EVENT BY", 2.4, start, logoY+21, canvas.Left)
	p.image(p.a.kachim, start+lw+10, logoY, 36)
	p.tracked(name, org, 0.96, start+lw+56, logoY+24, canvas.Left)
}

func (p *page) terms(d Doc) {
	p.card(termsCard)
	p.fill(gold, 1, canvas.Rectangle(mm(72.7), mm(22)), 62, 436)
	p.tracked(p.latin(13, ink), "TERMS", 2.6, 62+72.7/2, 453, canvas.Center)
	cw := p.tracked(p.latin(13, offWhite), "& CONDITIONS", 3.9, 146.7, 451.5, canvas.Left)
	p.fill(gold, 0.6, canvas.Rectangle(mm(732-(146.7+cw+16)), mm(1)), 146.7+cw+16, 446.5)
	p.dashed(gold, 0.35, 1, 3, 397, 471, 397, 776)

	items := terms(clock(d.GatesOpen), clock(d.GatesClose))
	half := (len(items) + 1) / 2
	// Start at the design's 11.2 px and step down until both columns fit
	// above the card's bottom edge.
	size := 11.2
	for ; size > 8; size -= 0.2 {
		if p.column(items[:half], 1, 90, size, false) <= 785 && p.column(items[half:], half+1, 440, size, false) <= 785 {
			break
		}
	}
	p.column(items[:half], 1, 90, size, true)
	p.column(items[half:], half+1, 440, size, true)
}

// column lays out numbered terms from x (text) with the number circle
// 18.5 px to its left, and returns the last baseline.
func (p *page) column(items [][]run, first int, x, size float64, draw bool) float64 {
	const width = 295.0
	lh, gap := size*1.4, size*0.76
	y := 483.0
	for i, item := range items {
		lines := p.wrap(item, size, width)
		if draw {
			cy := y - 2.5*size/11.2
			p.fill(gold, 1, canvas.Circle(mm(9.5)), x-18.5, cy)
			p.text(p.latin(10, ink), fmt.Sprint(first+i), x-18.5, cy+3.4, canvas.Center)
			for j, line := range lines {
				p.line(line, size, x, y+float64(j)*lh)
			}
		}
		y += float64(len(lines)-1)*lh + lh + gap
	}
	return y - lh - gap
}

func (p *page) cutLine() {
	p.dashed(offWhite, 0.5, 1, 3, 48, 820.5, 379.5, 820.5)
	p.dashed(offWhite, 0.5, 1, 3, 414.5, 820.5, 746, 820.5)
	p.scissors(389.5, 813, 15)
}

// ---------- the tear-off ticket ----------

func (p *page) ticket(d Doc, qr [][]bool) {
	p.frame()
	p.title(ticketTitle)

	// Presented by, and the organizer, above the holder box.
	p.logo(p.a.senseIt, 256.74, 841.97, 83.88)
	p.text(p.latin(6.32, offWhite), "BY", 344.61, 861.58, canvas.Left)
	p.image(p.a.letsVibe, 357.07, 851.28, 25.38)
	p.tracked(p.latin(8.64, offWhite), "PRESENTS", 2.59, 319.6, 881.86, canvas.Center)
	p.image(p.a.kachim, 416.9, 845.97, 35.9)
	p.tracked(p.latin(6.65, offWhite), "AN EVENT BY", 1.46, 459.45, 858.26, canvas.Left)
	org := strings.ToUpper(d.Organizer)
	size, org := p.fit(org, 11.3, 7, 0.57, 548-459.45)
	p.tracked(p.faceFor(org, size, gold), org, 0.57, 459.45, 873.55, canvas.Left)

	p.holder(d)
	p.lineup(d)
	p.dashed(gold, 0.65, 1.33, 3.99, 563.19, 850.61, 563.19, frameY+frameH-18.6)
	p.stub(d, qr)
}

func (p *page) holder(d Doc) {
	p.card(holderCard)
	p.rotated(2, 501.6, 894.5, func() {
		p.fill(gold, 1, canvas.Rectangle(mm(79.31), mm(11.97)), 461.94, 888.5)
		p.tracked(p.latin(6.65, ink), "TICKET HOLDER", 1.33, 501.6, 897.1, canvas.Center)
	})
	fields := []struct {
		label, value string
		x, y         float64
	}{
		{"FULL NAME", d.HolderName, 270.03, 912},
		{"AGE", fmt.Sprint(d.HolderAge), 410.3, 912},
		{"PHONE", d.HolderPhone, 270.03, 944},
		{"EMAIL", d.HolderEmail, 410.3, 944},
	}
	const fieldW = 124.31
	for _, f := range fields {
		p.tracked(p.latin(6.65, gold), f.label, 1.6, f.x, f.y, canvas.Left)
		size, v := p.fit(f.value, 9.6, 6, 0, fieldW)
		p.text(p.faceFor(v, size, offWhite), v, f.x, f.y+12.5, canvas.Left)
		p.fill(offWhite, 0.4, canvas.Rectangle(mm(fieldW), mm(0.66)), f.x, f.y+16.2)
	}
}

func (p *page) lineup(d Doc) {
	const cx, bottom, gap = 402.3, 1062.0, 10.3
	p.card(lineupCard)
	lw := p.tracked(p.latin(7.31, gold), "LINEUP", 2.92, cx, 995.5, canvas.Center)
	p.fill(gold, 0.7, canvas.Rectangle(mm(39.89), mm(0.66)), cx-lw/2-8-39.89, 992.5)
	p.fill(gold, 0.7, canvas.Rectangle(mm(39.89), mm(0.66)), cx+lw/2+8, 992.5)
	if len(d.Lineup) == 0 {
		return
	}

	sizes := make([]float64, len(d.Lineup))
	total := gap * float64(len(d.Lineup)-1)
	for i, b := range d.Lineup {
		sizes[i] = 42.54
		if strings.EqualFold(b, headliner) {
			sizes[i] = 55.84
		}
		total += sizes[i]
	}
	scale := min(1, 280/total) // more bands than the design shrink to fit
	x := cx - total*scale/2
	pitch := (42.54 + gap) * scale
	for i, b := range d.Lineup {
		s := sizes[i] * scale
		name := strings.ToUpper(b)
		mid := x + s/2
		if img, ok := p.a.bands[name]; ok {
			p.image(img, x, bottom-s, s)
		} else {
			p.fill(ink, 1, canvas.Rectangle(mm(s), mm(s)), x, bottom-s)
			in := initials(name)
			p.text(p.faceFor(in, s*0.45, gold), in, mid, bottom-s*0.33, canvas.Center)
		}
		face, track, maxW := 6.98, 0.14, pitch
		col := offWhite
		if name == headliner {
			face, track, maxW, col = 9.31, 0.56, s+gap*scale, gold
		}
		size, name := p.fit(name, face, 4.5, track, maxW)
		p.tracked(p.latin(size, col), name, track, mid, 1072, canvas.Center)
		x += s + gap*scale
	}
}

func initials(name string) string {
	var b strings.Builder
	for _, w := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(w)
		b.WriteRune(r)
	}
	return b.String()
}

func (p *page) stub(d Doc, qr [][]bool) {
	const cx = 653.6
	p.card(stubCard)
	p.priceTag(d, 611, 862, 85, 43, -2, 24, 888, true)
	if d.Currency == "BDT" {
		p.text(p.bangla(8.5, gold, true), "টিকেট মূল্য "+bnDigits.Replace(amount(d.PriceMinor))+" টাকা", cx, 918, canvas.Center)
	}

	// The QR plate: a yellow frame around a light field that holds the
	// code and its four-module quiet zone.
	const plate, plateY = 104.0, 924.0
	p.fill(gold, 1, canvas.RoundedRectangle(mm(plate), mm(plate), mm(3)), cx-plate/2, plateY)
	inner := plate - 6
	p.fill(offWhite, 1, canvas.RoundedRectangle(mm(inner), mm(inner), mm(1.5)), cx-inner/2, plateY+3)
	n := float64(len(qr))
	m := inner / (n + 8)
	p.qr(qr, cx-inner/2+4*m, plateY+3+4*m, m)

	p.tracked(p.latin(6.32, gold), "SCAN AT GATE", 1.26, cx, 1038, canvas.Center)
	p.tracked(p.latin(8, offWhite), d.FallbackCode, 0.5, cx, 1049, canvas.Center)
	const w = 146.0
	where := fmt.Sprintf("%d %s · %s %s", d.StartsAt.Day(), strings.ToUpper(d.StartsAt.Format("Jan")),
		strings.ToUpper(d.VenueCity), strings.ToUpper(d.VenueName))
	size, where := p.fit(where, 6.98, 4.5, 0.7, w)
	p.tracked(p.latin(size, offWhite), where, 0.7, cx, 1059, canvas.Center)
	kind := fmt.Sprintf("%s · %d OF %d", strings.ToUpper(d.TicketType), d.Ordinal, d.Of)
	size, kind = p.fit(kind, 6.3, 4.5, 0.5, w)
	p.tracked(p.latin(size, gold), kind, 0.5, cx, 1068.5, canvas.Center)
	p.tracked(p.latin(6, canvas.Hex("#a9a69e")), "ORDER "+d.OrderRef, 0.5, cx, 1077.5, canvas.Center)
}

// priceTag draws the yellow tag with the price, rotated like stuck-on tape.
// BDT prices use the taka sign; others print the currency code.
func (p *page) priceTag(d Doc, x, y, w, h, deg, size, baseline float64, code bool) {
	cx, cy := x+w/2, y+h/2
	p.rotated(deg, cx, cy, func() {
		p.fill(gold, 1, canvas.Rectangle(mm(w), mm(h)), x, y)
		num := p.latin(size, ink)
		sign := d.Currency + " "
		var signFace *canvas.FontFace
		if d.Currency == "BDT" {
			sign, signFace = "৳", p.bangla(size, ink, true)
		} else {
			signFace = p.latin(size*0.5, ink)
		}
		sw := signFace.TextWidth(sign) / k
		total := sw + num.TextWidth(amount(d.PriceMinor))/k
		p.text(signFace, sign, cx-total/2, baseline, canvas.Left)
		p.text(num, amount(d.PriceMinor), cx-total/2+sw, baseline, canvas.Left)
		if code { // the stub's tag also names the currency under the price
			p.tracked(p.latin(7.31, ink), d.Currency, 1.75, cx, baseline+11.5, canvas.Center)
		}
	})
}
