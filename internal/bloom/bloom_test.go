package bloom

import (
	"fmt"
	"math"
	"testing"
)

func TestNewRejectsInvalidParameters(t *testing.T) {
	tests := []struct {
		name string
		n    int
		fpr  float64
	}{
		{name: "zero capacity", n: 0, fpr: 0.01},
		{name: "negative capacity", n: -1, fpr: 0.01},
		{name: "zero rate", n: 10, fpr: 0},
		{name: "negative rate", n: 10, fpr: -0.1},
		{name: "rate at one", n: 10, fpr: 1},
		{name: "rate above one", n: 10, fpr: 1.1},
		{name: "nan rate", n: 10, fpr: math.NaN()},
		{name: "infinite rate", n: 10, fpr: math.Inf(1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.n, tt.fpr); err == nil {
				t.Fatal("New() expected an error")
			}
		})
	}
}

func TestFilterMembershipAndCount(t *testing.T) {
	filter, err := New(1000, 0.01)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	for _, value := range []string{"apple", "banana", "cherry"} {
		filter.Insert(value)
	}
	for _, value := range []string{"apple", "banana", "cherry"} {
		if !filter.Contains(value) {
			t.Errorf("Contains(%q) = false for inserted value", value)
		}
	}
	if filter.Contains("certainly-not-inserted") {
		t.Error("Contains() = true for an absent value")
	}
	if got := filter.InsertedCount(); got != 3 {
		t.Errorf("InsertedCount() = %d, want 3", got)
	}
	if filter.Bits() <= 0 || filter.HashFunctions() <= 0 {
		t.Error("filter dimensions must be positive")
	}
}

func TestEstimatedFPR(t *testing.T) {
	filter, err := New(10000, 0.01)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	for i := 0; i < 10000; i++ {
		filter.Insert(fmt.Sprintf("inserted-%d", i))
	}

	falsePositives := 0
	for i := 0; i < 10000; i++ {
		if filter.Contains(fmt.Sprintf("absent-%d", i)) {
			falsePositives++
		}
	}
	observed := float64(falsePositives) / 10000
	if observed >= 0.03 {
		t.Errorf("observed FPR = %.4f, want less than 0.03", observed)
	}
	if estimated := filter.EstimatedFPR(); estimated < 0.005 || estimated > 0.02 {
		t.Errorf("EstimatedFPR() = %.4f, want near configured rate 0.01", estimated)
	}
}

func TestHashIndexIsWithinFilter(t *testing.T) {
	for i := 0; i < 100; i++ {
		if got := hashIndex(uint64(i), uint64(i*17), i, 73); got < 0 || got >= 73 {
			t.Fatalf("hashIndex() = %d, want value in [0, 73)", got)
		}
	}
}
