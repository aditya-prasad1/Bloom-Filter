package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"

	"bloomfilter/internal/bloom"
)

const maxRequestBodySize = 64 * 1024

//go:embed assets/*
var staticAssets embed.FS

type filter interface {
	Bits() int
	HashFunctions() int
	InsertedCount() uint64
	EstimatedFPR() float64
	Contains(string) bool
}

type handler struct {
	filter     filter
	filterKind string
	insert     func(string) error
	remove     func(string) bool
	mu         sync.RWMutex
	added      map[string]uint64
}

type valueRequest struct {
	Value string `json:"value"`
}

type statsResponse struct {
	FilterKind       string            `json:"filterKind"`
	PositionCount    int               `json:"positionCount"`
	HashCount        int               `json:"hashFunctions"`
	Inserted         uint64            `json:"insertedCount"`
	UniqueValueCount int               `json:"uniqueValueCount"`
	Elements         []elementResponse `json:"elements"`
	EstimatedFPR     float64           `json:"estimatedFalsePositiveRate"`
}

type elementResponse struct {
	Value      string `json:"value"`
	Insertions uint64 `json:"insertions"`
}

type checkResponse struct {
	Value           string `json:"value"`
	PossiblyPresent bool   `json:"possiblyPresent"`
	Message         string `json:"message"`
}

func NewBloomHandler(filter *bloom.Filter) http.Handler {
	return newHandler(filter, "bloom", func(value string) error {
		filter.Insert(value)
		return nil
	}, nil)
}

func NewCountingHandler(filter *bloom.CountingFilter) http.Handler {
	return newHandler(filter, "counting", filter.Insert, filter.Remove)
}

func newHandler(filter filter, filterKind string, insert func(string) error, remove func(string) bool) http.Handler {
	app := &handler{
		filter:     filter,
		filterKind: filterKind,
		insert:     insert,
		remove:     remove,
		added:      make(map[string]uint64),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stats", app.stats)
	mux.HandleFunc("POST /api/insert", app.insertValue)
	mux.HandleFunc("POST /api/check", app.checkValue)
	mux.HandleFunc("POST /api/remove", app.removeValue)
	mux.HandleFunc("GET /{$}", serveAsset("assets/index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /app.js", serveAsset("assets/app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /style.css", serveAsset("assets/style.css", "text/css; charset=utf-8"))
	return mux
}

func (h *handler) stats(w http.ResponseWriter, _ *http.Request) {
	h.mu.RLock()
	elements := make([]elementResponse, 0, len(h.added))
	for value, insertions := range h.added {
		elements = append(elements, elementResponse{Value: value, Insertions: insertions})
	}
	sort.Slice(elements, func(i, j int) bool {
		return elements[i].Value < elements[j].Value
	})
	response := statsResponse{
		FilterKind:       h.filterKind,
		PositionCount:    h.filter.Bits(),
		HashCount:        h.filter.HashFunctions(),
		Inserted:         h.filter.InsertedCount(),
		UniqueValueCount: len(elements),
		Elements:         elements,
		EstimatedFPR:     h.filter.EstimatedFPR(),
	}
	h.mu.RUnlock()
	writeJSON(w, http.StatusOK, response)
}

func (h *handler) insertValue(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeValue(w, r)
	if !ok {
		return
	}
	h.mu.Lock()
	err := h.insert(request.Value)
	if err == nil {
		h.added[request.Value]++
	}
	h.mu.Unlock()
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, bloom.ErrCounterOverflow) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"inserted": true})
}

func (h *handler) checkValue(w http.ResponseWriter, r *http.Request) {
	request, ok := decodeValue(w, r)
	if !ok {
		return
	}
	present := h.filter.Contains(request.Value)
	message := "Definitely not in the set."
	if present {
		message = "Possibly in the set; false positives are possible."
	}
	writeJSON(w, http.StatusOK, checkResponse{
		Value:           request.Value,
		PossiblyPresent: present,
		Message:         message,
	})
}

func (h *handler) removeValue(w http.ResponseWriter, r *http.Request) {
	if h.remove == nil {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "remove is only supported by the counting filter",
		})
		return
	}
	request, ok := decodeValue(w, r)
	if !ok {
		return
	}
	h.mu.Lock()
	insertions := h.added[request.Value]
	removed := insertions > 0 && h.remove(request.Value)
	if removed {
		if insertions == 1 {
			delete(h.added, request.Value)
		} else {
			h.added[request.Value]--
		}
	}
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"removed": removed})
}

func decodeValue(w http.ResponseWriter, r *http.Request) (valueRequest, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request valueRequest
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain a JSON value"})
		return valueRequest{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return valueRequest{}, false
	}
	if strings.TrimSpace(request.Value) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "value must not be empty"})
		return valueRequest{}, false
	}
	return request, true
}

func serveAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		content, err := staticAssets.ReadFile(name)
		if err != nil {
			log.Printf("read embedded asset %q: %v", name, err)
			http.Error(w, "could not load page asset", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		if _, err := w.Write(content); err != nil {
			log.Printf("write embedded asset %q: %v", name, err)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
