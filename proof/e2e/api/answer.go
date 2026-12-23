package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strings"
)

const stateHeader = "P2p-State"

var alwaysAllowed = []string{"Connection", "Content-Length", "Content-Type", "Date", "Server"}

func (f *File) CheckAnswer(o *Operation, status int, header http.Header, body []byte) (state string, problems []string) {
	response := o.response(status)
	if response == nil {
		return "", []string{fmt.Sprintf("the API file has no status %d for this operation", status)}
	}
	contents := response["content"].(object)
	kind := slices.Collect(maps.Keys(contents))[0]
	content := contents[kind].(object)
	problems = f.checkHeaders(o, status, kind, header)
	var fields object
	if kind == "application/json" {
		value, err := readJSON(body)
		if err != nil {
			return "", append(problems, err.Error())
		}
		problems = append(problems, f.check("body", content["schema"].(object), value)...)
		fields, _ = value.(object)
	}
	if len(o.States) == 0 {
		return "", problems
	}
	state, _ = fields["state"].(string)
	if _, inHeader := declaredHeaders(response)[stateHeader]; inHeader {
		state = header.Get(stateHeader)
	}
	_, short, found := strings.Cut(state, "/p-")
	if !found || !slices.Contains(o.States, short) || !strings.Contains(short, fmt.Sprintf("-%d-", status)) {
		return short, append(problems, fmt.Sprintf("the API file has no state %q with the status %d for this operation", state, status))
	}
	if status >= 400 {
		problems = append(problems, sameFieldsAsExample(content, short, fields)...)
	}
	return short, problems
}

func (f *File) CheckRequest(o *Operation, body any) []string {
	contents, _ := o.request["content"].(object)
	for _, content := range contents {
		return f.check("request", content.(object)["schema"].(object), body)
	}
	return nil
}

func ReadJSON(body []byte) (any, error) { return readJSON(body) }

func readJSON(body []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("the body is no JSON: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("the body has something behind its JSON")
	}
	return value, nil
}

func (f *File) checkHeaders(o *Operation, status int, kind string, header http.Header) []string {
	var problems []string
	response := o.response(status)
	if got, _, _ := mime.ParseMediaType(header.Get("Content-Type")); got != kind {
		problems = append(problems, fmt.Sprintf("the Content-Type is %q, and the API file has %q", header.Get("Content-Type"), kind))
	}
	declared := declaredHeaders(response)
	for name, described := range declared {
		values := header.Values(name)
		if len(values) != 1 {
			problems = append(problems, fmt.Sprintf("the header %s is there %d times", name, len(values)))
			continue
		}
		problems = append(problems, f.check(name, described.(object)["schema"].(object), values[0])...)
	}
	allowed := slices.Clone(alwaysAllowed)
	for name := range declared {
		allowed = append(allowed, canonical(name))
	}
	if status == http.StatusUnauthorized {
		allowed = append(allowed, "Www-Authenticate")
		if header.Get("Www-Authenticate") != "Bearer" {
			problems = append(problems, fmt.Sprintf("a 401 needs WWW-Authenticate: Bearer, and has %v", header))
		}
	}
	proven := !o.open && status != http.StatusUnauthorized && status != http.StatusServiceUnavailable
	if !proven && header.Get("Connection") != "close" {
		problems = append(problems, fmt.Sprintf("the answer %d to a client without a proven credential does not close the connection", status))
	}
	if isHealth(response) {
		allowed = append(allowed, "Cache-Control")
		if header.Get("Cache-Control") != "no-store" {
			problems = append(problems, "a health answer needs Cache-Control: no-store")
		}
	}
	for name := range header {
		if !slices.Contains(allowed, name) {
			problems = append(problems, "the API file does not name the header "+name)
		}
	}
	return problems
}

func isHealth(response object) bool {
	content, _ := response["content"].(object)["application/json"].(object)
	schema, _ := content["schema"].(object)
	return schema["$ref"] == "#/components/schemas/Health"
}

func sameFieldsAsExample(content object, state string, fields object) []string {
	example, there := content["examples"].(object)["case_"+state[len(state)-2:]].(object)
	if !there {
		return []string{"the API file has no example of " + state}
	}
	want := slices.Sorted(maps.Keys(example["value"].(object)))
	got := slices.Sorted(maps.Keys(fields))
	if !slices.Equal(want, got) {
		return []string{fmt.Sprintf("the fields are %v, and the example of %s has %v", got, state, want)}
	}
	return nil
}
