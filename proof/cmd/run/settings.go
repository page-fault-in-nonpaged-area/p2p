package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const nodeText = `poll_interval: 5s
bundle:
  endpoint: https://%s
  region: auto
  bucket: speed
  folder: node/%s
  credentials_file: /keys/node-storage.yml
check_keys:
  - %s
environment: dev
certificate_file: /keys/server.crt
certificate_key_file: /keys/server.key
listen: %s
local_listen: %s
data_folder: /data
records: https://%s/node
`

const opaText = `services:
  storage:
    url: https://%s/speed
    tls: {ca_cert: /keys/ca.crt}
    credentials: {s3_signing: {environment_credentials: {}}}
  receiver:
    url: https://%s
    tls: {ca_cert: /keys/ca.crt}
keys:
  speed:
    algorithm: ES256
    key: "%s"
persistence_directory: /data
decision_logs:
  service: receiver
  resource: /opa
  reporting: {%s}
bundles:
`

const opaBundleText = `  %s:
    service: storage
    resource: opa/%s/%s.tar.gz
    persist: true
    signing: {keyid: speed}
    polling: {min_delay_seconds: 5, max_delay_seconds: 5}
`

const usualReporting = "min_delay_seconds: 1, max_delay_seconds: 1, upload_size_limit_bytes: 1048576"

func (l *lab) keys() string { return filepath.Join(l.work, "keys") }

func (l *lab) key(name string) string {
	raw, err := os.ReadFile(filepath.Join(l.keys(), name))
	must(err)
	return strings.TrimSpace(string(raw))
}

func (l *lab) nodeSettings(check string, limits map[string]string) string {
	text := fmt.Sprintf(nodeText, storageAt, check, l.key("node-check.key"), address, localAddress, receiverAt)
	if len(limits) > 0 {
		text += "limits:\n"
	}
	for _, name := range slices.Sorted(maps.Keys(limits)) {
		text += fmt.Sprintf("  %s: %s\n", name, limits[name])
	}
	return text
}

func (l *lab) opaSettings(check string, s setup) string {
	reporting := s.Reporting
	if reporting == "" {
		reporting = usualReporting
	}
	text := fmt.Sprintf(opaText, storageAt, receiverAt, strings.ReplaceAll(l.key("opa-signing.pub"), "\n", `\n`), reporting)
	for _, name := range s.Bundles {
		text += fmt.Sprintf(opaBundleText, name, check, name)
	}
	return text
}
