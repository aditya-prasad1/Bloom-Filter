package bloom

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestCountingFilterInsertRemoveAndDuplicates(t *testing.T) {
	filter, err := NewCounting(1000, 0.01)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}

	if err := filter.Insert("hello"); err != nil {
		t.Fatalf("Insert(hello) error = %v", err)
	}
	if !filter.Contains("hello") {
		t.Error("Contains(hello) = false after insertion")
	}
	if filter.Contains("certainly-not-inserted") {
		t.Error("Contains() = true for an absent value")
	}
	if filter.Remove("ghost") {
		t.Error("Remove(ghost) = true for an absent value")
	}

	if err := filter.Insert("duplicate"); err != nil {
		t.Fatalf("first Insert(duplicate) error = %v", err)
	}
	if err := filter.Insert("duplicate"); err != nil {
		t.Fatalf("second Insert(duplicate) error = %v", err)
	}
	if !filter.Remove("duplicate") || !filter.Contains("duplicate") {
		t.Error("one removal should leave a duplicate insertion present")
	}
	if !filter.Remove("duplicate") || filter.Contains("duplicate") {
		t.Error("second removal should clear the duplicate insertion")
	}
	if !filter.Contains("hello") {
		t.Error("removing duplicate affected unrelated inserted value")
	}
	if got := filter.InsertedCount(); got != 1 {
		t.Errorf("InsertedCount() = %d, want 1", got)
	}
}

func TestCountingFilterOverflowDoesNotMutateState(t *testing.T) {
	filter, err := NewCounting(1, 0.5)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}
	for i := 0; i < int(maxCounterValue); i++ {
		if err := filter.Insert("full"); err != nil {
			t.Fatalf("Insert() #%d error = %v", i+1, err)
		}
	}
	beforeCounters := append([]uint8(nil), filter.counters...)

	if err := filter.Insert("full"); !errors.Is(err, ErrCounterOverflow) {
		t.Fatalf("Insert() error = %v, want ErrCounterOverflow", err)
	}
	if !reflect.DeepEqual(filter.counters, beforeCounters) {
		t.Error("overflowing insertion partially modified counters")
	}
	if got := filter.InsertedCount(); got != uint64(maxCounterValue) {
		t.Errorf("InsertedCount() = %d, want %d", got, maxCounterValue)
	}
	if !filter.Contains("full") {
		t.Error("value no longer present after rejected insertion")
	}
}

func TestCountingFilterDuplicateIndicesOverflowAtomically(t *testing.T) {
	filter, err := NewCounting(1, 0.0001)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}

	value := ""
	for i := 0; i < 10000; i++ {
		candidate := fmt.Sprintf("duplicate-index-%d", i)
		seen := make(map[int]bool)
		for _, index := range filter.indices(candidate) {
			if seen[index] {
				value = candidate
				break
			}
			seen[index] = true
		}
		if value != "" {
			break
		}
	}
	if value == "" {
		t.Fatal("could not find a value with repeated hash indices")
	}

	for {
		err := filter.Insert(value)
		if errors.Is(err, ErrCounterOverflow) {
			break
		}
		if err != nil {
			t.Fatalf("Insert() error = %v", err)
		}
	}
	beforeCounters := append([]uint8(nil), filter.counters...)
	beforeCount := filter.InsertedCount()

	if err := filter.Insert(value); !errors.Is(err, ErrCounterOverflow) {
		t.Fatalf("Insert() error = %v, want ErrCounterOverflow", err)
	}
	if !reflect.DeepEqual(filter.counters, beforeCounters) {
		t.Error("overflowing insertion with repeated indices partially modified counters")
	}
	if got := filter.InsertedCount(); got != beforeCount {
		t.Errorf("InsertedCount() = %d, want %d", got, beforeCount)
	}
}

func TestCountingFilterRemovalDoesNotUnderflowFalsePositive(t *testing.T) {
	filter, err := NewCounting(1, 0.0001)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}

	value := ""
	var indices []int
	for i := 0; i < 10000; i++ {
		candidate := fmt.Sprintf("false-positive-%d", i)
		candidateIndices := filter.indices(candidate)
		seen := make(map[int]bool)
		hasRepeatedIndex := false
		for _, index := range candidateIndices {
			if seen[index] {
				hasRepeatedIndex = true
				break
			}
			seen[index] = true
		}
		if hasRepeatedIndex {
			value = candidate
			indices = candidateIndices
			break
		}
	}
	if value == "" {
		t.Fatal("could not find a value with repeated hash indices")
	}

	filter.nInserted = 1
	for index := range countIndices(indices) {
		filter.setCounter(index, 1)
	}
	beforeCounters := append([]uint8(nil), filter.counters...)

	if filter.Remove(value) {
		t.Error("Remove() succeeded despite insufficient counters for repeated indices")
	}
	if !reflect.DeepEqual(filter.counters, beforeCounters) {
		t.Error("failed removal partially modified counters")
	}
	if got := filter.InsertedCount(); got != 1 {
		t.Errorf("InsertedCount() = %d, want 1", got)
	}
}

func TestCountingFilterConcurrentAccess(t *testing.T) {
	const (
		workers             = 8
		operationsPerWorker = 200
	)
	filter, err := NewCounting(workers*operationsPerWorker, 0.01)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < operationsPerWorker; i++ {
				value := fmt.Sprintf("worker-%d-item-%d", worker, i)
				if err := filter.Insert(value); err != nil {
					t.Errorf("Insert(%q) error = %v", value, err)
					continue
				}
				if !filter.Contains(value) {
					t.Errorf("Contains(%q) = false after insertion", value)
				}
				_ = filter.EstimatedFPR()
				if !filter.Remove(value) {
					t.Errorf("Remove(%q) = false after insertion", value)
				}
			}
		}(worker)
	}
	wg.Wait()

	if got := filter.InsertedCount(); got != 0 {
		t.Errorf("InsertedCount() = %d after removals, want 0", got)
	}
}
