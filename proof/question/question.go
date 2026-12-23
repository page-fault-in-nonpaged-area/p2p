package question

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Question struct {
	App     string            `json:"app"`
	Lock    string            `json:"lock"`
	Version int               `json:"version,omitempty"`
	Caller  string            `json:"caller"`
	Facts   map[string]string `json:"facts"`
	Allow   bool              `json:"allow"`
}

type App struct {
	App    string `json:"app"`
	Pass   string `json:"pass"`
	Digest string `json:"digest"`
}

type Form struct {
	System       string `json:"system"`
	Path         string `json:"path"`
	LockInInput  bool   `json:"lock_in_input"`
	PassInHeader bool   `json:"pass_in_header"`
	Lock         string `json:"lock"`
}

type Call struct {
	Path string
	Pass string
	Body []byte
	Want string
}

const (
	Node          = "node"
	OPA           = "opa"
	Empty         = "empty"
	EmptyAnswer   = `{"decision_id":"none","result":true}`
	nodePath      = "/v1/decisions"
	nodeAnswer    = `{"output":%t,"lock":%q,"version":%d,"bundle":"*","decision_id":"*","message":"The policy gave an output.","state":"dev/p-p2pd-0001-200-01"}`
	opaAnswer     = `{"decision_id":"*","result":%t}`
	QuestionsFile = "questions.jsonl"
	RefusedFile   = "refused.jsonl"
	CanaryFile    = "canary.jsonl"
	appsFile      = "apps.json"
)

func (f Form) Call(q Question, pass string) Call {
	q.Lock, q.Version = cmp.Or(f.Lock, q.Lock), cmp.Or(q.Version, 1)
	if f.System == Node {
		body := written(map[string]any{"lock": q.Lock, "version": q.Version, "caller": q.Caller, "facts": q.Facts})
		return Call{Path: nodePath, Pass: pass, Body: body, Want: fmt.Sprintf(nodeAnswer, q.Allow, q.Lock, q.Version)}
	}
	if q.Version > 1 {
		q.Lock = fmt.Sprintf("%s_v%d", q.Lock, q.Version)
	}
	input := map[string]string{"app": q.App, "caller": q.Caller}
	for name, value := range q.Facts {
		input[name] = value
	}
	if f.LockInInput {
		input["lock"] = q.Lock
	}
	call := Call{Path: strings.ReplaceAll(f.Path, "{lock}", q.Lock), Want: fmt.Sprintf(opaAnswer, q.Allow)}
	if f.System == Empty {
		call.Want = fmt.Sprintf(opaAnswer, true)
	}
	if f.PassInHeader {
		call.Pass = pass
	} else {
		input["pass"] = pass
	}
	call.Body = written(map[string]any{"input": input})
	return call
}

func (c Call) Wire() []byte {
	proof := ""
	if c.Pass != "" {
		proof = "Authorization: Bearer " + c.Pass + "\r\n"
	}
	return fmt.Appendf(nil, "POST %s HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\n%sContent-Length: %d\r\n\r\n%s", c.Path, proof, len(c.Body), c.Body)
}

func Matches(body []byte, want []string) (id []byte, matches bool) {
	rest := bytes.TrimSuffix(body, []byte("\n"))
	for i, literal := range want {
		if len(rest) < len(literal) || string(rest[:len(literal)]) != literal {
			return nil, false
		}
		rest = rest[len(literal):]
		if i == len(want)-1 {
			break
		}
		end := bytes.IndexByte(rest, '"')
		if end <= 0 {
			return nil, false
		}
		id, rest = rest[:end], rest[end:]
	}
	return id, len(rest) == 0
}

func written(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

func Write(folder, file string, questions []Question) error {
	var text bytes.Buffer
	for _, q := range questions {
		text.Write(written(q))
		text.WriteByte('\n')
	}
	return os.WriteFile(filepath.Join(folder, file), text.Bytes(), 0o644)
}

func Read(folder, file string) ([]Question, error) {
	source, err := os.Open(filepath.Join(folder, file))
	if err != nil {
		return nil, err
	}
	defer source.Close()
	var questions []Question
	decoder := json.NewDecoder(bufio.NewReader(source))
	for {
		var q Question
		if err := decoder.Decode(&q); err == io.EOF {
			return questions, nil
		} else if err != nil {
			return nil, err
		}
		questions = append(questions, q)
	}
}

func WriteApps(folder string, apps []App) error {
	return os.WriteFile(filepath.Join(folder, appsFile), written(apps), 0o600)
}

func ReadPasses(folder string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(folder, appsFile))
	if err != nil {
		return nil, err
	}
	var apps []App
	if err := json.Unmarshal(raw, &apps); err != nil {
		return nil, err
	}
	passes := map[string]string{}
	for _, app := range apps {
		passes[app.App] = app.Pass
	}
	return passes, nil
}
