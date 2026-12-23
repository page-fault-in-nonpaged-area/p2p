package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/tally"
)

const spare = 1 << 20

type receiver struct {
	mutex  sync.Mutex
	report tally.Report
}

func main() {
	address := flag.String("listen", "127.0.0.1:9100", "")
	certificate := flag.String("certificate", "", "")
	key := flag.String("key", "", "")
	flag.Parse()
	r := &receiver{}
	http.HandleFunc("POST /opa", r.take(`"decision_id":"`))
	http.HandleFunc("POST /node", r.take(`"id":"`))
	http.HandleFunc("GET /report", r.hand)
	log.Fatal(http.ListenAndServeTLS(*address, *certificate, *key, nil))
}

func (r *receiver) take(mark string) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		records, err := readBody(request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		got := count(records, []byte(mark))
		r.mutex.Lock()
		defer r.mutex.Unlock()
		if r.report.Batches == 0 {
			r.report.First = first(records)
		}
		r.report.Join(got)
		r.report.Batches++
		r.report.Bytes += int64(len(records))
		r.report.Secrets += int64(bytes.Count(records, []byte("p2p_ap_")))
	}
}

func readBody(request *http.Request) ([]byte, error) {
	var source io.Reader = request.Body
	size := request.ContentLength
	if request.Header.Get("Content-Encoding") == "gzip" {
		unzipped, err := gzip.NewReader(request.Body)
		if err != nil {
			return nil, err
		}
		source, size = unzipped, size*16
	}
	content := bytes.NewBuffer(make([]byte, 0, max(size, 0)+spare))
	_, err := content.ReadFrom(source)
	return content.Bytes(), err
}

func count(records, mark []byte) tally.Tally {
	var got tally.Tally
	for {
		at := bytes.Index(records, mark)
		if at < 0 {
			return got
		}
		records = records[at+len(mark):]
		got.Add(records[:bytes.IndexByte(records, '"')])
	}
}

func first(records []byte) json.RawMessage {
	decoder := json.NewDecoder(bytes.NewReader(records))
	if records[0] == '[' {
		decoder.Token()
	}
	var record json.RawMessage
	if err := decoder.Decode(&record); err != nil {
		return json.RawMessage(`"no JSON"`)
	}
	return record
}

func (r *receiver) hand(w http.ResponseWriter, request *http.Request) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	json.NewEncoder(w).Encode(r.report)
	if request.URL.Query().Has("reset") {
		r.report = tally.Report{}
	}
}
