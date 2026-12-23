package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

func main() {
	address := flag.String("listen", "127.0.0.1:9000", "")
	certificate := flag.String("certificate", "", "")
	key := flag.String("key", "", "")
	flag.Parse()
	backend := s3mem.New()
	if err := backend.CreateBucket("speed"); err != nil {
		log.Fatal(err)
	}
	log.Fatal(http.ListenAndServeTLS(*address, *certificate, *key, gofakes3.New(backend, gofakes3.WithLogger(gofakes3.DiscardLog())).Server()))
}
