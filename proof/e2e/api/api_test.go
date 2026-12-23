package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const contracts = "../../../specs/001-p2p-authorization/contracts/"

func read(t *testing.T, name string) *File {
	t.Helper()
	file, err := Read(contracts + name)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestEveryExampleFits(t *testing.T) {
	for _, name := range []string{"p2p-d.openapi.yml", "p2p-m.openapi.yml"} {
		file := read(t, name)
		for _, operation := range file.Operations {
			for status, response := range operation.responses {
				content, isJSON := response.(object)["content"].(object)["application/json"].(object)
				if !isJSON {
					continue
				}
				for example, written := range content["examples"].(object) {
					raw, _ := json.Marshal(written.(object)["value"])
					value, _ := readJSON(raw)
					if problems := file.check("body", content["schema"].(object), value); len(problems) > 0 {
						t.Errorf("%s, %s, %s: %v", operation.ID, status, example, problems)
					}
				}
			}
		}
	}
}

func header(more ...string) http.Header {
	h := http.Header{"Content-Type": {"application/json"}}
	for i := 0; i < len(more); i += 2 {
		h.Set(more[i], more[i+1])
	}
	return h
}

func TestWrongAnswersAreFound(t *testing.T) {
	file := read(t, "p2p-d.openapi.yml")
	ask := file.Find("POST", "/v1/decisions")
	right := object{
		"output": true, "lock": "lock_b7", "version": 1, "bundle": "1-1", "decision_id": "dec_1", "message": "Yes.",
		"state": "dev/p-p2pd-0001-200-01",
	}
	check := func(status int, h http.Header, change func(object)) string {
		body := maps.Clone(right)
		change(body)
		raw, _ := json.Marshal(body)
		_, problems := file.CheckAnswer(ask, status, h, raw)
		return strings.Join(problems, "\n")
	}
	if problems := check(200, header(), func(object) {}); problems != "" {
		t.Fatalf("a right answer has problems: %s", problems)
	}
	refusal := func(state string, more ...string) func(object) {
		return func(body object) {
			clear(body)
			body["message"], body["state"] = "No.", "dev/p-p2pd-0001-"+state
			for _, name := range more {
				body[name] = "dec_1"
			}
		}
	}
	if problems := check(400, header(), refusal("400-00", "decision_id")); problems != "" {
		t.Fatalf("a right refusal has problems: %s", problems)
	}
	for name, c := range map[string]struct {
		status int
		header http.Header
		change func(object)
		want   string
	}{
		"one field more":           {200, header(), func(b object) { b["error"] = "x" }, "the field error is unknown"},
		"one field less":           {200, header(), func(b object) { delete(b, "bundle") }, "the field bundle is missing"},
		"a number as text":         {200, header(), func(b object) { b["version"] = "1" }, "is no integer"},
		"version zero":             {200, header(), func(b object) { b["version"] = 0 }, "outside of its limits"},
		"a wrong ID":               {200, header(), func(b object) { b["lock"] = "LOCK" }, "does not fit"},
		"an unknown case":          {200, header(), func(b object) { b["state"] = "dev/p-p2pd-0001-200-02" }, "no state"},
		"another operation":        {200, header(), func(b object) { b["state"] = "dev/p-p2pd-0002-200-01" }, "no state"},
		"an unknown status":        {201, header(), func(object) {}, "no status 201"},
		"another content type":     {200, http.Header{"Content-Type": {"text/html"}}, func(object) {}, "Content-Type"},
		"a header more":            {200, header("P2p-State", "x"), func(object) {}, "does not name the header P2p-State"},
		"a refusal without ID":     {400, header(), refusal("400-00"), "the fields are"},
		"a refusal with a bundle":  {400, header(), refusal("400-00", "decision_id", "bundle"), "the fields are"},
		"a 401 without its header": {401, header(), refusal("401-02", "decision_id"), "WWW-Authenticate"},
	} {
		if problems := check(c.status, c.header, c.change); !strings.Contains(problems, c.want) {
			t.Errorf("%s: %q, wanted %q", name, problems, c.want)
		}
	}
}

func TestFormOfAPolicy(t *testing.T) {
	file := read(t, "p2p-m.openapi.yml")
	publish := file.Find("POST", "/v1/locks/lock_1/policy")
	for _, c := range []struct {
		names string
		right bool
	}{
		{"description file contract", true}, {"description built_in", true}, {"description", false},
		{"description file", false}, {"description file contract built_in", false}, {"file contract", false},
	} {
		body := object{}
		for name := range strings.FieldsSeq(c.names) {
			body[name] = map[string]any{"description": "x", "file": "x", "contract": object{}, "built_in": "caller_listed/1"}[name]
		}
		if problems := file.CheckRequest(publish, body); (len(problems) == 0) != c.right {
			t.Errorf("%s: %v", c.names, problems)
		}
	}
}

func TestStates(t *testing.T) {
	ask := read(t, "p2p-d.openapi.yml").Find("POST", "/v1/decisions")
	if len(ask.States) != 14 || !slices.Contains(ask.States, "p2pd-0001-404-0d") {
		t.Errorf("ask has the states %v", ask.States)
	}
	if got := ask.StateOf("node_overloaded"); got != "0001-429-0b" {
		t.Errorf("the state is %s", got)
	}
}

func TestMessages(t *testing.T) {
	ask := read(t, "p2p-d.openapi.yml").Find("POST", "/v1/decisions")
	for message, right := range map[string]bool{
		"App app_1 cannot use this lock.": true, "App app_1 can use this lock.": false, "The app pass is not valid.": false,
		"App app_1 cannot use this lock. Ask its owner.": true, "": false,
	} {
		if ask.Says("p2pd-0001-403-03", nil, message) != right {
			t.Errorf("%q: wanted %v", message, right)
		}
	}
}
