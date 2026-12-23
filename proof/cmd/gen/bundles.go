package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
)

type object = map[string]any

type opaBundle struct {
	name        string
	state       int
	roots       []string
	policies    map[string]string
	data        func() object
	entrypoints []string
}

const installation = "installation_speed"

func (m maker) node(content workload) {
	parts := filepath.Join(m.folder, "node")
	for state := range content.states {
		number := bundle.Number{Series: 1, Count: 1}
		root, files, problems := bundle.FromDocument(content.document(state), number, time.Now())
		if len(problems) > 0 {
			log.Fatal(problems)
		}
		root.Installation = installation
		for digest, file := range files {
			put(filepath.Join(parts, digest.Path()), file)
		}
		put(filepath.Join(parts, fmt.Sprintf("root-%d.json", state)), written(root))
	}
}

func (m maker) build(b opaBundle) {
	name := fmt.Sprintf("%s.s%d", b.name, b.state)
	source := filepath.Join(m.folder, "opa-source", name)
	put(filepath.Join(source, ".manifest"), written(object{"revision": name, "roots": b.roots}))
	for file, text := range b.policies {
		put(filepath.Join(source, file), []byte(text))
	}
	if b.data != nil {
		put(filepath.Join(source, "data.json"), written(b.data()))
	}
	m.pack(source, name)
	if len(b.entrypoints) > 0 {
		optimized := []string{"--optimize=1"}
		for _, entrypoint := range b.entrypoints {
			optimized = append(optimized, "--entrypoint="+entrypoint)
		}
		m.pack(source, fmt.Sprintf("%s-o1.s%d", b.name, b.state), optimized...)
	}
}

func (m maker) pack(source, name string, options ...string) {
	target := filepath.Join(m.folder, "opa", name+".tar.gz")
	check(os.MkdirAll(filepath.Dir(target), 0o755))
	arguments := append([]string{"build", "--bundle", source, "--output", target,
		"--signing-alg", "ES256", "--signing-key", filepath.Join(m.keys, "opa-signing.key")}, options...)
	if out, err := exec.Command(m.opa, arguments...).CombinedOutput(); err != nil {
		log.Fatalf("opa build %s: %v\n%.2000s", name, err, out)
	}
}

func put(path string, content []byte) {
	check(os.MkdirAll(filepath.Dir(path), 0o755))
	check(os.WriteFile(path, content, 0o644))
}

func written(value any) []byte {
	raw, err := json.Marshal(value)
	check(err)
	return raw
}
