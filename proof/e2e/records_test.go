package e2e

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

type mark string

const (
	required mark = "a value"
	optional mark = "maybe a value"

	recordTime = "2006-01-02T15:04:05.000Z"
)

var hiddenFacts = regexp.MustCompile(`(?:did not see the facts?|does not know the fact) (.+?)(?:, because|\.)`)

type asked struct {
	pass     string
	question object
	answer   lab.Answer
}

type changed struct {
	state      string
	credential string
	request    object
	answer     lab.Answer
}

func unlike(record, wanted object) []string {
	var problems []string
	for name, value := range wanted {
		got, there := record[name]
		if value == optional || there && (value == required || reflect.DeepEqual(got, value)) {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s is %v, wanted %v", name, got, value))
	}
	for name := range record {
		if _, known := wanted[name]; !known {
			problems = append(problems, "it must not have "+name)
		}
	}
	return problems
}

func (w *watcher) checkNodeRecords(l *lab.Lab, nodes ...*lab.Node) {
	w.t.Helper()
	recorded, others := map[string]object{}, map[string]int{}
	for _, n := range nodes {
		health, err := n.Health()
		if err != nil {
			w.t.Fatal(err)
		}
		beforeStop := len(l.Receiver.Records(n.Name))
		n.Stop()
		count := map[any]float64{}
		for i, record := range l.Receiver.Records(n.Name) {
			id := record["id"].(string)
			if i >= beforeStop && reflect.DeepEqual(recorded[id], record) {
				continue
			}
			w.checkTime(record)
			count[record["kind"]]++
			switch made, known := w.answered[id]; {
			case recorded[id] != nil:
				w.t.Errorf("the record %s is there two times", id)
			case known:
				w.checkQuestionRecord(l, record, made)
			case record["kind"] == "decision" || record["kind"] == "refusal":
				w.t.Errorf("no app got an answer for the record %v", record)
			default:
				others[nameOf(record["kind"], record["operation"], record["result"])]++
			}
			recorded[id] = record
		}
		counted := health.Metrics
		if counted["decisions"] != count["decision"] || counted["refused"] != count["refusal"] || counted["records_lost"] != 0.0 {
			w.t.Errorf("%s has the records %v, and its health check says %v", n.Name, count, counted)
		}
	}
	for id, made := range w.answered {
		if recorded[id] == nil {
			w.t.Errorf("no node has a record of %v, which got %s", made.question, made.answer.Body)
		}
	}
	if wanted := w.recordsOfLoads(); !maps.Equal(others, wanted) {
		w.t.Errorf("the nodes have the records %v about dumps and loads, wanted %v", others, wanted)
	}
}

func (w *watcher) checkTime(record object) {
	w.t.Helper()
	text, _ := record["time"].(string)
	if at, err := time.Parse(recordTime, text); err != nil || time.Since(at).Abs() > time.Hour {
		w.t.Errorf("the time of a record is wrong: %v", record)
	}
}

func nameOf(parts ...any) string {
	parts = slices.DeleteFunc(parts, func(part any) bool { return part == nil })
	return strings.TrimSuffix(fmt.Sprintln(parts...), "\n")
}

func (w *watcher) recordsOfLoads() map[string]int {
	wanted := map[string]int{}
	for _, row := range tableOf(w.t, "records.md", "| State code ends with | Record | `result` |") {
		name := strings.Replace(strings.Join(words(row[1]+row[2]), " "), " operation ", " ", 1)
		if count := w.states["p2pd-"+words(row[0])[0]]; count > 0 {
			wanted[name] += count
		}
	}
	return wanted
}

func (w *watcher) checkQuestionRecord(l *lab.Lab, record object, made asked) {
	w.t.Helper()
	host, _ := os.Hostname()
	body := fieldsOf(made.answer.Body)
	wanted := object{
		"kind": "refusal", "id": body["decision_id"], "time": required, "node": host, "duration_us": required, "bundle": required,
	}
	if made.answer.Status == 200 {
		wanted["kind"] = "decision"
	}
	if body["bundle"] != nil {
		wanted["bundle"] = body["bundle"]
	}
	row := w.rowOf("records.md", "| State code ends with | `result` | `app` |", made.answer.State)
	results, withApp, withQuestion, withVersion, withHidden, withLine := words(row[1]), row[2], row[3], row[4], row[5], row[6]
	wanted["result"] = results[0]
	if len(results) > 1 {
		wanted["result"] = "other_output"
		if output := made.answer.Output(); slices.Contains(results, output) {
			wanted["result"] = output
		}
	}
	if withApp == "yes" {
		wanted["app"] = l.OwnerOf(made.pass)
	}
	number, isNumber := made.question["version"].(float64)
	if strings.HasPrefix(withQuestion, "yes") {
		wanted["lock"], wanted["caller"], wanted["asked_current"] = made.question["lock"], made.question["caller"], !isNumber
	}
	if withVersion != "no" && isNumber {
		wanted["version"] = number
	} else if withVersion == "yes" {
		wanted["version"] = required
	}
	if hidden := hiddenIn(made.answer.Text("message")); len(hidden) > 0 {
		wanted["hidden_facts"] = hidden
	} else if withHidden == "if any" && made.answer.Status != 200 {
		wanted["hidden_facts"] = optional
	}
	if withLine == "yes" {
		wanted["line"] = required
	}
	if problems := unlike(record, wanted); len(problems) > 0 {
		w.t.Errorf("%v got %s, and its record %v is wrong: %q", made.question, made.answer.Body, record, problems)
	}
}

func hiddenIn(message string) []any {
	var names []any
	if match := hiddenFacts.FindStringSubmatch(message); match != nil {
		for name := range strings.SplitSeq(match[1], ", ") {
			names = append(names, name)
		}
	}
	return names
}

func (w *watcher) rowOf(document, header, state string) []string {
	w.t.Helper()
	_, short, _ := strings.Cut(state, "-")
	for _, row := range tableOf(w.t, document, header) {
		if slices.Contains(words(row[0]), short) {
			return row
		}
	}
	w.t.Fatalf("%s says nothing about the record of %s", document, state)
	return nil
}

func (w *watcher) rememberChange(params map[string]string, key string, call lab.Call, answer lab.Answer) {
	if w.kindOf(answer.State) == nil {
		return
	}
	request := object{}
	if body, isJSON := sentBody(call.Body); isJSON {
		raw, _ := json.Marshal(body)
		request = fieldsOf(raw)
	}
	for name, value := range params {
		request[name] = value
	}
	if version, err := strconv.ParseFloat(params["version"], 64); err == nil {
		request["version"] = version
	}
	if key != "" {
		request["metadata_key"], request["action"] = key, map[bool]string{true: "removed", false: "set"}[request["value"] == ""]
	}
	if request["replace_all"] == nil {
		request["replace_all"] = false
	}
	w.changes = append(w.changes, changed{answer.State, call.Credential, request, answer})
}

func (w *watcher) kindOf(state string) []string {
	_, short, _ := strings.Cut(state, "-")
	for _, row := range w.kinds {
		if slices.Contains(statesIn(row[2]), short) {
			return row
		}
	}
	return nil
}

func (w *watcher) checkChangeRecords(l *lab.Lab, m *lab.Manager) {
	w.t.Helper()
	health, err := m.Health()
	if err != nil {
		w.t.Fatal(err)
	}
	m.Restart()
	m.WaitHealth("healthy")
	var records [][]map[string]any
	lab.Until(patience, func() bool {
		records = changes(l, m)
		return len(records) >= len(w.changes)
	})
	if len(records) != len(w.changes) || health.Metrics["changes"] != float64(len(records)) {
		w.t.Fatalf("p2p-m accepted %d changes, its log of changes has %d, and its health check says %v", len(w.changes), len(records), health.Metrics["changes"])
	}
	for i, made := range w.changes {
		for _, record := range records[i] {
			w.checkTime(record)
			if problems := unlike(record, made.record(l, w.kindOf(made.state))); len(problems) > 0 {
				w.t.Errorf("%s of %v has the wrong record %v: %q", made.state, made.request, record, problems)
			}
		}
		if made.request["revision"] != nil && made.request["replace_all"] == false {
			w.checkKeys(made, records[i])
		}
	}
}

func changes(l *lab.Lab, m *lab.Manager) [][]map[string]any {
	var all [][]map[string]any
	at := map[any]int{}
	for _, record := range l.Receiver.Records(m.Name) {
		if record["credential"] == "host" {
			continue
		}
		number, known := at[record["id"]]
		if !known {
			number = len(all)
			at[record["id"]] = number
			all = append(all, nil)
		}
		if !slices.ContainsFunc(all[number], func(other map[string]any) bool { return reflect.DeepEqual(other, record) }) {
			all[number] = append(all[number], record)
		}
	}
	return all
}

func (c changed) record(l *lab.Lab, row []string) object {
	wanted := object{"kind": words(row[0])[0], "id": required, "time": required, "bundle": required, "credential": "none"}
	kinds := map[string]string{"p2p_as_": "app_secret", "p2p_dp_": "data_pass", "p2p_pp_": "publish_pass", "p2p_mk_": "master_key"}
	if c.credential != "" {
		wanted["credential"] = kinds[c.credential[:bodyAt]]
	}
	if app := l.OwnerOf(c.credential); app != "" {
		wanted["by_app"] = app
	}
	own, _, _ := strings.Cut(row[3], ". ")
	names := words(own)
	if wanted["kind"] == "data_changed" {
		names = []string{"lock", "version", "data_set", "replace_all"}
		for _, list := range []string{"added", "changed", "removed", "part", "parts"} {
			wanted[list] = optional
		}
	}
	answer := fieldsOf(c.answer.Body)
	if c.request["all_versions"] == true {
		c.request = maps.Clone(c.request)
		delete(c.request, "version")
	}
	for _, name := range names {
		wanted[name] = required
		if value, there := c.request[name]; there {
			wanted[name] = value
		} else if value, there := answer[name]; there {
			wanted[name] = value
		}
		if strings.Contains(own, "if there are any") && name != "app" {
			wanted[name] = optional
		}
	}
	return wanted
}

func (w *watcher) checkKeys(made changed, lines []map[string]any) {
	w.t.Helper()
	named := func(field string, records ...map[string]any) map[string]bool {
		keys := map[string]bool{}
		for _, record := range records {
			list, _ := record[field].([]any)
			for _, key := range list {
				if entry, isEntry := key.(map[string]any); isEntry {
					key = entry["key"]
				}
				keys[fmt.Sprint(key)] = true
			}
		}
		return keys
	}
	put, remove := named("added", lines...), named("removed", lines...)
	maps.Copy(put, named("changed", lines...))
	wantedRemove := named("remove", made.request)
	if made.state == "p2pm-000i-200-0b" {
		wantedRemove = map[string]bool{}
	}
	if !maps.Equal(put, named("put", made.request)) || !maps.Equal(remove, wantedRemove) {
		w.t.Errorf("the change %v has records with other keys: %v", made.request, lines)
	}
}

func fieldsOf(body []byte) object {
	var fields object
	json.Unmarshal(body, &fields)
	return fields
}
