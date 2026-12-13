package spellcheck

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"bloomfilter/internal/bloom"
)

const scannerMaxTokenSize = 1024 * 1024

type Misspelling struct {
	Word string
	Line int
}

type Report struct {
	TotalWords   int
	Misspellings []Misspelling
}

func LoadDictionary(path string, falsePositiveRate float64) (*bloom.Filter, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open dictionary %q: %w", path, err)
	}
	defer file.Close()

	var words []string
	scanner := newScanner(file)
	for scanner.Scan() {
		if word := NormalizeWord(scanner.Text()); word != "" {
			words = append(words, word)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read dictionary %q: %w", path, err)
	}

	expectedItems := len(words)
	if expectedItems == 0 {
		expectedItems = 1
	}
	filter, err := bloom.New(expectedItems, falsePositiveRate)
	if err != nil {
		return nil, fmt.Errorf("create dictionary filter: %w", err)
	}
	for _, word := range words {
		filter.Insert(word)
	}
	return filter, nil
}

func CheckInput(reader io.Reader, filter *bloom.Filter) (Report, error) {
	var report Report
	scanner := newScanner(reader)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		for _, token := range strings.Fields(scanner.Text()) {
			word := NormalizeWord(token)
			if word == "" {
				continue
			}
			report.TotalWords++
			if !filter.Contains(word) {
				report.Misspellings = append(report.Misspellings, Misspelling{
					Word: word,
					Line: lineNumber,
				})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Report{}, fmt.Errorf("read input: %w", err)
	}
	return report, nil
}

func NormalizeWord(value string) string {
	var normalized strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) {
			normalized.WriteRune(unicode.ToLower(r))
		}
	}
	return normalized.String()
}

func newScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), scannerMaxTokenSize)
	return scanner
}
