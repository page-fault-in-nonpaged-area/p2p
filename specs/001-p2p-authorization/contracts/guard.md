# The Go package: guard and guardtest

This document fixes the Go package for apps (FR-021 to FR-027), its test stand-in, its failure tests (SC-004), and what its documentation says (FR-025, SC-009).

- `p2p-d.openapi.yml` wins over this text. `credentials.md` owns the form of the app pass.
- Declarations here are exact. Names, types, and order of parameters do not change without the owner of this file.
- "Block" is the protected code of the app. "Check" is one (1) call of `Run` or `Output`. "Try" is one (1) HTTP request.

## 1. Module and files

| What | Value |
|---|---|
| Repository | `p2p-d` |
| Module | `github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard`, folder `pkg/guard/`, with its own `go.mod`. An app thus does not get the dependencies of the node. |
| `go.mod` | `go 1.25.0`, no `require`, no `toolchain` |
| Packages | `.../p2p-d/pkg/guard` for apps, `.../p2p-d/pkg/guard/guardtest` for tests of apps |
| Dependencies | only the standard library (FR-021), and no code from the rest of `p2p-d` |
| JSON | `encoding/json`. Reason: `encoding/json/v2` is an experiment in Go 1.25, so a module for Go 1.25.0 cannot import it. |
| Newest API allowed | Go 1.25. `http.ClientConn` and `errors.AsType` are from Go 1.26, so they are not allowed. |
| Release tag | `pkg/guard/v0.1.0`, because the module is in a subfolder |

```
pkg/guard/go.mod
pkg/guard/README.md                 the documentation for developers (section 12)
pkg/guard/guard.go                  Options, Facts, Guard, New, Run, Output
pkg/guard/version.go                Version, VersionNumber, CurrentVersion
pkg/guard/errors.go                 ErrDenied, DeniedError, NoDecisionError, Reason
pkg/guard/pass.go                   app pass from a file or a function
pkg/guard/ask.go                    question, the two (2) transports, time limit, retry
pkg/guard/answer.go                 Answer, check of an answer
pkg/guard/<file>_test.go            one (1) for each file above
pkg/guard/failure_test.go           the failure tests of section 9
pkg/guard/example_test.go           the code of README.md
pkg/guard/testdata/answers/         sample answers (section 9)
pkg/guard/guardtest/guardtest.go    the stand-in
pkg/guard/guardtest/guardtest_test.go
```

Go files have no comments. All explanations are in `README.md` and in `example_test.go`.

## 2. Exported API of guard

This is all of it. Nothing else is exported.

```go
package guard

type Version struct {
	number  int64
	current bool
}

func VersionNumber(number int64) Version
func CurrentVersion() Version
func (v Version) String() string

type Facts map[string]any

type Options struct {
	Address   string
	PassFile  string
	Pass      func(ctx context.Context) (string, error)
	Roots     *x509.CertPool
	TimeLimit time.Duration
}

type Guard struct{ /* only unexported fields */ }

func New(lock string, version Version, options Options) (*Guard, error)
func (g *Guard) Run(ctx context.Context, caller string, facts Facts, block func()) error
func (g *Guard) Output(ctx context.Context, caller string, facts Facts) (Answer, error)

type Answer struct {
	Output     json.RawMessage
	Version    int64
	Bundle     string
	DecisionID string
	Message    string
	State      string
}

var ErrDenied = errors.New("p2p: denied")

type DeniedError struct {
	Message    string
	State      string
	DecisionID string
	Bundle     string
	Version    int64
}

func (e *DeniedError) Error() string
func (e *DeniedError) Is(target error) bool

type NoDecisionError struct {
	Reason         Reason
	Message        string
	State          string
	DecisionID     string
	Bundle         string
	HighestVersion int64
	Tries          int
	cause          error
}

func (e *NoDecisionError) Error() string
func (e *NoDecisionError) Unwrap() error

type Reason string

const (
	ReasonBadRequest         Reason = "bad_request"
	ReasonAppNotProven       Reason = "app_not_proven"
	ReasonAppNotAssociated   Reason = "app_not_associated"
	ReasonLockUnknown        Reason = "lock_unknown"
	ReasonVersionNotFound    Reason = "version_not_found"
	ReasonFactMissingOrWrong Reason = "fact_missing_or_wrong"
	ReasonDataSetUnavailable Reason = "data_set_unavailable"
	ReasonPolicyNotLoaded    Reason = "policy_not_loaded"
	ReasonPolicyFailed       Reason = "policy_failed"
	ReasonLimitReached       Reason = "limit_reached"
	ReasonNodeOverloaded     Reason = "node_overloaded"
	ReasonNodeNotReady       Reason = "node_not_ready"
)

const (
	ReasonCallerMissing      Reason = "caller_missing"
	ReasonQuestionInvalid    Reason = "question_invalid"
	ReasonAppPassUnavailable Reason = "app_pass_unavailable"
	ReasonTimedOut           Reason = "timed_out"
	ReasonCanceled           Reason = "canceled"
	ReasonNodeUnreachable    Reason = "node_unreachable"
	ReasonNodeNotTrusted     Reason = "node_not_trusted"
	ReasonAnswerInvalid      Reason = "answer_invalid"
	ReasonAnswerMismatch     Reason = "answer_mismatch"
	ReasonOutputNotBoolean   Reason = "output_not_boolean"
)
```

**What the package does not have, on purpose**

| Missing | Reason |
|---|---|
| A lock or a version as a parameter of `Run` or `Output` | Whoever chooses them chooses a lock that says yes (FR-021). |
| A default version | The developer writes one (1) of the two (2) (FR-021). |
| A caller from an `*http.Request` | FR-025 |
| A setting that opens after a failure | FR-026 |
| An option for `*http.Client`, `http.RoundTripper`, or `*tls.Config` | Each of them can switch the check of the certificate off, or put a false "yes" in. |
| A call that returns only yes or no | A forgotten `if` would open the block. `Run` holds the block itself. |
| A cache of decisions | A cached "yes" outlives a removed role. |
| Environment variables, logging, `Close` | Not needed. Idle connections end after thirty (30) seconds. |

## 3. Making a guard

```go
bills, err := guard.New("lock_b7x4t1n8", guard.VersionNumber(1), guard.Options{
	Address:  "https://p2p-d.example.com",
	PassFile: "/run/secrets/p2p/app-pass",
})
```

For the current version (FR-064), the second argument is `guard.CurrentVersion()`.

`New` checks these rules in this order, and returns the first mistake. It never contacts a node, so an app also starts while p2p-d is away.

| Value | Rule | Error text |
|---|---|---|
| `lock` | matches `^lock_[a-z0-9]+$` | `guard: "x" is not the ID of a lock` |
| `version` | `CurrentVersion()`, or a number from 1 to 9007199254740991. The zero value `guard.Version{}` is an error. | `guard: use VersionNumber with a number from 1 to 9007199254740991, or CurrentVersion` |
| `Address` | required. `https://host` or `https://host:port`, with or without one (1) `/` at the end. No user, path, query, or fragment. | `guard: Address must have the form https://host or https://host:port` |
| `TimeLimit` | zero (0) means two hundred (200) ms. A negative value is an error. There is no upper limit. | `guard: TimeLimit must not be negative` |
| `PassFile`, `Pass` | exactly one (1) of them | `guard: set exactly one of PassFile and Pass` |
| content of `PassFile` | the file is there, is a regular file or a link to one, and has the right form, see below | `guard: PassFile: ` and the cause, never the content |

- `Roots` nil means the roots of the host. A test or a company with its own root gives a pool. The pool then replaces the roots of the host.
- A `Guard` never changes after `New`. Many goroutines can use it at the same time.
- An app makes each guard one (1) time at its start, and keeps it. Each guard has its own connections.
- `(*Guard)(nil)` and `guard.Guard{}` keep every block closed, with `question_invalid`.
- `Version.String()` gives `1` or `current`.

**App pass (FR-017)**
- Form check: `\Ap2p_ap_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]\z`. The guard runs it on every value before use. The secret of an app (`p2p_as_`) fails it, so the package never sends one.
- `PassFile`: one (1) line break (`\n` or `\r\n`) at the end is allowed, and nothing else. `New` reads the file. When the last read began ten (10) seconds ago or more, the next check starts one (1) new read, unless an earlier read still runs. It does not wait for this read, and goes on with the pass that it has. If a later read fails, the last good pass stays.
- `Pass`: the guard calls the function one (1) time for each check, not for each try. The function runs in its own goroutine, and must be safe for calls at the same time. The guard stops waiting when the time limit ends, also if the function ignores its context. The function does its own caching. `New` does not call it.
- No error text and no printed guard shows a pass. The guard keeps the pass behind a function value, so `fmt.Printf("%+v", bills)` shows only an address.

## 4. Run: a check with a block

```go
err := bills.Run(ctx, session.UserID, guard.Facts{"organization": organization}, func() {
	showBills(w, organization)
})
```

Rule: `Run` returns nil exactly when the block ran to its end. In every other case the block did not run.

1. Refuse without a question: a guard that `New` did not make, a missing block, an empty caller, a caller or a fact that is not valid UTF-8, facts that JSON cannot express (sections 6 and 7).
2. Start the time limit. Get the app pass. If the limit or `ctx` has already ended, stop here with `Tries` 0.
3. Ask, with a maximum of one (1) retry (section 7).
4. Check the answer (section 8).
5. Look at the time limit and the context one (1) more time. If one of them ended, keep the block closed.
6. If the output is exactly `true`, call the block one (1) time, in the goroutine of `Run`.

- The time limit covers steps 2 to 5, never the block. Step 1 waits for nothing. The block uses the `ctx` of the app, and not one with the time limit of the guard.
- A panic of the block goes through `Run` unchanged.
- The block has no result. It puts a value or an error into a variable outside. Reason: an error from inside the block, such as `ErrDenied` of another guard, would otherwise look like the result of this check.

```go
var saved error
err := edit.Run(ctx, caller, facts, func() { saved = store.Save(ctx, page) })
if err == nil {
	err = saved
}
```

## 5. Output: a check without a block

This call is for policies that say more than yes or no (FR-023). It never runs a block.

```go
answer, err := limits.Output(ctx, session.UserID, guard.Facts{"organization": organization})
if err != nil {
	return err
}
var limit struct{ Amount int }
if err := json.Unmarshal(answer.Output, &limit); err != nil {
	return err
}
```

- `Answer.Output` holds the bytes of the JSON value as the node sent them.
- **No error does not mean yes.** The output `false` comes with a nil error. `Output` never returns `ErrDenied`.
- Everything else is a `*NoDecisionError`, with the same reasons as `Run`, except `output_not_boolean`.
- `Answer.Version` is the number that decided, also for `CurrentVersion()`.
- `Answer.Message` names the facts that the policy did not see (FR-007).

## 6. Errors

| Result | Meaning | How the app sees it |
|---|---|---|
| nil from `Run` | The block ran. | `err == nil` |
| denied | The output was exactly `false` (FR-024). | `errors.Is(err, guard.ErrDenied)`. Details: `errors.As` with `*guard.DeniedError` |
| no decision | Anything else (FR-024) | `errors.As` with `*guard.NoDecisionError`, then `Reason` |

`Run` and `Output` return only nil, `*DeniedError`, or `*NoDecisionError`. `ErrDenied` itself is never returned.

```go
var none *guard.NoDecisionError
switch {
case err == nil:
case errors.Is(err, guard.ErrDenied):
	http.Error(w, "You cannot see these bills.", http.StatusForbidden)
case errors.As(err, &none):
	log.Printf("bills: %v, decision %s", none, none.DecisionID)
	http.Error(w, "Try again later.", http.StatusServiceUnavailable)
}
```

**Error text**
- `p2p: denied: dec_01kd2m8x5v7q: The policy gave an output.`
- `p2p: no decision: version_not_found: This node does not have version 2.`
- Form: `p2p: denied: <DecisionID>: <Message>` and `p2p: no decision: <Reason>: <Message>`.
- The text is for logs, and never for the caller. It can name an address or a fact.

**Fields of NoDecisionError**

| Field | Content |
|---|---|
| `Reason` | one (1) of the twenty-two (22) values in section 2 |
| `Message` | the `message` of the node, also with an unknown state code, or a text of the package |
| `State`, `DecisionID`, `Bundle` | from the answer of the node. Empty if no valid answer came. A valid refusal with an unknown state code fills them too. |
| `HighestVersion` | only for `version_not_found`. If `Bundle` is empty, the node did not say it. |
| `Tries` | how many requests the check sent or tried to send: 0, 1, or 2 |

`Unwrap` gives `context.Canceled` for `canceled`, `context.DeadlineExceeded` for `timed_out`, and nil for everything else. Reason: an error of the function `Pass` could itself be `ErrDenied`, and must not look like "denied".

**Reasons from the node.** The guard decides from the last part of the state code: the operation, the HTTP status, and the case. It ignores the environment in front. No other field of an answer says the cause (FR-059). The names of the twelve (12) reasons are those of `x-causes` at `ask` in `p2p-d.openapi.yml`. The first list in section 2 has them all.

This table has every state code of `ask`, which is the operation `0001`.

| State code | Meaning | What the app sees | Second try |
|---|---|---|---|
| `0001-200-01`, output `true` | The policy gave an output. | `Run` runs the block and returns nil. `Output` returns the answer. | no |
| `0001-200-01`, output `false` | The policy gave an output. | `Run` returns "denied". `Output` returns the answer. | no |
| `0001-200-01`, any other output | The policy gave an output. | `Run` returns no decision, `output_not_boolean`. `Output` returns the answer. | no |
| `0001-400-00` | The request has a wrong form, or it is too big. | no decision, `bad_request` | no |
| `0001-401-02` | The app pass is missing or wrong, or someone deleted the app. | no decision, `app_not_proven` | no |
| `0001-403-03` | The app cannot use this lock. | no decision, `app_not_associated` | no |
| `0001-404-04` | The node does not know the lock. | no decision, `lock_unknown` | no |
| `0001-404-05` | The node does not have the version. | no decision, `version_not_found` | yes |
| `0001-404-0d` | The question asks for `current`, but no version of the lock is current on this node. | no decision, `version_not_found` | yes |
| `0001-422-06` | A fact is missing, empty, or wrong, or its name looks misspelled. | no decision, `fact_missing_or_wrong` | no |
| `0001-422-07` | The policy read a data set that is not filled on this node. | no decision, `data_set_unavailable` | no |
| `0001-422-08` | This node cannot load the policy. | no decision, `policy_not_loaded` | no |
| `0001-422-09` | The policy stopped with a mistake. | no decision, `policy_failed` | no |
| `0001-422-0a` | The policy used too much time, work, or memory. | no decision, `limit_reached` | no |
| `0001-429-0b` | Too many decisions run at the same time. | no decision, `node_overloaded` | yes |
| `0001-503-0c` | The node has no usable bundle. | no decision, `node_not_ready` | yes |
| any other code, or no code | This release does not know what happened. | no decision, `answer_invalid` | no |

- An answer counts as the table says only if it passes the checks of section 8.
- "Yes" in the last column means a maximum of one (1) retry, as section 7 says.
- The status and the case count together. The guard never guesses from the HTTP status alone, so an unknown code with 429 or 503 gets no second try.

**Reasons from the package**

| Reason | When | `Tries` | What helps |
|---|---|---|---|
| `caller_missing` | The caller is the empty text. | 0 | Check who the caller is before you use the guard. |
| `question_invalid` | The caller or a fact is not valid UTF-8, a fact has no JSON form or panics while it makes one, the block is nil, or `New` did not make the guard. | 0 | Correct the code of the app. `Message` says what is wrong. |
| `app_pass_unavailable` | `Pass` returned an error, a panic, or a text with a wrong form. The message does not repeat either. | 0 | Look at your function `Pass`. It must return a text from `p2p pass app`. |
| `timed_out` | The time limit ended, or the deadline of `ctx`. | 0, 1, or 2 | Look at the health of p2p-d, and at the network. If it happens only for one (1) lock, tell its owner. |
| `canceled` | The app canceled `ctx`. | 0, 1, or 2 | Usually nothing. The caller has left. |
| `node_unreachable` | The connection failed, it broke before the answer was complete, or the answer is no HTTP or has a header larger than 64 KiB. A node also cuts the connection after a mistake in its own code. | 2, or 1 if no time was left | Check the address, the network, whether p2p-d runs, and its log. |
| `node_not_trusted` | The certificate does not fit the roots or the name, or the other side does not speak TLS. | 1 or 2 | Check the certificate of p2p-d, the name in the address, and `Roots`. Never switch the check off. |
| `answer_invalid` | The answer is damaged, it has the status 101, it does not come from p2p-d, or it has no state code or one that this release does not know. | 1 or 2 | Check that the address leads to p2p-d, and not to another service. A plain 404 or 405 without a body means a wrong path or a wrong service. If the address is right, use a newer release of the guard. |
| `answer_mismatch` | The answer is about another lock or version. | 1 or 2 | Tell the team that runs p2p. This is never a normal case. |
| `output_not_boolean` | `Run` got an output that is neither `true` nor `false`. The policy needs `Output`. | 1 or 2 | Use `Output` for this policy, or name a version that returns true or false. |

## 7. The question, the time limit, and the retry

**Request.** `POST <Address>/v1/decisions`

```
Authorization: Bearer p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU
Content-Type: application/json
Accept: application/json
User-Agent: p2p-guard

{"lock":"lock_b7x4t1n8","version":1,"caller":"42","facts":{"organization":"acme"}}
```

- For the current version, `"version":"current"`.
- Without facts, the field `facts` is missing. `Facts{}` and nil mean the same.
- `json.Marshal` writes the facts. A nil slice, nil map, or nil pointer becomes `null`, and the node refuses that for a declared fact.
- The guard does not check names, types, or the size of the facts. The node does (FR-007, FR-008). Reason: only the node knows the version and its limits.
- The caller, the names of the facts, and facts of the Go type `string` must be valid UTF-8. Otherwise the reason is `question_invalid`. Reason: `json.Marshal` turns every invalid byte into the same character, so two (2) callers or two (2) organizations would become one (1).
- The guard does not look into lists, objects, and other Go types. The README tells developers to check such texts themselves.

**Connections**

| Rule | Value | Reason |
|---|---|---|
| Protocol | HTTP/1.1 only, set with `http.Protocols` | An ended try then closes its connection. With HTTP/2, a dead connection could serve the next checks too. |
| TLS | TLS 1.2 or newer, `RootCAs: options.Roots`, no other change | FR-020 |
| First try | transport 1, which keeps up to sixty-four (64) idle connections for thirty (30) seconds. No limit on open ones. | |
| Retry | transport 2, with `DisableKeepAlives: true` | It opens a new connection every time (FR-026). |
| Connecting in transport 1 | a quarter of the time limit for TCP, and the same for TLS: fifty (50) ms each by default | A dead machine then leaves time for the retry. |
| Connecting in transport 2 | the time limit, for each | Without a limit, attempts to connect go on in the background after the check. |
| Redirects | never followed. The guard calls `RoundTrip`, and not `http.Client`. | A redirect could carry the app pass away. |
| Hidden repeats of Go | off, with `GetBody = nil` on every request | Otherwise a check could send more than two (2) requests. |
| Proxy | none, also not from the environment | A variable for the internet must not close blocks. |
| Compression | off, with `DisableCompression: true` | A small answer cannot become a huge one. |
| Response headers | a maximum of sixty-four (64) KiB | |

**Time limit (FR-026)**
- `TimeLimit` is the time within which a check returns. The default is two hundred (200) ms, with the retry. One (1) exception: the guard cannot interrupt the reading of one (1) very large value, so such a check can return later. The block stays closed.
- The guard stops all work at nineteen twentieths (19/20) of it, which is one hundred and ninety (190) ms by default. Reason: the return itself also needs time.
- An earlier deadline of `ctx` wins.
- The first try can use all of the time that is left. A node can need one hundred and fifty (150) ms for a correct answer: fifty (50) ms to wait and one hundred (100) ms to decide.

**Retry.** A maximum of one (1) for each check, and only if the time limit has not ended. It starts at once, without a pause, with the same bytes and the same app pass.

| Result of the first try | Retry |
|---|---|
| `node_unreachable` | yes |
| a valid answer of the node (section 8) | as the table in section 6 says: yes for `404-05`, `404-0d`, `429-0b`, and `503-0c`, and no for all others |
| `timed_out`, `canceled` | no, because no time is left |
| every other reason | no |

- After `404-05`, `404-0d`, `429-0b`, or `503-0c`, the guard closes the connection of the first try. Take it from `httptrace.ClientTrace.GotConn`. Reason: the next checks then do not go to the same node again. A check at the same moment can already have taken this connection. It then uses its own retry.
- The retry never asks about another version.
- The result of the retry counts. One (1) exception: if the retry got no valid answer from p2p-d and the first try did, the result of the first try counts. A valid refusal with an unknown state code is a valid answer here. Example: first `version_not_found`, then a timeout gives `version_not_found` with `Tries` 2.
- A new connection leads to another node only if the address stands for several nodes, such as behind a load balancer.

## 8. How an answer is checked

The guard goes through these steps in order. The first step that fails gives the reason.

A valid answer is one of these two (2). Sections 6 and 7 use the word in this sense.
- a success that passes steps 1 to 9, also if a later step fails
- a refusal that passes steps 1 to 6 and has the form of a valid refusal below

| # | Check | Reason if it fails |
|---|---|---|
| 1 | The certificate fits the roots and the name in the address. | `node_not_trusted` |
| 2 | The whole body arrived in time. | `timed_out`, `canceled`, or `node_unreachable` |
| 3 | The body has a maximum of sixteen (16) MiB (16,777,216 bytes). | `answer_invalid` |
| 4 | There is one (1) `Content-Type`, and it is `application/json`, with or without parameters. There is no `Content-Encoding`. | `answer_invalid` |
| 5 | The body is one (1) JSON object in valid UTF-8, with only white space around it. | `answer_invalid` |
| 6 | No name at the top level is there two (2) times. This also holds for a name that the guard does not know. One (1) such name alone is no mistake, see "Unknown fields" below. Compare the names after the decoding of JSON, so `"\u006futput"` is `output`. Capital letters count. | `answer_invalid` |
| 7 | If the status is not 200, the body is a refusal, see below. | the reason of its state code (section 6), or `answer_invalid` |
| 8 | All seven (7) fields of `Answer` are there with their exact names and their types. | `answer_invalid` |
| 9 | `state` matches `^[a-z0-9]+/p-p2pd-0001-200-01$`. | `answer_invalid` |
| 10 | `lock` is the lock of the guard, byte for byte. | `answer_mismatch` |
| 11 | `version` is the number of the guard. A guard for the current version accepts every number from 1 on (FR-022). | `answer_mismatch` |
| 12 | Only for `Run`: `output` is the JSON value `true` or `false`. | `output_not_boolean` |
| 13 | The time limit and `ctx` have not ended. | `timed_out` or `canceled` |

**Unknown fields.** The guard ignores a field that it does not know, in an answer and in a refusal. It never looks at the value. Reason: a newer node can then add a field without closing every block of apps with an older guard.
- Capital letters count, so `Output` is an unknown field. An answer with `Output` in place of `output` has no `output`, and fails step 8.
- `{"output":false,"Output":true}` with all other fields is thus a correct "denied".

**Types in step 8**

| Field | Rule |
|---|---|
| `output` | any JSON value, also `null`. The guard does not look inside. |
| `lock`, `message` | text |
| `version` | digits only, from 1 to 9007199254740991. `1.0`, `1e0`, and `"1"` are wrong. |
| `bundle` | text, `^[0-9]+-[0-9]+$` |
| `decision_id` | text, not empty |
| `state` | text |

**A valid refusal (step 7)** has all of this:
- The fields `message` and `state` are there, and both are texts.
- `decision_id` and `bundle` can be missing. If they are there, they are texts.
- `highest_version` can be missing. If it is there, it has only digits, from 0 to 9007199254740991.
- `details` can be missing. The guard ignores its value, and every field that it does not know.
- `state` matches `^[a-z0-9]+/p-p2pd-0001-([0-9]{3})-[0-9a-z]{2,}$`, and its status is the HTTP status of the answer. The form alone makes a refusal valid, also with a case that the guard does not know.
- Example of a wrong one: a load balancer answers 502 with HTML. The reason is `answer_invalid`.

**How to read the JSON.** Do not use `json.Unmarshal` for the whole answer. It takes `OUTPUT` for `output`, and with a repeated name the last one wins, so `{"output":false,"OUTPUT":true}` would open the block. Read the top level with `json.Decoder.Token`, and each value into a `json.RawMessage`. Keep the values in a map with the exact name, refuse a name that is already in it, and take only the known names out of it. A field of the type text must begin with `"`, because `json.Unmarshal` accepts `null` for a text without an error.

**Known limit.** An answer does not say to which question it belongs. The guard trusts the party that holds the certificate of the node. If this party makes a mistake, such as a broken load balancer, it could give the answer of one (1) question to another question about the same lock. The guard cannot notice this.

## 9. Failure tests of the package (SC-004)

**Time limits in tests.** A case without a timeout sets `TimeLimit` to ten (10) seconds. A case with a timeout sets it to two (2) seconds, and expects the return within these two (2) seconds. One (1) test inside the package checks that `New` turns zero into two hundred (200) ms. Reason: many tests can run on the same machine at the same time, and the default would give wrong timeouts there.

**Harness.** Each test uses `httptest` with TLS on a random port, and the certificate of the server as `Roots`. `InsecureSkipVerify` is nowhere. A counter in the block counts its runs, and a counter in the server counts the requests. Each case checks all of these:
- the block ran zero (0) times
- the exact `Reason`, or `ErrDenied`
- `Tries` and the counter of the server
- if a timeout is part of the case, the check returned within `TimeLimit`

Rule: every test function also runs one (1) control in the same harness with the output `true`. Its block must run one (1) time. Without it, zero (0) runs prove nothing.

**Samples.** `testdata/answers/` holds the body of each answer example of `ask` in `p2p-d.openapi.yml`, unchanged, as `<status>-<case>.json`, such as `404-05.json`. The five (5) examples for 200 are `200-01-allowed.json`, `200-01-current.json`, `200-01-denied.json`, `200-01-data.json`, and `200-01-hidden.json`.

| Test | Cases | Expected |
|---|---|---|
| `TestFailureRefusals` | all thirteen (13) refusals from the samples | the reason that section 6 gives for the state code. Two (2) requests for `404-05`, `404-0d`, `429-0b`, `503-0c`, else one (1) |
| `TestFailureUnknownCode` | valid refusals with `404-zz`, `422-zz`, `429-zz`, and `503-zz`, and with `422-0b`, which is a known case with another status | `answer_invalid` with this code in `State`, one (1) request |
| | a refusal without `state`, with `null` as `state`, and with the operation `0002` in it | `answer_invalid`, one (1) request |
| | a correct yes with `200-zz`, and one with the operation `0002` | `answer_invalid`, one (1) request |
| `TestFailureOutputs` | `false` | `ErrDenied` |
| | `"true"`, `"false"`, `""`, `0`, `1`, `null`, `[]`, `[true]`, `{}`, `{"allow":true}` | `output_not_boolean` |
| `TestFailureDamagedAnswer` | cut in the middle with a correct length, empty, `True`, second object behind the first, text behind it, invalid UTF-8, a JSON list, a JSON `true` alone | `answer_invalid` |
| | `output` two (2) times, also one (1) time as `"\u006futput"`. An unknown field two (2) times. `Output` in place of `output`. `Decision_id` in place of `decision_id` | `answer_invalid` |
| | each of the seven (7) fields missing, each with a wrong type, `null` for each except `output` | `answer_invalid` |
| | more than sixteen (16) MiB, `Content-Encoding: gzip`, `Content-Type: text/html` or none | `answer_invalid` |
| `TestFailureUnknownField` | `output:false` with `Output:true` | `ErrDenied` |
| | `output:null` with `OUTPUT:true` | `output_not_boolean` |
| | a refusal `lock_unknown` with an unknown field and with `output:true` | `lock_unknown` |
| | a refusal with an unknown field two (2) times | `answer_invalid` |
| `TestFailureWrongStatus` | a correct yes with 201, 202, 403, 404, and 500. A refusal with 200. A refusal whose state has another status. HTML with 502. | `answer_invalid` |
| `TestFailureOtherLockOrVersion` | another lock, the lock in capital letters, another version, each with `true` | `answer_mismatch` |
| | the same for a guard with `CurrentVersion()`: another lock | `answer_mismatch` |
| | version 0 and version -1 for `CurrentVersion()` | `answer_invalid` |
| `TestFailureTimeout` | no answer, a stop in the middle of the body, a complete body that never ends, a yes after the time limit, a yes after an earlier deadline of `ctx` | `timed_out`, one (1) request |
| `TestFailureCanceled` | `ctx` canceled before the check, and during it | `canceled` |
| `TestFailureStoppedNode` | nobody listens | `node_unreachable`, `Tries` 2 |
| | a listener that never answers TLS | `timed_out`, and no goroutine is left after one (1) more time limit |
| | a connection that breaks in the middle of the body, two (2) times | `node_unreachable`, two (2) requests, never three (3) |
| | a server that cuts the connection without an answer, as after a panic (`panic(http.ErrAbortHandler)`) | `node_unreachable`, two (2) requests |
| `TestFailureWrongService` | unknown root, certificate for another name, plain HTTP on the port | `node_not_trusted`, zero (0) requests |
| | 404 and 405 without a body | `answer_invalid`, one (1) request |
| | 301, 302, 307, and 308 to a server that says yes | `answer_invalid`, and the second server gets zero (0) requests |
| `TestFailureNotAsked` | empty caller, caller `"\xff"`, fact `"a\xff"`, name of a fact `"o\xff"`, a function as a fact, nil block, nil guard, `Guard{}` | section 6, zero (0) requests |
| | `Pass` gives an error, `ErrDenied`, the secret of an app, an empty text | `app_pass_unavailable`, not `ErrDenied`, zero (0) requests |
| | `Pass` never returns | `timed_out`, zero (0) requests |
| `TestFailureRetryAlsoFails` | `404-05`, then no answer. `404-05`, then another lock with `true`. `503-0c`, then `false`. `404-05`, then a valid refusal with `404-zz`. | `version_not_found`. `answer_mismatch`. `ErrDenied`. `answer_invalid` with `404-zz` in `State` |
| `TestFailureStandIn` in `guardtest` | nothing allowed. Allowed, but with another lock, version, caller, fact, or one (1) more fact. Number allowed and `current` asked, and the other way round. | `lock_unknown` |

**More tests of the package**
- `TestUnknownFieldOpens`: a correct yes with an unknown field opens the block one (1) time, and so does `output:true` with `Output:false`.
- `TestRetryOpensNewConnection`: the server compares `RemoteAddr`. The retry has a new one, and the check after it does not use the connection of the first try.
- `TestPassFileIsReadAgain`: with `testing/synctest`, ten (10) seconds pass without waiting.
- `TestNoPassInText`: no error and no printed guard shows the pass or the secret.
- `TestManyChecks`: sixty-four (64) goroutines with `-race`, half of them denied. No block of a denied caller runs.
- `TestOnlyStandardLibrary`: `go list -deps` names no module except `guard`.
- `TestReadme`: every Go block of `README.md` is in `example_test.go`, line by line, and the counted example has a maximum of ten (10) lines (SC-009).

**What belongs to others.** The guard sees only answers. That a policy really fails in the cases of FR-009, that a real node stops, and that a real node and the guard fit, is tested in the repository `p2p` with the real p2p-d and this package.

Proof, from the root of `p2p-d`: `cd pkg/guard && go vet . ./guardtest && go test -race -count=1 . ./guardtest`

## 10. guardtest: the stand-in for tests (FR-027)

```go
package guardtest

type Question struct {
	Lock    string
	Version guard.Version
	Caller  string
	Facts   guard.Facts
}

type Node struct{ /* only unexported fields */ }

func New(t testing.TB) *Node
func (n *Node) Options() guard.Options
func (n *Node) Guard(lock string, version guard.Version) *guard.Guard
func (n *Node) Allow(q Question)
func (n *Node) Deny(q Question)
func (n *Node) Answer(q Question, output any)
func (n *Node) Refuse(q Question, reason guard.Reason)
func (n *Node) Questions() []Question
```

| Call | What it does |
|---|---|
| `New` | Starts a small HTTPS server on `127.0.0.1` with a random port, and stops it with `t.Cleanup`. |
| `Options` | Address, app pass, and roots of the stand-in, and a time limit of ten (10) seconds. For code that makes its own guard. |
| `Guard` | `guard.New` with these options. It ends the test if that fails. |
| `Allow`, `Deny` | The output of this question is `true`, or `false`. |
| `Answer` | The output is this value, written with `json.Marshal`. |
| `Refuse` | The node refuses the question. `reason` must be one (1) of the twelve (12) reasons from a node. The answer has the state code of this reason from section 6. For `version_not_found`, this is `404-05` if the question names a number, and `404-0d` if it asks for the current version. Its `message` is the text of the column "Meaning" there. |
| `Questions` | Every question that arrived, in order. A retry is a question of its own. A request with a wrong form or another app pass is not in the list. |

- The app under test uses a real guard, with all checks of section 8. The package `guard` therefore needs no door for tests.
- `New` needs a `testing.TB`, so a program outside of a test cannot make a stand-in.
- **Everything that the test did not name gets a refusal** with `lock_unknown` (`404-04`) and the message `The test did not allow this question: ` and the question. The stand-in also writes it into the log of the test. It is not `false`. Reason: a typing mistake in the test would otherwise look like a correct "denied".
- A question fits only if the lock, the version, the caller, and all facts are equal. The version is compared as asked, so `VersionNumber(1)` and `CurrentVersion()` differ. Facts are compared as JSON values, and nil equals `Facts{}`.
- If a test names a question two (2) times, the last call counts.
- For `CurrentVersion()`, the answer names version 1.
- An answer has every field that the API gives it for its state code. The values that the test does not choose, such as `bundle`, `decision_id`, `highest_version`, and the environment `dev`, are those of the examples in `p2p-d.openapi.yml`.
- The facts in `Questions` come from JSON. A number is a `json.Number`, a list is `[]any`, and an object is `map[string]any`. Do not compare them with `reflect.DeepEqual` with the facts that you sent.
- There is no "allow everything".
- The stand-in answers `bad_request` to a question whose JSON a node refuses: a name two (2) times in one object, half of a character such as `\ud800`, or bytes that are not UTF-8. A fact of the type `json.RawMessage` can have such a mistake.
- A wrong lock, a zero version, an empty caller, or a value without a JSON form ends the test with `t.Fatal`. Call these methods only from the goroutine of the test.

```go
func TestBillsPage(t *testing.T) {
	node := guardtest.New(t)
	node.Allow(guardtest.Question{
		Lock: "lock_b7x4t1n8", Version: guard.VersionNumber(1),
		Caller: "42", Facts: guard.Facts{"organization": "acme"},
	})
	bills := node.Guard("lock_b7x4t1n8", guard.VersionNumber(1))
	if got := page(t.Context(), bills, "42"); got != "bills" {
		t.Fatal(got)
	}
	if got := page(t.Context(), bills, "43"); got == "bills" {
		t.Fatal("caller 43 got in")
	}
}
```

## 11. The short example (SC-009)

```go
bills, err := guard.New("lock_b7x4t1n8", guard.VersionNumber(1), guard.Options{
	Address:  "https://p2p-d.example.com",
	PassFile: "/run/secrets/p2p/app-pass",
})
if err != nil {
	return err
}
```

This part stands at the start of the app. The next one stands in the code that answers a request:

```go
err := bills.Run(ctx, session.UserID, guard.Facts{"organization": organization}, func() {
	showBills(w, organization)
})
```

- Count: every line of both parts without the lines of the block, plus the `import` line of the package. That is nine (9) and one (1), so ten (10).
- The example has two (2) parts on purpose. Each guard keeps a connection of its own open for thirty (30) seconds. A guard for each request would thus leave one (1) open connection for each request, in the app and at the node.

## 12. What the documentation for developers says

`pkg/guard/README.md` has these parts, in this order.

1. **The short example** of section 11, and how to get an app pass (`p2p pass app`).
2. **Rules.** Each with one (1) sentence for the reason (FR-025):
   - Write the lock and the version in your code or your settings. Never take them from a request.
   - Check first who the caller is. Take the caller from that login, such as a session or a signed token, and never from an ordinary field of a request.
   - Look up the facts about the thing that you open yourself. Example: load the bill, and send the organization that is stored with it, not the one in the address.
   - After "no decision", keep the block closed. Do not ask another version, because a stranger could cause "no decision" on purpose.
   - Check that texts inside lists and objects are valid UTF-8 if they come from outside. The guard checks only the caller, the names of facts, and facts that are a single text.
   - After a deadline or an error, do not run the code of the block in another way.
3. **Number or current.** A number never changes its policy. With `CurrentVersion()`, an owner of the lock changes your decisions without a change in your code, and for a few seconds two (2) nodes can use different versions (FR-064).
4. **Denied and no decision.** The `switch` of section 6. Suggest 403 for "denied" and 503 for "no decision". Log `Reason` and `DecisionID`. Show the caller neither.
5. **What each reason means and who can help.** All twenty-two (22) reasons, with the column "What helps": from the table at the schema `Error` in the API for the twelve (12) of a node, and from section 6 for the ten (10) of the package.
6. **Facts that do not count.** The message of an answer names a fact that the policy does not declare. Call `Output` one (1) time during development, and read `Message`.
7. **Output.** The example of section 5, and the sentence "No error does not mean yes".
8. **Time.** The two hundred (200) ms, the one (1) retry, and that a new connection needs several nodes behind the address to help.
9. **Tests.** The example of section 10.
10. **Two (2) example policies** (FR-025). One keeps two (2) organizations apart. One has services as callers. `policy-file.md`, section 15, has their exact content and their test cases. The README only shows both policies and names these paths from the root of the repository `p2p-d`:
    - `examples/policies/organizations/`, with `policy.star`, `contract.json`, and `data.json`
    - `examples/policies/services/`, with the same three (3) names
11. **Apps in other languages.** An app without this package must do all of this:
    - check the certificate, follow no redirect, and set a time limit
    - open only if the status is 200 and `output` is exactly `true`
    - compare `lock` with its question, and `version` too if it asked for a number
    - take only the exact name `output`, not `Output`, and refuse an answer that has a name two (2) times
    - ignore fields that it does not know
    - keep the block closed after everything else

## 13. What other parts must do

| Part | Rule |
|---|---|
| p2p-d, `ask` | Sends `Content-Type: application/json` with every answer, and never `Content-Encoding`. |
| p2p-d, server | Accepts HTTP/1.1. Keeps an idle connection for sixty (60) seconds (`config.md`, section 10). Reason: the guard keeps its own for thirty (30) seconds, so the guard closes first. |
| p2p-d, `ask` | A later release can add a field to `Answer` or `Error`. An older guard ignores it, so a reason to keep a block closed must never be only in a new field. |
| p2p-d, `ask` | A new case for 200 closes every block of apps with an older guard, because step 9 of section 8 accepts only `200-01`. A new case for a refusal is `answer_invalid` for an older guard, without a retry. |
| p2p-d | After a panic outside a policy, it cuts the connection without an answer. An unknown address or method gets a plain 404 or 405 without a body (`credentials.md`, section 9). |
| Load balancers | Do not end TLS with a certificate that the app does not know, and do not change the body. |
| Samples | Whoever changes the samples of the answers of `ask` in `p2p-d` also changes `pkg/guard/testdata/answers/`. The tests of the guard only read these files. The module of the guard has no `require`, so its tests use `httptest`, and not the test helpers of the node. |
| Repository `p2p` | Holds the API files and the proof over both programs. The proof compares the samples of the answers of `ask` in `p2p-d` and the files in `pkg/guard/testdata/answers/` with the examples in `p2p-d.openapi.yml`. |
