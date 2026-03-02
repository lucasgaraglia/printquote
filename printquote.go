package printquote

import (
	"fmt"
	"image"
	"io"
	"math"

	"github.com/gen2brain/go-fitz"
)

const (
	PAGE_SIZE_TOLERANCE_MM     = 6
	PS_TO_MM_CONVERSION_FACTOR = 0.352778
)

type StandardSize struct {
	Name     string
	WidthMm  float64
	HeightMm float64
}

var paperStandards = []StandardSize{
	{"A0", 841, 1189},
	{"A1", 594, 841},
	{"A2", 420, 594},
	{"A3", 297, 420},
	{"A4", 210, 297},
	{"A5", 148, 210},
	{"A6", 105, 148},
	{"Letter", 215.9, 279.4},
	{"Legal", 215.9, 355.6},
	{"Legal AR", 216, 330},
	{"Tabloid", 279.4, 431.8},
}

func GetPaperStandards() []StandardSize {
	return paperStandards
}

func GetPaperStandard(name string) StandardSize {
	for _, std := range paperStandards {
		if std.Name == name {
			return std
		}
	}
	return StandardSize{}
}

func AddPaperStandard(name string, widthMm float64, heightMm float64) {
	paperStandards = append(paperStandards, StandardSize{Name: name, WidthMm: widthMm, HeightMm: heightMm})
}

func RemovePaperStandard(name string) {
	for i, std := range paperStandards {
		if std.Name == name {
			paperStandards = append(paperStandards[:i], paperStandards[i+1:]...)
			return
		}
	}
}

// QuoteConfig holds the price per page type
type QuoteConfig struct {
	PricesPerPage      map[string]SizePrices // Key is "A4", "Legal", etc. Make sure to add a "Fallback" key for unknown sizes; otherwise, unknown sizes will be unsupported and will return an error
	FullColorThreshold float64               // Percentage of color pixels to consider the page "Full color" (e.g., 0.25 for 25%)
}

type SizePrices struct {
	BW        float64
	Color     float64
	FullColor float64
}

type SizeQuantity struct {
	BW        int
	Color     int
	FullColor int
}

// QuoteResult holds the result of the quote
type QuoteResult struct {
	Pages      map[string]SizeQuantity // Key is "A4", "Legal", etc.
	TotalPrice float64
}

// Quoter holds the configuration and provides methods to calculate the quote
type Quoter struct {
	Config QuoteConfig
}

func NewQuoter(config QuoteConfig) *Quoter {
	return &Quoter{Config: config}
}

// Estimate receives any Go file-like object or bytes and returns the quote
func (q *Quoter) Estimate(r io.ReadSeeker) (QuoteResult, error) {

	data, err := io.ReadAll(r)
	if err != nil {
		return QuoteResult{}, err
	}

	doc, err := fitz.NewFromMemory(data)
	if err != nil {
		return QuoteResult{}, fmt.Errorf("unsupported or corrupt format: %w", err)
	}
	defer doc.Close()

	result := QuoteResult{Pages: make(map[string]SizeQuantity)}

	for n := 0; n < doc.NumPage(); n++ {

		// Identify page size

		rect, err := doc.Bound(n)
		if err != nil {
			return QuoteResult{}, fmt.Errorf("failed to get page %d bounds: %w", n, err)
		}
		wPts := float64(rect.Dx())
		hPts := float64(rect.Dy())

		pageSize := q.IdentifyPageSize(wPts, hPts)

		_, ok := q.Config.PricesPerPage[pageSize.Name]
		if !ok {
			if _, hasFallback := q.Config.PricesPerPage["Fallback"]; !hasFallback {
				return QuoteResult{}, fmt.Errorf("no price configured for page size %q and no \"Fallback\" entry found in PricesPerPage", pageSize.Name)
			}
		}

		// Analyze color ratio

		img, err := doc.Image(n)
		if err != nil {
			return QuoteResult{}, fmt.Errorf("failed to get image from page %d: %w", n, err)
		}

		colorRatio := calculateColorRatio(img)

		entry := result.Pages[pageSize.Name]
		if colorRatio == 0 {
			entry.BW++
		} else if colorRatio > q.Config.FullColorThreshold {
			entry.FullColor++
		} else {
			entry.Color++
		}
		result.Pages[pageSize.Name] = entry
	}

	// Compute total price via multiplication to avoid floating-point drift
	// from repeated addition (e.g. 0.05 added 290 times ≠ 0.05*290 exactly).
	for sizeName, qty := range result.Pages {
		prices, ok := q.Config.PricesPerPage[sizeName]
		if !ok {
			prices = q.Config.PricesPerPage["Fallback"]
		}
		result.TotalPrice += float64(qty.BW)*prices.BW +
			float64(qty.Color)*prices.Color +
			float64(qty.FullColor)*prices.FullColor
	}

	return result, nil
}

// IdentifyPageSize receives the width and height in points and returns the closest standard size. If no standard size is found, returns a fallback size.
func (q *Quoter) IdentifyPageSize(wPts float64, hPts float64) StandardSize {
	wMm := wPts * PS_TO_MM_CONVERSION_FACTOR
	hMm := hPts * PS_TO_MM_CONVERSION_FACTOR

	actualMin := math.Min(wMm, hMm)
	actualMax := math.Max(wMm, hMm)

	for _, std := range paperStandards {
		stdMin := math.Min(std.WidthMm, std.HeightMm)
		stdMax := math.Max(std.WidthMm, std.HeightMm)
		if math.Abs(actualMin-stdMin) < PAGE_SIZE_TOLERANCE_MM && math.Abs(actualMax-stdMax) < PAGE_SIZE_TOLERANCE_MM {
			return std
		}
	}

	return StandardSize{Name: "Fallback", WidthMm: actualMin, HeightMm: actualMax}
}

// calculateColorRatio returns the percentage of "chromatic" pixels (0.0 to 1.0)
func calculateColorRatio(img image.Image) float64 {
	bounds := img.Bounds()
	totalPixels := 0
	colorPixels := 0

	// Sample every 10th pixel for performance
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 10 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 10 {
			totalPixels++
			r, g, b, _ := img.At(x, y).RGBA()

			// If R, G, B are not nearly equal, it's a color pixel
			if diff(r, g) > 500 || diff(g, b) > 500 {
				colorPixels++
			}
		}
	}
	return float64(colorPixels) / float64(totalPixels)
}

func diff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
