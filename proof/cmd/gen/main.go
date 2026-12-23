package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

type workload struct {
	apps      []question.App
	document  func(state int) bundle.Document
	states    int
	questions []question.Question
	refused   []question.Question
	canary    []question.Question
	bundles   []opaBundle
}

type maker struct {
	folder string
	opa    string
	keys   string
}

var workloads = map[string]func() workload{
	"entries-100k": func() workload { return calendar{organizations: 100, states: 1}.workload() },
	"entries-1m":   func() workload { return calendar{organizations: 1000, states: 1}.workload() },
	"change-one":   func() workload { return calendar{organizations: 100, states: states}.workload() },
	"change-all":   func() workload { return calendar{organizations: 100, states: states, all: true}.workload() },
	"locks-10k":    locks,
	"rules":        rules,
	"memory":       memory,
}

const states = 4

func main() {
	out := flag.String("out", "work", "the folder for everything")
	opa := flag.String("opa", "bin/opa", "the program that builds the bundles of OPA")
	flag.Parse()
	keys := filepath.Join(*out, "keys")
	if _, err := os.Stat(keys); err != nil {
		makeKeys(keys)
	}
	for _, name := range flag.Args() {
		build, known := workloads[name]
		if !known {
			log.Fatal("unknown workload ", name)
		}
		folder := filepath.Join(*out, name)
		check(os.RemoveAll(folder))
		check(os.MkdirAll(folder, 0o755))
		content := build()
		check(question.Write(folder, question.QuestionsFile, content.questions))
		check(question.Write(folder, question.RefusedFile, content.refused))
		check(question.Write(folder, question.CanaryFile, content.canary))
		check(question.WriteApps(folder, content.apps))
		m := maker{folder: folder, opa: *opa, keys: keys}
		m.node(content)
		for _, made := range content.bundles {
			m.build(made)
		}
		allowed := 0
		for _, q := range content.questions {
			if q.Allow {
				allowed++
			}
		}
		log.Printf("%s: %d questions, %d of them allowed", name, len(content.questions), allowed)
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
