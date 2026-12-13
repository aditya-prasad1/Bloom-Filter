package bloom

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

const maxCounterValue = uint8(15)

// ErrCounterOverflow means an insertion was rejected without changing the filter.
var ErrCounterOverflow = errors.New("counting bloom filter counter overflow")

// CountingFilter is safe for concurrent use and supports approximate removal.
type CountingFilter struct {
	mu        sync.RWMutex
	m         int
	k         int
	nInserted uint64
	counters  []uint8
}

// NewCounting creates a counting filter sized for the expected item count and false-positive rate.
func NewCounting(expectedItems int, falsePositiveRate float64) (*CountingFilter, error) {
	m, k, err := filterDimensions(expectedItems, falsePositiveRate)
	if err != nil {
		return nil, err
	}

	return &CountingFilter{
		m:        m,
		k:        k,
		counters: make([]uint8, m/2+m%2),
	}, nil
}

// Insert adds value or returns ErrCounterOverflow without partially updating the filter.
func (f *CountingFilter) Insert(value string) error {
	indices := f.indices(value)
	increments := countIndices(indices)

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.nInserted == math.MaxUint64 {
		return fmt.Errorf("insert count overflow")
	}
	for index, increment := range increments {
		if int(f.counter(index))+increment > int(maxCounterValue) {
			return ErrCounterOverflow
		}
	}
	for index, increment := range increments {
		f.setCounter(index, f.counter(index)+uint8(increment))
	}
	f.nInserted++
	return nil
}

func (f *CountingFilter) Contains(value string) bool {
	indices := f.indices(value)

	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.containsIndices(indices)
}

// Remove removes value's counters when they are present. Callers should only remove
// values they know were inserted because a false-positive membership result is possible.
func (f *CountingFilter) Remove(value string) bool {
	indices := f.indices(value)

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.nInserted == 0 {
		return false
	}
	if !f.containsIndices(indices) {
		return false
	}
	decrements := countIndices(indices)
	for index, decrement := range decrements {
		if int(f.counter(index)) < decrement {
			return false
		}
	}
	for index, decrement := range decrements {
		f.setCounter(index, f.counter(index)-uint8(decrement))
	}
	f.nInserted--
	return true
}

func (f *CountingFilter) EstimatedFPR() float64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return math.Pow(1-math.Exp(-float64(f.k)*float64(f.nInserted)/float64(f.m)), float64(f.k))
}

func (f *CountingFilter) Bits() int {
	return f.m
}

func (f *CountingFilter) HashFunctions() int {
	return f.k
}

func (f *CountingFilter) InsertedCount() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.nInserted
}

func (f *CountingFilter) indices(value string) []int {
	h1 := fnv1a64(value, fnvOffset64)
	h2 := fnv1a64(value, h1)
	indices := make([]int, f.k)
	for i := range indices {
		indices[i] = hashIndex(h1, h2, i, f.m)
	}
	return indices
}

func (f *CountingFilter) containsIndices(indices []int) bool {
	for _, index := range indices {
		if f.counter(index) == 0 {
			return false
		}
	}
	return true
}

func countIndices(indices []int) map[int]int {
	counts := make(map[int]int, len(indices))
	for _, index := range indices {
		counts[index]++
	}
	return counts
}

func (f *CountingFilter) counter(index int) uint8 {
	value := f.counters[index/2]
	if index%2 == 0 {
		return value & 0x0F
	}
	return value >> 4
}

func (f *CountingFilter) setCounter(index int, value uint8) {
	byteIndex := index / 2
	if index%2 == 0 {
		f.counters[byteIndex] = (f.counters[byteIndex] & 0xF0) | value
	} else {
		f.counters[byteIndex] = (f.counters[byteIndex] & 0x0F) | (value << 4)
	}
}
