package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"bloomfilter/internal/bloom"
)

func TestBloomHandlerServesUIAndAPI(t *testing.T) {
	filter, err := bloom.New(100, 0.01)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := NewBloomHandler(filter)

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK ||
		!strings.Contains(page.Body.String(), "Bloom Filter demo") ||
		!strings.Contains(page.Body.String(), "Added elements") {
		t.Fatalf("GET / status/body = %d/%q, want demo page", page.Code, page.Body.String())
	}
	script := httptest.NewRecorder()
	handler.ServeHTTP(script, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if script.Code != http.StatusOK || !strings.Contains(script.Body.String(), "/api/check") {
		t.Fatalf("GET /app.js status/body = %d/%q, want embedded app script", script.Code, script.Body.String())
	}
	style := httptest.NewRecorder()
	handler.ServeHTTP(style, httptest.NewRequest(http.MethodGet, "/style.css", nil))
	if style.Code != http.StatusOK || !strings.Contains(style.Body.String(), ".card") {
		t.Fatalf("GET /style.css status/body = %d/%q, want embedded stylesheet", style.Code, style.Body.String())
	}
	unknown := httptest.NewRecorder()
	handler.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if unknown.Code != http.StatusNotFound {
		t.Errorf("GET /unknown status = %d, want 404", unknown.Code)
	}

	inserted := performJSONRequest(handler, http.MethodPost, "/api/insert", `{"value":"pear"}`)
	if inserted.Code != http.StatusOK {
		t.Fatalf("POST /api/insert status = %d, want 200: %s", inserted.Code, inserted.Body.String())
	}
	checked := performJSONRequest(handler, http.MethodPost, "/api/check", `{"value":"pear"}`)
	if checked.Code != http.StatusOK {
		t.Fatalf("POST /api/check status = %d, want 200", checked.Code)
	}
	var result checkResponse
	if err := json.Unmarshal(checked.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode check response: %v", err)
	}
	if !result.PossiblyPresent {
		t.Error("check response says inserted value is absent")
	}
	if result.Message == "" {
		t.Error("check response did not explain probabilistic result")
	}
	duplicate := performJSONRequest(handler, http.MethodPost, "/api/insert", `{"value":"pear"}`)
	if duplicate.Code != http.StatusOK {
		t.Fatalf("second POST /api/insert status = %d, want 200", duplicate.Code)
	}

	stats := performJSONRequest(handler, http.MethodGet, "/api/stats", "")
	var statsResult statsResponse
	if err := json.Unmarshal(stats.Body.Bytes(), &statsResult); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	if stats.Code != http.StatusOK ||
		statsResult.FilterKind != "bloom" ||
		statsResult.Inserted != 2 ||
		statsResult.UniqueValueCount != 1 ||
		len(statsResult.Elements) != 1 ||
		statsResult.Elements[0].Value != "pear" ||
		statsResult.Elements[0].Insertions != 2 {
		t.Errorf("stats = status %d, %#v; want one listed value with two insertions", stats.Code, statsResult)
	}

	remove := performJSONRequest(handler, http.MethodPost, "/api/remove", `{"value":"pear"}`)
	if remove.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/remove status = %d, want 405", remove.Code)
	}
}

func TestCountingHandlerSupportsRemoval(t *testing.T) {
	filter, err := bloom.NewCounting(100, 0.01)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}
	handler := NewCountingHandler(filter)

	for i := 0; i < 2; i++ {
		inserted := performJSONRequest(handler, http.MethodPost, "/api/insert", `{"value":"pear"}`)
		if inserted.Code != http.StatusOK {
			t.Fatalf("POST /api/insert status = %d, want 200: %s", inserted.Code, inserted.Body.String())
		}
	}
	removed := performJSONRequest(handler, http.MethodPost, "/api/remove", `{"value":"pear"}`)
	if removed.Code != http.StatusOK || !strings.Contains(removed.Body.String(), `"removed":true`) {
		t.Fatalf("POST /api/remove status/body = %d/%q, want successful removal", removed.Code, removed.Body.String())
	}
	stats := performJSONRequest(handler, http.MethodGet, "/api/stats", "")
	var statsResult statsResponse
	if err := json.Unmarshal(stats.Body.Bytes(), &statsResult); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	if statsResult.UniqueValueCount != 1 || statsResult.Elements[0].Insertions != 1 {
		t.Errorf("stats after one removal = %#v, want one remaining insertion", statsResult)
	}
	removed = performJSONRequest(handler, http.MethodPost, "/api/remove", `{"value":"pear"}`)
	if removed.Code != http.StatusOK || !strings.Contains(removed.Body.String(), `"removed":true`) {
		t.Fatalf("second POST /api/remove status/body = %d/%q, want successful removal", removed.Code, removed.Body.String())
	}
	unknownRemoval := performJSONRequest(handler, http.MethodPost, "/api/remove", `{"value":"pear"}`)
	if unknownRemoval.Code != http.StatusOK || !strings.Contains(unknownRemoval.Body.String(), `"removed":false`) {
		t.Errorf("removing an untracked value = status %d, body %q; want false", unknownRemoval.Code, unknownRemoval.Body.String())
	}
	checked := performJSONRequest(handler, http.MethodPost, "/api/check", `{"value":"pear"}`)
	if checked.Code != http.StatusOK || !strings.Contains(checked.Body.String(), `"possiblyPresent":false`) {
		t.Fatalf("POST /api/check status/body = %d/%q, want absent result", checked.Code, checked.Body.String())
	}
	stats = performJSONRequest(handler, http.MethodGet, "/api/stats", "")
	if err := json.Unmarshal(stats.Body.Bytes(), &statsResult); err != nil {
		t.Fatalf("decode empty stats response: %v", err)
	}
	if statsResult.UniqueValueCount != 0 || len(statsResult.Elements) != 0 || statsResult.Inserted != 0 {
		t.Errorf("stats after removals = %#v, want empty filter list", statsResult)
	}
}

func TestConcurrentInsertionsAreListed(t *testing.T) {
	const (
		workers         = 8
		valuesPerWorker = 50
	)
	filter, err := bloom.New(workers*valuesPerWorker, 0.01)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := NewBloomHandler(filter)

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < valuesPerWorker; i++ {
				body := fmt.Sprintf(`{"value":"item-%d-%d"}`, worker, i)
				response := performJSONRequest(handler, http.MethodPost, "/api/insert", body)
				if response.Code != http.StatusOK {
					t.Errorf("concurrent insert status = %d, want 200", response.Code)
				}
			}
		}(worker)
	}
	wg.Wait()

	response := performJSONRequest(handler, http.MethodGet, "/api/stats", "")
	var stats statsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	want := uint64(workers * valuesPerWorker)
	if stats.Inserted != want || stats.UniqueValueCount != int(want) || len(stats.Elements) != int(want) {
		t.Errorf("stats after concurrent inserts = count %d, unique %d, listed %d; want %d",
			stats.Inserted, stats.UniqueValueCount, len(stats.Elements), want)
	}
}

func TestHandlerRejectsInvalidRequestsAndSurfacesOverflow(t *testing.T) {
	filter, err := bloom.New(100, 0.01)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := NewBloomHandler(filter)
	for _, body := range []string{
		`not json`,
		`{"value":"pear","extra":true}`,
		`{"value":"pear"} {"value":"apple"}`,
		`{"value":"   "}`,
	} {
		response := performJSONRequest(handler, http.MethodPost, "/api/check", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("body %q status = %d, want 400", body, response.Code)
		}
	}

	countingFilter, err := bloom.NewCounting(1, 0.5)
	if err != nil {
		t.Fatalf("NewCounting() error = %v", err)
	}
	for i := 0; i < 15; i++ {
		if err := countingFilter.Insert("full"); err != nil {
			t.Fatalf("Insert() #%d error = %v", i+1, err)
		}
	}
	response := performJSONRequest(NewCountingHandler(countingFilter), http.MethodPost, "/api/insert", `{"value":"full"}`)
	if response.Code != http.StatusConflict {
		t.Errorf("overflow response status = %d, want 409: %s", response.Code, response.Body.String())
	}
}

func performJSONRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	handler.ServeHTTP(response, request)
	return response
}
