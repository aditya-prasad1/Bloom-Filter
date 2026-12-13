package bloom

import (
	"fmt"
	"math"
	"sync"
)

const (
	fnvOffset64 = uint64(14695981039346656037)
	fnvPrime64  = uint64(1099511628211)
)

// Filter is safe for concurrent use.
type Filter struct {
	mu        sync.RWMutex
	m         int
	k         int
	nInserted uint64
	bits      []uint64
}

func New(expectedItems int, falsePositiveRate float64) (*Filter, error) {
	m, k, err := filterDimensions(expectedItems, falsePositiveRate)
	if err != nil {
		return nil, err
	}

	wordCount := m / 64
	if m%64 != 0 {
		wordCount++
	}

	return &Filter{
		m:    m,
		k:    k,
		bits: make([]uint64, wordCount),
	}, nil
}

func filterDimensions(expectedItems int, falsePositiveRate float64) (int, int, error) {
	if expectedItems <= 0 ||
		math.IsNaN(falsePositiveRate) ||
		math.IsInf(falsePositiveRate, 0) ||
		falsePositiveRate <= 0 ||
		falsePositiveRate >= 1 {
		return 0, 0, fmt.Errorf("expected items must be positive and false-positive rate must be between 0 and 1")
	}

	maxInt := int(^uint(0) >> 1)
	mFloat := math.Ceil(-float64(expectedItems) * math.Log(falsePositiveRate) /
		(math.Ln2 * math.Ln2))
	if math.IsInf(mFloat, 0) || mFloat >= float64(maxInt) {
		return 0, 0, fmt.Errorf("filter size exceeds supported range")
	}
	m := int(mFloat)
	if m < 1 {
		m = 1
	}

	kFloat := math.Round(float64(m) / float64(expectedItems) * math.Ln2)
	if math.IsInf(kFloat, 0) || kFloat >= float64(maxInt) {
		return 0, 0, fmt.Errorf("hash count exceeds supported range")
	}
	k := int(kFloat)
	if k < 1 {
		k = 1
	}

	return m, k, nil
}

func (f *Filter) Insert(value string) {
	h1 := fnv1a64(value, fnvOffset64)
	h2 := fnv1a64(value, h1)

	f.mu.Lock()
	defer f.mu.Unlock()

	for i := 0; i < f.k; i++ {
		index := hashIndex(h1, h2, i, f.m)
		f.bits[index/64] |= uint64(1) << uint(index%64)
	}
	f.nInserted++
}

func (f *Filter) Contains(value string) bool {
	h1 := fnv1a64(value, fnvOffset64)
	h2 := fnv1a64(value, h1)

	f.mu.RLock()
	defer f.mu.RUnlock()

	for i := 0; i < f.k; i++ {
		index := hashIndex(h1, h2, i, f.m)
		if f.bits[index/64]&(uint64(1)<<uint(index%64)) == 0 {
			return false
		}
	}
	return true
}

func (f *Filter) EstimatedFPR() float64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return math.Pow(1-math.Exp(-float64(f.k)*float64(f.nInserted)/float64(f.m)), float64(f.k))
}

func (f *Filter) Bits() int {
	return f.m
}

func (f *Filter) HashFunctions() int {
	return f.k
}

func (f *Filter) InsertedCount() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.nInserted
}

func fnv1a64(value string, seed uint64) uint64 {
	hash := seed
	for i := 0; i < len(value); i++ {
		hash ^= uint64(value[i])
		hash *= fnvPrime64
	}
	return hash
}

func hashIndex(h1, h2 uint64, i, m int) int {
	return int((h1 + uint64(i)*h2) % uint64(m))
}
