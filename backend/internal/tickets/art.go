package tickets

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/png" // band photos and the title artwork are PNG
	"io/fs"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

// The artwork comes from the organizer's design pack. Logos stay vector
// (SVG). The title lettering is an 11,800-path trace, so it ships as an
// 800 px PNG (about 390 dpi at its largest printed size); the city line art
// ships as a 1600 px alpha mask. Paper cards are the pack's torn-edge
// outlines, stretched to each card.
//
//go:embed art fonts
var embedded embed.FS

// assetFS is a seam for tests that check broken or missing assets.
var assetFS fs.FS = embedded

// Fonts: Special Elite (Apache 2.0) for the letterpress look the design asks
// for, and Noto Serif Bengali (OFL) for Bangla, shaped by canvas's pure-Go
// HarfBuzz port so conjuncts such as স্টে and ক্র render correctly.
type art struct {
	latin, bangla, banglaBold *canvas.Font

	title       image.Image // the event title lettering
	titleShadow image.Image // its soft drop shadow, one pixel per design px
	pageArt     image.Image // city line art behind the whole page
	ticketArt   image.Image // the same art clipped to the ticket frame
	backdrop    image.Image // everything static and soft, see backdrop

	senseIt *canvas.Canvas // the script logo stays vector
	// The traced Let's Vibe and Kachim logos are rasterized at about 750 dpi
	// of their largest printed size: as vectors they would add ~350 KB of
	// path data to every ticket.
	letsVibe, kachim image.Image

	paper map[string]paper
	bands map[string]image.Image
}

type paper struct {
	w, h float64 // the outline's own view box
	path *canvas.Path
}

var bandFiles = map[string]string{
	"LEVEL FIVE":  "band-level-five.png",
	"KARNIVAL":    "band-karnival.png",
	"MEGHDOL":     "band-meghdol.png",
	"INDALO":      "band-indalo.png",
	"FIROZE JONG": "band-firoze-jong.png",
}

var (
	artOnce   sync.Once
	artLoaded *art
	artErr    error
)

func loadedArt() (*art, error) {
	artOnce.Do(func() { artLoaded, artErr = loadArt(assetFS) })
	return artLoaded, artErr
}

func loadArt(fsys fs.FS) (*art, error) {
	a := &art{paper: map[string]paper{}, bands: map[string]image.Image{}}
	var err error
	for _, f := range []struct {
		dst  **canvas.Font
		name string
	}{
		{&a.latin, "fonts/SpecialElite-Regular.ttf"},
		{&a.bangla, "fonts/NotoSerifBengali-Regular.ttf"},
		{&a.banglaBold, "fonts/NotoSerifBengali-SemiBold.ttf"},
	} {
		if *f.dst, err = readFont(fsys, f.name); err != nil {
			return nil, err
		}
	}
	if a.senseIt, err = readSVG(fsys, "art/sense-it.svg"); err != nil {
		return nil, err
	}
	for _, s := range []struct {
		dst  *image.Image
		name string
		px   float64
	}{
		{&a.letsVibe, "art/lets-vibe.svg", 300},
		{&a.kachim, "art/kachim-comms.svg", 280},
	} {
		c, err := readSVG(fsys, s.name)
		if err != nil {
			return nil, err
		}
		*s.dst = rasterizer.Draw(c, canvas.DPMM(s.px/c.W), canvas.DefaultColorSpace)
	}
	for _, kind := range []string{"square", "terms", "wide"} {
		if a.paper[kind], err = readPaper(fsys, "art/paper-"+kind+".path"); err != nil {
			return nil, err
		}
	}
	for band, name := range bandFiles {
		if a.bands[band], err = readPNG(fsys, "art/"+name); err != nil {
			return nil, err
		}
	}
	if a.title, err = readPNG(fsys, "art/title.png"); err != nil {
		return nil, err
	}
	a.titleShadow = shadowOf(alphaOf(a.title, float64(a.title.Bounds().Dx())/titleW), 12, 0.85)
	mask, err := readPNG(fsys, "art/line-art-mask.png")
	if err != nil {
		return nil, err
	}
	a.pageArt, a.ticketArt = lineArt(mask)
	a.backdrop = backdrop(a)
	return a, nil
}

func readFont(fsys fs.FS, name string) (*canvas.Font, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("tickets: font: %w", err)
	}
	f, err := canvas.LoadFont(b, 0, canvas.FontRegular)
	if err != nil {
		return nil, fmt.Errorf("tickets: font %s: %w", name, err)
	}
	return f, nil
}

func readSVG(fsys fs.FS, name string) (*canvas.Canvas, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("tickets: logo: %w", err)
	}
	c, err := canvas.ParseSVG(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("tickets: logo %s: %w", name, err)
	}
	return c, nil
}

func readPNG(fsys fs.FS, name string) (image.Image, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("tickets: image: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("tickets: image %s: %w", name, err)
	}
	return img, nil
}

// readPaper reads "viewBox\npath data": the outline of a torn paper card.
func readPaper(fsys fs.FS, name string) (paper, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return paper{}, fmt.Errorf("tickets: paper: %w", err)
	}
	box, d, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(box)
	if len(f) != 4 {
		return paper{}, fmt.Errorf("tickets: paper %s: bad view box", name)
	}
	w, errW := strconv.ParseFloat(f[2], 64)
	h, errH := strconv.ParseFloat(f[3], 64)
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return paper{}, fmt.Errorf("tickets: paper %s: bad view box", name)
	}
	p, err := canvas.ParseSVGPath(strings.TrimSpace(d))
	if err != nil || p.Empty() {
		return paper{}, fmt.Errorf("tickets: paper %s: bad outline", name)
	}
	return paper{w: w, h: h, path: p}, nil
}

// alphaOf returns img's alpha channel scaled down by factor (img pixels per
// output pixel), for shadows that only need design-pixel resolution.
func alphaOf(img image.Image, factor float64) *image.Alpha {
	b := img.Bounds()
	w, h := int(float64(b.Dx())/factor), int(float64(b.Dy())/factor)
	out := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			_, _, _, a := img.At(b.Min.X+int(float64(x)*factor), b.Min.Y+int(float64(y)*factor)).RGBA()
			out.Pix[y*out.Stride+x] = uint8(a >> 8)
		}
	}
	return out
}

// shadowOf blurs a silhouette (one pixel per design px) into a black shadow
// with a margin of three blur radii, like an SVG feDropShadow.
func shadowOf(silhouette *image.Alpha, blur, opacity float64) *image.NRGBA {
	pad := int(3 * blur)
	b := silhouette.Bounds()
	w, h := b.Dx()+2*pad, b.Dy()+2*pad
	buf := make([]float64, w*h)
	for y := range b.Dy() {
		for x := range b.Dx() {
			buf[(y+pad)*w+x+pad] = float64(silhouette.Pix[y*silhouette.Stride+x]) / 255
		}
	}
	// Three box blurs approximate a Gaussian with this standard deviation.
	r := max(1, int(math.Round(math.Sqrt(12*blur*blur/3+1)/2)))
	for range 3 {
		boxBlur(buf, w, h, r, 1, w)
		boxBlur(buf, h, w, r, w, 1)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, v := range buf {
		out.Pix[i*4+3] = uint8(math.Min(1, v*opacity) * 255)
	}
	return out
}

// boxBlur blurs n lines of length l in place; step moves along a line and
// stride moves between lines.
func boxBlur(buf []float64, l, n, r, step, stride int) {
	line := make([]float64, l)
	for i := range n {
		base := i * stride
		sum := 0.0
		for k := -r; k <= r; k++ {
			sum += at(buf, base, step, l, k)
		}
		for k := range l {
			line[k] = sum / float64(2*r+1)
			sum += at(buf, base, step, l, k+r+1) - at(buf, base, step, l, k-r)
		}
		for k := range l {
			buf[base+k*step] = line[k]
		}
	}
}

func at(buf []float64, base, step, l, k int) float64 {
	if k < 0 || k >= l {
		return 0
	}
	return buf[base+k*step]
}

// Line art placement in design px, from the design pack.
const (
	pageArtX, pageArtY, pageArtW = -83.0, -20.0, 960.0
	tktArtX, tktArtY, tktArtW    = 48.0, 554.13, 698.0
	pageArtOpacity               = 0.41
	tktArtOpacity                = 0.44
)

// lineArt colours the mask yellow at the page and ticket opacities. The
// ticket copy is cut to the ticket frame (rounded corners and the two
// perforation notches) because PDF images cannot be clipped by a path here.
func lineArt(mask image.Image) (page, ticket *image.NRGBA) {
	b := mask.Bounds()
	page = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(page, page.Bounds(), &image.Uniform{yellow}, image.Point{}, draw.Src)
	alpha := func(x, y int) float64 { // the mask is grayscale: its gray level is the coverage
		g, _, _, _ := mask.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return float64(g) / 0xffff
	}
	for y := range b.Dy() {
		for x := range b.Dx() {
			page.Pix[y*page.Stride+x*4+3] = uint8(alpha(x, y) * pageArtOpacity * 255)
		}
	}

	s := float64(b.Dx()) / tktArtW // mask pixels per design px
	tw, th := int(frameW*s), int(frameH*s)
	ticket = image.NewNRGBA(image.Rect(0, 0, tw, th))
	draw.Draw(ticket, ticket.Bounds(), &image.Uniform{yellow}, image.Point{}, draw.Src)
	off := (frameY - tktArtY) * s
	for y := range th {
		for x := range tw {
			a := 0.0
			if insideFrame(frameX+float64(x)/s, frameY+float64(y)/s) {
				a = alpha(x, y+int(off)) * tktArtOpacity // beyond the mask reads as transparent
			}
			ticket.Pix[y*ticket.Stride+x*4+3] = uint8(a * 255)
		}
	}
	return page, ticket
}

var yellow = color.NRGBA{0xf2, 0xb8, 0x24, 0xff}
