package lab

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const longestCall = time.Minute

type Call struct {
	Method, Path string
	Credential   string
	Header       http.Header
	Query        url.Values
	Body         any
	Limit        time.Duration
}

type Form map[string]string

type Answer struct {
	Status int
	Header http.Header
	Body   []byte
	State  string
}

func (l *Lab) Do(address string, call Call) Answer {
	l.t.Helper()
	answer, err := l.Try(address, call)
	if err != nil {
		l.t.Fatalf("%s %s: %v", call.Method, call.Path, err)
	}
	return answer
}

func (l *Lab) Try(address string, call Call) (Answer, error) {
	content, kind := call.body()
	target := address + call.Path
	if len(call.Query) > 0 {
		target += "?" + call.Query.Encode()
	}
	ctx, stop := context.WithTimeout(context.Background(), cmp.Or(call.Limit, longestCall))
	defer stop()
	request, err := http.NewRequestWithContext(ctx, call.Method, target, content)
	if err != nil {
		return Answer{}, err
	}
	for name, values := range call.Header {
		request.Header[name] = values
	}
	if kind != "" && request.Header.Get("Content-Type") == "" {
		request.Header.Set("Content-Type", kind)
	}
	if call.Credential != "" {
		request.Header.Set("Authorization", "Bearer "+call.Credential)
	}
	reply, err := l.client.Do(request)
	if err != nil {
		return Answer{}, err
	}
	return l.read(address, call, reply)
}

func (l *Lab) read(address string, call Call, reply *http.Response) (Answer, error) {
	defer reply.Body.Close()
	body, err := io.ReadAll(reply.Body)
	if err != nil {
		return Answer{}, err
	}
	if reply.Close {
		reply.Header.Set("Connection", "close")
	}
	answer := Answer{Status: reply.StatusCode, Header: reply.Header, Body: body}
	answer.State = strings.TrimPrefix(answer.fullState(), Environment+"/p-")
	if l.Watch != nil {
		l.Watch(address, call, answer)
	}
	return answer, nil
}

func (c Call) body() (io.Reader, string) {
	switch body := c.Body.(type) {
	case nil:
		return nil, ""
	case string:
		return strings.NewReader(body), "application/json"
	case []byte:
		return bytes.NewReader(body), "application/json"
	case Form:
		var content bytes.Buffer
		writer := multipart.NewWriter(&content)
		for name, text := range body {
			writer.WriteField(name, text)
		}
		writer.Close()
		return &content, writer.FormDataContentType()
	default:
		content, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		return bytes.NewReader(content), "application/json"
	}
}

func (a Answer) fullState() string {
	if state := a.Header.Get("P2p-State"); state != "" {
		return state
	}
	var named struct {
		State string `json:"state"`
	}
	json.Unmarshal(a.Body, &named)
	return named.State
}

func (a Answer) Read(target any) {
	if err := json.Unmarshal(a.Body, target); err != nil {
		panic(err)
	}
}

func (a Answer) Text(field string) string {
	var fields map[string]any
	json.Unmarshal(a.Body, &fields)
	text, _ := fields[field].(string)
	return text
}

func (a Answer) Output() string {
	var answer struct {
		Output json.RawMessage `json:"output"`
	}
	json.Unmarshal(a.Body, &answer)
	return string(answer.Output)
}
