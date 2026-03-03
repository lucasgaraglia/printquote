# printquote

`printquote` is a Go library designed to automate printing cost or price estimation. It analyzes documents page-by-page to detect dimensions (A4, Letter, Legal, etc.) and color coverage (Grayscale vs. Spot Color vs. Full Color).

## Notes

This package works with PDF and it's not well tested with other formats.

## Installation

This package requires MuPDF development headers installed on your system.

**On debian/ubuntu**:

```bash
sudo apt install libmupdf-dev
```

Then install the package:

```bash
go get github.com/lucasgaraglia/printquote
```

## Usage

**Single-threaded alternative:**

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/lucasgaraglia/printquote"
)

func main() {
	f, err := os.Open("test_files/Pragmatic_systemd.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := printquote.NewQuoter(printquote.QuoteConfig{
		PricesPerPage: map[string]printquote.SizePricesByColor{
			"A4":     {BW: 0.05, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
			"Letter": {BW: 0.05, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
		},
		FullColorThreshold: 0.25,
		IsDoubleSided:      true,
	})

	result, err := quoter.Estimate(f)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	sideStr := "Single Sided"
	if result.IsDoubleSided {
		sideStr = "Double Sided"
	}

	fmt.Printf("=== Print Quote Estimate (%s) ===\n", sideStr)
	fmt.Println()
	fmt.Printf("%-12s  %5s  %7s  %10s\n", "Page Size", "BW", "Color", "Full Color")
	fmt.Println("-------------------------------------------")
	for size, qty := range result.Pages {
		fmt.Printf("%-12s  %5d  %7d  %10d\n", size, qty.BW, qty.Color, qty.FullColor)
	}
	fmt.Println("-------------------------------------------")
	fmt.Printf("Total Price: $%.2f\n", result.TotalPrice)
}
```

**Multi-threaded alternative:**

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/lucasgaraglia/printquote"
)

func main() {
	f, err := os.Open("test_files/Pragmatic_systemd.pdf")
	if err != nil {
		log.Fatalf("failed to open PDF: %v", err)
	}
	defer f.Close()

	quoter := printquote.NewQuoter(printquote.QuoteConfig{
		PricesPerPage: map[string]printquote.SizePricesByColor{
			"A4":     {BW: 0.05, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
			"Letter": {BW: 0.05, Color: 0.15, FullColor: 0.30, PaperSheet: 0.05},
		},
		FullColorThreshold: 0.25,
		IsDoubleSided:      true,
	})

	result, err := quoter.EstimateWithWorkers(f, 10)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	sideStr := "Single Sided"
	if result.IsDoubleSided {
		sideStr = "Double Sided"
	}

	fmt.Printf("=== Print Quote Estimate (%s) ===\n", sideStr)
	fmt.Println()
	fmt.Printf("%-12s  %5s  %7s  %10s\n", "Page Size", "BW", "Color", "Full Color")
	fmt.Println("-------------------------------------------")
	for size, qty := range result.Pages {
		fmt.Printf("%-12s  %5d  %7d  %10d\n", size, qty.BW, qty.Color, qty.FullColor)
	}
	fmt.Println("-------------------------------------------")
	fmt.Printf("Total Price: $%.2f\n", result.TotalPrice)
}
```

Both examples should print something like:

```
=== Print Quote Estimate (Double Sided) ===

Page Size        BW    Color  Full Color
-------------------------------------------
Letter           46       81           3
-------------------------------------------
Total Price: $18.60
```
