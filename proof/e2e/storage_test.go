package e2e

import (
	"bytes"
	"cmp"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.yaml.in/yaml/v4"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

const (
	rootLimit      = 5 * time.Second
	fileLimit      = 60 * time.Second
	connectLimit   = 10 * time.Second
	sameTime       = 64
	oneWriteEach   = 1100 * time.Millisecond
	pauseAfter429  = time.Second
	sendsOfRoot    = 3
	sendsOfFile    = 5
	writers        = 10
	manyFiles      = 200
	fileSize       = 100_000
	largeFileSize  = 8_000_000
	listedObjects  = 1100
	manyEntries    = 100_000
	removeRounds   = 5
	groupOfPlace   = "bundle"
	settingsLimit  = 64 << 10
	accountLength  = 16
	wrongClock     = time.Hour
	shortAsk       = 20 * time.Millisecond
	lookForRemoval = 10 * time.Second
	refusedCode    = 4

	codeOfWrongClock = "RequestTimeTooSkewed"
)

const (
	written    = "200"
	noContent  = "204"
	same       = "304"
	keyRefused = "401 or 403"
	noObject   = "404 NoSuchKey"
	conflict   = "409"
	tooMany    = "429"
	refused    = "another refusal"
	unclear    = "no clear answer"
)

const testServer = "the test server versitygw, and no real storage"

const settingsOfPlace = "It takes only endpoint, region, bucket, and credentials_file, each one time, and no folder."

var (
	storageFile = flag.String("storage", "", "run TestStorage against the place in this file, and not against the storage of the lab")

	formsOfPlace = []struct {
		name, wanted string
		form         *regexp.Regexp
	}{
		{"endpoint", "https:// and the name of a host, without a path and without a slash at its end", regexp.MustCompile(`^https://[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*(:[0-9]{1,5})?$`)},
		{"region", "a name such as eu-central-1, or auto for R2", regexp.MustCompile(`^[a-z0-9-]{1,64}$`)},
		{"bucket", "the name of a bucket", regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)},
		{"credentials_file", "a path that begins with /", regexp.MustCompile(`^/.+$`)},
	}
	visible     = regexp.MustCompile(`^[!-~]+$`)
	readable    = regexp.MustCompile(`^[A-Za-z0-9.]{1,64}$`)
	errForeign  = errors.New("the list has an object that does not belong into it")
	errBadPages = errors.New("the pages of the list do not fit together")
)

type place struct {
	settings map[string]string
	key      aws.Credentials
}

func readPlace(path string) (place, []string) {
	if !filepath.IsAbs(path) {
		return place{}, []string{"The path after -storage must begin with /."}
	}
	groups := map[string]map[string]string{}
	if problem := readSettings(path, &groups); problem != "" {
		return place{}, []string{"The file after -storage " + problem}
	}
	settings := groups[groupOfPlace]
	switch {
	case len(settings) == 0:
		return place{}, []string{"The group bundle is missing in the file after -storage."}
	case len(groups) > 1:
		return place{}, []string{"The file after -storage takes only the group bundle."}
	}
	var mistakes []string
	known := 0
	for _, setting := range formsOfPlace {
		value, there := settings[setting.name]
		if there {
			known++
		}
		switch {
		case value == "":
			mistakes = append(mistakes, "bundle."+setting.name+" is missing.")
		case !setting.form.MatchString(value):
			mistakes = append(mistakes, "bundle."+setting.name+" must be "+setting.wanted+".")
		}
	}
	if len(settings) > known {
		mistakes = append(mistakes, "bundle has a setting that does not belong here. "+settingsOfPlace)
	}
	if len(mistakes) > 0 {
		return place{}, mistakes
	}
	key, problem := readKey(settings["credentials_file"])
	if problem != "" {
		return place{}, []string{"The file of bundle.credentials_file " + problem}
	}
	return place{settings, key}, nil
}

func readKey(path string) (aws.Credentials, string) {
	const wanted = "needs access_key_id and secret_access_key, and takes only session_token beside them."
	fields := map[string]string{}
	if problem := readSettings(path, &fields); problem != "" {
		return aws.Credentials{}, problem
	}
	key := aws.Credentials{AccessKeyID: fields["access_key_id"], SecretAccessKey: fields["secret_access_key"], SessionToken: fields["session_token"]}
	token, withToken := fields["session_token"]
	count := 2
	if withToken {
		count = 3
	}
	switch {
	case len(fields) != count || key.AccessKeyID == "" || key.SecretAccessKey == "" || withToken && token == "":
		return key, wanted
	case !visible.MatchString(key.AccessKeyID + key.SecretAccessKey + token):
		return key, "has a value with a space or a character that is not visible ASCII."
	}
	return key, ""
}

func readSettings(path string, target any) string {
	content, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "does not exist."
	case err != nil:
		return "cannot be read."
	case len(content) > settingsLimit:
		return "has more than 64 KiB."
	case yaml.Load(content, target) != nil:
		return "is not YAML of the form that proof/README.md shows."
	}
	return ""
}

func (p place) forPrograms(folder string) lab.Settings {
	settings := lab.Settings{"folder": folder}
	for name, value := range p.settings {
		settings[name] = value
	}
	return settings
}

func (p place) kind() string {
	switch host := p.host(); {
	case strings.HasSuffix(host, ".r2.cloudflarestorage.com"):
		return "Cloudflare R2"
	case strings.HasSuffix(host, ".amazonaws.com"):
		return "Amazon S3"
	}
	return "another storage"
}

func (p place) host() string {
	address, _ := url.Parse(p.settings["endpoint"])
	return address.Hostname()
}

func (p place) secrets() []string {
	endpoint := p.settings["endpoint"]
	words := []string{endpoint, strings.TrimPrefix(endpoint, "https://"), p.host(), p.settings["bucket"], p.key.AccessKeyID, p.key.SecretAccessKey, p.key.SessionToken}
	for label := range strings.SplitSeq(p.host(), ".") {
		if len(label) >= accountLength {
			words = append(words, label)
		}
	}
	return words
}

func hiding(folder string, places ...place) *strings.Replacer {
	var words []string
	for _, p := range places {
		for _, word := range p.secrets() {
			words = append(words, word, url.QueryEscape(word))
		}
	}
	slices.SortFunc(words, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	pairs := []string{folder, folder}
	for _, word := range slices.Compact(words) {
		if word != "" {
			pairs = append(pairs, word, "(hidden)")
		}
	}
	return strings.NewReplacer(pairs...)
}

type quiet struct {
	testing.TB
	words *strings.Replacer
}

func (q *quiet) line(arguments []any) string {
	return q.words.Replace(strings.TrimSuffix(fmt.Sprintln(arguments...), "\n"))
}

func (q *quiet) form(format string, arguments []any) string {
	return q.words.Replace(fmt.Sprintf(format, arguments...))
}

func (q *quiet) Log(arguments ...any)   { q.TB.Helper(); q.TB.Log(q.line(arguments)) }
func (q *quiet) Error(arguments ...any) { q.TB.Helper(); q.TB.Error(q.line(arguments)) }
func (q *quiet) Fatal(arguments ...any) { q.TB.Helper(); q.TB.Fatal(q.line(arguments)) }
func (q *quiet) Skip(arguments ...any)  { q.TB.Helper(); q.TB.Skip(q.line(arguments)) }

func (q *quiet) Logf(format string, arguments ...any) {
	q.TB.Helper()
	q.TB.Log(q.form(format, arguments))
}

func (q *quiet) Errorf(format string, arguments ...any) {
	q.TB.Helper()
	q.TB.Error(q.form(format, arguments))
}

func (q *quiet) Fatalf(format string, arguments ...any) {
	q.TB.Helper()
	q.TB.Fatal(q.form(format, arguments))
}

func (q *quiet) Skipf(format string, arguments ...any) {
	q.TB.Helper()
	q.TB.Skip(q.form(format, arguments))
}

func (q *quiet) part(name string, work func()) {
	outer := q.TB.(*testing.T)
	outer.Run(name, func(t *testing.T) {
		q.TB = t
		t.Cleanup(func() { q.TB = outer })
		work()
	})
}

type answer struct {
	status      int
	code, cause string
	etag        string
	body        []byte
	took        time.Duration
	pages       int
}

func (a answer) meaning() string {
	switch {
	case a.cause != "":
		return unclear
	case a.status == http.StatusOK:
		return written
	case a.status == http.StatusNoContent:
		return noContent
	case a.status == http.StatusNotModified:
		return same
	case a.status == http.StatusNotFound && a.code == "NoSuchKey":
		return noObject
	case a.status == http.StatusConflict:
		return conflict
	case a.status == http.StatusTooManyRequests:
		return tooMany
	case a.status == http.StatusUnauthorized || a.status == http.StatusForbidden:
		return keyRefused
	case a.status >= http.StatusInternalServerError || a.status/100 == 2:
		return unclear
	}
	return refused
}

func (a answer) text() string {
	switch {
	case a.cause != "":
		return a.cause
	case a.status < 300 || a.status == http.StatusNotModified:
		return fmt.Sprint(a.status)
	case !readable.MatchString(a.code):
		return fmt.Sprint(a.status, " without a readable code")
	}
	return fmt.Sprint(a.status, " ", a.code)
}

type wire struct {
	web    http.RoundTripper
	status int
}

func (w *wire) Do(request *http.Request) (*http.Response, error) {
	reply, err := w.web.RoundTrip(request)
	if err == nil {
		w.status = reply.StatusCode
	}
	return reply, err
}

type bucket struct {
	name, folder string
	limit        time.Duration
	options      s3.Options
	client       *s3.Client
	web          *http.Transport
}

func (p place) open(folder string, roots *x509.CertPool) *bucket {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	b := &bucket{
		name: p.settings["bucket"], folder: folder + "/", limit: fileLimit,
		web: &http.Transport{
			Protocols: protocols, TLSClientConfig: &tls.Config{RootCAs: roots}, TLSHandshakeTimeout: connectLimit,
			DialContext: (&net.Dialer{Timeout: connectLimit}).DialContext, MaxIdleConnsPerHost: sameTime, DisableCompression: true,
		},
		options: s3.Options{
			BaseEndpoint: aws.String(p.settings["endpoint"]), Region: p.settings["region"], UsePathStyle: true,
			Credentials: credentials.StaticCredentialsProvider{Value: p.key}, Retryer: aws.NopRetryer{},
			RequestChecksumCalculation:   aws.RequestChecksumCalculationWhenRequired,
			ResponseChecksumValidation:   aws.ResponseChecksumValidationWhenRequired,
			DisableS3ExpressSessionAuth:  aws.Bool(true),
			ContinueHeaderThresholdBytes: -1,
		},
	}
	b.client = s3.New(b.options)
	return b
}

func (b *bucket) with(change func(*s3.Options)) *bucket {
	changed := *b
	change(&changed.options)
	changed.client = s3.New(changed.options)
	return &changed
}

type lateSigner struct{}

func (lateSigner) SignHTTP(ctx context.Context, key aws.Credentials, request *http.Request, hash, service, region string, at time.Time, options ...func(*v4.SignerOptions)) error {
	return v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true }).
		SignHTTP(ctx, key, request, hash, service, region, at.Add(-wrongClock), options...)
}

type coded interface {
	error
	ErrorCode() string
}

func (b *bucket) send(limit time.Duration, operation func(ctx context.Context, options func(*s3.Options)) error) answer {
	ctx, stop := context.WithTimeout(context.Background(), limit)
	defer stop()
	web := &wire{web: b.web}
	began := time.Now()
	err := operation(ctx, func(options *s3.Options) { options.HTTPClient = web })
	a := answer{status: web.status, took: time.Since(began)}
	if known, found := errors.AsType[coded](err); found {
		a.code = known.ErrorCode()
	}
	if err != nil && a.status < 300 {
		a.cause = causeOf(a.status, err)
	}
	return a
}

func causeOf(status int, err error) string {
	if _, found := errors.AsType[*tls.CertificateVerificationError](err); found {
		return "a certificate that this machine does not trust"
	}
	if late, found := errors.AsType[net.Error](err); found && late.Timeout() || errors.Is(err, context.DeadlineExceeded) {
		return "no answer in time"
	}
	if status == 0 {
		return "no connection"
	}
	return "no complete answer"
}

func (b *bucket) object(name string) *string { return aws.String(b.folder + name) }

func (b *bucket) put(name string, body []byte) answer {
	input := &s3.PutObjectInput{Bucket: &b.name, Key: b.object(name), ContentType: aws.String("application/octet-stream"), Body: bytes.NewReader(body)}
	return b.send(b.limit, func(ctx context.Context, options func(*s3.Options)) error {
		_, err := b.client.PutObject(ctx, input, options)
		return err
	})
}

func (b *bucket) get(name, known string) answer {
	input := &s3.GetObjectInput{Bucket: &b.name, Key: b.object(name)}
	if known != "" {
		input.IfNoneMatch = &known
	}
	var etag string
	var body []byte
	a := b.send(b.limit, func(ctx context.Context, options func(*s3.Options)) error {
		output, err := b.client.GetObject(ctx, input, options)
		if err != nil {
			return err
		}
		defer output.Body.Close()
		etag = aws.ToString(output.ETag)
		body, err = io.ReadAll(output.Body)
		return err
	})
	a.etag, a.body = etag, body
	return a
}

func (b *bucket) delete(name string) answer {
	return b.send(rootLimit, func(ctx context.Context, options func(*s3.Options)) error {
		_, err := b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &b.name, Key: b.object(name)}, options)
		return err
	})
}

func (b *bucket) list(prefix string) (map[string]int64, answer, error) {
	found, used := map[string]int64{}, map[string]bool{}
	all := answer{}
	input := &s3.ListObjectsV2Input{Bucket: &b.name, Prefix: b.object(prefix)}
	for {
		var output *s3.ListObjectsV2Output
		page := b.send(fileLimit, func(ctx context.Context, options func(*s3.Options)) (err error) {
			output, err = b.client.ListObjectsV2(ctx, input, options)
			return err
		})
		page.took += all.took
		page.pages = all.pages + 1
		all = page
		if page.meaning() != written {
			return found, all, errors.New("the storage did not give the list: " + page.text())
		}
		for _, object := range output.Contents {
			name, inside := strings.CutPrefix(aws.ToString(object.Key), b.folder)
			if !inside || !strings.HasPrefix(name, prefix) {
				return found, all, errForeign
			}
			found[name] = aws.ToInt64(object.Size)
		}
		next := aws.ToString(output.NextContinuationToken)
		switch {
		case output.IsTruncated == nil, *output.IsTruncated && (next == "" || used[next]):
			return found, all, errBadPages
		case !*output.IsTruncated:
			return found, all, nil
		}
		used[next], input.ContinuationToken = true, &next
	}
}

func each(count int, send func(i int) answer) []answer {
	answers := make([]answer, count)
	free := make(chan struct{}, sameTime)
	var group sync.WaitGroup
	for i := range count {
		free <- struct{}{}
		group.Go(func() {
			answers[i] = send(i)
			<-free
		})
	}
	group.Wait()
	return answers
}

func counted(answers []answer) string {
	counts := map[string]int{}
	for _, a := range answers {
		counts[a.text()]++
	}
	var parts []string
	for _, text := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%d x %s", counts[text], text))
	}
	return strings.Join(parts, ", ")
}

func slowest(answers []answer) time.Duration {
	return slices.MaxFunc(answers, func(a, b answer) int { return cmp.Compare(a.took, b.took) }).took
}

func shown(took time.Duration) string {
	switch {
	case took < time.Second:
		return fmt.Sprintf("%d ms", took.Milliseconds())
	case took < time.Minute:
		return fmt.Sprintf("%.1f s", took.Seconds())
	}
	return took.Round(time.Second).String()
}

type proof struct {
	*quiet
	lab            *lab.Lab
	kind, folder   string
	place          place
	bucket         *bucket
	used           bool
	answers, steps []string
}

func newProof(t testing.TB) *proof {
	return &proof{quiet: &quiet{TB: t, words: strings.NewReplacer()}, folder: "p2p-proof-" + strings.ToLower(rand.Text()[:8])}
}

func (p *proof) at(where place, kind string) {
	p.place, p.kind, p.words = where, kind, hiding(p.folder, where)
	p.print("\nThe folder of this run in the bucket: " + p.folder + "\n")
}

func TestStorage(t *testing.T) {
	t.Parallel()
	p := newProof(t)
	path, given := *storageFile, *storageFile != ""
	if !given {
		p.lab = lab.New(p)
		path = p.lab.Write("places.yml", placesOf(t, p.lab, ""))
	}
	where, mistakes := readPlace(path)
	if len(mistakes) > 0 {
		t.Fatalf("Nothing was sent.\n%s", strings.Join(mistakes, "\n"))
	}
	var roots *x509.CertPool
	if given {
		p.at(where, where.kind())
		p.lab = lab.New(p)
	} else {
		p.at(where, testServer)
		roots = p.lab.Authority.Roots
	}
	if *small {
		p.smallRun(smallLimit, roots)
		return
	}
	p.bucket = where.open(p.folder, roots)
	t.Cleanup(p.report)
	t.Cleanup(p.remove)
	if p.bucketWorks() {
		p.part("answers", p.answersOfTheStorage)
		p.part("programs", p.programs)
	}
}

func (p *proof) report() {
	verdict := "Every answer was right for p2p."
	if p.Failed() {
		verdict = "This run FAILED. The lines above the tables say why."
	}
	p.print("\n**Answers of " + p.kind + "**\n\n| Case | Answer | Time |\n|---|---|---|\n" + strings.Join(p.answers, "") +
		"\n**p2p-m and one node with " + p.kind + "**\n\n| Step | Time |\n|---|---|\n" + strings.Join(p.steps, "") + "\n" + verdict + "\n\n")
}

func placesOf(t testing.TB, l *lab.Lab, endpoint string) string {
	t.Helper()
	settings := l.Storage.WithoutGate()
	delete(settings, "folder")
	if endpoint != "" {
		settings["endpoint"] = endpoint
	}
	content, err := yaml.Marshal(map[string]lab.Settings{groupOfPlace: settings})
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func (p *proof) print(text string) { fmt.Print(p.words.Replace(text)) }

func (p *proof) bucketWorks() bool {
	const name = "first"
	b := p.bucket
	for _, request := range []struct {
		name    string
		send    func() answer
		allowed []string
	}{
		{"list objects", func() answer { _, a, _ := b.list(""); return a }, []string{written}},
		{"write an object", func() answer { return b.put(name, []byte(name)) }, []string{written}},
		{"read an object", func() answer { return b.get(name, "") }, []string{written}},
		{"delete an object", func() answer { time.Sleep(oneWriteEach); return b.delete(name) }, []string{written, noContent}},
	} {
		a := request.send()
		if !slices.Contains(request.allowed, a.meaning()) {
			p.Errorf("The first request to %s gets %s. Everything else is left out. Check the endpoint, the region, the bucket, the key, and its rights.", request.name, a.text())
			return false
		}
		p.used = true
	}
	return true
}

func (p *proof) remove() {
	if !p.used {
		return
	}
	if problem := p.bucket.empty(); problem != "" {
		p.Errorf("The bucket: %s. Delete the folder %s in this bucket by hand, as proof/README.md says.", problem, p.folder)
		return
	}
	p.print("The folder " + p.folder + " is empty now in the bucket.\n")
}

func (b *bucket) empty() (problem string) {
	for round := range removeRounds {
		time.Sleep(time.Duration(round) * time.Second)
		left, _, err := b.list("")
		switch {
		case errors.Is(err, errForeign):
			return err.Error()
		case err != nil:
			problem = err.Error()
			continue
		case len(left) == 0:
			return ""
		}
		names := slices.Collect(maps.Keys(left))
		answers := each(len(names), func(i int) answer { return b.delete(names[i]) })
		problem = fmt.Sprintf("it still had %d objects, and the DELETEs got %s", len(left), counted(answers))
	}
	return problem
}

func (p *proof) row(name, text string, took time.Duration) {
	p.answers = append(p.answers, fmt.Sprintf("| %s | %s | %s |\n", name, text, shown(took)))
}

func (p *proof) want(name string, a answer, allowed ...string) answer {
	p.Helper()
	if slices.Contains(allowed, a.meaning()) {
		p.row(name, a.text(), a.took)
	} else {
		p.row(name, a.text()+" (wrong)", a.took)
		p.Errorf("%s: the answer is %s, and p2p needs %s here", name, a.text(), strings.Join(allowed, " or "))
	}
	return a
}

func (p *proof) check(right bool, problem string) {
	p.Helper()
	if !right {
		p.Error(problem)
	}
}

func (p *proof) answersOfTheStorage() {
	files := *p.bucket
	files.folder += "answers/"
	roots := files
	roots.limit = rootLimit
	p.oneObject(&roots)
	p.fastWrites(&roots)
	p.refusals(&roots)
	p.pagesOfAList(&files)
	p.manyFiles(&files)
}

func (p *proof) oneObject(b *bucket) {
	const name = "object"
	one, two := []byte("one"), []byte("two")
	if first := p.want("PUT of a new object", b.put(name, one), written); first.meaning() != written {
		return
	}
	read := p.want("GET", b.get(name, ""), written)
	p.check(read.etag != "", "the storage gives no ETag for a GET, so every look of a node loads the root again")
	p.check(bytes.Equal(read.body, one), "the GET has other bytes than the PUT")
	p.want("GET with If-None-Match and the same ETag", b.get(name, read.etag), same)
	time.Sleep(oneWriteEach)
	p.want("PUT of another content", b.put(name, two), written)
	news := p.want("GET directly after it, with If-None-Match and the old ETag", b.get(name, read.etag), written)
	p.check(news.etag != read.etag, "the new content has no new ETag")
	p.check(bytes.Equal(news.body, two), "a GET directly after a PUT does not give the new object")
	p.want("GET of a missing object", b.get("never-there", ""), noObject)
	time.Sleep(oneWriteEach)
	p.want("DELETE", b.delete(name), written, noContent)
	p.want("GET after the DELETE", b.get(name, ""), noObject)
	p.want("DELETE of a missing object", b.delete("never-there"), written, noContent, noObject)
	time.Sleep(oneWriteEach)
	p.want("PUT after the DELETE", b.put(name, one), written)
}

func (p *proof) fastWrites(b *bucket) {
	const name = "fast"
	last := b.put(name, []byte("before"))
	if last.meaning() != written {
		p.Errorf("a PUT of a new object gets %s, so the fast PUTs are left out", last.text())
		return
	}
	time.Sleep(oneWriteEach)
	content := "before"
	var answers []answer
	var refusedAt time.Time
	works := time.Duration(0)
	send := func() {
		text := fmt.Sprint("write ", len(answers))
		last = b.put(name, []byte(text))
		answers = append(answers, last)
		if last.meaning() == written {
			content = text
			if !refusedAt.IsZero() && works == 0 {
				works = time.Since(refusedAt)
			}
		}
		if last.meaning() == tooMany && refusedAt.IsZero() {
			refusedAt = time.Now()
		}
	}
	usable := func() bool { return last.meaning() == written || last.meaning() == tooMany }
	began := time.Now()
	for len(answers) < writers && usable() {
		send()
	}
	p.row(fmt.Sprintf("%d PUTs of one object as fast as possible", len(answers)), counted(answers), time.Since(began))
	for sends := 1; sends < sendsOfRoot && last.meaning() == tooMany; sends++ {
		time.Sleep(pauseAfter429)
		send()
	}
	if works > 0 {
		p.row("From the first 429 until a PUT works again", written, works)
	}
	switch {
	case !usable():
		p.Errorf("a fast PUT of one object gets %s, and p2p needs %s or %s here", last.text(), written, tooMany)
		return
	case last.meaning() == tooMany:
		p.row(fmt.Sprintf("The last PUT, after %d pauses of one second", sendsOfRoot-1), last.text()+" (wrong)", last.took)
		p.Errorf("after a 429, the object takes no PUT within the %d sends of p2p-m", sendsOfRoot)
	}
	p.check(string(b.get(name, "").body) == content, "a GET directly after the fast PUTs does not give the object of the last 200")
}

func (p *proof) refusals(b *bucket) {
	wrongSecret := b.with(func(options *s3.Options) {
		key, _ := options.Credentials.Retrieve(context.Background())
		key.SecretAccessKey = rand.Text() + rand.Text()
		options.Credentials = credentials.StaticCredentialsProvider{Value: key}
	})
	read := p.want("GET with a wrong secret", wrongSecret.get("object", ""), keyRefused)
	write := p.want("PUT with a wrong secret", wrongSecret.put("refused", []byte("refused")), keyRefused)
	p.check(read.code != codeOfWrongClock && write.code != codeOfWrongClock, "for a wrong secret, p2p would look for a wrong clock")
	p.check(b.get("refused", "").meaning() != written, "a PUT with a wrong secret wrote an object")
	late := b.with(func(options *s3.Options) { options.HTTPSignerV4 = lateSigner{} })
	p.want("GET with a clock that is one hour late", late.get("object", ""), keyRefused, refused)
	noBucket := *b
	noBucket.name = "p2p-proof-" + strings.ToLower(rand.Text())
	p.want("GET from a bucket that does not exist", noBucket.get("root", ""), refused, keyRefused)
}

func (p *proof) many(title string, count int, send func(i int) answer, done ...string) {
	p.Helper()
	answers := each(count, send)
	times, left := make([]time.Duration, count), make([]int, count)
	failed := 0
	for i, a := range answers {
		times[i], left[i] = a.took, i
		if !slices.Contains(done, a.meaning()) {
			failed++
		}
	}
	slices.Sort(times)
	title = fmt.Sprintf("%d %s, %d at the same time", count, title, sameTime)
	p.row(title+": the middle one", fmt.Sprintf("%s, so %d failed", counted(answers), failed), times[count/2])
	p.row("The slowest of them", "", times[count-1])

	for sends := 1; ; sends++ {
		var again []int
		var wrong []answer
		for i, a := range answers {
			switch meaning := a.meaning(); {
			case slices.Contains(done, meaning):
			case meaning == tooMany || meaning == conflict || meaning == unclear:
				again = append(again, left[i])
			default:
				wrong = append(wrong, a)
			}
		}
		if len(wrong) > 0 {
			p.Errorf("%s: %s, and p2p does not send such a request again", title, counted(wrong))
		}
		if len(again) == 0 {
			return
		}
		if sends == sendsOfFile {
			p.Errorf("%s: %d failed %d times. The last answers are %s", title, len(again), sendsOfFile, counted(answers))
			return
		}
		time.Sleep(pauseAfter429)
		left = again
		answers = each(len(left), func(i int) answer { return send(left[i]) })
	}
}

func (p *proof) pagesOfAList(b *bucket) {
	name := func(i int) string { return fmt.Sprintf("list/%04d", i) }
	content := func(i int) []byte { return fmt.Append(nil, i) }
	p.check(b.put("list-other", []byte("other")).meaning() == written, "the storage did not take an object beside the listed ones")
	p.many("PUTs of tiny objects", listedObjects, func(i int) answer { return b.put(name(i), content(i)) }, written)
	found, all, err := b.list("list/")
	p.row(fmt.Sprintf("A list of %d objects", listedObjects), fmt.Sprintf("%s, %d objects in %d pages", all.text(), len(found), all.pages), all.took)
	if err != nil {
		p.Error(err)
		return
	}
	p.check(all.pages > 1, "the list has only one page, so nothing is known about the next one")
	var missing, wrongSize []string
	for i := range listedObjects {
		if size, there := found[name(i)]; !there {
			missing = append(missing, name(i))
		} else if size != int64(len(content(i))) {
			wrongSize = append(wrongSize, name(i))
		}
	}
	if len(missing) > 0 {
		p.Errorf("the list leaves out %d objects that are there, such as %s", len(missing), missing[0])
	}
	if len(wrongSize) > 0 {
		p.Errorf("the list has a wrong size for %d objects, such as %s", len(wrongSize), wrongSize[0])
	}
}

func (p *proof) manyFiles(b *bucket) {
	files, names := make([][]byte, manyFiles), make([]string, manyFiles)
	for i := range files {
		files[i], names[i] = newFile(fileSize)
	}
	read := make([][]byte, manyFiles)
	p.many("PUTs of files with 100 KB", manyFiles, func(i int) answer { return b.put(names[i], files[i]) }, written)
	p.many("GETs of files with 100 KB", manyFiles, func(i int) answer {
		a := b.get(names[i], "")
		read[i] = a.body
		return a
	}, written)
	p.check(slices.EqualFunc(read, files, bytes.Equal), "some GETs of 100 KB have other bytes than the PUTs")
	p.many("DELETEs of files with 100 KB", manyFiles, func(i int) answer { return b.delete(names[i]) }, written, noContent, noObject)

	large, name := newFile(largeFileSize)
	p.want("PUT of 8 MB", b.put(name, large), written)
	p.check(bytes.Equal(p.want("GET of 8 MB", b.get(name, ""), written).body, large), "the GET of 8 MB has other bytes than the PUT")
}

func newFile(size int) (content []byte, name string) {
	content = make([]byte, size)
	rand.Read(content)
	digest := fmt.Sprintf("%x", sha256.Sum256(content))
	return content, "parts/" + digest[:2] + "/" + digest
}

func (p *proof) step(name string, took time.Duration) {
	p.steps = append(p.steps, fmt.Sprintf("| %s | %s |\n", name, shown(took)))
}

func timed(work func()) time.Duration {
	began := time.Now()
	work()
	return time.Since(began)
}

type change struct {
	name           string
	question       lab.Question
	output         string
	sinceTheAnswer bool
	do             func()
}

type running struct {
	*proof
	manager *lab.Manager
	node    *lab.Node
	owner   lab.App
	lock    string
}

func (p *proof) programs() {
	folder := p.folder + "/p2p"
	storage := lab.Settings{"bundle": p.place.forPrograms(folder)}
	ofManager := lab.Settings{"log_level": "info"}
	maps.Copy(ofManager, storage)
	ofNode := lab.Settings{"poll_interval": nil, "start_wait": nil, "log_level": "info"}
	maps.Copy(ofNode, storage)

	m := p.lab.NewManager("manage", ofManager)
	p.step("`p2p-m init`", timed(m.Init))
	p.step("p2p-m, from its start until it is healthy", timed(func() { m.Start(); m.WaitHealth("healthy") }))
	r := &running{proof: p, manager: m, owner: m.NewApp("owner")}
	r.lock = m.NewLock(r.owner.Secret, "Bills")
	m.Publish(r.owner.Secret, r.lock, "Admins.", admins, false)
	m.Fill(r.owner.Secret, r.lock, 1, "roles", role("1", "admin"), role("2", "helper"), role("3", "helper"))
	m.Switch(r.owner.Secret, r.lock, 1)
	p.step("The first bundle release", timed(func() { m.Release() }))
	r.node = p.lab.NewNode("node", ofNode)
	began := time.Now()
	r.node.Launch()
	p.step("A new node, from its start to its first right answer", r.waitFor(r.node, ask(r.lock, 1, "1"), "true", began))

	r.smallChanges()
	r.follow(change{name: "All 100,000 entries are replaced", question: ask(r.lock, 1, "1"), output: "true", sinceTheAnswer: true, do: func() {
		m.Fill(r.owner.Secret, r.lock, 1, "roles", (&delivery{entries: manyEntries}).people(0)...)
	}})
	revision := m.Revision(r.owner.Secret, r.lock, 1, "roles")
	r.follow(change{"One of the 100,000 entries goes away (both times from the request)", ask(r.lock, 1, "7"), "false", false, func() {
		m.Change(r.owner.Secret, r.lock, 1, "roles", lab.Change{Revision: revision, Remove: [][]string{{"acme", "7"}}})
	}})
	empty := r.emptyNode(ofNode)
	r.stopAndStart(p.lab.NewManager("other", ofManager))
	if *lab.Long {
		r.deletedVersion(folder)
	}
	r.end(m.Program, r.node.Program, empty.Program)
}

func (r *running) waitFor(n *lab.Node, question lab.Question, output string, since time.Time) time.Duration {
	r.Helper()
	for time.Since(since) < 2*allNodesLimit {
		answer, err := r.lab.Try(n.URL, lab.Call{Method: http.MethodPost, Path: "/v1/decisions", Credential: r.owner.Pass, Body: question})
		if err == nil && answer.Output() == output {
			return time.Since(since)
		}
		time.Sleep(shortAsk)
	}
	r.Fatalf("%s does not give %s within %s", n.Name, output, 2*allNodesLimit)
	return 0
}

func (r *running) follow(c change) {
	r.Helper()
	if before := r.node.Ask(r.owner.Pass, c.question); before.Output() == c.output {
		r.Fatalf("%s: the node gives this answer already, so this proves nothing", c.name)
	}
	began := time.Now()
	c.do()
	answered := time.Now()
	since := began
	if c.sinceTheAnswer {
		since = answered
	}
	took := r.waitFor(r.node, c.question, c.output, since)
	r.step(c.name+": until p2p-m answers", answered.Sub(began))
	r.step(c.name+": until the node decides by it", took)
	if took > mostNodesLimit && (*alone || r.kind != testServer) {
		r.Errorf("%s: SC-005 allows %s, and the node needed %s", c.name, mostNodesLimit, shown(took))
	}
}

func (r *running) smallChanges() {
	m, secret := r.manager, r.owner.Secret
	revision := m.Revision(secret, r.lock, 1, "roles")
	r.follow(change{"One entry changes", ask(r.lock, 1, "2"), "true", true, func() {
		m.Change(secret, r.lock, 1, "roles", lab.Change{Revision: revision, Put: []lab.Entry{role("2", "admin")}})
	}})
	revision = m.Revision(secret, r.lock, 1, "roles")
	r.follow(change{"One entry goes away (both times from the request)", ask(r.lock, 1, "1"), "false", false, func() {
		m.Change(secret, r.lock, 1, "roles", lab.Change{Revision: revision, Remove: [][]string{{"acme", "1"}}})
	}})
	r.follow(change{"A new version", ask(r.lock, 2, "3"), "true", true, func() { m.Publish(secret, r.lock, "Helpers.", helpers, true) }})
	r.follow(change{"The current version switches", ask(r.lock, "current", "3"), "true", true, func() { m.Switch(secret, r.lock, 2) }})
}

func (r *running) emptyNode(settings lab.Settings) *lab.Node {
	n := r.lab.NewNode("empty", settings)
	began := time.Now()
	n.Launch()
	took := r.waitFor(n, ask(r.lock, 1, "1"), "true", began)
	n.WaitSaved()
	files := lab.Files(filepath.Join(n.DataFolder(), "bundle"))
	size := 0
	for _, content := range files {
		size += len(content)
	}
	r.step(fmt.Sprintf("An empty node, from its start to its first right answer (%d files, %.1f MB)", len(files), float64(size)/1e6), took)
	return n
}

func (r *running) stopAndStart(other *lab.Manager) {
	m := r.manager
	r.step("p2p-m stops", timed(m.Stop))
	for text, host := range map[string]*lab.Manager{"There is an installation already.": m, "This place holds the bundle of an installation. Use another folder, or the database that belongs to it.": other} {
		ended := host.Command("yes\n", "init", "--out", filepath.Join(r.lab.Folder, "second-master"))
		if ended.Code != refusedCode || !strings.Contains(ended.Err, text) {
			r.Errorf("a second init on %s ends with the code %d and %s, wanted: %s", host.Name, ended.Code, ended.Err, text)
		}
	}
	r.step("p2p-m starts again, until it is healthy", timed(func() { m.Start(); m.WaitHealth("healthy") }))
	r.step("p2p-m lists its files, and compares them with its bundle", timed(m.CleanNow))
	r.follow(change{"The current version switches back, after this start", ask(r.lock, "current", "5"), "true", true, func() { m.Switch(r.owner.Secret, r.lock, 1) }})
}

func (r *running) files(folder string) map[string]bool {
	r.Helper()
	found, _, err := r.bucket.list(strings.TrimPrefix(folder, r.folder+"/") + "/parts/")
	if err != nil {
		r.Fatal(err)
	}
	files := map[string]bool{}
	for name := range found {
		files[name] = true
	}
	return files
}

func (r *running) deletedVersion(folder string) {
	m, secret := r.manager, r.owner.Secret
	before := r.files(folder)
	version := m.Publish(secret, r.lock, "One more.", rolesPolicy(rand.Text()), false)
	m.Fill(secret, r.lock, version, "roles", role("1", rand.Text()))
	m.Release()
	added := r.files(folder)
	maps.DeleteFunc(added, func(name string, _ bool) bool { return before[name] })
	count := len(added)
	r.check(count > 0, "a new version brought no file into the storage")
	m.Must("000g-200-01", lab.Call{Method: http.MethodDelete, Path: fmt.Sprintf("/v1/locks/%s/policy/%d", r.lock, version), Credential: secret})
	began := time.Now()
	for len(added) > 0 && time.Since(began) < everythingOut {
		time.Sleep(lookForRemoval)
		now := r.files(folder)
		maps.DeleteFunc(added, func(name string, _ bool) bool { return !now[name] })
	}
	r.step(fmt.Sprintf("The %d files of a deleted version are gone from the storage", count), time.Since(began))
	if len(added) > 0 {
		r.Errorf("after %s, %d files of a deleted version are still there", everythingOut, len(added))
	}
}

func (r *running) end(programs ...*lab.Program) {
	for _, program := range programs {
		program.WaitHealth("healthy")
		if health, err := program.Health(); err != nil || len(health.Problems) > 0 {
			r.Errorf("%s has the problems %q (%v)", program.Name, health.Problems, err)
		}
		program.Stop()
		for line := range strings.Lines(program.Log()) {
			var entry struct{ Level string }
			if json.Unmarshal([]byte(line), &entry) != nil || entry.Level != "INFO" {
				r.Errorf("the log of %s has the line %s", program.Name, line)
			}
		}
	}
}

type listener struct {
	testing.TB
	heard strings.Builder
}

func (l *listener) Log(arguments ...any)   { fmt.Fprintln(&l.heard, arguments...) }
func (l *listener) Error(arguments ...any) { fmt.Fprintln(&l.heard, arguments...) }
func (l *listener) Fatal(arguments ...any) { fmt.Fprintln(&l.heard, arguments...) }
func (l *listener) Skip(arguments ...any)  { fmt.Fprintln(&l.heard, arguments...) }

func TestNothingNamesThePlace(t *testing.T) {
	t.Parallel()
	const account, folder = "0123456789abcdef0123456789abcdef", "p2p-proof-1a2b3c4d"
	places := []place{
		{map[string]string{"endpoint": "https://" + account + ".r2.example:1", "region": "auto", "bucket": "team-bundles"}, aws.Credentials{AccessKeyID: "KEYONE", SecretAccessKey: "se/cret+one", SessionToken: "token-one"}},
		{map[string]string{"endpoint": "https://s3.example", "region": "auto", "bucket": "team-bundles-own"}, aws.Credentials{AccessKeyID: "KEYTWO", SecretAccessKey: "secret-two"}},
		{map[string]string{"endpoint": "https://s3.example", "region": "auto", "bucket": "p2p-proof"}, aws.Credentials{}},
	}
	heard := &listener{TB: t}
	q := &quiet{heard, hiding(folder, places...)}
	_, err := places[0].open("folder", nil).client.GetObject(t.Context(), &s3.GetObjectInput{Bucket: aws.String("team-bundles"), Key: aws.String("root")})
	if err == nil || !strings.Contains(err.Error(), account) {
		t.Fatalf("the error of the S3 library is %v, so this test proves nothing", err)
	}
	text := fmt.Sprint(err, " ", places, " <Resource>/team-bundles-own/root</Resource> se%2Fcret%2Bone account "+account+" p2p-proof/root in "+folder)
	q.Log(text)
	q.Logf("%s", text)
	q.Error(text)
	q.Errorf("%s", text)
	q.Fatal(text)
	q.Fatalf("%s", text)
	q.Skip(text)
	q.Skipf("%s", text)
	if lines := strings.Count(heard.heard.String(), "\n"); lines != 8 {
		t.Errorf("the output has %d lines, wanted 8", lines)
	}
	if count := strings.Count(heard.heard.String(), folder); count != 8 || strings.Contains(heard.heard.String(), "p2p-proof/") {
		t.Errorf("the output names the folder %d times, wanted 8: %s", count, heard.heard.String())
	}
	for _, secret := range []string{account, "r2.example", "s3.example", "team-bundles", "-own", "KEYONE", "KEYTWO", "se/cret", "cret%2B", "secret-two", "token-one"} {
		if strings.Contains(heard.heard.String(), secret) {
			t.Errorf("the output has %s: %s", secret, heard.heard.String())
		}
	}
}

func TestFileWithThePlaces(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	key := write("key.yml", "access_key_id: ID\nsecret_access_key: \"0123\"\n")
	group := func(name, bucket, more string) string {
		return name + ":\n  endpoint: https://s3.example\n  region: auto\n  bucket: " + bucket + "\n" + more
	}
	withKey := "  credentials_file: " + key + "\n"
	bundle := group("bundle", "one", withKey)
	const (
		form    = "The file after -storage is not YAML of the form that proof/README.md shows."
		missing = "The group bundle is missing in the file after -storage."
		keyForm = "The file of bundle.credentials_file needs access_key_id and secret_access_key, and takes only session_token beside them."
	)
	keyWith := func(content string) string {
		return group("bundle", "one", "  credentials_file: "+write(rand.Text(), content)+"\n")
	}
	tests := map[string]struct {
		content string
		wanted  []string
	}{
		"right":             {bundle, nil},
		"token":             {keyWith("access_key_id: a\nsecret_access_key: b\nsession_token: c\n"), nil},
		"empty":             {"", []string{form}},
		"no bundle":         {group("own_part", "two", withKey), []string{missing}},
		"another group":     {bundle + group("own_part", "two", withKey), []string{"The file after -storage takes only the group bundle."}},
		"no YAML":           {"bundle: [", []string{form}},
		"a text":            {"bundle: secret", []string{form}},
		"a group twice":     {bundle + bundle, []string{form}},
		"too long":          {bundle + strings.Repeat("#", settingsLimit), []string{"The file after -storage has more than 64 KiB."}},
		"folder":            {bundle + "  folder: dev\n", []string{"bundle has a setting that does not belong here. " + settingsOfPlace}},
		"nothing right":     {"bundle:\n  endpoint: https://s3.example/two\n  region: EU\n  bucket: b\n  credentials_file: key.yml\n", []string{"bundle.endpoint must be https:// and the name of a host, without a path and without a slash at its end.", "bundle.region must be a name such as eu-central-1, or auto for R2.", "bundle.bucket must be the name of a bucket.", "bundle.credentials_file must be a path that begins with /."}},
		"nothing there":     {"bundle:\n  region: auto\n", []string{"bundle.endpoint is missing.", "bundle.bucket is missing.", "bundle.credentials_file is missing."}},
		"no encryption":     {strings.Replace(bundle, "https", "http", 1), []string{"bundle.endpoint must be https:// and the name of a host, without a path and without a slash at its end."}},
		"no key file":       {group("bundle", "one", "  credentials_file: /missing/key.yml\n"), []string{"The file of bundle.credentials_file does not exist."}},
		"key without a key": {keyWith("access_key_id: a\n"), []string{keyForm}},
		"key with more":     {keyWith("access_key_id: a\nsecret_access_key: b\nregion: c\n"), []string{keyForm}},
		"empty token":       {keyWith("access_key_id: a\nsecret_access_key: b\nsession_token:\n"), []string{keyForm}},
		"key with a space":  {keyWith("access_key_id: a\nsecret_access_key: b c\n"), []string{"The file of bundle.credentials_file has a value with a space or a character that is not visible ASCII."}},
	}
	for name, test := range tests {
		found, mistakes := readPlace(write("places.yml", test.content))
		if !slices.Equal(mistakes, test.wanted) {
			t.Errorf("%s: got %q, wanted %q", name, mistakes, test.wanted)
		}
		if name == "right" && found.key.SecretAccessKey != "0123" {
			t.Errorf("the secret is %q", found.key.SecretAccessKey)
		}
	}
	if _, mistakes := readPlace("places.yml"); !slices.Equal(mistakes, []string{"The path after -storage must begin with /."}) {
		t.Errorf("a relative path gives %q", mistakes)
	}
}

func TestTheProofSendsWhatP2PSends(t *testing.T) {
	t.Parallel()
	l := lab.New(t)
	m := l.NewManager("manage", nil)
	n := l.NewNode("node", nil)
	var mutex sync.Mutex
	sent := map[string]map[string]bool{"p2p": {}, "proof": {}}
	record := func(sender string, gate *lab.Gate) {
		gate.Set(func(r lab.Request) lab.Act {
			mutex.Lock()
			defer mutex.Unlock()
			sent[sender][formOf(r)] = true
			return lab.Act{}
		})
	}
	own := l.Storage.NewGate("own")
	record("proof", own)
	record("p2p", m.Storage)
	record("p2p", n.Storage)
	where := placeAt(t, l, own.URL)
	b := where.open("proof", l.Authority.Roots)
	b.put("object", []byte("one"))
	b.get("object", b.get("object", "").etag)
	b.delete("object")
	b.list("")

	m.Init()
	m.Start()
	m.WaitHealth("healthy")
	owner := m.NewApp("owner")
	lock := m.NewLock(owner.Secret, "Bills")
	m.Publish(owner.Secret, lock, "Admins.", admins, false)
	n.Start()
	n.WaitBundle(m.Release())
	m.Must("000g-200-01", lab.Call{Method: http.MethodDelete, Path: "/v1/locks/" + lock + "/policy/1", Credential: owner.Secret})
	n.WaitBundle(m.Release())
	l.Storage.MakeOlder(olderThanFiles)
	m.CleanNow()
	if !lab.Until(patience, func() bool {
		mutex.Lock()
		defer mutex.Unlock()
		return maps.Equal(sent["p2p"], sent["proof"])
	}) {
		mutex.Lock()
		defer mutex.Unlock()
		t.Errorf("p2p sends\n%s\nand the proof sends\n%s", strings.Join(slices.Sorted(maps.Keys(sent["p2p"])), "\n"), strings.Join(slices.Sorted(maps.Keys(sent["proof"])), "\n"))
	}
}

func placeAt(t testing.TB, l *lab.Lab, endpoint string) place {
	t.Helper()
	where, mistakes := readPlace(l.Write("places.yml", placesOf(t, l, endpoint)))
	if len(mistakes) > 0 {
		t.Fatal(mistakes)
	}
	return where
}

func formOf(r lab.Request) string {
	kind := r.Method
	if r.Object == "" {
		kind = "LIST"
	}
	form := []string{kind}
	for _, name := range slices.Sorted(maps.Keys(r.Header)) {
		switch name {
		case "Content-Type", "X-Amz-Content-Sha256", "Accept-Encoding":
			name += "=" + r.Header.Get(name)
		}
		form = append(form, name)
	}
	return strings.Join(form, " ")
}

func TestTheProofKnowsAWrongStorage(t *testing.T) {
	t.Parallel()
	l := lab.New(t)
	object, list, files := (*proof).oneObject, (*proof).pagesOfAList, (*proof).manyFiles
	first := func(p *proof, b *bucket) {
		p.bucket = b
		p.check(p.bucketWorks(), "the first requests fail")
	}
	turned := func(from, to int) lab.Rule {
		return changing(func(_ lab.Request, reply *lab.Reply) {
			if reply.Status == from {
				reply.Status, reply.Body = to, nil
			}
		})
	}
	etag := func(change func(etag string) string) lab.Rule {
		return changing(func(_ lab.Request, reply *lab.Reply) { reply.Header.Set("Etag", change(reply.Header.Get("Etag"))) })
	}
	tests := map[string]struct {
		rule          lab.Rule
		work          func(p *proof, b *bucket)
		error, answer string
	}{
		"like R2, one object":     {likeR2(time.Second), object, "", "| PUT after the DELETE | 200 |"},
		"like R2, fast":           {likeR2(time.Second), (*proof).fastWrites, "", "| From the first 429 until a PUT works again | 200 |"},
		"like R2, refusals":       {likeR2(time.Second), (*proof).refusals, "", "| GET from a bucket that does not exist | 404 NoSuchBucket |"},
		"like R2, first requests": {likeR2(time.Second), first, "", ""},
		"one write in a minute":   {likeR2(time.Minute), (*proof).fastWrites, "takes no PUT within the 3 sends", "after 2 pauses of one second | 429 TooManyRequests (wrong) |"},
		"an old GET":              {oneOldGET(), object, "a GET directly after a PUT does not give the new object", "304 (wrong)"},
		"no ETag":                 {etag(func(string) string { return "" }), object, "gives no ETag for a GET", "200"},
		"no first write":          {turned(200, 403), object, "the answer is 403 Forbidden, and p2p needs 200 here", "(wrong)"},
		"404 for no change":       {turned(304, 404), object, "GET with If-None-Match and the same ETag: the answer is 404", "(wrong)"},
		"404 without a code":      {turned(404, 404), object, "GET of a missing object: the answer is 404 NotFound, and p2p needs 404 NoSuchKey here", "(wrong)"},
		"a short list":            {changing(withoutOneObject), list, "the list leaves out 2 objects that are there, such as list/0000", "1098 objects in 2 pages"},
		"an error in a list":      {errorWith200("GET", ""), list, "the storage did not give the list", "no complete answer"},
		"an error in a GET":       {errorWith200("GET", "/parts/"), files, "some GETs of 100 KB have other bytes", "200 x 200"},
		"an error in a PUT":       {errorWith200("PUT", "/parts/"), files, "200 failed 5 times", "200 failed"},
		"busy at times":           {everyTwentieth(http.MethodPut, http.StatusServiceUnavailable, "SlowDown"), files, "", "so 10 failed"},
		"refuses at times":        {everyTwentieth(http.MethodPut, http.StatusForbidden, "AccessDenied"), files, "10 x 403 AccessDenied, and p2p does not send such a request again", "so 10 failed"},
		"forgets at times":        {everyTwentieth(http.MethodGet, http.StatusNotFound, "NoSuchKey"), files, "10 x 404 NoSuchKey, and p2p does not send such a request again", "so 10 failed"},
	}
	var group sync.WaitGroup
	for name, test := range tests {
		gate := l.Storage.NewGate(strings.ReplaceAll(name, " ", "-"))
		gate.Set(test.rule)
		where := placeAt(t, l, gate.URL)
		group.Go(func() {
			heard := &listener{TB: t}
			p := &proof{quiet: &quiet{heard, hiding("p2p-proof-1a2b3c4d", where)}}
			test.work(p, where.open("answers"+rand.Text(), l.Authority.Roots))
			errors, rows := heard.heard.String(), strings.Join(p.answers, "")
			if (test.error == "") != (errors == "") || !strings.Contains(errors, test.error) || !strings.Contains(rows, test.answer) {
				t.Errorf("%s: the errors are %s, and the rows are\n%s", name, errors, rows)
			}
		})
	}
	group.Wait()
}

func changing(change func(r lab.Request, reply *lab.Reply)) lab.Rule {
	return func(r lab.Request) lab.Act {
		return lab.Act{Change: func(reply *lab.Reply) { change(r, reply) }}
	}
}

func failing(status int, code string) lab.Act {
	return lab.Act{Status: status, Change: func(reply *lab.Reply) {
		reply.Status, reply.Header = status, http.Header{"Content-Type": {"application/xml"}}
		reply.Body = fmt.Appendf(nil, "<Error><Code>%s</Code><Message>Another text.</Message></Error>", code)
	}}
}

func likeR2(pause time.Duration) lab.Rule {
	var mutex sync.Mutex
	last := map[string]time.Time{}
	return func(r lab.Request) lab.Act {
		mutex.Lock()
		defer mutex.Unlock()
		if r.Method == http.MethodPut || r.Method == http.MethodDelete {
			if time.Since(last[r.Object]) < pause {
				return failing(http.StatusTooManyRequests, "TooManyRequests")
			}
			last[r.Object] = time.Now()
		}
		return lab.Act{}
	}
}

func etagOf(body []byte) string { return fmt.Sprintf(`"%x"`, md5.Sum(body)) }

func oneOldGET() lab.Rule {
	type object struct{ before, now []byte }
	var mutex sync.Mutex
	objects := map[string]object{}
	return changing(func(r lab.Request, reply *lab.Reply) {
		mutex.Lock()
		defer mutex.Unlock()
		known := objects[r.Object]
		switch {
		case r.Method == http.MethodPut && reply.Status == http.StatusOK:
			objects[r.Object] = object{known.now, r.Body}
		case r.Method == http.MethodGet && known.before != nil:
			objects[r.Object] = object{nil, known.now}
			reply.Status, reply.Header, reply.Body = http.StatusOK, http.Header{"Etag": {etagOf(known.before)}}, known.before
			if r.Header.Get("If-None-Match") == etagOf(known.before) {
				reply.Status, reply.Body = http.StatusNotModified, nil
			}
		}
	})
}

func withoutOneObject(_ lab.Request, reply *lab.Reply) {
	before, rest, isList := bytes.Cut(reply.Body, []byte("<Contents>"))
	if isList {
		_, after, _ := bytes.Cut(rest, []byte("</Contents>"))
		reply.Body = slices.Concat(before, after)
	}
}

func errorWith200(method, object string) lab.Rule {
	return func(r lab.Request) lab.Act {
		isList, wantsList := r.Object == "", object == ""
		if r.Method == method && isList == wantsList && strings.Contains(r.Object, object) {
			return failing(http.StatusOK, "InternalError")
		}
		return lab.Act{}
	}
}

func everyTwentieth(method string, status int, code string) lab.Rule {
	var count atomic.Int64
	return func(r lab.Request) lab.Act {
		if r.Method == method && count.Add(1)%20 == 0 {
			return failing(status, code)
		}
		return lab.Act{}
	}
}

func TestTheProofDeletesOnlyItsFolder(t *testing.T) {
	t.Parallel()
	l := lab.New(t)
	gate := l.Storage.NewGate("deletions")
	where := placeAt(t, l, gate.URL)
	mine, all := where.open("mine", l.Authority.Roots), where.open("", l.Authority.Roots)
	all.folder = ""
	others := []string{"root", "mine-too/root", "mine.root", "other/mine/root"}
	for _, name := range append([]string{"mine/root", "mine/parts/a"}, others...) {
		if a := all.put(name, []byte(name)); a.meaning() != written {
			t.Fatal(a.text())
		}
	}
	gate.Set(func(r lab.Request) lab.Act {
		if r.Method == http.MethodDelete {
			t.Errorf("after a wrong list, the proof deletes %s", r.Object)
		}
		return lab.Act{Change: func(reply *lab.Reply) {
			reply.Body = bytes.ReplaceAll(reply.Body, []byte("<Key>mine/"), []byte("<Key>other/mine/"))
		}}
	})
	if _, _, err := mine.list(""); !errors.Is(err, errForeign) {
		t.Errorf("a list with a foreign object gives %v", err)
	}
	if problem := mine.empty(); problem != errForeign.Error() {
		t.Errorf("the deletion after a wrong list says %q", problem)
	}
	gate.Open()
	if problem := mine.empty(); problem != "" {
		t.Error(problem)
	}
	left, _, err := all.list("")
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(left)), slices.Sorted(slices.Values(others))) {
		t.Errorf("after the deletion, the bucket has %v (%v), wanted %q", left, err, others)
	}
}
