# Quickstart: prove that p2p works

This page starts p2p on one (1) machine, and shows that each user story of the specification works. The API pages (`p2p-d.openapi.yml`, `p2p-m.openapi.yml`) win over this page.

**This page is also a test.** The following command runs its blocks in the order of the page. It fails if a line begins with `WRONG`:

```sh
python3 specs/001-p2p-authorization/tools/quickstart.py
```

## 1. Where each user story is

| User story | Proves | Section |
|---|---|---|
| US1, protect a block | FR-001 to FR-007, FR-014 to FR-019, FR-021 to FR-024 | 4 |
| US2, teams set up apps and locks | FR-028 to FR-036, FR-060, FR-063 | 5 and 6 |
| US3, versions | FR-035, FR-037, FR-039, FR-062, FR-064 | 7 |
| US4, outages | FR-049 to FR-057, FR-066 | 8 and 11 |
| US5, access to data | FR-033, FR-040, FR-041, FR-043, FR-048 | 9 |
| US6, master key and repairs by hand | FR-044 to FR-048, FR-060, FR-066 | 10 |

- Section 3 prepares everything. Section 4 needs only section 3, one (1) node, and no p2p-m.
- The sections 6 to 11 need section 5, and run in the order of the page.
- The sections 12 and 13 check the whole system under load and with faults. They are not a part of the command above.

## 2. What you need

| Tool | Version | For |
|---|---|---|
| Linux, `bash` 4.4 or newer | | All blocks use bash |
| Go | 1.26 or newer | Builds the programs |
| `curl` | 7.82 or newer | Needs `--json` and `--aws-sigv4` |
| `jq` | 1.6 or newer | Reads the answers |
| `python3` | 3.10 or newer | Only for the command at the top of this page |
| `openssl` | 3.0 or newer | Makes a certificate authority for this test |
| Postgres, with `initdb`, `pg_isready`, and `psql` | 15 or newer | The database of p2p-m |
| `versitygw` | v1.12.0 | The local S3 server. It is a separate program, never a dependency of p2p |

- **Why this S3 server:** p2p needs a storage that can read, write, delete, and list objects (FR-049). versitygw does this, checks the key of each request, and speaks TLS. gofakes3 accepts every key, so it is only for tests inside Go. MinIO has no more releases.
- **Why TLS:** `bundle.endpoint` accepts only `https://` (FR-020). An S3 server without TLS cannot work.
- The folder must be on a disk with extended attributes, such as ext4, xfs, or btrfs. versitygw keeps the ETag there.
- Do not run this page as root. Postgres refuses to start as root, and section 8 needs a user who cannot always write.

## 3. Prepare once

Run everything in one (1) bash window. `P2P` is the folder that holds the repositories `p2p-d` and `p2p-m`.

```bash
export P2P="${P2P:-$HOME/p2p}" Q="${Q:-$HOME/p2p-quickstart}"
umask 077
mkdir -p "$Q"/{bin,tls,secret,header,id,log,pid,conf,data,policy,app} "$Q"/s3/p2p-bundles
(cd "$P2P/p2p-d" && go build -o "$Q/bin/" ./cmd/p2p ./cmd/p2p-d)
(cd "$P2P/p2p-m" && go build -o "$Q/bin/" ./cmd/p2p-m)
GOBIN="$Q/bin" go install github.com/versity/versitygw/cmd/versitygw@v1.12.0
# Debian and Ubuntu keep the programs of Postgres outside of the path
command -v initdb > /dev/null || export PATH="$(printf '%s\n' /usr/lib/postgresql/*/bin | sort -V | tail -n 1):$PATH"
```

A folder in `s3/` is a bucket.

### 3.1 Certificate

One (1) certificate for `localhost` serves all programs here.

```bash
cd "$Q/tls"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days 30 \
  -subj "/CN=p2p quickstart" -addext "keyUsage=critical,keyCertSign,cRLSign" -keyout ca.key -out ca.crt
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -subj "/CN=localhost" -keyout service.key -out service.csr
printf 'subjectAltName=DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth\n' > service.ext
openssl x509 -req -in service.csr -CA ca.crt -CAkey ca.key -days 30 -extfile service.ext -out service.crt
```

Who trusts this authority, and how:

| Program | How |
|---|---|
| `curl` | `--cacert "$Q/tls/ca.crt"` |
| `p2p-d`, `p2p-m` | `SSL_CERT_FILE="$Q/tls/ca.crt"`. Go reads it, not p2p, and only for this one (1) process. It also counts for the database. |
| `psql` | `PGSSLROOTCERT="$Q/tls/ca.crt"` |
| The guard | `Options.Roots` |

### 3.2 Helpers

The helpers keep the scenarios short. **Each call names the state code that it expects, and prints `ok` or `WRONG`.** The codes leave out `dev/p-`: `p2pm-0001-201-01` is `dev/p-p2pm-0001-201-01`. A scenario passes if no line begins with `WRONG`.

```bash
cat > "$Q/q.sh" <<'EOF'
export PATH="$Q/bin:$PATH"
STOPPED="The storage has a bundle that this p2p-m did not make. If this p2p-m is a copy, stop it. If its state must count, first stop every other p2p-m, and then delete the object root in the storage. It goes on after one (1) minute."
: "${M:=https://localhost:8444}" "${M2:=https://localhost:8445}" "${N0:=https://localhost:8743}" "${S:=https://localhost:7070}"
: "${N1:=https://localhost:8443}" "${N2:=https://localhost:8543}" "${N3:=https://localhost:8643}"
ACME='{"organization":"acme"}'

# verdict <wanted> <got> <text>
verdict() { if [ "$1" = "$2" ]; then echo "ok     $2  $3"; else echo "WRONG  $2, wanted $1  $3"; return 1; fi; }
# get <jq filter>: a value of the last answer. is <wanted> <jq filter>: check it
get() { jq -rc "$1" "$Q/answer.json"; }
is() { verdict "$1" "$(get "$2")" "$2"; }
# shows <text> <command> [arguments]: the output of the command must hold this text
shows() {
  local text=$1 out; shift; out=$("$@" 2>&1)
  case $out in *"$text"*) echo "ok     $text" ;; *) echo "WRONG  $out, wanted $text"; return 1 ;; esac
}
# ends <exit code> <command> [arguments]: the command must end with this code
ends() { local want=$1 got; shift; "$@"; got=$?; verdict "$want" "$got" "exit code of $*"; }
id() { cat "$Q/id/$1"; }
# header <name>: curl reads a credential from a file, so that no other user sees it in the list of processes
header() { printf 'Authorization: Bearer %s\n' "$(cat "$Q/secret/$1")" > "$Q/header/$1"; }

# call <wanted code> <credential, or -> <method> <address> [options of curl]
call() {
  local want=$1 who=$2 method=$3 url=$4 out=${ANSWER:-$Q/answer.json} got; shift 4
  local options=(--silent --show-error --cacert "$Q/tls/ca.crt" --request "$method")
  [ "$who" = - ] || options+=(--header "@$Q/header/$who")
  curl "${options[@]}" "$@" --output "$out" --dump-header "$out.head" "$url" || { echo "WRONG  no answer from $url"; return 1; }
  got=$(tr -d '\r' < "$out.head" | sed -n 's/^[Pp]2p-[Ss]tate: //p')
  if [ -n "$got" ]; then verdict "$want" "${got#*/p-}" "a file"; return; fi
  got=$(jq -r '.state // "no state"' "$out")
  verdict "$want" "${got#*/p-}" "$(jq -r '[.message, .details[]?] | join(" | ")' "$out")"
}

# start <name> <program> [arguments]. stop <name>
start() {
  local name=$1; shift
  SSL_CERT_FILE="$Q/tls/ca.crt" "$@" > "$Q/log/$name.out" 2>> "$Q/log/$name.err" &
  echo $! > "$Q/pid/$name"
}
# schedule <name> <address> ...: calls each address one (1) time each second, as the scheduler in the image does
schedule() {
  local pid address; pid=$(cat "$Q/pid/$1"); shift
  for address; do
    while kill -0 "$pid" 2> /dev/null; do curl --silent --max-time 10 --request POST "$address"; sleep 1; done > /dev/null 2>&1 &
  done
}
# node <name>: starts a node and its scheduler. manager [name]: the same for p2p-m
node() { start "$1" p2p-d --config "$Q/conf/$1.yml"; schedule "$1" "$(local_port "$1")"/v1/{bundle/pull,records/send}; }
manager() {
  local name=${1:-manage}
  start "$name" p2p-m serve --config "$Q/conf/$name.yml"; schedule "$name" "$(local_port "$name")"/v1/{bundle/release,storage/clean,log/send}
}
local_port() { sed -n 's#^local_listen: *#http://#p' "$Q/conf/$1.yml"; }
# Postgres gets SIGINT, because after SIGTERM it waits until p2p-m goes away
stop() {
  local pid signal=TERM; pid=$(cat "$Q/pid/$1"); [ "$1" != database ] || signal=INT
  kill -s $signal "$pid"
  while kill -0 "$pid" 2> /dev/null; do sleep 0.1; done
  rm "$Q/pid/$1"
}
# database: starts Postgres, and waits a maximum of 30 seconds until it answers
database() {
  local end=$((SECONDS + 30))
  start database postgres -D "$Q/data/database" -c listen_addresses=localhost -c port=7432 -c unix_socket_directories= \
    -c ssl=on -c ssl_cert_file="$Q/tls/service.crt" -c ssl_key_file="$Q/tls/service.key"
  until pg_isready --quiet --host=localhost --port=7432; do
    [ $SECONDS -lt $end ] || { echo "WRONG  the database does not answer"; return 1; }
    sleep 0.2
  done
}
# login <user>: makes a password for this user of the database, and saves it for psql
login() { openssl rand -hex 20 > "$Q/secret/$1"; printf 'localhost:7432:*:%s:%s\n' "$1" "$(cat "$Q/secret/$1")" >> "$Q/conf/pgpass"; }
# sql <user> <database>: runs the SQL from stdin
sql() {
  PGPASSFILE="$Q/conf/pgpass" PGSSLROOTCERT="$Q/tls/ca.crt" psql --no-psqlrc --no-password --quiet --tuples-only --no-align --set=ON_ERROR_STOP=1 \
    "postgres://$1@localhost:7432/$2?sslmode=verify-full" || echo "WRONG  the SQL of $1 failed"
}

# health <wanted status> <address> [text in problems]: waits a maximum of 30 seconds, or of WAIT
health() {
  local end=$((SECONDS + ${WAIT:-30})) got
  while :; do
    got=$(curl --silent --cacert "$Q/tls/ca.crt" "$2/health")
    if jq -e --arg s "$1" --arg p "${3:-}" '.status == $s and ($p == "" or (.problems | index($p) != null))' <<< "$got" > /dev/null 2>&1; then
      echo "ok     $1  ${3:-}"; return; fi
    [ $SECONDS -lt $end ] || { echo "WRONG  health is $got, wanted $1 ${3:-}"; return 1; }
    sleep 0.5
  done
}
bundle() { curl --silent --cacert "$Q/tls/ca.crt" "$1/health" | jq -r .bundle; }
# release: asks for a bundle release. After an ok, the storage has every change from before this call
release() { call p2pm-000y-200-01 - POST "$M/v1/bundle/release"; }
# new_series <number of a bundle>: until p2p-m has a higher series than this number, a maximum of 30 seconds
new_series() {
  local end=$((SECONDS + 30)) now
  until now=$(bundle "$M"); [ "${now%-*}" -gt "${1%-*}" ] 2> /dev/null; do
    [ $SECONDS -lt $end ] || { echo "WRONG  p2p-m has $now, wanted a new series after $1"; return 1; }
    sleep 0.5
  done
  echo "ok     new series $now after $1"
}
# wait_node <address>: until the node has the newest bundle of p2p-m, a maximum of 30 seconds
wait_node() {
  local end=$((SECONDS + 30)) newest; newest=$(bundle "$M")
  until jq -ne --arg a "$(bundle "$1")" --arg b "$newest" 'def n: split("-") | map(tonumber); ($a | n) >= ($b | n)' > /dev/null 2>&1; do
    [ $SECONDS -lt $end ] || { echo "WRONG  the node has no bundle $newest"; return 1; }
    sleep 0.5
  done
}

# ask <wanted output, or code of a refusal> <app> <node> <lock> <version> <caller> [facts]
ask() {
  local want=$1 code=p2pd-0001-200-01 facts=${7:-}
  [ -n "$facts" ] || facts='{}'
  case $want in p2pd-*) code=$want ;; esac
  call "$code" "$2.app" POST "$3/v1/decisions" --json "$(jq -nc --arg l "$4" --arg v "$5" --arg c "$6" --argjson f "$facts" \
    '{lock: $l, version: (if $v == "current" then $v else ($v | tonumber) end), caller: $c, facts: $f}')" || return
  [ "$code" = "$want" ] || is "$want" .output
}
# new_app <name>: creates the app, keeps its secret, and makes the three passes
new_app() {
  call p2pm-0001-201-01 - POST "$M/v1/apps" --json "$(jq -nc --arg n "$1" '{name: $n}')" || return
  get .app > "$Q/id/$1"; get .secret > "$Q/secret/$1"; rm "$Q/answer.json"; header "$1"
  local kind; for kind in app data publish; do
    p2p pass "$kind" --secret-file "$Q/secret/$1" --out "$Q/secret/$1.$kind"; header "$1.$kind"
  done
}
# new_lock <credential> <name>: the ID is then in LOCK
new_lock() {
  call p2pm-0006-201-01 "$1" POST "$M/v1/locks" --json "$(jq -nc --arg n "$2" '{name: $n, description: "Quickstart"}')" && LOCK=$(get .lock)
}
# publish <wanted code> <credential> <lock> <description> [form fields]
publish() { call "$1" "$2" POST "$M/v1/locks/$3/policy" --form-string "description=$4" "${@:5}"; }
# access <wanted code> <credential> <lock> <app> <access>
access() {
  call "$1" "$2" PUT "$M/v1/locks/$3/associations/$(id "$4")" --json "$(jq -nc --arg a "$5" '{access: $a, reason: "Quickstart"}')"
}
# revision <credential> <lock> <version>: reads the data set roles. The revision is then in R
revision() { call p2pm-000h-200-01 "$1" GET "$M/v1/locks/$2/policy/$3/data/roles" && R=$(get .revision); }
# change <wanted code> <credential> <lock> <version> <change as JSON, or @file> [query]. It names the revision in R
change() {
  local body=${ANSWER:-$Q/answer.json}.body
  case $5 in @*) jq -c --arg r "$R" '. + {revision: $r}' "${5#@}" ;; *) jq -c --arg r "$R" '. + {revision: $r}' <<< "$5" ;; esac > "$body"
  call "$1" "$2" PATCH "$M/v1/locks/$3/policy/$4/data/roles${6:-}" --json "@$body"
}
fill() { revision "$1" "$2" "$3" && change p2pm-000i-200-01 "$1" "$2" "$3" "@$Q/policy/entries.json"; }
# current <wanted code> <credential> <lock> <version, or null>
current() { call "$1" "$2" PUT "$M/v1/locks/$3/version" --json "{\"version\": $4}"; }
# s3 [options of curl] <address>: a request with the key of the storage
s3() { curl --silent --show-error --fail-with-body --cacert "$Q/tls/ca.crt" --aws-sigv4 aws:amz:us-east-1:s3 --config "$Q/conf/s3.curl" "$@"; }
# stored <bucket> <file>: how many times the storage holds these exact bytes
stored() { find "$Q/s3/$1" -name "$(sha256sum < "$2" | cut -d' ' -f1)" | wc -l | tr -d ' '; }
EOF
. "$Q/q.sh"
```

**Why `schedule` is there:** p2p does no work by itself between two (2) requests (FR-065). In the image, the scheduler `supercronic` calls the local port of the program every second. On this page, a small loop makes the same calls. Section 12 uses the image.

### 3.3 Policies, contracts, and entries

Each policy names its data sets in `DATA` (`policy-file.md`, section 3). Without this line, p2p refuses the file.

```bash
cd "$Q/policy"
cat > bill1.star <<'EOF'
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
EOF
cat > bill2.star <<'EOF'
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    roles = data["roles"].get(key, [])
    return "billing-admin" in roles or "accountant" in roles
EOF
cat > limit.star <<'EOF'
FACTS = {}
DATA = ["limits"]

def evaluate(input, data):
    return data["limits"][(input.caller,)]
EOF
cat > mail.star <<'EOF'
FACTS = {}
DATA = ["services"]

def evaluate(input, data):
    return data["services"].get((input.caller,), False)
EOF
cat > open.star <<'EOF'
FACTS = {}

def evaluate(input, data):
    return True
EOF
sed '$ s/\[\])$/[/' bill1.star > broken.star
{ cat bill1.star; echo "# only in User Story 3"; } > bill3.star
{ cat open.star; echo "# shared by a stranger"; } > hostile.star

cat > roles.json <<'EOF'
{"roles": {"description": "Who has which role. The organization is the ID from the billing system, and the user is the customer number.",
  "key": ["organization", "user"], "value": {"type": "list", "items": {"type": "text"}}}}
EOF
cat > limits.json <<'EOF'
{"limits": {"description": "How much a user can spend in one (1) month.", "key": ["user"],
  "value": {"type": "object", "fields": {"amount": {"type": "number"}, "currency": {"type": "text"}}}}}
EOF
cat > services.json <<'EOF'
{"services": {"description": "Which services can send mail.", "key": ["service"], "value": {"type": "boolean"}}}
EOF
echo '{}' > none.json
cat > entries.json <<'EOF'
{"replace_all": true, "put": [
  {"key": ["acme", "42"], "value": ["billing-admin"]},
  {"key": ["acme", "43"], "value": ["viewer"]},
  {"key": ["acme", "44"], "value": ["accountant"]}]}
EOF
```

`p2p check` tests a policy and its contract without a network:

```bash
cd "$Q/policy"
ends 0 p2p check --policy bill1.star --contract roles.json
ends 3 p2p check --policy broken.star --contract roles.json
ends 3 p2p check --policy bill1.star --contract none.json
```

These three (3) calls also print:

```text
The policy and its contract are right.
Line 7 of the policy: The file ends too early.
Line 2 of the policy: The contract has no data set roles.
```

## 4. User Story 1: protect a block of code

One (1) standalone node. No p2p-m and no storage.

**Start the node.** It has no bundle, so it refuses every question (FR-054).

```bash
p2p admin-secret --out "$Q/secret/alone"; header alone
p2p credentials --app app_k3v9q2m7 --out "$Q/secret/shop.app" > "$Q/conf/shop.json"; header shop.app
cat > "$Q/conf/alone.yml" <<EOF
standalone: true
environment: dev
certificate_file: $Q/tls/service.crt
certificate_key_file: $Q/tls/service.key
admin_secret_file: $Q/secret/alone
listen: 127.0.0.1:8743
local_listen: 127.0.0.1:8753
data_folder: $Q/data/alone
records: $Q/log/alone.jsonl
EOF
node alone
health not_ready "$N0" "The node has no bundle. Load one."
BILLS=lock_b7x4t1n8 LIMIT=lock_c2d8f5g1 MAIL=lock_h6j3k9m4
ask p2pd-0001-503-0c shop "$N0" $BILLS 1 42 "$ACME"
```

**Load a bundle** with one (1) app and three (3) locks. `--rawfile` keeps every byte of a policy.

```bash
cd "$Q/policy"
jq -n --slurpfile app "$Q/conf/shop.json" --arg bills $BILLS --arg limit $LIMIT --arg mail $MAIL \
  --rawfile f1 bill1.star --slurpfile c1 roles.json --slurpfile e1 entries.json \
  --rawfile f2 limit.star --slurpfile c2 limits.json --rawfile f3 mail.star --slurpfile c3 services.json '
  def lock($id; $file; $contract; $data): {lock: $id, associations: [$app[0].app],
    versions: [{version: 1, file: $file, contract: $contract, data: $data}]};
  {apps: $app, locks: [
    lock($bills; $f1; $c1[0]; {roles: $e1[0].put}),
    lock($limit; $f2; $c2[0]; {limits: [{key: ["42"], value: {amount: 500, currency: "EUR"}}]}),
    lock($mail; $f3; $c3[0]; {services: [{key: ["mailer"], value: true}]})]}' > "$Q/bundle1.json"
call p2pd-0003-401-02 shop.app PUT "$N0/v1/bundle" --json "@$Q/bundle1.json"
call p2pd-0003-200-01 alone PUT "$N0/v1/bundle" --json "@$Q/bundle1.json"
is true .saved
health healthy "$N0"
```

**Write the small program with the guard.**

```bash
cd "$Q/app"
cat > go.mod <<EOF
module quickstart

go 1.25.0

require github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard v0.0.0

replace github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard => $P2P/p2p-d/pkg/guard
EOF
cat > main.go <<'EOF'
package main

import (
	"context"
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard"
)

func main() {
	home, lock, caller := os.Getenv("Q"), os.Args[1], os.Args[2]
	authority, err := os.ReadFile(home + "/tls/ca.crt")
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(authority) {
		log.Fatal("no certificate authority")
	}
	check, err := guard.New(lock, guard.VersionNumber(1), guard.Options{
		Address: os.Getenv("NODE"), PassFile: home + "/secret/shop.app", Roots: roots,
	})
	if err != nil {
		log.Fatal(err)
	}
	facts := guard.Facts{}
	if len(os.Args) > 3 {
		facts["organization"] = os.Args[3]
	}
	start := time.Now()
	err = check.Run(context.Background(), caller, facts, func() { fmt.Println("the block ran") })
	fmt.Println("within 200 ms:", time.Since(start) <= 200*time.Millisecond, "result:", err)
	if answer, err := check.Output(context.Background(), caller, facts); err == nil {
		fmt.Println("output:", string(answer.Output))
	}
}
EOF
go build -o "$Q/bin/shop" . && export NODE="$N0"
```

The lock is an argument only here, so that one (1) program serves all scenarios. A real app fixes it in its code (FR-021).

```bash
# 1. The caller can enter, and the block runs
shows "the block ran" shop $BILLS 42 acme; shows "result: <nil>" shop $BILLS 42 acme
# 2. Another organization, and 3. No organization: the block does not run
shows "p2p: denied: dec_" shop $BILLS 42 beta
shows "p2p: no decision: fact_missing_or_wrong: The fact organization is missing." shop $BILLS 42
# 6. The policy returns an object. The app can read it, but the block does not run
shows "output_not_boolean" shop $LIMIT 42; shows 'output: {"amount":500,"currency":"EUR"}' shop $LIMIT 42
# 8. Another subject. Nothing in p2p-d changed for it
shows "the block ran" shop $MAIL mailer; shows "p2p: denied: dec_" shop $MAIL web
verdict 0 "$({ shop $BILLS 42 beta; shop $BILLS 42; shop $LIMIT 42; shop $MAIL web; } | grep -c 'the block ran')" "blocks that ran without a yes"
```

**Scenario 5: a copy of the saved bundle is not enough.** It holds only the digest of the app pass (FR-019).

```bash
verdict 0 "$(grep -rl "$(cat "$Q/secret/shop.app")" "$Q/data/alone" | wc -l)" "files with the app pass"
jq -r .pass_digest "$Q/conf/shop.json" > "$Q/secret/thief.app"; header thief.app
ask p2pd-0001-401-02 thief "$N0" $BILLS 1 42 "$ACME"
```

**Scenario 7: load version 2.** Dump, add a version, and load. `If-Match` protects the change of somebody else (FR-014).

```bash
call p2pd-0002-200-01 alone GET "$N0/v1/bundle"
OLD=$(tr -d '\r' < "$Q/answer.json.head" | sed -n 's/^[Ee][Tt][Aa][Gg]: //p')
jq --arg l $BILLS --rawfile f "$Q/policy/bill2.star" \
  '(.locks[] | select(.lock == $l) | .versions) |= . + [.[0] + {version: 2, file: $f}]' "$Q/answer.json" > "$Q/bundle2.json"
call p2pd-0003-200-01 alone PUT "$N0/v1/bundle" --header "If-Match: $OLD" --json "@$Q/bundle2.json"
ask true  shop "$N0" $BILLS 2 44 "$ACME"
ask false shop "$N0" $BILLS 1 44 "$ACME"
ask true  shop "$N0" $BILLS 1 42 "$ACME"
call p2pd-0003-412-04 alone PUT "$N0/v1/bundle" --header "If-Match: $OLD" --json "@$Q/bundle1.json"
```

**Scenario 4: a stopped node.**

```bash
ASKED=$(curl --silent --cacert "$Q/tls/ca.crt" "$N0/health" | jq -c '.metrics | [.decisions, .refused, .records_lost]')
stop alone
shows "within 200 ms: true result: p2p: no decision: node_unreachable: " shop $BILLS 42 acme
```

**Records.** Every question left one (1) record, and no record holds a pass or the value of a fact (FR-013). The node counts its decisions, its refusals, and the records that it lost. The file must have as many.

```bash
jq -rc '[.kind, .result, .lock, .version, .caller]' "$Q/log/alone.jsonl"
verdict "$ASKED" "$(jq -sc '[(map(select(.kind == "decision")) | length), (map(select(.kind == "refusal")) | length), 0]' "$Q/log/alone.jsonl")" "records of decisions and refusals, and lost ones"
verdict 0 "$(grep -c -e p2p_ap_ -e acme "$Q/log/alone.jsonl")" "records with a pass or with the value of a fact"
```

## 5. Start the storage, the database, p2p-m, and a node

Sections 6 to 11 need this.

**Storage.** The second server shows the same files on another port, and only reads. Node 2 uses it. If it stops, only node 2 is cut off.

```bash
openssl rand -hex 20 > "$Q/secret/storage"
printf 'access_key_id: quickstart\nsecret_access_key: %s\n' "$(cat "$Q/secret/storage")" > "$Q/conf/storage.yml"
printf 'user = "quickstart:%s"\n' "$(cat "$Q/secret/storage")" > "$Q/conf/s3.curl"
export ROOT_ACCESS_KEY=quickstart ROOT_SECRET_KEY; ROOT_SECRET_KEY=$(cat "$Q/secret/storage")
# gateway <name> <port> [--readonly]: starts it, and waits a maximum of ten (10) seconds until it answers
gateway() {
  start "$1" versitygw --port "127.0.0.1:$2" --cert "$Q/tls/service.crt" --key "$Q/tls/service.key" --quiet "${@:3}" posix "$Q/s3"
  curl --silent --retry 100 --retry-max-time 10 --retry-delay 1 --retry-connrefused --cacert "$Q/tls/ca.crt" --output /dev/null "https://localhost:$2/"
}
gateway storage 7070
gateway storage2 7071 --readonly
```

All programs share one (1) key here. A real node gets a key that can only read the bundle (`config.md`, section 6).

**Database.** p2p-m keeps everything here (FR-066). It has a user of its own, who owns the database and has no other right. Postgres speaks TLS with the same certificate.

```bash
login postgres; login p2p_m
initdb --pgdata="$Q/data/database" --username=postgres --pwfile="$Q/secret/postgres" --auth=scram-sha-256 --encoding=UTF8 --locale=C > "$Q/log/initdb.out"
database
printf "CREATE ROLE p2p_m LOGIN PASSWORD '%s';\nCREATE DATABASE p2p OWNER p2p_m;\n" "$(cat "$Q/secret/p2p_m")" | sql postgres postgres
```

**Config files.** Four (4) values differ from the defaults, only to make this page shorter: `poll_interval`, `start_wait`, `limits.locks_per_app`, and `limits.lock_space_per_app`.

```bash
CHECK_KEY=$(p2p signing-key --out "$Q/secret/signing-key")
place() { printf '%s:\n  endpoint: https://localhost:%s\n  region: us-east-1\n  bucket: %s\n  folder: dev\n  credentials_file: %s\n' "$1" "$2" "$3" "$Q/conf/storage.yml"; }
common() { printf 'check_keys:\n  - %s\nenvironment: dev\ncertificate_file: %s\ncertificate_key_file: %s\n' "$CHECK_KEY" "$Q/tls/service.crt" "$Q/tls/service.key"; }

{ place bundle 7070 p2p-bundles; common; cat <<EOF
database: postgres://p2p_m@localhost:7432/p2p
database_password_file: $Q/secret/p2p_m
signing_key_file: $Q/secret/signing-key
listen: 127.0.0.1:8444
local_listen: 127.0.0.1:8454
change_log: $Q/log/changes.jsonl
limits:
  locks_per_app: 5
  lock_space_per_app: 1MiB
EOF
} > "$Q/conf/manage.yml"

node_config() {   # <name> <port> <local port> <port of the storage>
  p2p admin-secret --out "$Q/secret/$1"; header "$1"
  { echo 'poll_interval: 1s'; echo 'start_wait: 2s'; place bundle "$4" p2p-bundles; common; cat <<EOF
admin_secret_file: $Q/secret/$1
listen: 127.0.0.1:$2
local_listen: 127.0.0.1:$3
data_folder: $Q/data/$1
records: $Q/log/$1.jsonl
EOF
  } > "$Q/conf/$1.yml"
}
node_config node1 8443 8453 7070; node_config node2 8543 8553 7071; node_config node3 8643 8653 7070
manage() { SSL_CERT_FILE="$Q/tls/ca.crt" p2p-m "$1" --config "$Q/conf/manage.yml" "${@:2}"; }
```

**New installation** (FR-047). `init` makes the tables, asks one (1) question, and the script answers it. The first bundle release of p2p-m then puts the first bundle into the storage.

```bash
echo yes | ends 0 manage init --out "$Q/secret/master"
header master
manager; node node1
health healthy "$M"; health healthy "$N1"
release; is "$(bundle "$M")" .bundle
verdict "$(bundle "$M")" "$(bundle "$N1")" "the same bundle in p2p-m and in the node"
```

**When a change reaches the nodes.** p2p-m answers as soon as its database has the change. The next bundle release brings it into the storage, and the nodes take it from there (FR-056). The scheduler asks for a bundle release every second. `release` asks for one at once, and anyone can do this without a secret.

## 6. User Story 2: teams set up their own apps and locks

**1 and 2. App a1 creates lock L1, publishes, and fills it.**

```bash
new_app a1
call p2pm-0005-200-01 a1 GET "$M/v1/apps/$(id a1)"; is false 'has("secret")'
new_lock a1 "Billing page"; L1=$LOCK; is policy_required .status
publish p2pm-000f-201-01 a1 $L1 "Billing admins enter." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"
is 1 .version; is '["roles"]' .missing_data
call p2pm-000a-200-01 a1 GET "$M/v1/locks/$L1"; is data_required .status
fill a1 $L1 1
call p2pm-000a-200-01 a1 GET "$M/v1/locks/$L1"; is ready .status
wait_node "$N1"; ask true a1 "$N1" $L1 1 42 "$ACME"
```

**3 and 4. App a2 asks for access, gets it, and ends it.** `wait_node` is necessary before each question. Otherwise the node can still answer from the bundle before, with another code.

```bash
new_app a2; wait_node "$N1"
ask p2pd-0001-403-03 a2 "$N1" $L1 1 42 "$ACME"
access p2pm-000c-200-02 a2 $L1 a2 use
wait_node "$N1"; ask p2pd-0001-403-03 a2 "$N1" $L1 1 42 "$ACME"
access p2pm-000c-200-01 a1 $L1 a2 use
wait_node "$N1"; ask true a2 "$N1" $L1 1 42 "$ACME"
call p2pm-000d-200-01 a2 DELETE "$M/v1/locks/$L1/associations/$(id a2)"
wait_node "$N1"; ask p2pd-0001-403-03 a2 "$N1" $L1 1 42 "$ACME"
```

**5 and 6. A mistake changes nothing. Two (2) publications get two (2) numbers.**

```bash
publish p2pm-000f-422-07 a1 $L1 "Broken." --form file=@"$Q/policy/broken.star" --form contract=@"$Q/policy/roles.json"
is '["Line 7 of the policy: The file ends too early."]' .details
ask true a1 "$N1" $L1 1 42 "$ACME"
publish p2pm-000f-201-01 a1 $L1 "First person." --form file=@"$Q/policy/bill2.star" --form contract=@"$Q/policy/roles.json"; is 2 .version
publish p2pm-000f-201-01 a1 $L1 "Second person." --form file=@"$Q/policy/open.star" --form contract=@"$Q/policy/none.json"; is 3 .version
```

**7. Without the secret of an owner, nobody publishes or deletes.** Scenario 9 also uses `form`.

```bash
form=(--form file=@"$Q/policy/open.star" --form contract=@"$Q/policy/none.json")
publish p2pm-000f-401-03 a1.app  $L1 "No." "${form[@]}"
publish p2pm-000f-403-0b a1.data $L1 "No." "${form[@]}"
publish p2pm-000f-403-04 a2      $L1 "No." "${form[@]}"
```

The same for a deletion:

```bash
call p2pm-000g-401-02 a1.app  DELETE "$M/v1/locks/$L1/policy/1"
call p2pm-000g-403-07 a1.data DELETE "$M/v1/locks/$L1/policy/1"
call p2pm-000g-403-03 a2      DELETE "$M/v1/locks/$L1/policy/1"
```

**8. Limits.** The config of this page allows five (5) locks and 1 MiB for each app.

```bash
new_app a9; for n in 1 2 3 4 5; do new_lock a9 "Lock $n"; done
call p2pm-0006-422-06 a9 POST "$M/v1/locks" --json '{"name": "Lock 6", "description": "Too many"}'
publish p2pm-000f-201-01 a9 $LOCK "Too big." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"
jq -nc '{replace_all: true, put: [range(30000) | {key: ["acme", tostring], value: ["billing-admin", "accountant"]}]}' > "$Q/big.json"
revision a9 $LOCK 1; change p2pm-000i-422-08 a9 $LOCK 1 "@$Q/big.json"
```

**9. A lock of the master key has no owner.**

```bash
new_lock master "Company lock"; LM=$LOCK
wait_node "$N1"; ask p2pd-0001-403-03 a1 "$N1" $LM 1 42
access p2pm-000c-200-01 master $LM a2 owner
publish p2pm-000f-201-01 a2 $LM "Everyone enters." "${form[@]}"
access p2pm-000c-200-02 a1 $LM a1 use; access p2pm-000c-200-01 a2 $LM a1 use
wait_node "$N1"; ask true a1 "$N1" $LM 1 42
```

**10. One (1) wrong entry among one thousand (1,000) stops all of them.**

```bash
jq -nc '{put: [range(1000) | {key: ["acme", tostring], value: (if . == 500 then "viewer" else ["viewer"] end)}]}' > "$Q/wrong.json"
revision a1 $L1 1; change p2pm-000i-422-07 a1 $L1 1 "@$Q/wrong.json"
is '["put, key acme 500: The value is a text, but the contract asks for a list."]' .details
wait_node "$N1"; ask true a1 "$N1" $L1 1 42 "$ACME"
```

**11 and 12. Requests that wait.**

```bash
new_app a3
access p2pm-000c-200-02 a3 $L1 a3 read_write
call p2pm-000b-200-05 a1 GET "$M/v1/associations?pending=true"
is "[\"$L1\",\"$(id a3)\",\"read_write\",\"Quickstart\"]" '.associations[] | [.lock, .app, .asks_for, .reason]'
call p2pm-000a-200-01 a3 GET "$M/v1/locks/$L1"; is '["none",false]' '[.access, has("versions")]'
access p2pm-000c-200-02 a3 $L1 a3 read_write                    # the same request again
access p2pm-000c-200-01 a1 $L1 a3 read; is read .access         # less than a3 asked for
call p2pm-000b-200-05 a1 GET "$M/v1/associations?pending=true"; is 0 '.associations | length'
access p2pm-000c-200-02 a3 $L1 a3 read_write
access p2pm-000c-200-02 a3 $L1 a3 owner; is owner .asks_for     # replaces the request before
access p2pm-000c-200-01 a1 $L1 a3 read                          # the owner refuses
call p2pm-000a-200-01 a3 GET "$M/v1/locks/$L1"; is '["read",false]' '[.access, has("asks_for")]'
```

**13 and 14. One (1) shared policy at two (2) locks.** The file name in the storage is the SHA-256 of the policy, so the disk shows that it is there one (1) time (FR-063).

```bash
{ cat "$Q/policy/bill1.star"; echo "# shared"; } > "$Q/policy/shared.star"
call p2pm-000j-201-01 a2 POST "$M/v1/shared_policies" --form-string "name=Billing admins" --form-string "description=Billing admins enter." \
  --form file=@"$Q/policy/shared.star" --form contract=@"$Q/policy/roles.json"; P=$(get .shared_policy)
new_lock a1 "Shared 1"; X1=$LOCK; new_lock a3 "Shared 3"; X3=$LOCK
publish p2pm-000f-201-01 a1 $X1 "From a2." --form-string shared_policy=$P; is '["roles"]' .missing_data
publish p2pm-000f-201-01 a3 $X3 "From a2." --form-string shared_policy=$P; is '["roles"]' .missing_data
fill a1 $X1 1; fill a3 $X3 1; release
verdict 1 "$(stored p2p-bundles "$Q/policy/shared.star")" "file in the bundle"
revision a1 $X1 1; change p2pm-000i-200-01 a1 $X1 1 '{"remove": [["acme", "42"]]}'
wait_node "$N1"; ask false a1 "$N1" $X1 1 42 "$ACME"; ask true a3 "$N1" $X3 1 42 "$ACME"
call p2pm-000h-403-03 a2 GET "$M/v1/locks/$X1/policy/1/data/roles"      # sharing gives no access
```

The deletion of the shared policy changes no lock:

```bash
call p2pm-000m-200-01 a2 DELETE "$M/v1/shared_policies/$P"
wait_node "$N1"; ask true a3 "$N1" $X3 1 42 "$ACME"
new_lock a3 "Third"; publish p2pm-000f-404-0c a3 $LOCK "Too late." --form-string shared_policy=$P
```

## 7. User Story 3: change a policy without surprise

**1 to 4. Two (2) versions side by side.** Caller 44 is an accountant, so only version 2 lets this caller in.

```bash
new_app b1; new_app b2; new_lock b1 "Bills"; L3=$LOCK
publish p2pm-000f-201-01 b1 $L3 "Billing admins enter." --form file=@"$Q/policy/bill3.star" --form contract=@"$Q/policy/roles.json"
fill b1 $L3 1
access p2pm-000c-200-02 b2 $L3 b2 use; access p2pm-000c-200-01 b1 $L3 b2 use
publish p2pm-000f-201-01 b1 $L3 "Accountants enter too." --form file=@"$Q/policy/bill2.star" --form contract=@"$Q/policy/roles.json" --form-string copy_data=true
is '[2,[]]' '[.version, .missing_data]'
wait_node "$N1"; ask false b2 "$N1" $L3 1 44 "$ACME"; ask true b2 "$N1" $L3 2 44 "$ACME"
revision b1 $L3 1; change p2pm-000i-200-01 b1 $L3 1 '{"remove": [["acme", "42"]]}'
is '[[1],[2]]' '[.covered_versions, .other_versions]'
wait_node "$N1"; ask false b2 "$N1" $L3 1 42 "$ACME"; ask true b2 "$N1" $L3 2 42 "$ACME"
revision b1 $L3 1; change p2pm-000i-200-01 b1 $L3 1 '{"remove": [["acme", "42"]], "all_versions": true}'
is '[[1,2],[]]' '[.covered_versions, .other_versions]'
wait_node "$N1"; ask false b2 "$N1" $L3 2 42 "$ACME"
```

**9 and 10. The switch of the current version** (FR-064). b1 asks for `current`, b2 names version 1.

```bash
ask p2pd-0001-404-0d b1 "$N1" $L3 current 44 "$ACME"                       # a publication makes nothing current
current p2pm-000p-200-01 b1 $L3 1; wait_node "$N1"; ask false b1 "$N1" $L3 current 44 "$ACME"; is 1 .version
current p2pm-000p-200-01 b1 $L3 2; wait_node "$N1"; ask true b1 "$N1" $L3 current 44 "$ACME"; is 2 .version
ask false b2 "$N1" $L3 1 44 "$ACME"
current p2pm-000p-200-01 b1 $L3 1; wait_node "$N1"; ask false b1 "$N1" $L3 current 44 "$ACME"
publish p2pm-000f-201-01 b1 $L3 "No data yet." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is 3 .version
current p2pm-000p-409-08 b1 $L3 3
call p2pm-000a-200-01 b1 GET "$M/v1/locks/$L3"; is 1 .current_version
```

**5 and 11. A pipeline with the publish pass** (FR-062). The master key publishes the last version.

```bash
publish p2pm-000f-200-02 b1.publish $L3 "No data yet." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is 3 .version
publish p2pm-000f-201-01 b1.publish $L3 "From the pipeline." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is 4 .version
publish p2pm-000f-201-01 master $L3 "From the master key." "${form[@]}"; is 5 .version
call p2pm-000n-200-01 b1 GET "$M/v1/locks/$L3/policy/1/file"
verdict true "$(cmp -s "$Q/answer.json" "$Q/policy/bill3.star" && echo true)" "version 1 is unchanged, byte for byte"
```

**12. A thief with the publish pass.**

```bash
new_lock b2 "Of b2"; V="$M/v1/locks/$L3/policy"
call p2pm-000g-403-07 b1.publish DELETE "$V/2"
current p2pm-000p-403-06 b1.publish $L3 2
call p2pm-000h-403-06 b1.publish GET "$V/2/data/roles"
change p2pm-000i-403-0d b1.publish $L3 2 '{"remove": [["acme", "43"]]}'
call p2pm-000j-403-04 b1.publish POST "$M/v1/shared_policies" --form-string name=X --form-string description=X "${form[@]}"
publish p2pm-000f-403-04 b1.publish $LOCK "No." "${form[@]}"
```

**6 and 7. Delete version 1.** Nobody can delete the current version, so the owner switches first.

```bash
call p2pm-000g-409-08 b1 DELETE "$V/1"
current p2pm-000p-200-01 b1 $L3 2; call p2pm-000g-200-01 b1 DELETE "$V/1"; DELETED=$SECONDS
is "Version deleted, with its data. Nodes follow with the next bundle release." .message
verdict 0 "$(sql postgres p2p <<< "SELECT count(*) FROM policy_files WHERE sha256 = '\\x$(sha256sum < "$Q/policy/bill3.star" | cut -d' ' -f1)'")" "rows with the deleted policy"
wait_node "$N1"; ask p2pd-0001-404-05 b2 "$N1" $L3 1 44 "$ACME"; is 5 .highest_version
ask true b1 "$N1" $L3 2 44 "$ACME"
```

No query finds the policy in the database any more. p2p-m looks every ten (10) minutes for files in the storage that the bundle no longer names, and deletes those that are older than ten (10) minutes. They are always gone within one (1) hour (FR-037). Section 11.3 looks at this at the end, so that nobody has to wait here.

Scenario 8 is in the next section, because it needs a node that is cut off.

## 8. User Story 4: p2p-m or the storage is away

**Prepare a second node.**

```bash
node node2
new_app c1; new_lock c1 "Bills"; L4=$LOCK
publish p2pm-000f-201-01 c1 $L4 "Billing admins enter." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"
fill c1 $L4 1; wait_node "$N1"; wait_node "$N2"; health healthy "$N2"
ask true c1 "$N2" $L4 1 42 "$ACME"
```

**1, 2, 5, and US3 scenario 8. Cut off node 2, restart it, and change something.**

```bash
stop storage2
health degraded "$N2" "The node cannot reach the storage."
ask true c1 "$N2" $L4 1 42 "$ACME"
stop node2; node node2
health degraded "$N2" "The node cannot reach the storage."
ask true c1 "$N2" $L4 1 42 "$ACME"
revision c1 $L4 1; change p2pm-000i-200-01 c1 $L4 1 '{"remove": [["acme", "42"]]}'
publish p2pm-000f-201-01 c1 $L4 "Accountants enter too." --form file=@"$Q/policy/bill2.star" --form contract=@"$Q/policy/roles.json" --form-string copy_data=true
wait_node "$N1"; ask false c1 "$N1" $L4 1 42 "$ACME"
ask true c1 "$N2" $L4 1 42 "$ACME"                                 # old access stays while the node is cut off
ask p2pd-0001-404-05 c1 "$N2" $L4 2 44 "$ACME"; is 1 .highest_version
```

**3. Reconnect.** `wait_node` fails after thirty (30) seconds, which is the limit of the specification.

```bash
gateway storage2 7071 --readonly
wait_node "$N2"; ask false c1 "$N2" $L4 1 42 "$ACME"
health healthy "$N2"
```

**4. p2p-m is down, then the storage too.**

```bash
stop manage
node node3; health healthy "$N3"
ask true c1 "$N3" $L4 2 44 "$ACME"
stop node3; stop storage; rm -r "$Q/data/node3"
node node3
health not_ready "$N3" "The node has no saved bundle, and it cannot read a bundle from the storage."
ask p2pd-0001-503-0c c1 "$N3" $L4 2 44 "$ACME"
ask true c1 "$N1" $L4 2 44 "$ACME"                                 # node 1 has a bundle, and goes on
gateway storage 7070; manager
health healthy "$M"; health healthy "$N3"; health healthy "$N1"
```

**5. A node that cannot save.**

```bash
chmod -R a-w "$Q/data/node1"
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"remove": [["acme", "44"]]}'
wait_node "$N1"; ask false c1 "$N1" $L4 2 44 "$ACME"                # the node uses the new bundle all the same
health degraded "$N1" "The node cannot save its bundle."
chmod -R u+w "$Q/data/node1"
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"put": [{"key": ["acme", "44"], "value": ["accountant"]}]}'
wait_node "$N1"; health healthy "$N1"
```

**7. Somebody writes into the storage without the signing key.** Write through S3, and not into the folder. The ETag would stay the same, and nobody would notice.

```bash
ROOT="$S/p2p-bundles/dev/root"
release; s3 --output "$Q/root.good" "$ROOT"
jq -cj '.signatures[0].sig |= "AAAA" + .[4:]' "$Q/root.good" > "$Q/root.bad"
s3 --request PUT --data-binary "@$Q/root.bad" "$ROOT"
health degraded "$N1" "The node refused a bundle, because its signature is wrong."
ask true c1 "$N1" $L4 2 44 "$ACME"
health not_ready "$M" "$STOPPED"
call p2pm-0001-503-04 - POST "$M/v1/apps" --json '{"name": "refused"}'
```

**Repair it** (FR-056). p2p-m goes on by itself when the storage has exactly its last bundle again. Section 11 shows the other way: a person deletes the object `root`.

```bash
s3 --request PUT --data-binary "@$Q/root.good" "$ROOT"
health healthy "$M"; health healthy "$N1"
```

Scenario 6 needs a bundle with a policy that does not load. p2p-m publishes no such policy, so no `curl` can make this case. The tests of `pull_bundle` cover it, and so does fault 4 in section 13.

## 9. User Story 5: other apps read or change the data

d1 owns the lock. d2 gets `use`, d3 gets `read`, and d4 gets `read_write`.

```bash
for a in d1 d2 d3 d4; do new_app $a; done; new_lock d1 "Bills"; L5=$LOCK; V="$M/v1/locks/$L5/policy"
publish p2pm-000f-201-01 d1 $L5 "Billing admins enter." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"
fill d1 $L5 1
for pair in "d2 use" "d3 read" "d4 read_write"; do set -- $pair
  access p2pm-000c-200-02 $1 $L5 $1 $2; access p2pm-000c-200-01 d1 $L5 $1 $2; done
wait_node "$N1"
```

**1 to 3. What each access allows.** `d3.data` is the data pass of d3.

```bash
ask true d2 "$N1" $L5 1 42 "$ACME"
call p2pm-000e-403-03 d2 GET "$V/1"; call p2pm-000h-403-03 d2.data GET "$V/1/data/roles"
call p2pm-000e-200-01 d3 GET "$V/1"
call p2pm-000n-200-01 d3.data GET "$V/1/file"; verdict true "$(cmp -s "$Q/answer.json" "$Q/policy/bill1.star" && echo true)" "the same file"
revision d3.data $L5 1; change p2pm-000i-403-03 d3.data $L5 1 '{"remove": [["acme", "43"]]}'
revision d4.data $L5 1; change p2pm-000i-200-01 d4.data $L5 1 '{"put": [{"key": ["acme", "45"], "value": ["billing-admin"]}]}'
publish p2pm-000f-403-04 d4 $L5 "No." "${form[@]}"; publish p2pm-000f-403-0b d4.data $L5 "No." "${form[@]}"
call p2pm-000g-403-03 d4 DELETE "$V/1"
access p2pm-000c-403-04 d4 $L5 d2 read
access p2pm-000c-200-02 d4 $L5 d4 owner; is read_write .access      # a request alone gives nothing
```

**4. Take the access back.**

```bash
access p2pm-000c-200-01 d1 $L5 d4 use
revision d1 $L5 1; change p2pm-000i-403-03 d4.data $L5 1 '{"put": [{"key": ["acme", "46"], "value": ["billing-admin"]}]}'
wait_node "$N1"; ask true d4 "$N1" $L5 1 45 "$ACME"
verdict '[["acme","45"]]' "$(jq -c --arg a "$(id d4)" 'select(.kind == "data_changed" and .by_app == $a) | .added' "$Q/log/changes.jsonl")" "keys in the log of changes"
access p2pm-000c-200-02 d4 $L5 d4 read_write
access p2pm-000c-200-01 d1 $L5 d4 use                               # one (1) owner refuses
access p2pm-000c-403-05 d1 $L5 d4 read_write                        # a late yes finds no request
```

The case "a request started before the owner lowered the access" needs a slow upload. The tests of p2p-m cover it: a change checks the access again directly before the database saves it, and p2p-m refuses it also if the owner has given the access back since then (FR-045).

**5. A thief with the data pass of d2.**

```bash
new_lock d1 "Private"; call p2pm-000a-403-03 d2.data GET "$M/v1/locks/$LOCK"
call p2pm-0006-403-04 d2.data POST "$M/v1/locks" --json '{"name": "X", "description": "X"}'
publish p2pm-000f-403-0b d2.data $L5 "No." "${form[@]}"
```

**6. An old full upload loses.** The program read its revision first (FR-040).

```bash
revision d1 $L5 1; EARLY=$R
change p2pm-000i-200-01 d1 $L5 1 '{"remove": [["acme", "42"]]}'
R=$EARLY; change p2pm-000i-409-06 d1 $L5 1 "@$Q/policy/entries.json"
revision d1 $L5 1; is 0 '[.entries[] | select(.key == ["acme", "42"])] | length'
```

**7. Two (2) programs change different entries at the same time.** Both name the same revision, and both succeed.

```bash
revision d1 $L5 1
ANSWER="$Q/one" change p2pm-000i-200-01 d1 $L5 1 '{"put": [{"key": ["acme", "51"], "value": ["viewer"]}]}' & ONE=$!
ANSWER="$Q/two" change p2pm-000i-200-01 d1 $L5 1 '{"put": [{"key": ["acme", "52"], "value": ["viewer"]}]}' &
wait $ONE $!
```

**8. An empty export needs a confirmation** (FR-043).

```bash
revision d1 $L5 1; change p2pm-000i-409-05 d1 $L5 1 '{"replace_all": true, "put": []}'
is '["Version 1 has no entries after this change."]' .details
change p2pm-000i-200-01 d1 $L5 1 '{"replace_all": true, "put": []}' '?confirm=true'
```

## 10. User Story 6: step in with the master key

**1, 2, and 8. A version lets everyone in, and it is current.** The last line deletes a version that is not current.

```bash
new_app e1; new_app e2; new_lock e1 "Bills"; L6=$LOCK; V="$M/v1/locks/$L6/policy"
publish p2pm-000f-201-01 e1 $L6 "Everyone enters." "${form[@]}"; current p2pm-000p-200-01 e1 $L6 1
access p2pm-000c-200-02 e2 $L6 e2 use; access p2pm-000c-200-01 e1 $L6 e2 use
wait_node "$N1"; ask true e2 "$N1" $L6 current stranger "$ACME"
publish p2pm-000f-201-01 master $L6 "Billing admins enter." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is 2 .version
fill master $L6 2
call p2pm-000g-409-08 master DELETE "$V/1"
current p2pm-000p-200-01 master $L6 2; call p2pm-000g-200-01 master DELETE "$V/1"
wait_node "$N1"; ask false e2 "$N1" $L6 current stranger "$ACME"; ask p2pd-0001-404-05 e2 "$N1" $L6 1 stranger "$ACME"
publish p2pm-000f-201-01 e1 $L6 "Everyone enters." "${form[@]}"; is 3 .version      # never number 1 again
call p2pm-000g-200-01 master DELETE "$V/3"
```

**Remove one (1) entry.** This takes one (1) read and one (1) change (SC-010).

```bash
revision master $L6 2; change p2pm-000i-200-01 master $L6 2 '{"remove": [["acme", "42"]]}'
wait_node "$N1"; ask false e2 "$N1" $L6 2 42 "$ACME"; ask false e2 "$N1" $L6 2 44 "$ACME"
```

**4. The secret of e1 leaked.** Another app of the team becomes an owner first. Then the team deletes e1.

```bash
new_app e3; access p2pm-000c-200-02 e3 $L6 e3 owner; access p2pm-000c-200-01 e1 $L6 e3 owner
call p2pm-0003-200-01 e1 DELETE "$M/v1/apps/$(id e1)"
call p2pm-000a-401-02 e1 GET "$M/v1/locks/$L6"                     # the secret
call p2pm-000a-401-02 e1.data GET "$M/v1/locks/$L6"                # the data pass
publish p2pm-000f-401-03 e1.publish $L6 "No." "${form[@]}"         # the publish pass
wait_node "$N1"; ask p2pd-0001-401-02 e1 "$N1" $L6 2 43 "$ACME"    # the app pass, as soon as the node knows it
ask false e2 "$N1" $L6 2 43 "$ACME"                                # the lock goes on
```

**3, 5, and 6. A thief has the secret of e3, and makes the app e4 an owner.** The thief deletes the app of the team, and then the good version. Only the master key can help now.

```bash
new_app e4; access p2pm-000c-200-02 e4 $L6 e4 owner; access p2pm-000c-200-01 e3 $L6 e4 owner
call p2pm-0003-200-01 e3 DELETE "$M/v1/apps/$(id e3)"
current p2pm-000p-200-03 e4 $L6 null; call p2pm-000g-200-01 e4 DELETE "$V/2"

call p2pm-0003-200-01 master DELETE "$M/v1/apps/$(id e4)"
call p2pm-000a-401-02 e4 GET "$M/v1/locks/$L6"
new_app e5; access p2pm-000c-200-01 master $L6 e5 owner            # a new app. Nobody gets a new secret for e3
publish p2pm-000f-201-01 e5 $L6 "Billing admins enter." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is 4 .version
fill e5 $L6 4; wait_node "$N1"
ask p2pd-0001-404-05 e2 "$N1" $L6 2 42 "$ACME"; ask true e2 "$N1" $L6 4 42 "$ACME"
jq -rc --arg a "$(id e4)" 'select(.by_app == $a) | [.time, .kind, .version]' "$Q/log/changes.jsonl"     # what the thief changed
```

**9. A hostile shared policy.** Its deletion changes no lock. The master key then finds every lock that uses it.

```bash
new_app e6
call p2pm-000j-201-01 e6 POST "$M/v1/shared_policies" --form-string name=Helpful --form-string description=Helpful \
  --form file=@"$Q/policy/hostile.star" --form contract=@"$Q/policy/none.json"; P=$(get .shared_policy)
new_lock e5 "Uses it"; Y=$LOCK
publish p2pm-000f-201-01 e5 $Y "Copied." --form-string shared_policy=$P
publish p2pm-000f-201-01 e5 $L6 "Copied." --form-string shared_policy=$P; is 5 .version
call p2pm-000m-200-01 master DELETE "$M/v1/shared_policies/$P"
wait_node "$N1"; ask true e5 "$N1" $Y 1 stranger
call p2pm-0009-200-01 master GET "$M/v1/locks?copied_from=$P"; is 2 '.locks | length'
call p2pm-000g-200-01 master DELETE "$M/v1/locks/$Y/policy/1"; call p2pm-000g-200-01 master DELETE "$V/5"
```

**7. The log of changes shows each use of the master key** (FR-048), and never a secret or a value.

```bash
jq -rc 'select(.credential == "master_key") | [.time, .kind, .lock // .app // .shared_policy, .version]' "$Q/log/changes.jsonl"
verdict 0 "$(grep -c -e p2p_as_ -e p2p_mk_ -e billing-admin "$Q/log/changes.jsonl")" "changes with a secret or a value"
```

**10 and 11. A person repairs a row with SQL** (FR-066). The administrator of the database gives this person a user of their own (`database.md`, section 4). A change by hand takes a number like every other change, so it goes out with the next bundle release.

```bash
login anna
sql postgres p2p <<'EOF'
CREATE ROLE p2p_repair NOLOGIN;
GRANT SELECT, INSERT, UPDATE, DELETE ON apps, locks, associations, association_requests,
    policy_versions, shared_policies, policy_data, policy_data_entries TO p2p_repair;
GRANT SELECT ON policy_files, bundle_release, change_log TO p2p_repair;
GRANT SELECT (id, series, count, changed_by_hand) ON installation TO p2p_repair;
EOF
printf "CREATE ROLE anna LOGIN PASSWORD '%s' IN ROLE p2p_repair;\nALTER ROLE anna SET idle_in_transaction_session_timeout = '15s';\n" "$(cat "$Q/secret/anna")" | sql postgres p2p
ROW="policy_data_id = (SELECT id FROM policy_data WHERE lock_id = '$L6' AND version = 4 AND name = 'roles')"
revision e5 $L6 4; EARLY=$R
sql anna p2p <<< "DELETE FROM policy_data_entries WHERE $ROW AND key = '{acme,42}'"
wait_node "$N1"; ask false e2 "$N1" $L6 4 42 "$ACME"; sleep 2
verdict '["anna","policy_data_entries","delete"]' "$(jq -c 'select(.kind == "changed_by_hand") | [.database_user, .table, .operation]' "$Q/log/changes.jsonl")" "the change by hand in the log of changes"
R=$EARLY; change p2pm-000i-409-06 e5 $L6 4 '{"remove": [["acme", "43"]]}'
```

An entry that does not fit its contract holds back the bundle release. p2p-m still accepts changes, but no node gets one until somebody corrects the entry.

```bash
KEPT=$(bundle "$N1")
sql anna p2p <<< "UPDATE policy_data_entries SET value = '\"viewer\"' WHERE $ROW AND key = '{acme,43}'"
health degraded "$M" "p2p-m cannot release a bundle, because data does not fit its contract. The table bundle_release of the database names the place."
verdict "Lock $L6, version 4, data set roles, key acme 43." "$(sql anna p2p <<< 'SELECT problem_detail FROM bundle_release')" "the place of the mistake"
new_app e7; call p2pm-000y-503-03 - POST "$M/v1/bundle/release"
verdict "$KEPT" "$(bundle "$N1")" "the bundle of the node, which stays"
sql anna p2p <<< "UPDATE policy_data_entries SET value = '[\"viewer\"]' WHERE $ROW AND key = '{acme,43}'"
health healthy "$M"; release; wait_node "$N1"
```

## 11. Failures of the storage and the database

### 11.1 By hand

**The storage does not answer** (FR-049, FR-053). p2p-m still accepts changes. Access that someone removed works on the nodes until the storage is back. Afterwards the nodes follow without help.

```bash
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"put": [{"key": ["acme", "60"], "value": ["accountant"]}]}'
wait_node "$N1"; ask true c1 "$N1" $L4 2 60 "$ACME"
stop storage
health degraded "$M" "p2p-m cannot reach the storage."; health degraded "$N1" "The node cannot reach the storage."
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"remove": [["acme", "60"]]}'
is "Data changed. Nodes follow with the next bundle release." .message
call p2pm-000y-503-03 - POST "$M/v1/bundle/release"
ask true c1 "$N1" $L4 2 60 "$ACME"
gateway storage 7070; health healthy "$M"; health healthy "$N1"
wait_node "$N1"; ask false c1 "$N1" $L4 2 60 "$ACME"
```

**The database does not answer** (FR-049). p2p-m refuses every request, and the nodes go on.

```bash
stop database
health not_ready "$M" "p2p-m cannot use its database."
call p2pm-0001-503-04 - POST "$M/v1/apps" --json '{"name": "x"}'
health healthy "$N1"; ask true c1 "$N1" $L4 2 44 "$ACME"
database; health healthy "$M"
```

**The key file of a node is empty, and later holds a wrong key** (FR-058). In a running node, an empty file changes nothing: the last key stays in use. At a start with a wrong key, the node answers from its saved bundle.

```bash
cp "$Q/conf/storage.yml" "$Q/conf/storage1.yml"; sed -i "s#credentials_file: .*#credentials_file: $Q/conf/storage1.yml#" "$Q/conf/node1.yml"
stop node1; node node1; health healthy "$N1"
: > "$Q/conf/storage1.yml"
health degraded "$N1" "The node cannot use the file with the key for the storage."
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"put": [{"key": ["acme", "61"], "value": ["accountant"]}]}'
wait_node "$N1"; ask true c1 "$N1" $L4 2 61 "$ACME"
printf 'access_key_id: quickstart\nsecret_access_key: wrong\n' > "$Q/conf/storage1.yml"
stop node1; node node1; health degraded "$N1" "The storage refuses the key of the node."; ask true c1 "$N1" $L4 2 61 "$ACME"
cp "$Q/conf/storage.yml" "$Q/conf/storage1.yml"; health healthy "$N1"
```

**The root of the bundle is gone** (FR-056). p2p-m begins a new series, and puts the complete bundle there again. It stops first here, so that the page can look at the node before that.

```bash
revision c1 $L4 2; EARLY=$R; release; OLD=$(bundle "$M"); stop manage
s3 --request DELETE "$ROOT"
health degraded "$N1" "The storage has no bundle at this place."; ask true c1 "$N1" $L4 2 61 "$ACME"
manager; new_series "$OLD"
health healthy "$M"; wait_node "$N1"; health healthy "$N1"
R=$EARLY; change p2pm-000i-409-06 c1 $L4 2 '{"remove": [["acme", "61"]]}'
```

The count goes on in a new series, and never starts again. Example: after `1766390400-4711` comes `1797931200-4712`. The next version of each lock skips one hundred (100) numbers, and every revision from before is outdated.

**An older bundle comes back** (FR-050). No removed entry comes back with it. p2p-m knows this bundle, and puts its last one there again.

```bash
release; s3 --output "$Q/root.old" "$ROOT"
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"remove": [["acme", "61"]]}'
release; wait_node "$N1"; ask false c1 "$N1" $L4 2 61 "$ACME"
stop manage; s3 --request PUT --data-binary "@$Q/root.old" "$ROOT"
health degraded "$N1" "The node refused a bundle, because it is older than its own."; ask false c1 "$N1" $L4 2 61 "$ACME"
manager; health healthy "$M"; health healthy "$N1"
```

**The saved bundle of a node is damaged.** With the storage, the node takes the bundle from there. Without the storage, it refuses every question.

```bash
stop node1; echo x > "$Q/data/node1/bundle/root"; node node1; health healthy "$N1"
stop node2; stop storage2; echo x > "$Q/data/node2/bundle/root"; node node2
health not_ready "$N2" "The saved bundle is damaged, and the node cannot read a bundle from the storage."
ask p2pd-0001-503-0c c1 "$N2" $L4 2 44 "$ACME"
gateway storage2 7071 --readonly; health healthy "$N2"
```

**One of two p2p-m stops hard in the middle of its work** (FR-056, FR-066). Both use the same database. Each change with an `ok` must be there afterwards, and each change in the state must have a record. After a hard stop, the same record can come two (2) times, always with the same ID. The second p2p-m brings all changes into the storage without help. Here, each p2p-m writes its log into a file of its own, because both run on this host and the page reads both files. On several hosts, use stdout or an HTTPS address (`records.md`, section 3.6).

```bash
sed -e 's/:8444$/:8445/' -e 's/:8454$/:8455/' -e 's/changes\.jsonl$/changes2.jsonl/' "$Q/conf/manage.yml" > "$Q/conf/manage2.yml"
manager manage2; health healthy "$M2"
revision c1 $L4 2; HARD=
for n in $(seq 20); do
  ANSWER="$Q/hard$n" change p2pm-000i-200-01 c1 $L4 2 "{\"put\": [{\"key\": [\"hard\", \"$n\"], \"value\": [\"accountant\"]}]}" > "$Q/hard$n.txt" 2>&1 & HARD="$HARD $!"
done
end=$((SECONDS + 10)); until grep -qs '^ok' "$Q"/hard*.txt || [ $SECONDS -ge $end ]; do sleep 0.01; done   # the first change has its ok
kill -9 "$(cat "$Q/pid/manage")"; wait $HARD; rm "$Q/pid/manage"
M=$M2 release
manager; health healthy "$M"; wait_node "$N1"; sleep 3
jq -cR --arg l "$L4" 'fromjson? | select(.kind == "data_changed" and .lock == $l)' "$Q"/log/changes*.jsonl | jq -sc 'unique_by(.id) | .[].added[]?' > "$Q/hard.keys"
revision c1 $L4 2; lost=0; silent=0
for n in $(seq 20); do
  there=$(get "[.entries[] | select(.key == [\"hard\", \"$n\"])] | length")
  grep -q '^ok' "$Q/hard$n.txt" && [ "$there" = 0 ] && lost=$((lost + 1))
  [ "$there" = "$(grep -cxF "[\"hard\",\"$n\"]" "$Q/hard.keys")" ] || silent=$((silent + 1))
done
verdict 0 $lost "changes with an ok that are gone"; verdict 0 $silent "changes without exactly one (1) record"
verdict true "$(grep -qs '^ok' "$Q"/hard*.txt && echo true)" "at least one (1) change had its ok before the stop"
stop manage2
```

**The database comes from a backup** (FR-056). First make the backup, and then two (2) more changes: remove an entry, and publish a version.

```bash
stop manage; stop database; cp -a "$Q/data/database" "$Q/data/backup"; database; manager; health healthy "$M"
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"remove": [["acme", "44"]]}'
publish p2pm-000f-201-01 c1 $L4 "After the backup." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; LOST=$(get .version)
release; wait_node "$N1"; ask false c1 "$N1" $L4 2 44 "$ACME"
```

Then restore it. The storage now has a newer bundle than the database, so p2p-m stops, and a person decides. The nodes keep their bundle.

```bash
stop manage; stop database; rm -r "$Q/data/database"; mv "$Q/data/backup" "$Q/data/database"; database
call p2pd-0002-200-01 node1 GET "$N1/v1/bundle"                        # the dump shows what is lost
is "$LOST" "[.locks[] | select(.lock == \"$L4\") | .versions[].version] | max"
echo yes | ends 0 manage master-key --out "$Q/secret/master.new"       # the master key from the time of the backup works again
mv "$Q/secret/master.new" "$Q/secret/master"; header master
manager; health not_ready "$M" "$STOPPED"
call p2pm-0001-503-04 - POST "$M/v1/apps" --json '{"name": "refused"}'
ask false c1 "$N1" $L4 2 44 "$ACME"
```

The person decides that the database counts, and deletes the object `root`. p2p-m goes on after one (1) minute. The entry that somebody removed after the backup is back, so somebody must remove it again. No version gets a number that a node already knows.

```bash
s3 --request DELETE "$ROOT"
WAIT=120 health healthy "$M"; wait_node "$N1"; health healthy "$N1"
ask true c1 "$N1" $L4 2 44 "$ACME"
revision c1 $L4 2; change p2pm-000i-200-01 c1 $L4 2 '{"remove": [["acme", "44"]]}'
publish p2pm-000f-201-01 c1 $L4 "Again." --form file=@"$Q/policy/bill1.star" --form contract=@"$Q/policy/roles.json"; is $((LOST + 100)) .version
wait_node "$N1"; ask false c1 "$N1" $L4 2 44 "$ACME"; health healthy "$N1"
```

### 11.2 Only with injected answers

No `curl` can make a storage answer 500 after it saved. The Go tests inject these answers. `storage-format.md`, sections 8.3 to 8.6, has the complete tables.

| Answer | Expected |
|---|---|
| 500, timeout, or a broken connection after the write of a root | p2p-m sends the same bytes again. It sends a root a maximum of three (3) times |
| The same, three (3) times | `release_bundle` answers `p2pm-000y-503-03`, and p2p-m is `degraded`: `p2p-m cannot reach the storage.` The changes stay saved, and the next call tries again |
| 401 or 403 | The same, with `The storage refuses the key of p2p-m.` |
| The write of an older root arrives after the newest one | p2p-m finds it after about five (5) seconds, and sends the newest root again |
| The connection to the database breaks while it saves a change | 504 `outcome_unknown`, such as `p2pm-000i-504-0a`. A host command ends with 6 |
| A bundle with a policy that does not load (US4, scenario 6) | Only this version gets `p2pd-0001-422-08`. Other versions decide, and the removal in the same bundle takes effect. The node is `degraded`: `The node cannot load one (1) policy.` |

### 11.3 The files of a deleted version are gone

Section 7 deleted version 1 of a lock. Its policy file was in no other version. The file must be ten (10) minutes old, and p2p-m looks every ten (10) minutes. This block therefore waits until a maximum of twenty-five (25) minutes after the deletion.

```bash
until [ "$(stored p2p-bundles "$Q/policy/bill3.star")" = 0 ] || [ $((SECONDS - DELETED)) -gt 1500 ]; do sleep 10; done
verdict 0 "$(stored p2p-bundles "$Q/policy/bill3.star")" "copies of the deleted policy"
```

## 12. The images

`make image` in each code repository builds an image with the program and its scheduler. The README of the repository says how to start it with Docker Compose. A run with the image of the node shows:

- A node without a bundle is `not_ready`, and Docker calls it unhealthy. After a load it is healthy.
- The scheduler alone keeps the node healthy when nobody asks a question.
- If the scheduler dies, the node is degraded after sixty (60) seconds, and goes on answering.
- `docker stop` ends it with code 0 after one (1) to two (2) seconds.
- A new container with the same volume uses the saved bundle.

## 13. Both programs under load and with faults

The programs for this are in the folder `proof/` of this repository. [tasks.md](./tasks.md) shows which of them are finished: the lanes `together`, `speed`, `faults`, and `real-storage`.

## 14. Clean up

```bash
for file in "$Q"/pid/*; do [ -e "$file" ] && stop "$(basename "$file")"; done
unset ROOT_SECRET_KEY ROOT_ACCESS_KEY
chmod -R u+w "$Q" && rm -r "${Q:?}"
```

The secrets in this folder are real for this installation only. Never use its certificate authority, its keys, or its config files anywhere else.
