# printquote

`printquote` is a Go library designed to automate printing cost estimation. It analyzes documents page-by-page to detect dimensions (A4, Letter, Legal, etc.) and color coverage (Grayscale vs. Spot Color vs. Full Color).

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
			"A4":       {BW: 0.05, Color: 0.15, FullColor: 0.30},
			"A3":       {BW: 0.10, Color: 0.25, FullColor: 0.50},
			"Letter":   {BW: 0.05, Color: 0.15, FullColor: 0.30},
			"Legal":    {BW: 0.07, Color: 0.18, FullColor: 0.35},
			"Fallback": {BW: 0.08, Color: 0.20, FullColor: 0.40},
		},
		FullColorThreshold: 0.25,
	})

	result, err := quoter.Estimate(f)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	fmt.Println("=== Print Quote Estimate ===")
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
			"A4":       {BW: 0.05, Color: 0.15, FullColor: 0.30},
			"A3":       {BW: 0.10, Color: 0.25, FullColor: 0.50},
			"Letter":   {BW: 0.05, Color: 0.15, FullColor: 0.30},
			"Legal":    {BW: 0.07, Color: 0.18, FullColor: 0.35},
			"Fallback": {BW: 0.08, Color: 0.20, FullColor: 0.40},
		},
		FullColorThreshold: 0.25,
	})

	result, err := quoter.EstimateWithWorkers(f, 10)
	if err != nil {
		log.Fatalf("estimation failed: %v", err)
	}

	fmt.Println("=== Print Quote Estimate ===")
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
=== Print Quote Estimate ===

Page Size        BW    Color  Full Color
-------------------------------------------
Letter           46       81           3
-------------------------------------------
Total Price: $15.35
```