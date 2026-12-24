package lab

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	Bundles     = "p2p-bundles"
	storageRoot = Environment + "/root"
	keyID       = "lab"
	region      = "us-east-1"
)

var noHTTP2 = map[string]func(*http.Server, *tls.Conn, http.Handler){}

type Storage struct {
	Folder string
	Secret string

	lab     *Lab
	program *Program
	address string
	keyFile string
	client  *s3.Client
}

func newStorage(l *Lab) *Storage {
	s := &Storage{lab: l, Folder: l.path("s3"), address: net.JoinHostPort(l.address(), strconv.Itoa(otherPort))}
	l.must(os.MkdirAll(filepath.Join(s.Folder, Bundles), 0o700))
	pair := l.Authority.issueToday("storage", s.host())
	s.program = l.newProgram("storage", gateway,
		"--port", s.address, "--cert", pair.Certificate, "--key", pair.Key, "--quiet", "posix", s.Folder)
	s.program.environment = append(s.program.environment, "GOMAXPROCS="+strconv.Itoa(runtime.NumCPU()), "ROOT_ACCESS_KEY="+keyID)
	s.start()
	return s
}

func (s *Storage) NewKey() {
	s.lab.t.Helper()
	s.program.Kill()
	s.start()
}

func (s *Storage) start() {
	s.lab.t.Helper()
	s.Secret = rand.Text()
	s.keyFile = s.lab.Write("storage.yml", "access_key_id: "+keyID+"\nsecret_access_key: "+s.Secret+"\n")
	s.client = s3.New(s3.Options{
		BaseEndpoint: aws.String("https://" + s.address), Region: region, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(keyID, s.Secret, ""), HTTPClient: s.lab.client,
	})
	s.program.environment = append(s.program.environment, "ROOT_SECRET_KEY="+s.Secret)
	s.program.Launch()
	if !Until(startLimit, func() bool {
		_, err := s.client.ListBuckets(context.Background(), &s3.ListBucketsInput{})
		return err == nil
	}) {
		s.lab.t.Fatal("the storage does not start")
	}
}

func (s *Storage) host() string {
	host, _, _ := net.SplitHostPort(s.address)
	return host
}

func (s *Storage) newGate(name string) *Gate {
	return s.lab.NewGate(name+"-storage", "https://"+s.address)
}

func (s *Storage) WithoutGate() Settings {
	return s.place("https://"+s.address, s.keyFile)
}

func (s *Storage) place(endpoint, keyFile string) Settings {
	return Settings{"endpoint": endpoint, "region": region, "bucket": Bundles, "folder": Environment, "credentials_file": keyFile}
}

func (s *Storage) Put(bucket, object string, content []byte) {
	s.lab.t.Helper()
	_, err := s.client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: &bucket, Key: &object, Body: bytes.NewReader(content),
	})
	s.lab.must(err)
}

func (s *Storage) Delete(bucket, object string) {
	s.lab.t.Helper()
	_, err := s.client.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: &bucket, Key: &object})
	s.lab.must(err)
}

func (s *Storage) Root(bucket string) []byte {
	s.lab.t.Helper()
	content, err := os.ReadFile(filepath.Join(s.Folder, bucket, storageRoot))
	s.lab.must(err)
	return content
}

func (s *Storage) PutRoot(bucket string, content []byte) {
	s.lab.t.Helper()
	s.Put(bucket, storageRoot, content)
}

func (s *Storage) DeleteRoot() {
	s.lab.t.Helper()
	s.Delete(Bundles, storageRoot)
}

func (s *Storage) HasRoot() bool {
	_, err := os.Stat(filepath.Join(s.Folder, Bundles, storageRoot))
	return err == nil
}

func (s *Storage) MakeOlder(by time.Duration) {
	s.lab.t.Helper()
	for path := range Files(filepath.Join(s.Folder, Bundles)) {
		file, err := os.Stat(path)
		if err == nil {
			err = os.Chtimes(path, time.Time{}, file.ModTime().Add(-by))
		}
		if err != nil && !os.IsNotExist(err) {
			s.lab.t.Fatal(err)
		}
	}
}

func Files(folder string) map[string][]byte {
	files := map[string][]byte{}
	filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if content, err := os.ReadFile(path); err == nil {
				files[path] = content
			}
		}
		return nil
	})
	return files
}
