package e2e

import (
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/e2e/api"
	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	contracts   = "../../specs/001-p2p-authorization/contracts/"
	nodesFollow = " Nodes follow with the next bundle release."
)

func TestMain(m *testing.M) { os.Exit(lab.Main(m)) }

type watcher struct {
	t        testing.TB
	node     *api.File
	manager  *api.File
	mutex    sync.Mutex
	states   map[string]int
	answered map[string]asked
	kinds    [][]string
	messages []string
	changes  []changed
	calls    []string
}

func watch(t testing.TB, l *lab.Lab) *watcher {
	t.Helper()
	w := &watcher{t: t, states: map[string]int{}, answered: map[string]asked{}}
	w.kinds = tableOf(t, "records.md", "| `kind` | Operation | Case | Own fields |")
	w.node, w.manager = readAPI(t, "p2p-d.openapi.yml"), readAPI(t, "p2p-m.openapi.yml")
	w.messages = []string{"p2p-m does not know this lock.", "The node uses the new bundle, but failed to save it."}
	for _, row := range tableOf(t, "credentials.md", "| Service | Case | `message` |") {
		w.messages = append(w.messages, words(row[2])...)
	}
	l.Watch = w.see
	return w
}

func readAPI(t testing.TB, name string) *api.File {
	t.Helper()
	file, err := api.Read(contracts + name)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func newLab(t testing.TB) (*lab.Lab, *watcher) {
	t.Helper()
	l := lab.New(t)
	return l, watch(t, l)
}

func (w *watcher) see(address string, call lab.Call, answer lab.Answer) {
	path, query, _ := strings.Cut(call.Path, "?")
	file, operation := w.find(call.Method, path, answer.Body)
	if operation == nil || !strings.HasPrefix(address, "https://") {
		return
	}
	state, problems := file.CheckAnswer(operation, answer.Status, answer.Header, answer.Body)
	if body, isJSON := sentBody(call.Body); isJSON && answer.Status < 300 {
		problems = append(problems, file.CheckRequest(operation, body)...)
	}
	if message := answer.Text("message"); message != "" && answer.Status != 400 && answer.Status != 422 && !operation.Says(state, w.messages, message) {
		problems = append(problems, "the message fits no example of "+state)
	}
	if file == w.manager && answer.Status < 300 && answer.Text("message") != "" && !operation.EndsLikeAnExample(state, nodesFollow, answer.Text("message")) {
		problems = append(problems, "the message says something else about the nodes than the example of "+state)
	}
	for _, problem := range problems {
		w.t.Errorf("%s gives %d: %s\n%.600s", operation.ID, answer.Status, problem, answer.Body)
	}
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.states[state]++
	w.calls = append(w.calls, call.Method+" "+path)
	if operation.ID == "ask" {
		question, _ := sentBody(call.Body)
		raw, _ := json.Marshal(question)
		w.answered[answer.Text("decision_id")] = asked{call.Credential, fieldsOf(raw), answer}
	}
	if file == w.manager {
		parameters, _ := url.ParseQuery(query)
		w.rememberChange(operation.Params(path), parameters.Get("key"), call, answer)
	}
}

func (w *watcher) find(method, path string, body []byte) (*api.File, *api.Operation) {
	ofNode := w.node.Find(method, path)
	if ofNode == nil || path == "/health" && !strings.Contains(string(body), "pulls_from_storage") {
		return w.manager, w.manager.Find(method, path)
	}
	return w.node, ofNode
}

func sentBody(body any) (any, bool) {
	switch body := body.(type) {
	case nil:
		return nil, false
	case lab.Form:
		fields := map[string]any{}
		for name, text := range body {
			fields[name] = text
		}
		if contract, there := body["contract"]; there {
			fields["contract"], _ = api.ReadJSON([]byte(contract))
		}
		if flag, there := body["copy_data"]; there {
			fields["copy_data"] = flag == "true"
		}
		return fields, true
	case string:
		return sentBody([]byte(body))
	case []byte:
		value, err := api.ReadJSON(body)
		return value, err == nil
	default:
		raw, _ := json.Marshal(body)
		value, err := api.ReadJSON(raw)
		return value, err == nil
	}
}

func (w *watcher) reached() []string {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	return slices.Collect(maps.Keys(w.states))
}

func (w *watcher) takeCalls() []string {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	calls := w.calls
	w.calls = nil
	return calls
}
