package api

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type File struct {
	Operations []*Operation

	schemas object
}

type Operation struct {
	ID, Method, Path string
	States           []string
	Causes           map[string]string

	open      bool
	messages  map[string][]string
	request   object
	responses object
}

var (
	stateCode = regexp.MustCompile("`dev/p-(p2p[dm]-[0-9a-z]{4}-([0-9]{3}-[0-9a-z]{2}))`: ")
	methods   = []string{"get", "put", "post", "patch", "delete"}
)

func Read(path string) (*File, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var document object
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, err
	}
	f := &File{schemas: document["components"].(object)["schemas"].(object)}
	var problems []string
	for name, schema := range f.schemas {
		problems = append(problems, f.unknownWords(name, schema.(object))...)
	}
	for path, methodsOfPath := range document["paths"].(object) {
		for _, method := range methods {
			if described, there := methodsOfPath.(object)[method].(object); there {
				operation := newOperation(strings.ToUpper(method), path, described)
				f.Operations = append(f.Operations, operation)
				problems = append(problems, operation.inconsistent()...)
			}
		}
	}
	slices.SortFunc(f.Operations, func(a, b *Operation) int { return strings.Compare(a.key(), b.key()) })
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %s", path, strings.Join(problems, "\n"))
	}
	return f, nil
}

func newOperation(method, path string, described object) *Operation {
	o := &Operation{ID: described["operationId"].(string), Method: method, Path: path, Causes: map[string]string{}, messages: map[string][]string{}}
	o.responses = described["responses"].(object)
	o.request, _ = described["requestBody"].(object)
	asked, limited := described["security"].([]any)
	o.open = limited && len(asked) == 0
	for _, found := range stateCode.FindAllStringSubmatch(described["description"].(string), -1) {
		o.States = append(o.States, found[1])
	}
	for _, response := range o.responses {
		contents, _ := response.(object)["content"].(object)
		content, _ := contents["application/json"].(object)
		examples, _ := content["examples"].(object)
		for _, example := range examples {
			fields, _ := example.(object)["value"].(object)
			state, _ := fields["state"].(string)
			message, _ := fields["message"].(string)
			_, short, _ := strings.Cut(state, "/p-")
			o.messages[short] = append(o.messages[short], message)
		}
	}
	causes, _ := described["x-causes"].(object)
	for state, cause := range causes {
		o.Causes[state] = cause.(string)
	}
	return o
}

func (o *Operation) inconsistent() []string {
	var problems []string
	refusals := 0
	for _, state := range o.States {
		status := state[len("p2pd-0001-") : len("p2pd-0001-")+3]
		if _, described := o.responses[status]; !described {
			problems = append(problems, o.ID+": no response has the status of "+state)
		}
		if status >= "400" {
			refusals++
			if _, there := o.Causes[state[len("p2pd-0001-"):]]; !there {
				problems = append(problems, o.ID+": no cause of "+state)
			}
		}
	}
	if refusals != len(o.Causes) {
		problems = append(problems, o.ID+": x-causes has other states than the text")
	}
	return problems
}

func (o *Operation) key() string {
	if len(o.States) == 0 {
		return ""
	}
	return o.States[0]
}

func (o *Operation) StateOf(cause string) string {
	for _, state := range o.States {
		_, short, _ := strings.Cut(state, "-")
		if o.Causes[short[len("0001-"):]] == cause {
			return short
		}
	}
	return ""
}

func (f *File) Find(method, path string) *Operation {
	for _, operation := range f.Operations {
		if operation.Method == method && samePath(operation.Path, path) {
			return operation
		}
	}
	return nil
}

func (o *Operation) Params(path string) map[string]string {
	params := map[string]string{}
	given := strings.Split(path, "/")
	for i, part := range strings.Split(o.Path, "/") {
		if name, isParam := strings.CutPrefix(part, "{"); isParam {
			params[strings.TrimSuffix(name, "}")] = given[i]
		}
	}
	return params
}

func samePath(form, path string) bool {
	parts, given := strings.Split(form, "/"), strings.Split(path, "/")
	if len(parts) != len(given) {
		return false
	}
	for i, part := range parts {
		if part != given[i] && !strings.HasPrefix(part, "{") {
			return false
		}
	}
	return true
}

func (o *Operation) response(status int) object {
	response, _ := o.responses[fmt.Sprint(status)].(object)
	return response
}

func declaredHeaders(response object) object {
	headers, _ := response["headers"].(object)
	return headers
}

func canonical(name string) string { return http.CanonicalHeaderKey(name) }
