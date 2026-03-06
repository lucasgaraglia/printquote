package printquote

import (
	"fmt"
	"image"
	"io"
	"math"
	"sync"

	"github.com/gen2brain/go-fitz"
)

const (
	PS_TO_MM_CONVERSION_FACTOR = 0.352778
)

var (
	// PAGE_SIZE_TOLERANCE_MM is the tolerance for page size matching.
	// Defaults to 6.0 mm.
	PAGE_SIZE_TOLERANCE_MM = 6.0
)

// SetPageSizeToleranceMM sets the tolerance for page size matching.
// Defaults to 6.0 mm.
func SetPageSizeToleranceMM(tolerance float64) {
	PAGE_SIZE_TOLERANCE_MM = tolerance
}

// GetPageSizeToleranceMM returns the current tolerance for page size matching.
func GetPageSizeToleranceMM() float64 {
	return PAGE_SIZE_TOLERANCE_MM
}

// StandardSize represents a standard paper size.
type StandardSize struct {
	Name     string
	WidthMm  float64
	HeightMm float64
}

// paperStandards holds the standard paper sizes.
var paperStandards = []StandardSize{
	// --- ISO 216 Series A (Global Standard) ---
	{"A0", 841, 1189},
	{"A1", 594, 841},
	{"A2", 420, 594},
	{"A3", 297, 420},
	{"A4", 210, 297}, // Standard for most documents, theses, and reports
	{"A5", 148, 210}, // Common for small notebooks and booklets
	{"A6", 105, 148},

	// --- ISO 216 Series B (Books & Envelopes) ---
	{"B5", 176, 250}, // Common for textbooks and manuals
	{"B6", 125, 176}, // Common for smaller paperback books

	// --- North American Standards ---
	{"Letter", 215.9, 279.4},
	{"Legal", 215.9, 355.6},
	{"Legal AR", 216, 330},    // "Oficio" standard in Argentina/Latin America
	{"Tabloid", 279.4, 431.8}, // Ledger/Tabloid size
	{"Executive", 184.1, 266.7},

	// --- Trade Paperback & Publishing Sizes (US/UK Standards) ---
	{"Pocket Book", 107.9, 174.6},       // 4.25 x 6.87 in (Mass market paperback)
	{"Digest", 139.7, 215.9},            // 5.5 x 8.5 in (Standard US trade size)
	{"US Trade", 152.4, 228.6},          // 6 x 9 in (Very common for non-fiction/novels)
	{"Trade Paperback", 181.6, 228.6},   // 7.15 x 9.0 in (As requested)
	{"Composition", 177.8, 235.0},       // 7.0 x 9.25 in (Standard Composition)
	{"Composition Large", 190.5, 235.0}, // 7.5 x 9.25 in (Extended Composition)
	{"Crown Quarto", 189, 246},          // 7.44 x 9.68 in (Common academic/textbook)

	// --- Journals and Notebooks ---
	{"Small Journal", 127, 203.2},    // 5 x 8 in
	{"Medium Journal", 152.4, 203.2}, // 6 x 8 in
	{"Large Journal", 203.2, 254},    // 8 x 10 in (Common for photo books/workbooks)

	// --- Professional & Technical ---
	{"Square Small", 215.9, 215.9}, // 8.5 x 8.5 in (Children's books/Art)
	{"Quarto", 203.2, 254},         // 8 x 10 in (Academic/Old journals)
}

// GetPaperStandards returns the list of standard paper sizes.
func GetPaperStandards() []StandardSize {
	return paperStandards
}

// GetPaperStandard returns the paper size with the given name.
func GetPaperStandard(name string) StandardSize {
	for _, std := range paperStandards {
		if std.Name == name {
			return std
		}
	}
	return StandardSize{}
}

// AddPaperStandard adds a new paper size to the list.
func AddPaperStandard(name string, widthMm float64, heightMm float64) {
	paperStandards = append(paperStandards, StandardSize{Name: name, WidthMm: widthMm, HeightMm: heightMm})
}

// RemovePaperStandard removes a paper size from the list.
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
	PricesPerPage      map[string]SizePricesByColor // Key is "A4", "Legal", etc. Make sure to add a "Fallback" key for unknown sizes; otherwise, unknown sizes will be unsupported and will return an error
	ColorThreshold     float64                      // Minimum percentage of color pixels to consider the page "Color" (not B&W) (e.g., 0.05 for 5%)
	FullColorThreshold float64                      // Percentage of color pixels to consider the page "Full color" (e.g., 0.25 for 25%)
	FullBlackThreshold float64                      // Minimum percentage of non-white pixels to classify a B&W page as "Full black" (high ink coverage) (e.g., 0.3 for 30%)
	IsDoubleSided      bool                         // When true, two printed sides share one physical sheet
	BWQuote            bool                         // When true, the entire document is treated as black-and-white: pages that would be classified as "Color" become "BW", and pages that would be "FullColor" become "FullBlack"
}

// SizePricesByColor holds the price per color category.
// PaperSheet is the cost of one physical sheet.
// BW, FullBlack, Color and FullColor are the costs per printed side.
type SizePricesByColor struct {
	PaperSheet float64
	BW         float64
	FullBlack  float64
	Color      float64
	FullColor  float64
}

// SizeQuantitiesByColor holds the quantity per color category
type SizeQuantitiesByColor struct {
	BW        int
	FullBlack int
	Color     int
	FullColor int
}

// QuoteResult holds the result of the quote
type QuoteResult struct {
	Pages         map[string]SizeQuantitiesByColor // Key is "A4", "Legal", etc.
	IsDoubleSided bool
	TotalPrice    float64
}

// Quoter holds the configuration and provides methods to calculate the quote
type Quoter struct {
	Config QuoteConfig
}

// NewQuoter creates a new Quoter with the given configuration
func NewQuoter(config QuoteConfig) *Quoter {
	return &Quoter{Config: config}
}

// Estimate receives any Go file-like object or bytes and returns the quote.
// It is equivalent to EstimateWithWorkers(r, 1).
// The BWQuote flag is read from the Quoter's Config.
func (q *Quoter) Estimate(r io.ReadSeeker) (QuoteResult, error) {
	return q.EstimateWithWorkers(r, 1)
}

// pageResult carries the outcome of processing a single page.
type pageResult struct {
	sizeName string
	kind     string // "bw", "color", or "fullcolor"
	err      error
}

// EstimateWithWorkers is like Estimate but renders pages concurrently using
// the given number of workers. Use workers > 1 to speed up large documents.
func (q *Quoter) EstimateWithWorkers(r io.ReadSeeker, workers int) (QuoteResult, error) {
	if workers < 1 {
		workers = 1
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return QuoteResult{}, err
	}

	doc, err := fitz.NewFromMemory(data)
	if err != nil {
		return QuoteResult{}, fmt.Errorf("unsupported or corrupt format: %w", err)
	}
	defer doc.Close()

	numPages := doc.NumPage()
	results := make(chan pageResult, numPages)

	// Validate all pages have a known/fallback price before spawning workers.
	for n := 0; n < numPages; n++ {
		rect, err := doc.Bound(n)
		if err != nil {
			return QuoteResult{}, fmt.Errorf("failed to get page %d bounds: %w", n, err)
		}
		pageSize := q.IdentifyPageSize(float64(rect.Dx()), float64(rect.Dy()))
		if _, ok := q.Config.PricesPerPage[pageSize.Name]; !ok {
			if _, hasFallback := q.Config.PricesPerPage["Fallback"]; !hasFallback {
				return QuoteResult{}, fmt.Errorf("no price configured for page size %q and no \"Fallback\" entry found in PricesPerPage", pageSize.Name)
			}
		}
	}

	// Distribute pages evenly across workers.
	// Each worker opens its own fitz.Document from the shared data bytes so
	// it gets an independent MuPDF context — no shared internal mutex, true
	// parallelism.
	var wg sync.WaitGroup
	chunkSize := (numPages + workers - 1) / workers

	for w := 0; w < workers; w++ {
		start := w * chunkSize
		if start >= numPages {
			break
		}
		end := start + chunkSize
		if end > numPages {
			end = numPages
		}

		wg.Add(1)
		go func(from, to int) {
			defer wg.Done()

			// Independent document → independent MuPDF context.
			wdoc, err := fitz.NewFromMemory(data)
			if err != nil {
				results <- pageResult{err: fmt.Errorf("worker failed to open document: %w", err)}
				return
			}
			defer wdoc.Close()

			for n := from; n < to; n++ {
				rect, err := wdoc.Bound(n)
				if err != nil {
					results <- pageResult{err: fmt.Errorf("failed to get page %d bounds: %w", n, err)}
					return
				}
				pageSize := q.IdentifyPageSize(float64(rect.Dx()), float64(rect.Dy()))

				img, err := wdoc.Image(n)
				if err != nil {
					results <- pageResult{err: fmt.Errorf("failed to get image from page %d: %w", n, err)}
					return
				}

				colorRatio := calculateColorRatio(img)
				var kind string
				switch {
				case colorRatio >= q.Config.ColorThreshold && colorRatio > q.Config.FullColorThreshold:
					// Page has heavy color content.
					// In BWQuote mode, downgrade to FullBlack (high-ink B&W equivalent).
					if q.Config.BWQuote {
						kind = "fullblack"
					} else {
						kind = "fullcolor"
					}
				case colorRatio >= q.Config.ColorThreshold:
					// Page has some color content.
					// In BWQuote mode, print as plain B&W.
					if q.Config.BWQuote {
						kind = "bw"
					} else {
						kind = "color"
					}
				case calculateBlackRatio(img) >= q.Config.FullBlackThreshold:
					kind = "fullblack"
				default:
					kind = "bw"
				}
				results <- pageResult{sizeName: pageSize.Name, kind: kind}
			}
		}(start, end)
	}

	// Close results channel once all workers finish.
	go func() {
		wg.Wait()
		close(results)
	}()

	// Collect results.
	result := QuoteResult{Pages: make(map[string]SizeQuantitiesByColor)}
	for pr := range results {
		if pr.err != nil {
			return QuoteResult{}, pr.err
		}
		entry := result.Pages[pr.sizeName]
		switch pr.kind {
		case "bw":
			entry.BW++
		case "fullblack":
			entry.FullBlack++
		case "fullcolor":
			entry.FullColor++
		default:
			entry.Color++
		}
		result.Pages[pr.sizeName] = entry
	}

	// Compute total price via multiplication to avoid floating-point drift
	// from repeated addition (e.g. 0.05 added 290 times ≠ 0.05*290 exactly).
	for sizeName, qty := range result.Pages {
		prices, ok := q.Config.PricesPerPage[sizeName]
		if !ok {
			prices = q.Config.PricesPerPage["Fallback"]
		}

		// Side costs (same regardless of single/double-sided).
		sideCost := float64(qty.BW)*prices.BW +
			float64(qty.FullBlack)*prices.FullBlack +
			float64(qty.Color)*prices.Color +
			float64(qty.FullColor)*prices.FullColor

		// Sheet cost: in double-sided mode two sides share one sheet.
		totalSides := qty.BW + qty.FullBlack + qty.Color + qty.FullColor
		var sheets int
		if q.Config.IsDoubleSided {
			sheets = (totalSides + 1) / 2 // ceil(totalSides / 2)
		} else {
			sheets = totalSides
		}
		sheetCost := float64(sheets) * prices.PaperSheet

		result.TotalPrice += sideCost + sheetCost
	}

	result.IsDoubleSided = q.Config.IsDoubleSided
	result.TotalPrice = math.Round(result.TotalPrice*1000) / 1000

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

// calculateBlackRatio returns the percentage of non-white (ink-covered) pixels (0.0 to 1.0).
// A pixel is considered non-white when its average channel value (in 16-bit space) is below 90% of maximum.
// This is used to detect high ink-coverage on achromatic (B&W) pages.
func calculateBlackRatio(img image.Image) float64 {
	bounds := img.Bounds()
	totalPixels := 0
	darkPixels := 0

	const whiteThreshold = 0xffff * 9 / 10 // ~90% of max brightness

	// Sample every 10th pixel for performance
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 10 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 10 {
			totalPixels++
			r, g, b, _ := img.At(x, y).RGBA()
			avg := (r + g + b) / 3
			if avg < whiteThreshold {
				darkPixels++
			}
		}
	}
	return float64(darkPixels) / float64(totalPixels)
}

func diff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
