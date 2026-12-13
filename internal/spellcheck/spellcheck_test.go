package spellcheck

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeWord(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "Hello,", want: "hello"},
		{input: "can't", want: "cant"},
		{input: "...", want: ""},
		{input: "ÉCOLE!", want: "école"},
	}
	for _, tt := range tests {
		if got := NormalizeWord(tt.input); got != tt.want {
			t.Errorf("NormalizeWord(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestLoadDictionaryAndCheckInput(t *testing.T) {
	dictionary := filepath.Join(t.TempDir(), "dictionary.txt")
	if err := os.WriteFile(dictionary, []byte("hello\nworld\n"), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	filter, err := LoadDictionary(dictionary, 0.01)
	if err != nil {
		t.Fatalf("LoadDictionary() error = %v", err)
	}
	report, err := CheckInput(strings.NewReader("Hello, wurld!\nworld...\n"), filter)
	if err != nil {
		t.Fatalf("CheckInput() error = %v", err)
	}

	if report.TotalWords != 3 {
		t.Errorf("TotalWords = %d, want 3", report.TotalWords)
	}
	want := []Misspelling{{Word: "wurld", Line: 1}}
	if !reflect.DeepEqual(report.Misspellings, want) {
		t.Errorf("Misspellings = %#v, want %#v", report.Misspellings, want)
	}
}

func TestLoadDictionaryReturnsReadError(t *testing.T) {
	if _, err := LoadDictionary(filepath.Join(t.TempDir(), "missing.txt"), 0.01); err == nil {
		t.Fatal("LoadDictionary() expected an error for a missing file")
	}
}
