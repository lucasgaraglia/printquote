package printquote

import (
	"image"
	"image/color"
	"io"
	"log"
	"math"
	"os"
	"reflect"
	"testing"
)

// ─── helpers ────────────────────────────────────────────────────────────────

// resetPaperStandards restores the global slice to its original state after a
// test that mutates it.
func resetPaperStandards(t *testing.T, original []StandardSize) {
	t.Helper()
	t.Cleanup(func() { paperStandards = original })
}

func copyStandards() []StandardSize {
	cp := make([]StandardSize, len(paperStandards))
	copy(cp, paperStandards)
	return cp
}

// newSolidImage creates a uniform-color image for color-ratio tests.
func newSolidImage(w, h int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// newCheckerImage creates an image where every other sampled pixel (every 10th)
// is chromatic so tests can be precise about the ratio.
func newCheckerImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	gray := color.RGBA{128, 128, 128, 255}
	red := color.RGBA{200, 50, 50, 255}
	for y := 0; y < h; y += 10 {
		for x := 0; x < w; x += 10 {
			if (x/10+y/10)%2 == 0 {
				img.Set(x, y, gray)
			} else {
				img.Set(x, y, red)
			}
		}
	}
	return img
}

// ─── GetPaperStandards ───────────────────────────────────────────────────────

func TestGetPaperStandards_ReturnsAllDefaults(t *testing.T) {
	standards := GetPaperStandards()
	if len(standards) == 0 {
		t.Fatal("expected at least one paper standard, got none")
	}
	// Spot-check a known entry
	found := false
	for _, s := range standards {
		if s.Name == "A4" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected A4 to be in the default paper standards")
	}
}

// ─── GetPaperStandard ───────────────────────────────────────────────────────

func TestGetPaperStandard_KnownSize(t *testing.T) {
	s := GetPaperStandard("A4")
	if s.Name != "A4" {
		t.Errorf("expected A4, got %q", s.Name)
	}
	if s.WidthMm != 210 || s.HeightMm != 297 {
		t.Errorf("unexpected A4 dimensions: %vx%v mm", s.WidthMm, s.HeightMm)
	}
}

func TestGetPaperStandard_Unknown(t *testing.T) {
	s := GetPaperStandard("XYZ_DOES_NOT_EXIST")
	if s.Name != "" || s.WidthMm != 0 || s.HeightMm != 0 {
		t.Errorf("expected zero-value StandardSize for unknown name, got %+v", s)
	}
}

// ─── AddPaperStandard ───────────────────────────────────────────────────────

func TestAddPaperStandard(t *testing.T) {
	resetPaperStandards(t, copyStandards())

	before := len(GetPaperStandards())
	AddPaperStandard("Custom", 100, 200)

	standards := GetPaperStandards()
	if len(standards) != before+1 {
		t.Errorf("expected %d standards after add, got %d", before+1, len(standards))
	}
	found := GetPaperStandard("Custom")
	if found.Name != "Custom" || found.WidthMm != 100 || found.HeightMm != 200 {
		t.Errorf("added standard not found or has wrong values: %+v", found)
	}
}

// ─── RemovePaperStandard ────────────────────────────────────────────────────

func TestRemovePaperStandard_Existing(t *testing.T) {
	resetPaperStandards(t, copyStandards())

	before := len(GetPaperStandards())
	RemovePaperStandard("A4")

	if len(GetPaperStandards()) != before-1 {
		t.Errorf("expected %d standards after remove, got %d", before-1, len(GetPaperStandards()))
	}
	if s := GetPaperStandard("A4"); s.Name != "" {
		t.Error("A4 should have been removed but was still found")
	}
}

func TestRemovePaperStandard_NonExistent(t *testing.T) {
	resetPaperStandards(t, copyStandards())

	before := len(GetPaperStandards())
	RemovePaperStandard("DOES_NOT_EXIST") // should be a no-op
	if len(GetPaperStandards()) != before {
		t.Errorf("removing a non-existent standard changed the slice length")
	}
}

// ─── IdentifyPageSize ───────────────────────────────────────────────────────

func TestIdentifyPageSize_A4Portrait(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	// A4 in points: 595 x 842
	size := q.IdentifyPageSize(595, 842)
	if size.Name != "A4" {
		t.Errorf("expected A4, got %q", size.Name)
	}
}

func TestIdentifyPageSize_A4Landscape(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	// Rotated A4
	size := q.IdentifyPageSize(842, 595)
	if size.Name != "A4" {
		t.Errorf("expected A4 for landscape orientation, got %q", size.Name)
	}
}

func TestIdentifyPageSize_WithinTolerance(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	// A4 exact mm: 210 x 297 → pts ≈ 595.28 x 841.89
	// Shift by a tiny amount in mm (< PAGE_SIZE_TOLERANCE_MM)
	shiftMm := PAGE_SIZE_TOLERANCE_MM - 1
	shiftPts := float64(shiftMm) / PS_TO_MM_CONVERSION_FACTOR
	size := q.IdentifyPageSize(595+shiftPts, 842+shiftPts)
	if size.Name != "A4" {
		t.Errorf("expected A4 within tolerance, got %q", size.Name)
	}
}

func TestIdentifyPageSize_OutsideTolerance_ReturnsFallback(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	// Very small page unlikely to match any standard
	size := q.IdentifyPageSize(10, 10)
	if size.Name != "Fallback" {
		t.Errorf("expected Fallback for unrecognised size, got %q", size.Name)
	}
}

func TestIdentifyPageSize_FallbackDimensionsAreCorrect(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	wPts, hPts := float64(10), float64(20)
	size := q.IdentifyPageSize(wPts, hPts)
	wMm := wPts * PS_TO_MM_CONVERSION_FACTOR
	hMm := hPts * PS_TO_MM_CONVERSION_FACTOR
	expectedMin := math.Min(wMm, hMm)
	expectedMax := math.Max(wMm, hMm)
	if math.Abs(size.WidthMm-expectedMin) > 1e-9 || math.Abs(size.HeightMm-expectedMax) > 1e-9 {
		t.Errorf("fallback dimensions wrong: got %v x %v, want %v x %v",
			size.WidthMm, size.HeightMm, expectedMin, expectedMax)
	}
}

// ─── calculateColorRatio ────────────────────────────────────────────────────

func TestCalculateColorRatio_PureGray(t *testing.T) {
	img := newSolidImage(100, 100, color.RGBA{128, 128, 128, 255})
	ratio := calculateColorRatio(img)
	if ratio != 0 {
		t.Errorf("expected 0 color ratio for gray image, got %v", ratio)
	}
}

func TestCalculateColorRatio_PureBlack(t *testing.T) {
	img := newSolidImage(100, 100, color.Black)
	ratio := calculateColorRatio(img)
	if ratio != 0 {
		t.Errorf("expected 0 color ratio for black image, got %v", ratio)
	}
}

func TestCalculateColorRatio_PureRed(t *testing.T) {
	img := newSolidImage(100, 100, color.RGBA{200, 0, 0, 255})
	ratio := calculateColorRatio(img)
	if ratio != 1.0 {
		t.Errorf("expected color ratio 1.0 for pure-red image, got %v", ratio)
	}
}

func TestCalculateColorRatio_BetweenZeroAndOne(t *testing.T) {
	img := newCheckerImage(100, 100)
	ratio := calculateColorRatio(img)
	if ratio <= 0 || ratio >= 1 {
		t.Errorf("expected ratio between 0 and 1 for checker image, got %v", ratio)
	}
}

// ─── calculateBlackRatio ─────────────────────────────────────────────────────

func TestCalculateBlackRatio_PureWhite(t *testing.T) {
	img := newSolidImage(100, 100, color.White)
	ratio := calculateBlackRatio(img)
	if ratio != 0 {
		t.Errorf("expected 0 black ratio for white image, got %v", ratio)
	}
}

func TestCalculateBlackRatio_PureBlack(t *testing.T) {
	img := newSolidImage(100, 100, color.Black)
	ratio := calculateBlackRatio(img)
	if ratio != 1.0 {
		t.Errorf("expected black ratio 1.0 for pure-black image, got %v", ratio)
	}
}

func TestCalculateBlackRatio_BetweenZeroAndOne(t *testing.T) {
	// Half white, half black → ratio should be ~0.5
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if x < 50 {
				img.Set(x, y, color.White)
			} else {
				img.Set(x, y, color.Black)
			}
		}
	}
	ratio := calculateBlackRatio(img)
	if ratio <= 0 || ratio >= 1 {
		t.Errorf("expected ratio between 0 and 1 for half-black image, got %v", ratio)
	}
}

// ─── diff (unexported) ──────────────────────────────────────────────────────

func TestDiff_AGreaterThanB(t *testing.T) {
	if d := diff(10, 3); d != 7 {
		t.Errorf("diff(10,3) = %d, want 7", d)
	}
}

func TestDiff_BGreaterThanA(t *testing.T) {
	if d := diff(3, 10); d != 7 {
		t.Errorf("diff(3,10) = %d, want 7", d)
	}
}

func TestDiff_Equal(t *testing.T) {
	if d := diff(5, 5); d != 0 {
		t.Errorf("diff(5,5) = %d, want 0", d)
	}
}

// ─── NewQuoter ──────────────────────────────────────────────────────────────

func TestNewQuoter_StoresConfig(t *testing.T) {
	cfg := QuoteConfig{ColorThreshold: 0.1, FullColorThreshold: 0.5, FullBlackThreshold: 0.3}
	q := NewQuoter(cfg)
	if q == nil {
		t.Fatal("NewQuoter returned nil")
	}
	if q.Config.ColorThreshold != 0.1 {
		t.Errorf("ColorThreshold not stored: got %v, want 0.1", q.Config.ColorThreshold)
	}
	if q.Config.FullColorThreshold != 0.5 {
		t.Errorf("FullColorThreshold not stored: got %v, want 0.5", q.Config.FullColorThreshold)
	}
	if q.Config.FullBlackThreshold != 0.3 {
		t.Errorf("FullBlackThreshold not stored: got %v, want 0.3", q.Config.FullBlackThreshold)
	}
}

// ─── Quoter.Estimate ────────────────────────────────────────────────────────

func TestEstimate_InvalidData_ReturnsError(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	r := &badReader{}
	_, err := q.Estimate(r)
	if err == nil {
		t.Error("expected error for unreadable data, got nil")
	}
}

func TestEstimate_CorruptData_ReturnsError(t *testing.T) {
	q := NewQuoter(QuoteConfig{})
	r := newStringReader([]byte("this is not a pdf"))
	_, err := q.Estimate(r)
	if err == nil {
		t.Error("expected error for corrupt PDF data, got nil")
	}
}

// ─── helpers for Estimate tests ─────────────────────────────────────────────

// badReader always returns an error on Read.
type badReader struct{}

func (b *badReader) Read(_ []byte) (int, error) {
	return 0, &testError{"forced read error"}
}
func (b *badReader) Seek(_ int64, _ int) (int64, error) { return 0, nil }

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }

// newStringReader wraps a byte slice as an io.ReadSeeker.
type stringReader struct {
	data []byte
	pos  int
}

func newStringReader(data []byte) *stringReader { return &stringReader{data: data} }

func (s *stringReader) Read(p []byte) (int, error) {
	if s.pos >= len(s.data) {
		return 0, io.EOF
	}
	n := copy(p, s.data[s.pos:])
	s.pos += n
	return n, nil
}

func (s *stringReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case 0:
		s.pos = int(offset)
	case 1:
		s.pos += int(offset)
	case 2:
		s.pos = len(s.data) + int(offset)
	}
	return int64(s.pos), nil
}

// ─── Integration tests ─────────────────────────────────────────────

func TestEstimate_BW_PDF(t *testing.T) {
	f, err := os.Open("test_files/C_Programming.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := NewQuoter(QuoteConfig{
		PricesPerPage: map[string]SizePricesByColor{
			"A4":       {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30},
			"A3":       {BW: 0.10, FullBlack: 0.15, Color: 0.25, FullColor: 0.50},
			"Letter":   {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30},
			"Legal":    {BW: 0.07, FullBlack: 0.10, Color: 0.18, FullColor: 0.35},
			"Fallback": {BW: 0.08, FullBlack: 0.12, Color: 0.20, FullColor: 0.40},
		},
		ColorThreshold:     0.05,
		FullColorThreshold: 0.25,
		FullBlackThreshold: 0.3,
	})

	result, err := quoter.Estimate(f)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	expected := QuoteResult{
		Pages: map[string]SizeQuantitiesByColor{
			"A4": {BW: 290, Color: 0, FullColor: 0},
		},
		TotalPrice: 0.05 * 290,
	}

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("expected %v, got %v", expected, result)
	}
}

func TestEstimate_BW_Color_FullColor_PDF(t *testing.T) {
	f, err := os.Open("test_files/Pragmatic_systemd.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := NewQuoter(QuoteConfig{
		PricesPerPage: map[string]SizePricesByColor{
			"A4":       {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30},
			"A3":       {BW: 0.10, FullBlack: 0.15, Color: 0.25, FullColor: 0.50},
			"Letter":   {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.32},
			"Legal":    {BW: 0.07, FullBlack: 0.10, Color: 0.18, FullColor: 0.35},
			"Fallback": {BW: 0.08, FullBlack: 0.12, Color: 0.20, FullColor: 0.40},
		},
		ColorThreshold:     0.05,
		FullColorThreshold: 0.25,
		FullBlackThreshold: 0.3,
	})

	result, err := quoter.Estimate(f)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	expectedPages := map[string]SizeQuantitiesByColor{
		"Letter": {BW: 69, FullBlack: 57, Color: 1, FullColor: 3},
	}
	expectedPrice := 0.05*69 + 0.08*57 + 0.15*1 + 0.32*3

	if !reflect.DeepEqual(result.Pages, expectedPages) {
		t.Errorf("pages mismatch: expected %v, got %v", expectedPages, result.Pages)
	}
	if math.Abs(result.TotalPrice-expectedPrice) > 1e-9 {
		t.Errorf("price mismatch: expected %v, got %v", expectedPrice, result.TotalPrice)
	}
}

func TestEstimateWithWorkers_BW_DoubleSided_PDF(t *testing.T) {
	f, err := os.Open("test_files/C_Programming.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := NewQuoter(QuoteConfig{
		PricesPerPage: map[string]SizePricesByColor{
			"A4":       {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
			"A3":       {BW: 0.10, FullBlack: 0.15, Color: 0.25, FullColor: 0.50, PaperSheet: 0.10},
			"Letter":   {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
			"Legal":    {BW: 0.07, FullBlack: 0.10, Color: 0.18, FullColor: 0.35, PaperSheet: 0.07},
			"Fallback": {BW: 0.08, FullBlack: 0.12, Color: 0.20, FullColor: 0.40, PaperSheet: 0.08},
		},
		ColorThreshold:     0.05,
		FullColorThreshold: 0.25,
		FullBlackThreshold: 0.3,
		IsDoubleSided:      true,
	})

	result, err := quoter.EstimateWithWorkers(f, 30)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	expected := QuoteResult{
		Pages: map[string]SizeQuantitiesByColor{
			"A4": {BW: 290, Color: 0, FullColor: 0},
		},
		IsDoubleSided: true,
		TotalPrice:    0.05*290 + 0.05*((290+1)/2),
	}

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("expected %v, got %v", expected, result)
	}
}

// TestEstimate_BWQuote verifies that when BWQuote is enabled, pages that would
// normally be classified as Color are reclassified as BW, and pages that would
// be FullColor are reclassified as FullBlack.
//
// The test uses the same Pragmatic_systemd.pdf file which naturally contains a
// mix of BW, FullBlack, Color, and FullColor pages (Letter size).
// Without BWQuote: {BW:69, FullBlack:57, Color:1, FullColor:3}.
// With    BWQuote: {BW:70, FullBlack:60, Color:0, FullColor:0}.
func TestEstimate_BWQuote(t *testing.T) {
	f, err := os.Open("test_files/Pragmatic_systemd.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := NewQuoter(QuoteConfig{
		PricesPerPage: map[string]SizePricesByColor{
			"A4":       {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30},
			"A3":       {BW: 0.10, FullBlack: 0.15, Color: 0.25, FullColor: 0.50},
			"Letter":   {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.32},
			"Legal":    {BW: 0.07, FullBlack: 0.10, Color: 0.18, FullColor: 0.35},
			"Fallback": {BW: 0.08, FullBlack: 0.12, Color: 0.20, FullColor: 0.40},
		},
		ColorThreshold:     0.05,
		FullColorThreshold: 0.25,
		FullBlackThreshold: 0.3,
		// BWQuote: Color pages → BW, FullColor pages → FullBlack
		BWQuote: true,
	})

	result, err := quoter.Estimate(f)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	// Color (1) → BW, FullColor (3) → FullBlack.
	// Expected: BW = 69+1 = 70, FullBlack = 57+3 = 60, Color = 0, FullColor = 0.
	expectedPages := map[string]SizeQuantitiesByColor{
		"Letter": {BW: 70, FullBlack: 60, Color: 0, FullColor: 0},
	}
	expectedPrice := 0.05*70 + 0.08*60

	if !reflect.DeepEqual(result.Pages, expectedPages) {
		t.Errorf("pages mismatch: expected %v, got %v", expectedPages, result.Pages)
	}
	if math.Abs(result.TotalPrice-expectedPrice) > 1e-9 {
		t.Errorf("price mismatch: expected %v, got %v", expectedPrice, result.TotalPrice)
	}
}

func TestEstimateWithWorkers_BW_Color_FullColor_PDF(t *testing.T) {
	f, err := os.Open("test_files/Pragmatic_systemd.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := NewQuoter(QuoteConfig{
		PricesPerPage: map[string]SizePricesByColor{
			"A4":       {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
			"A3":       {BW: 0.10, FullBlack: 0.15, Color: 0.25, FullColor: 0.50, PaperSheet: 0.10},
			"Letter":   {BW: 0.05, FullBlack: 0.08, Color: 0.15, FullColor: 0.32, PaperSheet: 0.05},
			"Legal":    {BW: 0.07, FullBlack: 0.10, Color: 0.18, FullColor: 0.35, PaperSheet: 0.07},
			"Fallback": {BW: 0.08, FullBlack: 0.12, Color: 0.20, FullColor: 0.40, PaperSheet: 0.08},
		},
		ColorThreshold:     0.05,
		FullColorThreshold: 0.25,
		FullBlackThreshold: 0.3,
		IsDoubleSided:      false,
	})

	result, err := quoter.EstimateWithWorkers(f, 30)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	expectedPages := map[string]SizeQuantitiesByColor{
		"Letter": {BW: 69, FullBlack: 57, Color: 1, FullColor: 3},
	}
	expectedPrice := 0.05*69 + 0.08*57 + 0.15*1 + 0.32*3 + 0.05*(69+57+1+3)

	if !reflect.DeepEqual(result.Pages, expectedPages) {
		t.Errorf("pages mismatch: expected %v, got %v", expectedPages, result.Pages)
	}
	if math.Abs(result.TotalPrice-expectedPrice) > 1e-9 {
		t.Errorf("price mismatch: expected %v, got %v", expectedPrice, result.TotalPrice)
	}
}
