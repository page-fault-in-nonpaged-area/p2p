package lab

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/bundle"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/contract"
	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/credential"
)

const installation = "installation_lab"

type Lock struct {
	ID       string
	Apps     []App
	Current  int64
	Versions []Version
}

type Version struct {
	Number int64
	Policy Policy
	Data   map[string][]Entry
}

func (l *Lab) NewAppAlone(id string) App {
	l.t.Helper()
	l.Tool("", "credentials", "--app", id, "--out", l.path(id))
	app := App{ID: id, Pass: l.readLine(id)}
	l.owners.Store(app.Pass, id)
	return app
}

func Document(locks ...Lock) bundle.Document {
	document := bundle.Document{Apps: []bundle.App{}, Locks: []bundle.DocumentLock{}}
	known := map[string]bool{}
	for _, lock := range locks {
		written := bundle.DocumentLock{Lock: lock.ID, CurrentVersion: lock.Current, Associations: []string{}, Versions: []bundle.DocumentVersion{}}
		for _, app := range lock.Apps {
			written.Associations = append(written.Associations, app.ID)
			if !known[app.ID] {
				known[app.ID] = true
				document.Apps = append(document.Apps, bundle.App{App: app.ID, PassDigest: sha256.Sum256([]byte(app.Pass))})
			}
		}
		for _, version := range lock.Versions {
			written.Versions = append(written.Versions, version.document())
		}
		document.Locks = append(document.Locks, written)
	}
	return document
}

func (v Version) document() bundle.DocumentVersion {
	data := map[string][]contract.Entry{}
	for name, entries := range v.Data {
		data[name] = []contract.Entry{}
		for _, entry := range entries {
			value, err := json.Marshal(entry.Value)
			if err != nil {
				panic(err)
			}
			data[name] = append(data[name], contract.Entry{Key: entry.Key, Value: value})
		}
	}
	return bundle.DocumentVersion{Version: v.Number, File: v.Policy.File, Contract: json.RawMessage(v.Policy.Contract), Data: data}
}

func (n *Node) Load(document bundle.Document) Answer {
	n.lab.t.Helper()
	return n.lab.Do(n.URL, Call{Method: http.MethodPut, Path: "/v1/bundle", Credential: n.Admin, Body: document})
}

func (l *Lab) PutBundle(document bundle.Document, count int64) {
	l.t.Helper()
	root, files, problems := bundle.FromDocument(document, bundle.Number{Series: 1, Count: count}, time.Now())
	if len(problems) > 0 {
		l.t.Fatal(problems)
	}
	root.Installation = installation
	key := l.signingKey()
	for digest, file := range files {
		l.Storage.Put(Bundles, Environment+"/"+digest.Path(), file)
	}
	l.Storage.PutRoot(Bundles, bundle.SealBundle(root, key))
}

func (l *Lab) RootOfAnotherInstallation(root []byte) []byte {
	l.t.Helper()
	key := l.signingKey()
	opened, _, err := bundle.OpenBundle(root, []ed25519.PublicKey{key.Public().(ed25519.PublicKey)})
	l.must(err)
	opened.Installation = installation
	opened.Number.Count++
	return bundle.SealBundle(opened, key)
}

func (l *Lab) signingKey() ed25519.PrivateKey {
	l.t.Helper()
	key, valid := credential.ParseSigningKey(l.SigningKey)
	if !valid {
		l.t.Fatal("the signing key has a wrong form")
	}
	return key
}
