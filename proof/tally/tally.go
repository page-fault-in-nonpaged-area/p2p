package tally

import "encoding/json"

type Tally struct {
	Count int64  `json:"count"`
	Sum   uint64 `json:"sum"`
}

const (
	offset = 14695981039346656037
	prime  = 1099511628211
)

func (t *Tally) Add(id []byte) {
	hash := uint64(offset)
	for _, letter := range id {
		hash = (hash ^ uint64(letter)) * prime
	}
	t.Count++
	t.Sum += hash
}

func (t *Tally) Join(other Tally) {
	t.Count += other.Count
	t.Sum += other.Sum
}

type Report struct {
	Tally
	Batches int64           `json:"batches"`
	Bytes   int64           `json:"bytes"`
	Secrets int64           `json:"secrets"`
	First   json.RawMessage `json:"first,omitempty"`
}
