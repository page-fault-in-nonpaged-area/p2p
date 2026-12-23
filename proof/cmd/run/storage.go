package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/credential"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

const uploads = 16

func (l *lab) put(name string, content []byte) {
	request, err := http.NewRequest(http.MethodPut, "https://"+storageAt+"/speed/"+name, bytes.NewReader(content))
	must(err)
	answer, err := l.client.Do(request)
	must(err)
	answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		must(fmt.Errorf("the storage refuses %s: %s", name, answer.Status))
	}
}

func (l *lab) uploadParts(check string) {
	if l.uploaded[check] {
		return
	}
	folder := filepath.Join(l.work, check, "node")
	files, err := filepath.Glob(filepath.Join(folder, "parts", "*", "*"))
	must(err)
	var group sync.WaitGroup
	places := make(chan struct{}, uploads)
	for _, file := range files {
		places <- struct{}{}
		group.Go(func() {
			content, err := os.ReadFile(file)
			must(err)
			l.put("node/"+check+strings.TrimPrefix(file, folder), content)
			<-places
		})
	}
	group.Wait()
	l.uploaded[check] = true
}

func (l *lab) publish(s setup, check string, state int) {
	if s.System == question.Node {
		l.uploadParts(check)
		l.put("node/"+check+"/"+bundle.RootName, l.root(check, state))
		return
	}
	for _, name := range s.Bundles {
		content, err := os.ReadFile(filepath.Join(l.work, check, "opa", fmt.Sprintf("%s.s%d.tar.gz", name, state)))
		if err == nil {
			l.put("opa/"+check+"/"+name+".tar.gz", content)
		}
	}
}

func (l *lab) root(check string, state int) []byte {
	raw, err := os.ReadFile(filepath.Join(l.work, check, "node", fmt.Sprintf("root-%d.json", state)))
	must(err)
	var root bundle.Root
	must(json.Unmarshal(raw, &root))
	key, valid := credential.ParseSigningKey(l.key("node-signing.key"))
	if !valid {
		must(fmt.Errorf("the signing key has a wrong form"))
	}
	root.Number = bundle.Number{Series: time.Now().Unix(), Count: 1}
	return bundle.SealBundle(root, key)
}
