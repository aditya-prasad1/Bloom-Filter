package main

import (
	"fmt"
	"os"

	"bloomfilter/internal/spellcheck"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "Usage: spellcheck <dictionary.txt> <input.txt>")
		os.Exit(1)
	}

	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(dictionaryPath, inputPath string) error {
	filter, err := spellcheck.LoadDictionary(dictionaryPath, 0.01)
	if err != nil {
		return err
	}

	fmt.Printf("Dictionary loaded: %d words (%.2f KB)\n\n",
		filter.InsertedCount(), float64(filter.Bits())/8/1024)

	input, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("open input file %q: %w", inputPath, err)
	}
	defer input.Close()

	report, err := spellcheck.CheckInput(input, filter)
	if err != nil {
		return err
	}
	for _, misspelling := range report.Misspellings {
		fmt.Printf("Line %d: %q not found in dictionary\n", misspelling.Line, misspelling.Word)
	}

	fmt.Printf("\nTotal words checked: %d\n", report.TotalWords)
	fmt.Printf("Possibly misspelled: %d\n", len(report.Misspellings))
	fmt.Printf("Note: false positives possible at ~%.2f%% rate\n", filter.EstimatedFPR()*100)
	return nil
}
