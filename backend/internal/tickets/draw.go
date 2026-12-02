package tickets

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

// page draws in design px (see Render) onto a y-down canvas in mm.
type page struct {
	ctx *canvas.Context
	a   *art
}

// Font sizes are given in design px; 1 px is 0.75 pt.
func (p *page) latin(px float64, col color.RGBA) *canvas.FontFace {
	return p.a.latin.Face(px*0.75, col)
}

func (p *page) bangla(px float64, col color.RGBA, bold bool) *canvas.FontFace {
	f := p.a.bangla
	if bold {
		f = p.a.banglaBold
	}
	return f.Face(px*0.75, col)
}

// text draws s with its baseline at y, anchored at x by align.
func (p *page) text(face *canvas.FontFace, s string, x, y float64, align canvas.TextAlign) {
	w := face.TextWidth(s) / k
	switch align {
	case canvas.Center:
		x -= w / 2
	case canvas.Right:
		x -= w
	}
	p.ctx.DrawText(mm(x), mm(y), canvas.NewTextLine(face, s, canvas.Left))
}

// trackedWidth is the width in px of s with track px added between letters.
func (p *page) trackedWidth(face *canvas.FontFace, s string, track float64) float64 {
	w := 0.0
	for _, r := range s {
		w += face.TextWidth(string(r))/k + track
	}
	return w - track
}

// tracked draws letter-spaced capitals, as the design's labels are, and
// returns their width in px.
func (p *page) tracked(face *canvas.FontFace, s string, track, x, y float64, align canvas.TextAlign) float64 {
	w := p.trackedWidth(face, s, track)
	switch align {
	case canvas.Center:
		x -= w / 2
	case canvas.Right:
		x -= w
	}
	for _, r := range s {
		p.ctx.DrawText(mm(x), mm(y), canvas.NewTextLine(face, string(r), canvas.Left))
		x += face.TextWidth(string(r))/k + track
	}
	return w
}

func hasBangla(s string) bool {
	for _, r := range s {
		if r >= 0x0980 && r <= 0x09FF {
			return true
		}
	}
	return false
}

func (p *page) faceFor(s string, size float64, col color.RGBA) *canvas.FontFace {
	if hasBangla(s) {
		return p.bangla(size, col, false)
	}
	return p.latin(size, col)
}

// fit returns the largest size from size down to minSize at which s fits in
// width; below that it shortens s with an ellipsis. Long names and emails
// therefore stay inside their field instead of running over the artwork.
func (p *page) fit(s string, size, minSize, track, width float64) (float64, string) {
	for ; size > minSize; size -= 0.25 {
		if p.trackedWidth(p.faceFor(s, size, ink), s, track) <= width {
			return size, s
		}
	}
	face := p.faceFor(s, minSize, ink)
	if p.trackedWidth(face, s, track) <= width {
		return minSize, s
	}
	r := []rune(s)
	for len(r) > 1 && p.trackedWidth(face, string(r)+"...", track) > width {
		r = r[:len(r)-1]
	}
	return minSize, string(r) + "..."
}

// word is one unbreakable piece of terms text.
type word struct {
	s     string
	hi    bool
	space bool // preceded by a space
}

// wrap breaks runs into lines no wider than width px. A highlight that ends
// mid-word (as in "only." ) stays glued to the following punctuation.
func (p *page) wrap(runs []run, size, width float64) [][]word {
	var words []word
	space := false
	for _, r := range runs {
		for i, f := range strings.Split(r.text, " ") {
			if i > 0 {
				space = true
			}
			if f != "" {
				words = append(words, word{f, r.hi, space})
				space = false
			}
		}
	}
	face := p.latin(size, ink)
	sp := face.TextWidth(" ") / k
	var lines [][]word
	var line []word
	lineW := 0.0
	for i := 0; i < len(words); {
		// A group is a word and everything glued to it without a space.
		j, gw := i+1, face.TextWidth(words[i].s)/k
		for ; j < len(words) && !words[j].space; j++ {
			gw += face.TextWidth(words[j].s) / k
		}
		if len(line) > 0 && lineW+sp+gw > width {
			lines, line, lineW = append(lines, line), nil, 0
		}
		if len(line) > 0 {
			lineW += sp
		}
		line, lineW = append(line, words[i:j]...), lineW+gw
		i = j
	}
	return append(lines, line)
}

func (p *page) line(words []word, size, x, y float64) {
	norm, high := p.latin(size, offWhite), p.latin(size, gold)
	sp := norm.TextWidth(" ") / k
	for i, w := range words {
		if i > 0 && w.space {
			x += sp
		}
		face := norm
		if w.hi {
			face = high
		}
		p.ctx.DrawText(mm(x), mm(y), canvas.NewTextLine(face, w.s, canvas.Left))
		x += face.TextWidth(w.s) / k
	}
}

// fill fills path (already in mm) at (x, y) px.
func (p *page) fill(col color.RGBA, opacity float64, path *canvas.Path, x, y float64) {
	p.ctx.SetFillColor(fade(col, opacity))
	p.ctx.SetStrokeColor(canvas.Transparent)
	p.ctx.DrawPath(mm(x), mm(y), path)
}

func fade(col color.RGBA, opacity float64) color.RGBA {
	f := func(v uint8) uint8 { return uint8(math.Round(float64(v) * opacity)) }
	return color.RGBA{f(col.R), f(col.G), f(col.B), f(col.A)} // premultiplied
}

func (p *page) stroke(col color.RGBA, opacity, width float64, path *canvas.Path, x, y float64) {
	p.ctx.SetFillColor(canvas.Transparent)
	p.ctx.SetStrokeColor(fade(col, opacity))
	p.ctx.SetStrokeWidth(mm(width))
	p.ctx.DrawPath(mm(x), mm(y), path)
}

// dashed draws a dashed line from (x0, y0) to (x1, y1).
func (p *page) dashed(col color.RGBA, opacity, width, dash, x0, y0, x1, y1 float64) {
	path := &canvas.Path{}
	path.MoveTo(0, 0)
	path.LineTo(mm(x1-x0), mm(y1-y0))
	p.ctx.SetDashes(0, mm(dash), mm(dash))
	p.stroke(col, opacity, width, path, x0, y0)
	p.ctx.SetDashes(0)
}

// rotated runs draw rotated by deg (clockwise, as in SVG) about (cx, cy).
func (p *page) rotated(deg, cx, cy float64, draw func()) {
	p.ctx.Push()
	p.ctx.ComposeView(canvas.Identity.RotateAbout(deg, mm(cx), mm(cy)))
	draw()
	p.ctx.Pop()
}

// image draws img with its top-left corner at (x, y), w px wide.
//
// canvas's PDF writer sets full opacity inside the image's q…Q block but
// keeps believing it is still set after Q, so anything opaque drawn next
// would inherit the earlier translucency. A tiny opaque mark off the page
// first makes the real and remembered opacity both 1.
func (p *page) image(img image.Image, x, y, w float64) {
	p.fill(color.RGBA{A: 255}, 1, canvas.Rectangle(0.01, 0.01), -20, -20)
	p.ctx.DrawImage(mm(x), mm(y), img, canvas.DPMM(float64(img.Bounds().Dx())/mm(w)))
}

// logo draws a vector logo w px wide with its top-left at (x, y). Parsed SVGs
// are y-up, so they are placed in the page's native coordinates.
func (p *page) logo(c *canvas.Canvas, x, y, w float64) {
	s := mm(w) / c.W
	c.RenderViewTo(p.ctx, canvas.Identity.Translate(mm(x), pageH-mm(y)-c.H*s).Scale(s, s))
}

type titleSpot struct{ x, y, w, dy float64 } // dy: how far its shadow falls

func titleAspect(a *art) float64 {
	return float64(a.title.Bounds().Dy()) / float64(a.title.Bounds().Dx())
}

// title draws the event lettering, tilted 1.5° as on the poster. Its shadow
// is part of the backdrop.
func (p *page) title(t titleSpot) {
	p.rotated(-1.5, t.x+t.w/2, t.y+t.w*titleAspect(p.a)/2, func() {
		p.image(p.a.title, t.x, t.y, t.w)
	})
}

// spot is where a torn paper card sits; mirror flips it for the right-hand card.
type spot struct {
	kind       string
	x, y, w, h float64
	mirror     bool
}

// shape is the card's outline (the design's torn-paper path stretched to
// w × h px) in mm, relative to its top-left corner.
func (p *page) shape(s spot, w, h float64) *canvas.Path {
	pp := p.a.paper[s.kind]
	m := canvas.Identity
	if s.mirror {
		m = m.Translate(mm(w), 0).Scale(-1, 1)
	}
	// Path.Transform works in place, so each card transforms its own copy.
	return pp.path.Copy().Transform(m.Scale(mm(w)/pp.w, mm(h)/pp.h))
}

// card draws a torn paper card. The edge is a second fill inset by 0.9 px
// rather than a stroke: canvas cannot always stroke these traced outlines.
func (p *page) card(s spot) {
	p.fill(cardEdge, 1, p.shape(s, s.w, s.h), s.x, s.y)
	p.fill(cardFill, 1, p.shape(s, s.w-1.8, s.h-1.8), s.x+0.9, s.y+0.9)
}

// cardShadow draws a card's two-layer drop shadow (as the design's feDropShadow
// pair) from its silhouette rasterized at one pixel per design px.
func (p *page) cardShadow(s spot) {
	c := canvas.New(mm(s.w), mm(s.h))
	ctx := canvas.NewContext(c)
	ctx.SetCoordSystem(canvas.CartesianIV)
	ctx.SetFillColor(canvas.Black)
	ctx.DrawPath(0, 0, p.shape(s, s.w, s.h))
	silhouette := alphaOf(rasterizer.Draw(c, canvas.DPMM(1/k), canvas.DefaultColorSpace), 1)
	for _, sh := range []struct{ blur, opacity, dy float64 }{{7, 0.6, 8}, {1, 0.5, 1}} {
		pad := 3 * sh.blur
		p.image(shadowOf(silhouette, sh.blur, sh.opacity), s.x-pad, s.y-pad+sh.dy, s.w+2*pad)
	}
}

// frame strokes the ticket outline: rounded corners and a half-circle notch
// at top and bottom where the stub tears off. Its fill is in the backdrop.
func (p *page) frame() {
	p.stroke(gold, 0.4, 1, framePath().Transform(canvas.Identity.Scale(k, k)), frameX, frameY)
	for _, y := range []float64{frameY, frameY + frameH} {
		p.stroke(gold, 0.4, 0.66, canvas.Circle(mm(11.97)), notchX, y)
	}
}

func framePath() *canvas.Path {
	n0, n1, r, w, h := notchX-frameX-notchR, notchX-frameX+notchR, frameR, frameW, frameH
	p := &canvas.Path{}
	p.MoveTo(r, 0)
	p.LineTo(n0, 0)
	p.ArcTo(notchR, notchR, 0, false, false, n1, 0)
	p.LineTo(w-r, 0)
	p.ArcTo(r, r, 0, false, true, w, r)
	p.LineTo(w, h-r)
	p.ArcTo(r, r, 0, false, true, w-r, h)
	p.LineTo(n1, h)
	p.ArcTo(notchR, notchR, 0, false, false, n0, h)
	p.LineTo(r, h)
	p.ArcTo(r, r, 0, false, true, 0, h-r)
	p.LineTo(0, r)
	p.ArcTo(r, r, 0, false, true, r, 0)
	p.Close()
	return p
}

// insideFrame reports whether design point (x, y) lies on the ticket.
func insideFrame(x, y float64) bool {
	rx, ry := x-frameX, y-frameY
	if rx < 0 || ry < 0 || rx > frameW || ry > frameH {
		return false
	}
	cx := math.Max(frameR, math.Min(rx, frameW-frameR))
	cy := math.Max(frameR, math.Min(ry, frameH-frameR))
	if math.Hypot(rx-cx, ry-cy) > frameR {
		return false // a rounded corner
	}
	return math.Hypot(x-notchX, y-frameY) > notchR && math.Hypot(x-notchX, y-frameY-frameH) > notchR
}

// pin draws the venue marker 9 × 11 px at (x, y).
func (p *page) pin(x, y float64) {
	s := 9.0 / 24 * k
	pin, _ := canvas.ParseSVGPath("M12 1C6 1 1.5 5.4 1.5 11.2 1.5 19 12 29 12 29s10.5-10 10.5-17.8C22.5 5.4 18 1 12 1z")
	p.fill(gold, 1, pin.Transform(canvas.Identity.Scale(s, s)), x, y)
	p.fill(ink, 1, canvas.Circle(4*s), x+12*s/k, y+11*s/k)
}

// scissors draws the cut-here mark size px square at (x, y).
func (p *page) scissors(x, y, size float64) {
	s := size / 24 * k
	blades, _ := canvas.ParseSVGPath("M8.5 7.5 20 18M8.5 16.5 20 6")
	p.stroke(gold, 1, 2*s/k, blades.Transform(canvas.Identity.Scale(s, s)), x, y)
	for _, cy := range []float64{6, 18} {
		p.stroke(gold, 1, 2*s/k, canvas.Circle(3*s), x+6*s/k, y+cy*s/k)
	}
}

// qr draws the code's dark modules as vector squares, m px each, from
// (x, y). Each row's runs merge into one rectangle and overlap the next row
// slightly, so viewers never show hairline seams between modules.
func (p *page) qr(bits [][]bool, x, y, m float64) {
	path := &canvas.Path{}
	for r, row := range bits {
		for c := 0; c < len(row); c++ {
			if !row[c] {
				continue
			}
			start := c
			for c < len(row) && row[c] {
				c++
			}
			path = path.Append(canvas.Rectangle(mm(float64(c-start)*m), mm(m*1.02)).Translate(mm(float64(start)*m), mm(float64(r)*m)))
		}
	}
	p.fill(color.RGBA{A: 255}, 1, path, x, y)
}
