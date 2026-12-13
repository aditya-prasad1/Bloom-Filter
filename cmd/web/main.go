package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"bloomfilter/internal/bloom"
	"bloomfilter/internal/web"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	filterKind := flag.String("filter", "bloom", "filter type: bloom or counting")
	expectedItems := flag.Int("expected", 1000, "expected number of inserted values")
	falsePositiveRate := flag.Float64("fpr", 0.01, "target false-positive rate")
	flag.Parse()

	var handler http.Handler
	switch *filterKind {
	case "bloom":
		filter, err := bloom.New(*expectedItems, *falsePositiveRate)
		if err != nil {
			log.Fatalf("create Bloom Filter: %v", err)
		}
		handler = web.NewBloomHandler(filter)
	case "counting":
		filter, err := bloom.NewCounting(*expectedItems, *falsePositiveRate)
		if err != nil {
			log.Fatalf("create Counting Bloom Filter: %v", err)
		}
		handler = web.NewCountingHandler(filter)
	default:
		log.Fatalf("unknown filter type %q: use bloom or counting", *filterKind)
	}

	server := &http.Server{
		Addr:              *address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Bloom Filter demo listening at http://%s", *address)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("serve web demo: %v", err)
	}
}
