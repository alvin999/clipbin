package tui

import (
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"
)

const (
	minImagePreviewCols = 8
	minImagePreviewRows = 3
)

type rgbColor struct {
	r, g, b uint8
}

// renderImagePreviewFromFile loads an image file and renders it as terminal art.
func renderImagePreviewFromFile(imagePath string, maxCols, maxRows int, colorEnabled bool) (string, error) {
	if strings.TrimSpace(imagePath) == "" {
		return "", fmt.Errorf("empty image path")
	}
	f, err := os.Open(imagePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	return renderImagePreview(img, maxCols, maxRows, colorEnabled), nil
}

// renderImagePreview scales img to fit within maxCols x maxRows character cells
// and returns a terminal-renderable string using Unicode half-blocks (▀).
func renderImagePreview(img image.Image, maxCols, maxRows int, colorEnabled bool) string {
	if img == nil || maxCols < minImagePreviewCols || maxRows < minImagePreviewRows {
		return ""
	}

	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return ""
	}

	maxPxW := maxCols
	maxPxH := maxRows * 2
	if !colorEnabled {
		// ASCII mode uses 1 pixel per character cell (approx 1:2 aspect ratio).
		maxPxH = maxRows
	}

	scaleW := float64(maxPxW) / float64(srcW)
	scaleH := float64(maxPxH) / float64(srcH)
	scale := math.Min(scaleW, scaleH)
	if scale > 1.0 {
		scale = 1.0
	}

	dstW := max(1, min(maxPxW, int(math.Round(float64(srcW)*scale))))
	dstH := max(1, min(maxPxH, int(math.Round(float64(srcH)*scale))))

	pixels := sampleScaledPixels(img, bounds, dstW, dstH)

	if !colorEnabled {
		return renderASCII(pixels, dstW, dstH)
	}
	return renderHalfBlocks(pixels, dstW, dstH)
}

func sampleScaledPixels(img image.Image, bounds image.Rectangle, dstW, dstH int) []rgbColor {
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	pixels := make([]rgbColor, dstW*dstH)

	stepX := float64(srcW) / float64(dstW)
	stepY := float64(srcH) / float64(dstH)

	// Sub-sample up to 4x4 points per target cell when downscaling heavily to avoid aliasing.
	subX := max(1, min(4, int(math.Ceil(stepX))))
	subY := max(1, min(4, int(math.Ceil(stepY))))

	for dy := 0; dy < dstH; dy++ {
		y0 := float64(bounds.Min.Y) + float64(dy)*stepY
		for dx := 0; dx < dstW; dx++ {
			x0 := float64(bounds.Min.X) + float64(dx)*stepX

			var sumR, sumG, sumB, sumA uint64
			samples := uint64(subX * subY)
			for sy := 0; sy < subY; sy++ {
				py := int(y0 + (float64(sy)+0.5)*stepY/float64(subY))
				py = clampInt(py, bounds.Min.Y, bounds.Max.Y-1)
				for sx := 0; sx < subX; sx++ {
					px := int(x0 + (float64(sx)+0.5)*stepX/float64(subX))
					px = clampInt(px, bounds.Min.X, bounds.Max.X-1)
					r, g, b, a := img.At(px, py).RGBA()
					sumR += uint64(r >> 8)
					sumG += uint64(g >> 8)
					sumB += uint64(b >> 8)
					sumA += uint64(a >> 8)
				}
			}

			avgR := uint8(sumR / samples)
			avgG := uint8(sumG / samples)
			avgB := uint8(sumB / samples)
			avgA := uint8(sumA / samples)

			pixels[dy*dstW+dx] = blendWithCheckerboard(avgR, avgG, avgB, avgA, dx, dy)
		}
	}

	return pixels
}

func blendWithCheckerboard(r, g, b, a uint8, x, y int) rgbColor {
	if a == 255 {
		return rgbColor{r: r, g: g, b: b}
	}
	bg := color.RGBA{R: 40, G: 42, B: 46, A: 255}
	if ((x / 2) + (y / 2))%2 == 1 {
		bg = color.RGBA{R: 58, G: 60, B: 66, A: 255}
	}
	if a == 0 {
		return rgbColor{r: bg.R, g: bg.G, b: bg.B}
	}
	alpha := uint16(a)
	invAlpha := 255 - alpha
	outR := uint8((uint16(r)*alpha + uint16(bg.R)*invAlpha) / 255)
	outG := uint8((uint16(g)*alpha + uint16(bg.G)*invAlpha) / 255)
	outB := uint8((uint16(b)*alpha + uint16(bg.B)*invAlpha) / 255)
	return rgbColor{r: outR, g: outG, b: outB}
}

func renderHalfBlocks(pixels []rgbColor, w, h int) string {
	var b strings.Builder
	b.Grow(w * h * 8)

	for y := 0; y < h; y += 2 {
		hasBot := y+1 < h
		var prevTop, prevBot rgbColor
		hasPrev := false

		for x := 0; x < w; x++ {
			top := pixels[y*w+x]
			var bot rgbColor
			if hasBot {
				bot = pixels[(y+1)*w+x]
			}

			if !hasPrev || top != prevTop || (hasBot && bot != prevBot) {
				if hasBot {
					fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm", top.r, top.g, top.b, bot.r, bot.g, bot.b)
				} else {
					fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[49m", top.r, top.g, top.b)
				}
				prevTop = top
				prevBot = bot
				hasPrev = true
			}
			b.WriteRune('▀')
		}
		b.WriteString("\x1b[0m")
		if y+2 < h {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func renderASCII(pixels []rgbColor, w, h int) string {
	const ramp = " .:-=+*#%@"
	var b strings.Builder
	b.Grow((w + 1) * h)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := pixels[y*w+x]
			// Perceptual luminance
			lum := (299*int(p.r) + 587*int(p.g) + 114*int(p.b)) / 1000
			idx := lum * (len(ramp) - 1) / 255
			b.WriteByte(ramp[idx])
		}
		if y+1 < h {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
