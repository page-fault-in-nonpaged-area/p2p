# Research: technical decisions of the plan

This document says what we chose, why, what we left out, and what nobody has checked. It gives no forms and no field names. The documents in the last column of the first table own those.

- "Measured" means that a program ran. "Calculated" means that a program or a person computed it. "Read" means that it comes from a page or from source code. Everything else is a judgement.
- All measurements are from 2026-12-22 to 2026-12-24. The older ones ran on a shared Linux machine with 20 processors and 17 GB of memory. The tests of the finished code run on a second shared machine with 20 processors. Other work ran on both at the same time, so all times are rough.
- "Finished" means that a part of p2p is built and tested. Both complete programs run. The finished p2p-m keeps its state in files of its own. With Postgres (section 8), only test programs have run. A time or size in the specification is a target until `proof/RESULTS.md` has a result for it.
- `decisions.md` has the reasons for the rules of p2p itself. This document has the reasons for how we build it.

| # | Subject | Decision | Exact rules in |
|---|---|---|---|
| 1 | Go | 1.26.0 for both services, 1.25.0 as the minimum for the guard | `guard.md` |
| 2 | HTTP server | `fasthttp` with `fasthttp/router`, HTTP/1.1 only | `credentials.md`, sections 8 and 9, and `config.md`, section 10 |
| 3 | Starlark | starlark-go at one pinned commit, with our own guards | `policy-file.md` |
| 4 | Data in memory | One compact block for each data set | section 4 here |
| 5 | S3 client | `aws-sdk-go-v2` | `config.md`, `storage-format.md` |
| 6 | Writes to the storage | No condition. Always the same bytes under the same name | `storage-format.md`, section 8 |
| 7 | Test server | `gofakes3` and a small HTTPS server of our own, inside the test | section 7 here |
| 8 | State of p2p-m | Postgres, in normal tables with one row for each entry | `database.sql` |
| 9 | Signature | Ed25519 in a DSSE envelope | `storage-format.md`, section 3 |
| 10 | Large data sets | Cut at keys, by their hash | `storage-format.md`, section 5 |
| 11 | YAML | `go.yaml.in/yaml/v4` | `config.md` |
| 12 | Records | A buffer in memory, and a command that sends JSON lines to stdout, a file, or HTTPS | `records.md` |
| 13 | Repositories | One for each service, one for the specification. The guard is a module of its own | section 13 here |
| 14 | Comparison with OPA | OPA v1.23.3, unchanged and as a program of its own | section 14 here |
| 15 | Tests | Tests beside the code, with a control for each "closed". They run on a test machine, and a second agent checks each part | section 15 here |
| 16 | Agents | A copy of the repository for each part, and one integrator | section 16 here |
| 18 | JSON | `github.com/go-json-experiment/json`, only in `strictjson` | `storage-format.md`, section 2.1 |
| 19 | Periodic work | A scheduler calls a local port. The program decides what is due | `commands.md`, section 1.8 |

Section 17 lists what must still be measured.

All direct dependencies of the module `p2p-d`:

| Module | Version | For |
|---|---|---|
| `go.starlark.net` | `v0.0.0-20261221180255-43101ead1d42` | policies |
| `github.com/valyala/fasthttp` | v1.82.0 | HTTP server |
| `github.com/fasthttp/router` | v1.5.4 | addresses of the HTTP server |
| `github.com/go-json-experiment/json` | v1.27.2 | strict and canonical JSON |
| `github.com/aws/aws-sdk-go-v2` with `config` (v1.34.3), `credentials` (v1.22.3), and `service/s3` (v1.119.3), and `github.com/aws/smithy-go` (v1.32.0) | v1.51.2 | storage |
| `go.yaml.in/yaml/v4` | v4.0.0 | config files |
| `golang.org/x/sys` | v0.50.0 | the terminal of the program `p2p` |
| `github.com/johannesboyne/gofakes3` | v1.4.0 | tests only |

p2p-m gets the shared code as a copy (section 13), and needs the same versions. Only p2p-m also needs `github.com/jackc/pgx/v5` v5.13.0, for its database (section 8). The guard has no dependency (FR-021). A new dependency needs a reason (constitution, principle VI).

## 1. Go version and toolchain

**Decision.** The modules of both services say `go 1.26.0`, without a `toolchain` line. The guard is a module of its own with `go 1.25.0`, no `toolchain`, and no `require`.

**Rationale**
- The code checker of the project owner is built with Go 1.26. Measured: it cannot scan a module that says `go 1.27`, and ends with an error.
- `fasthttp` v1.82.0 and the JSON library both ask for at least Go 1.26 (read in their `go.mod`).
- The number in the `go` line is a [minimum](https://go.dev/ref/mod#go-mod-file-go) for everyone who imports the module. Apps import only the guard, so only its number must be low. The current services of the project owner use Go 1.25.0.

**What Go 1.26 costs.** Go 1.27 has `encoding/json/v2` and `jsontext` without an experiment ([notes](https://go.dev/doc/go1.27)). In Go 1.26 we take the same code from a library (section 18).

**The guard differs.** It uses `encoding/json` with a strict reader of its own (`guard.md`, section 8). A library would be a dependency for every app.
- `go build` does not notice every function that is newer than Go 1.25. Measured: it accepts `errors.AsType` and `http.ClientConn` in the guard, and `go vet` refuses both. `go vet` therefore always runs for the guard.

**Alternatives considered**
- *Go 1.27 for the services:* strict JSON in the standard library, but no check of the code.
- *Go 1.25.0 for everything:* one number, but too old for both libraries.
- *Go 1.26.0 for the guard:* every app would first have to move to Go 1.26.

**When to look again.** As soon as the code checker accepts Go 1.27, the services can move. Then `strictjson` can use the standard library.

**Not verified**
- The guard ran one time with a real Go 1.25.0: `go vet` is clean, and all tests pass. No program repeats this run yet, because the image for the tests has Go 1.26.
- Go 1.25 has had no support since Go 1.27 came out ([policy](https://go.dev/doc/devel/release)).

## 2. `fasthttp` against `net/http`

**Decision.** Both services use `fasthttp` with `fasthttp/router`, on both ports. The public port has TLS in the process, and speaks only HTTP/1.1. The guard and the client for the storage use `net/http` as clients.

**Rationale.** Speed is a goal of p2p-d (SC-001), and `fasthttp` is clearly faster. Measured:

| Server | Questions per second, median | Range of 6 runs | Processor time per question, median | Slowest 1% begins at |
|---|---|---|---|---|
| `net/http` of Go 1.27.5 | 153,900 | 140,600 to 156,100 | 25.0 µs | 1.5 to 1.7 ms |
| `fasthttp` v1.82.0 | 224,100 | 214,400 to 228,400 | 17.0 µs | 0.9 to 1.1 ms |

- Setup: TLS with an ECDSA P-256 certificate, HTTP/1.1, 64 open connections, `GOMAXPROCS=4` for the server. The client was one `fasthttp` program on the same machine. 6 pairs of runs with 4 seconds each, in alternating order.
- Both servers did the same work: SHA-256 of the app pass, a strict decode of an 82-byte question with `encoding/json/v2`, and the seven fields of an answer.
- There was no policy, no record, and no limit on simultaneous decisions. The result is thus a difference of about 8 µs for each question, and not a ratio for p2p.
- Do not divide these numbers by the numbers for OPA in section 14. Those runs had no TLS and another client.
- p2p-m does not need this speed. It uses the same server, so that both services share one form.

**What it costs**
- Five modules in the program beside `fasthttp` itself. Counted with `go list -deps`: the router and four that `fasthttp` or the router bring.
- No HTTP/2. The guard speaks HTTP/1.1 only in any case (`guard.md`, section 7).
- The context of a request does not end when the client goes away. It ends only when the server stops. Read in the source of v1.82.0.
- The values of a request are valid only until the handler returns. Whatever lives longer must be copied. A mistake there would mix two questions.

**What we had to build around it.** Everything here is in `ports/v1/http`. The numbers come from tests over TLS with a first form of this code.

| Behaviour of `fasthttp` | What our code does |
|---|---|
| With bodies as a stream, its own limits for the size stop nothing. A chunked body has no limit at all | It counts the bytes itself |
| It does not skip a body that nobody read, and takes the rest as the next request | It closes the connection, except if the body was read to its end |
| If a server closes while the client still sends, the client often loses the answer. Measured without a stream: 20 of 50 clients saw the 400 | It sends the answer, throws away what arrives for a maximum of 500 ms, and then closes. Measured: a client that sent 64 MiB with a wrong secret saw the 401 in 200 of 200 tries |
| It reads a complete `multipart/form-data` body into files before the handler runs, without a credential | This is switched off |
| It can report a normal end if a connection breaks in the middle of a body | It compares the received bytes with the announced size. For a chunked body, only the JSON decoder can notice it |
| It accepts `Content-Length` together with `Transfer-Encoding: chunked`, and keeps the connection | Our code must close it after the answer, as RFC 9112 asks |
| It does not catch a panic. One mistake ends the program | A handler for panics cuts only this connection |
| At the stop it ends the contexts of all running requests at once | Questions, the dump, and the load get a context of the program that ends only after the ports have stopped. `pull_bundle` and `send_records` get one that ends with the stop signal |
| A stop that comes before the server accepts connections does nothing | The program closes both listeners itself, before it stops the servers |
| A silent connection holds the stop until its time limit | Each server has a limit for reading that is shorter than the limit of the stop |
| It writes bytes of a broken connection into the standard logger of Go. These can be entries of a team | The program turns off this logger, and only counts such connections |
| If no byte of a body arrives in time, no handler runs | The answer is a plain 408 without a state code (`credentials.md`, section 9) |

- A time limit on the context of `fasthttp` is expensive. Measured with 100 requests at the same time: it starts one more goroutine for each request, and takes about 2.5 µs. On a context of the program, it starts none and takes about 0.8 µs. A question uses neither.
- Writing an answer takes about 0.9 µs and 192 bytes with `encoding/json`. By hand it was 0.16 µs. We did not take that, because each text then needs quoting of our own.

**Alternatives considered**
- *`net/http`:* no dependency, HTTP/2, and a context that ends with the client. It costs about 8 µs more for each question. This document chose it before. The measurement above, and the speed that the project owner asks for, decided against it.
- *TLS in a proxy in front of the node:* FR-020 asks for encryption of all traffic to and from a node. A proxy would also be one more program to run.
- *gRPC:* the project owner chose HTTP, and the API files fix it.

**Proven since the first version of this page**
- Both complete programs run as child processes in tests of their repositories, with TLS and the real commands. The tests cover each row of the table of behaviours, clients that never end, slow clients, and a stop at every moment.
- After 1,000,000 connections one after the other, a node had 10 goroutines and 10 open files, and used 2 to 4 MB more memory.
- A connection that a client opens early and does not use got a plain 408 after 5 seconds, and the client could take it for the answer to its first question. Both services now end such a connection without an answer (`config.md`, section 10).

**Not verified**
- The ten rounds of SC-001 on a quiet machine. Section 14 has a first measurement, with TLS and records on for both systems.

## 3. Starlark pin and guards

**Decision.** We pin starlark-go at commit `43101ead1d42` of 2026-12-21. p2p puts its own guards around operators, built-in functions, and methods. A closed list says what a policy can use.

**Rationale for this commit**
- The project has no release tags, so a commit is the only exact name.
- [4f4267fb140d](https://github.com/google/starlark-go/commit/4f4267fb140d) repairs a crash in five methods of `set`. [bcb1a1a55bf9](https://github.com/google/starlark-go/commit/bcb1a1a55bf9) repairs a leak of iterators.
- [de228787c8fb](https://github.com/google/starlark-go/commit/de228787c8fb) counts ten steps for each function entry, after each call, and for each jump back in a loop. It looks for a stop only there. Step limits from before this change mean something else.

**Rationale for guards**
- Starlark has no memory limit. Its step limit does not see work inside one operation. Measured on the test server: `list(range(300000000))` took 2.4 GB, and repeated doubling ended the process without limits. With limits, a text of 1 GB, a list of 4.8 GB, and repeated doubling were each refused within 2 ms. These are single runs.
- A guard adds the cost to the step counter before it does the work. Work, time, and memory then end the policy in one way (FR-011).
- Built-in functions need no rewrite, because names that p2p gives come before those of Starlark. Operators and attribute reads need a rewrite of the syntax tree.
- Loading counts work and never time (`policy-file.md`, section 8). A busy node must reach the same verdict as p2p-m (FR-036).

**What this means for old numbers**
- "The limit of 100,000 steps stops a list after about 4,800 rules" in `decisions.md` is no longer true. A loop now has fewer than 10,000 turns. With two guarded operations in each turn, about 3,000 turns are left. This is calculated.
- "4 to 6% for lookups and 39% in the list of rules" is the cost of the guards of the first test server. It had fewer guards and an older commit.

**Alternatives considered**
- *The commit `5395d018f003` that the project owner's code already uses:* it has the crash, and counts steps in the old way.
- *An engine of our own:* running the policy took 0.7 of about 20 µs of processor time for a question. There is little to win.
- *Another language, such as Rego or WebAssembly:* the project owner chose Starlark.
- *One process for each policy with a memory limit of the system:* real memory limits, but each question would need a call into another process. Not measured.

**Proven since the first version of this page**
- The real engine with its guards for the pinned commit passes all sample cases of `policy-file.md`, and the cases with a number of steps that was calculated by hand.
- `TestClosedListOfNames` and `TestClosedListOfMethods` compare the closed list with `starlark.Universe` and `AttrNames()`. An upgrade with a new built-in function therefore fails in the tests, and not on a node.
- A policy that never ends stops about 28 ms after its limit of 100 ms. The slowest file of 256 KiB that agents made for this purpose needed 7.2 s to load.

**Not verified**
- The cost table and the default of 100,000 steps are judgements. The limits of loading are decided and fixed (`policy-file.md`, section 8, also has what they let in).
- Hostile policies can still use much memory. `policy-file.md` calculates about 16 GB for 250 MiB of files made for this purpose. The specification accepts that a hostile policy can stop a node.

## 4. One compact block for each data set

**Decision.** A node keeps a data set in one block: a text with all keys, sorted, the end of each key, the number of the value of each entry, a text with all different values, and an index with 32 bits of each key's hash. A value becomes a Starlark value only when a policy reads it. A policy sees it as a read-only table. The project owner chose the block.

**Rationale.** Measured with 1,000,000 entries, a key with two parts, and lists of roles as values. All three forms gave the same answers in 18,000 comparisons.

| Form | Memory for each entry | Time to prepare | One garbage collection | One changed value in place |
|---|---|---|---|---|
| Starlark dictionary | 210 bytes | 487 ms | 53 ms | 482 ms |
| Go map, key as one text | 106 bytes | 139 ms | 20 ms | 281 ms |
| **Block** | **43 bytes** | **88 ms** | **0.8 ms** | **2.6 ms** |

Over HTTP without TLS, with two processors for the server:

| Form | Questions per second | Memory of the process |
|---|---|---|
| Starlark dictionary | 83,668 | 498 MB |
| Go map | 91,204 | 234 MB |
| **Block** | **95,337** | **97 MB** |
| OPA, default setting (three short runs) | about 31,000 | 480 MB |

- The block is not faster than the Go map: the ratio is 0.98, with a range from 0.92 to 1.05. It wins with less than half of the memory, and with changes that are about 100 times faster.
- A rule that we fixed before the runs asked for one of these to justify a more complex form. The rule was: 10% more questions per second, 25% faster slow answers, or half of the memory.
- A changed value copies only the numbers of the values. A new or removed key makes a new block beside the running decisions.

**Changes since the measurement.** The keys are now a `string` and no longer a `[]byte`, so that going through a table copies nothing. A value that no entry uses any more is overwritten with zero bytes at once, because FR-037 wants a deleted value out of the memory. Its place in the list goes when more than 25% of the places are unused. To remove each place at once would make one changed entry about four times slower in a set with 1,000,000 different values. The builder refuses a set with more keys or bytes than 32 bits can count, because the old code wrapped around without a sign. The different values are now canonical JSON in one text, and no longer Starlark values. Only a value with more than 256 bytes stays as a Starlark value. Each read of a smaller value builds it new, so its bytes count against the memory limit of the decision. Reason: a small `dict` of starlark-go takes 512 bytes, and the garbage collector must follow every pointer. A question with one lookup takes the same time as before (about 0.8 µs in the engine), and a table with 1,000,000 entries is built about five times faster.

**The memory limit of the Go runtime.** A node calls `debug.SetMemoryLimit` with the larger one of two values: 900,000,000 bytes, and one and a half times the live heap. It does this at its start, after each new snapshot, and at each call of `pull_bundle`. `GOGC` stays at 100 (`config.md`, section 10).

Measured with the real node and the content of SC-011, with HTTP, TLS, records, and a storage on the same machine. The node had four processors, and other programs used the machine too. These are single runs:

| Node | Highest memory of the process | First bundle in use after | Changes that the node saw in its first minute |
|---|---|---|---|
| Values of data sets as Starlark values, and a limit of 800,000,000 bytes or two times the live heap | 1,949 MB | 44 s | not measured |
| Values as text, no second copy of a policy file, and the limit above | 895 MB | 25 s | 4 of 5, after 0.6 to 2.2 s |

- The content: 10,000 locks with two versions, each with its own policy of 2 KB and 1 KB of data, and one lock with 100,000 entries in each of three versions. Someone replaced all entries of one version again and again.
- The live heap after a collection fell from 548 MB to 421 MB. Two thirds of the rest are the compiled policies, about 14.5 KB for each one.
- Reason for a limit: by default, the heap grows to two times the live data before a collection. SC-011 allows 1 GB.
- With a factor of two, the limit never had an effect, because the runtime collects at two times anyway.
- A fixed limit alone is wrong. A node with more live data than the limit would collect all the time. The factor one and a half for this case is a judgement, and not measured.
- The price: while a node with this content takes over and saves a bundle, the garbage collector needs about a quarter of its processor time. The answers stay right.
- A lower `GOGC` for all nodes would cost speed in SC-001.

**Alternatives considered**
- *Go map:* simpler, and good enough for speed. Too much memory for the size in SC-011 with several versions.
- *A database on the disk of the node:* a question would then wait for a file. A node must also answer with a broken disk (FR-051).
- *A cache of answers:* it can save at most 0.7 µs, and it could keep a role that someone removed.

**Memory of the final table.** Measured with the finished code and 1,000,000 entries, as the live heap after a collection:

| Values | Memory for each entry |
|---|---|
| One of 15 lists of roles | 43 bytes |
| Every value different, 9 bytes | 74 bytes |
| Every value different, 40 bytes | 106 bytes |

- Entry `i`, from 0 to 999,999, has a key with two (2) texts, 16 bytes together: `org-` with `i/100`, rounded down, in five (5) digits, and `i` in seven (7) digits. Example: entry 4,711 has `["org-00047","0004711"]`.
- In the first row, its value is one (1) of the 15 lists that are not empty out of `billing-admin`, `viewer`, `accountant`, and `owner`. The bits of `i mod 15 + 1` choose the roles, the lowest bit for the first one.

**Not verified**
- SC-011 with a receiver of records that does not answer. The buffer for records can then hold up to 64 MiB more.

## 5. S3 client and its settings

**Decision.** `aws-sdk-go-v2` with `config` and `service/s3`, behind the repository `objectstore` of p2p-d. No other package imports it. p2p-m uses the same client through the shared code (section 13). The client is finished.

| Setting | Value | Reason |
|---|---|---|
| `RequestChecksumCalculation` | `WhenRequired` | Since s3 v1.73.0 the SDK adds a checksum to each PUT ([announcement](https://github.com/aws/aws-sdk-go-v2/discussions/2960)). Measured over TLS: the default sends the body in chunks with a trailer. This setting sends a plain body. |
| `ResponseChecksumValidation` | `WhenRequired` | p2p checks the SHA-256 of each file itself (FR-057). |
| Retries of the SDK | off, `aws.NopRetryer{}` | p2p decides itself what it sends again. Section 6 |
| Address form | path style | It works with R2, S3, and the test server. |
| Protocol | HTTPS with HTTP/1.1 only | A dead HTTP/2 connection could hold all 64 downloads. This is a judgement, and not measured. |
| Proxy | none, also if the environment names one | Measured: the SDK sent its request for the key of a container through `HTTP_PROXY`, without encryption. |
| Redirects | off | An answer 301 is a refusal (`storage-format.md`, section 8.3). |
| Own log of the SDK | off | Measured: it writes warnings to stderr, in the middle of our log. |
| Credentials from a file | own provider | Measured: a provider without an expiry is asked one time only, so the SDK never sees a new key. With an expiry and a missing file, the request fails. FR-058 wants the last key that worked. |

**Rationale**
- It finds the access of the host by itself, which FR-058 allows when no key file is named.
- It links 18 modules with `config`, and 11 without. Measured with `go list -deps`, and the same for the finished client.
- 304 comes back as an error. The code reads the status and never the text.

**What the second check found.** A second agent attacked the finished client with a hostile server. It found five faults. All are repaired, and each has a test that failed before:

| Fault | Now |
|---|---|
| An answer 101 held a request forever, also after the end of its time | Refused |
| After an answer with a header that the SDK cannot parse, the SDK read the body to its end. The test stopped it at 100 MiB, with a limit of 1,000 bytes | One place reads all answers, up to the expected size plus one byte |
| A list whose pages name each other in a circle never ended | The list ends as unclear |
| The SDK wrote its own warnings to stderr | Off |
| If the answer for the first key came after a second key was read, the client forgot that the first key works. A refused second key then had no key to go back to | The client keeps the first key |

- The lesson: the SDK does not limit what a server sends. Our code must do it for every answer.

**Alternatives considered**
- [`minio-go`](https://github.com/minio/minio-go) v7.4.1: 19 modules, and it needs Go 1.26. Not run. No advantage.
- *Own client on the signer of the SDK:* only 2 modules. We would write XML, errors, retries, and the access of the host ourselves.

**Price of looking for bundles.** 100 nodes that look every 5 seconds send 51.84 million GETs in 30 days. Calculated from the price lists: about 20.74 USD in S3 us-east-1 ([prices](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/us-east-1/index.csv)), and about 15.06 USD in R2 ([prices](https://developers.cloudflare.com/r2/pricing/)). We assume that an answer 304 costs a full GET. Neither page says so.

**Licences and known weaknesses.** The two programs link 28 modules of others, most of them parts of the SDK. All licences are Apache 2.0, MIT, or BSD. The images have these licences and three (3) `NOTICE` files in `/usr/share/licenses`. Whoever hands out a program without its image must add them. The licences of the Alpine packages and of supercronic are not there. `govulncheck` v1.11.0 found no known weakness in the two programs and in the guard on 2026-12-23.

**Not verified**
- Nothing ran against real S3 or R2, with or without the checksum.
- Access of the host on a real cloud machine. Tests cover only keys from environment variables and a stand-in for the server that gives keys to a machine.
- A PUT does not sign its content (`UNSIGNED-PAYLOAD`), so only TLS protects the bytes on their way. The first run against real storage must show that both accept this.
- The SDK corrects its clock from the header `Date` of the storage. The tests cover this only against a server of their own.

## 6. Writes to the storage

**Decision.** No write of p2p-m has a condition. p2p-m needs only GET, PUT, DELETE, and a list. The name of a file is the SHA-256 of its content. The finished root is in the database before p2p-m sends it, so each try of each p2p-m sends the same bytes. `decisions.md` has the reasons, under [No write with a condition](./decisions.md#no-write-with-a-condition).

**What p2p sends again** (`storage-format.md`, sections 8 and 9):

| Request | Rule |
|---|---|
| PUT of a file | At most 5 sends. The name is the SHA-256 of the content, so a repeated send is safe. After 429, it waits 1 second |
| PUT of a root | At most 3 sends, always of the same bytes. After 429, it waits 1 second |
| GET of a file by a node | At most 5 sends. Waits of 100, 200, 400, and 800 ms, each changed by up to 20 percent. The node keeps the files that it already has |
| Any request with a storage key that has not worked yet, and that gets 401 or 403 | 1 more send with the last key that worked. The storage changed nothing, so this is safe (`config.md`, section 7) |

**Rationale**
- Only one p2p-m at a time makes a bundle release, because it holds the lock on one row of the database. The storage does not have to protect p2p-m from itself.
- A PUT with a timeout can still arrive later, and put an older root over the newest one. p2p-m looks at the root before each bundle release, and otherwise every five seconds. It then sends the newest root again. Nodes refuse a lower number (FR-050).
- The same bytes twice do no harm. *Other* bytes under the same number would. This is why the root is in the database first.
- The retries of the SDK stay off. p2p-m decides after each answer what it does.
- R2 allows one write each second to one object ([limits](https://developers.cloudflare.com/r2/platform/limits/)), and answers more with 429. p2p-m puts all changes of one second into one root.

**What this overrules.** This section said before that each write needs a condition: `If-None-Match: *` for files, and `If-Match` with the `ETag` for a root. S3 and R2 both support this ([S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html), [R2](https://developers.cloudflare.com/r2/api/s3/conditional-operations/)). Garage v2.6.0 does not. The conditions were the only protection from a second p2p-m, as long as there was no database.

**Alternatives considered**
- *Conditions where the storage has them:* they would only save the seconds after a late write. Every test would have to run in two ways.
- *A lock object in the storage with a time limit:* it needs clocks that agree. A slow writer can also continue after its lock ended.

**Not verified**
- The numbers of sends and the waits are judgements.
- Nobody has seen how often a real storage lets a PUT arrive late. Such a PUT comes only from our tests and from the model.
- In the model, a late PUT hid a restore of the database in 3 of 177 cases, with 90 seconds between the crash and the start. p2p-m then does not stop by itself. The steps after a restore cover this (`commands.md`, section 3.6).

## 7. Test server for the storage

**Decision.** Three stand-ins run inside the test, on a free port or without one:
- `gofakes3` v1.4.0 with TLS, for the complete way of a file through the client
- a small HTTPS server of ours, which gives every wrong answer that we want
- answers in memory, for the rules that need no network

Tests of other packages use a storage in memory behind the interface of the domain.

**Rationale**
- `gofakes3` adds 2 modules to the tests. It needs no container and no fixed port, so many agents can test at the same time.
- `gofakes3` is a friendly server. The faults of section 5 did not show with it.

**What the server of ours must do**, because `gofakes3` does not:

| Injected case | Reason |
|---|---|
| 401 and 403 | `gofakes3` accepts every key |
| 409, 412, 429, 500, and 201 to 299 | Section 6. The test looks at what p2p sends next |
| 500 or a broken connection *after* the storage saved the object | The most important case for FR-049 and FR-056 |
| A PUT that arrives after the next GET | Section 6 |
| Endless headers, a body without an end, a server that says nothing, a list in a circle | A broken or hostile storage must not stop a node |

**Alternatives considered**

| Server | Why not |
|---|---|
| MinIO | Its repository is archived. The last release is from 2025-10 ([repository](https://github.com/minio/minio)) |
| Garage v2.6.0 | Needs a process of its own. It has no conditional PUT yet ([issue 1052](https://git.deuxfleurs.fr/Deuxfleurs/garage/issues/1052)), so one run against it must show that p2p needs none. Not run |
| SeaweedFS 4.59, RustFS 1.1.0 | Need a process of their own. Not run |
| [versitygw](https://github.com/versity/versitygw) v1.12.0 | Ran, and answers 404 like S3. It links 74 modules, and allows one server in a process. It is a possible second check, in a module of its own |

**Not verified**
- A fake proves nothing about S3 or R2. One run against each of them is needed before the first release. It needs a person with an account.

## 8. Postgres

**Decision.** p2p-m keeps its whole state in one Postgres database, version 15 or newer, in normal tables ([database.sql](./contracts/database.sql)). Each entry of each version is one row. The library is `github.com/jackc/pgx/v5`. The storage holds only the bundle, and p2p-m can make the bundle again from the database. `decisions.md` has the reasons, under [p2p-m on Postgres](./decisions.md#p2p-m-on-postgres).

**Rationale**
- Several p2p-m can run, because no state lies in the memory or on the disk of one of them.
- A change is one transaction with its record for the log. There is no half of a change after a crash, and nothing to finish.
- The first statement of each change locks one row and takes the next number. All changes thus have one order, and the bundle with the number N has exactly the changes 1 to N.
- A bundle release locks another row. If its process ends, Postgres frees the row, and the next p2p-m goes on.
- p2p-m saves the finished, signed root in the database before it sends it. Each later try sends the same bytes.
- The value of an entry is `json` and not `jsonb`. `jsonb` makes a whole number of `2.5e+06`, and loses `-0.0`.

**What this overrules.** This chapter said before that p2p-m needs no database, because the storage had to hold everything in any case. This was right for one p2p-m. It does not work for several, and the project owner wants to repair rows with SQL.

**What others do.** Read on 2026-12-24 in their sources:

| System | How it stores its state | Protection of the rows against changes |
|---|---|---|
| OPA Control Plane | Normal tables with tables between them. A data document is one row for each path, as bytes. Tokens as SHA-256, other secrets in clear. It builds bundles every 30 seconds and puts them into S3 | None found |
| OpenFGA, SpiceDB | One row for each relationship. Models as bytes | None found in the files that we read |

**What ran.** All measurements of this chapter come from test programs and scripts on a real Postgres in Docker. They are not the code of p2p-m. "Final tables" are those of [database.sql](./contracts/database.sql). The other runs had an earlier form of them.

*Rows against blocks.* Our first design kept the entries in blocks of up to 4,096. Postgres 17.12 and 18.7, with an earlier form of the tables. The test program made its own checks of each change:

| Case | One row for each entry | Blocks |
|---|---|---|
| 16 writers in one data set | 412 to 486 changes each second | 121 to 180 |
| The same, with 0.5 ms more for each request to the database | 174 to 192 | 67 to 106 |
| Replacement of 1,000,000 entries, time in which other changes wait | 0.9 to 1.8 s. With 300 differences 21 ms | 1.05 to 1.2 s |
| Preparing a bundle release after one change, set of 100,000 / 1,000,000 | 23 / 38 ms | about the same |
| Reading a whole set of 100,000 / 1,000,000 and cutting it into parts | 0.5 / 3.6 s | not needed |
| Size of 1,000,000 entries | 193 MB, and up to 584 MB with rows that Postgres has not cleaned yet | 236 MB after the runs |

- The order of the keys and the bytes of all parts were equal to those of the code that cuts parts today.

*The final tables.* Postgres 18.7:

| Case | Result |
|---|---|
| Storing 1,000,000 entries under a temporary name, before the change takes its turn | 14.0 and 14.4 s |
| The same without the foreign key from an entry to its data set | 5.2 to 5.4 s |
| The swap after it, in which other changes wait | 0.8 s |
| Small changes in one data set, from 16 connections | 614 each second |

- 548 checks passed, 137 on each of 15.20, 16.16, 17.12, and 18.7. They cover wrong rows that the tables must refuse, changes by hand, a transaction that somebody leaves open, and deletions beside an upload and a bundle release.

*Changes by hand.* Tested with SQL on these tables:
- 16 writers ran beside 4 people with SQL. They made 3,734 and 665 changes, and took exactly 4,399 numbers. There was no deadlock and no error.
- A person with the rights for a repair could not delete the line in the log, change the number, switch the trigger off, or pass as p2p-m.
- A transaction that a person left open stopped the other changes for 15.0 s. Then Postgres ended it, and they went on.
- The triggers cost nothing that we could measure: 443 and 459 changes each second with them, and 452 and 457 without.

*Bundle releases and faults.* An earlier form with blocks, Postgres 17 and 18, a storage in memory, and processes that were stopped or killed:
- The bundle with the number N always had exactly the changes 1 to N, in about 14,900 changes and 900 roots, with 1,200 connections that were killed. One number never had two contents.
- There was no deadlock. Limits held when many requests came at once. A right that ended during an upload no longer counted. Everything arrived after the faults ended.
- 100 callers at once made 159 changes each second.
- Reading and building all 256 shards took 207 ms.
- A process that freezes while it reads a result kept its lock for more than 60 seconds. With `tcp_user_timeout` of 15 seconds, the lock was free after 15.1 seconds. Every transaction of p2p-m therefore sets it.

**The price.** One more service, with a password, a backup, and outages of its own. Every change waits for the one before it. The upload to the storage comes after the answer, so SC-005 gets harder.

**Alternatives considered**

| Choice | For | Against |
|---|---|---|
| Own files, in the storage and on the host | No service beside the storage. Finished and tested: no acknowledged change was lost, whatever step a test stopped | Only one p2p-m can run, and nobody can repair a row |
| SQLite, `modernc.org/sqlite` v1.64.0 | One process, no C compiler. Measured: 2.99 s for 1,000,000 inserts, 0.69 s for a full scan, 111 MiB. That run was in memory and says nothing about a disk | Only one host, like files |
| SQLite, `mattn/go-sqlite3` v1.14.55 | Measured: 2.18 s and 0.80 s | The same, and it needs a C compiler |
| Entries in blocks inside of Postgres | A copy of 1,000,000 entries into a new version is one row, and took 2 ms | Nobody can repair an entry with SQL. Slower for small changes |
| A library for changes of the tables, such as `golang-migrate` | Known | Read in its source: it fails if the tables have a version whose file it does not know. The release before could then not start again after an update |
| A message broker for bundles | Changes arrive at once | Nodes and p2p-m must meet only in the storage (principle IV) |

**Not verified**
- The rules of p2p-m on these tables, and SC-005 with an upload that comes after the answer. 8 to 9 seconds at most for a small change is calculated.
- A change by hand on its whole way to a node, and an entry that does not fit its contract and holds back the bundle release.
- A user with these rights on Aurora or Cloud SQL, a proxy for connections such as PgBouncer, and Postgres 19.
- The stop of p2p-m because of another bundle, its 60 seconds, and the search for missing files. They ran only in a model, a program in Python without Postgres and without a storage.
- A superuser of the database can switch off the triggers and the log. Nothing in p2p prevents this.

## 9. Signature envelope

**Decision.** Each root is a [DSSE v1.0.2](https://github.com/secure-systems-lab/dsse/blob/master/protocol.md) envelope with one Ed25519 signature from `crypto/ed25519`. The root names 256 shards by SHA-256, the shards name all other files, and so the signature covers everything (FR-057).

**Rationale**
- The signature is over the exact bytes. A reader checks it before it parses anything. No canonical JSON is needed for the signature.
- The type of the content is part of what is signed, so nothing else with the same key can pass as a bundle.
- The list and its signature are in one object. One PUT covers only one object, and nodes must see a change completely or not at all (FR-050).
- It is a few lines on the standard library.
- The root stays small. Calculated: 31,514 bytes, with any number of locks. A flat list of all files, which an earlier report proposed, would have about 41,000 references in the case of SC-011. That is about 5 MB for each bundle release and each node.

**Alternatives considered**

| Choice | Why not |
|---|---|
| Only SHA-256 | Whoever can write to the storage can also write a matching hash |
| HMAC with a shared key | Each node could then sign bundles |
| A signature in a second object | Two objects cannot change in one step |
| JWS | It works too. Its header chooses the algorithm, and a reader must refuse all others. DSSE has no such choice |
| TUF or Sigstore | Roles, expiry, or a public log. p2p has one signer, and a cut-off node must work without a time limit (FR-053) |

**Proven since the first version of this page**
- `keyid` decides nothing: a root with a wrong or empty `keyid` and a right signature passes (`internal/p2p-d/domain/v1/bundle/seal_test.go`).
- Several agents attacked the signature, the passes, and the check value of revisions in the finished code. They found no way to forge one of them.

**Not verified**
- No person from outside has reviewed the signature, the passes, or the check value of revisions. This is needed before the first release.

## 10. Cutting data into parts

**Decision.** A sorted data set is cut before each key whose SHA-256 begins with 10 zero bits, and after 4,096 entries at the latest. An average part has about 1,000 entries. Only the keys decide, and never the values.

**Rationale**
- One changed entry must be a small download on each node (SC-005), also in a set with 1,000,000 entries.
- The place of a cut depends only on keys near it. The same entries give the same parts, in whatever order the changes came. Equal parts are then one file.
- Calculated for one changed value in a set of 1,000,000 entries with 51 bytes each: the node downloads 314,187 bytes on average, and 427,131 bytes for the largest part.

**What it does not promise.** A changed value changes exactly one part. A new or a removed key can change more. In 300 samples, it was one part in 279 cases and two parts in 21 cases.

**Alternatives considered**
- *The whole data set as one file:* 100,000 entries are about 5 MB for each change and each node.
- *A fixed number of entries for each part:* a new key at the start moves all later cuts.
- *A fixed number of groups by hash:* small sets get many tiny files, and the order of the keys is lost. Policies see the order (FR-004).
- *Cuts by content in bytes:* parts of equal size, but a changed value can then move a cut.
- *Only the differences:* a node that was away needs all of them in order. One lost difference breaks the rest.

**Marks of removed keys have a maximum.** The database remembers each removed key for 30 days, so that an old change cannot bring the entry back (FR-040). Each data set keeps a maximum of 100,000 marks. Above that, the marks with the lowest counts go first, and `forgotten` rises to the highest count among them (`storage-format.md`, section 7.2).
- Marks count in no limit of a team. Every key in `remove` leaves one, also a key that was not there.
- The price: p2p-m refuses more old revisions as `outdated`, and the program reads the revision again. An old change never gets in. A removal with an old revision can also be `outdated`, and works after the program reads the revision again.
- 100,000 is a judgement.

**A `replace_all` stores its entries before its turn.** Only one change runs at a time. If a large one also stored all its rows then, every other change would wait. p2p-m therefore stores them first under a name that nobody reads, and only the swap needs the turn. Section 8 has the times. A large change without `replace_all` cannot do this, because it depends on what the change before it left. Its limit is lower for this reason.

**The upload comes with the bundle release.** p2p-m reads the entries from the database, cuts them, and uploads only the files that the last bundle does not name, 64 at the same time.
- One bundle has all changes up to its number, so a large upload also holds back the small changes after it.

**Not verified**
- The real time of one request to S3 or R2. All times above depend on it.
- An empty node needs 40,934 GETs in the case of SC-011. With 64 at the same time and 20 ms for each, this takes about 13 seconds. The 20 ms are an assumption.
- Large values make large parts. Above 190 bytes for each entry in a full part, one change can pass 1 MB. This is calculated.
- One change in three versions that differ can reach about 1.14 MB. This is calculated.

## 11. YAML library

**Decision.** [`go.yaml.in/yaml/v4`](https://github.com/yaml/go-yaml/releases/tag/v4.0.0) v4.0.0, imported only by `internal/common/yamlfile` and by `service/application.go`, which reads the embedded file with the times of the stop. `yamlfile` has the checks that all files share. It loads the text into a `yaml.Node` and checks it against a table of settings.

**`yamlfile` never opens a file.** `internalconfig` opens the config file, and the repository `objectstore` the file with the key for the storage. They read a limited number of bytes, and give them to `yamlfile`. Reason: `internal/common` holds only helpers without input and output. The code checker of the project owner enforces this.

**Rationale**
- FR-058 asks for the name of the wrong setting, and never for its value. The messages of the package can repeat a value, so our code writes its own texts. For that it needs the line and the name, which a `yaml.Node` has.

| Measured input | v4, `Load` | v3.0.6 | [goccy](https://github.com/goccy/go-yaml) v1.19.2, `Strict()` |
|---|---|---|---|
| Unknown or repeated setting, into a struct | refused | refused | refused |
| Repeated setting, into a `yaml.Node` | **accepted** | not tested | not tested |
| Second document | refused | ignored | ignored |
| Empty file | refused | `EOF` | accepted |

**This overrules our own report**, which recommended `yaml.WithKnownFields()` with a struct. That way finds the mistakes, but it cannot name them without the text of the package. The second row is the price: our code must find repeated settings itself.

**What the tests of `yamlfile` found.** Our first form accepted an anchor or a tag on the whole file, a block text, and the bare tag `!`. A plain value with this tag, such as `! 1000`, was read as 1000. All of them are refused now.

**Alternatives considered**
- *v3:* frozen, with security fixes only.
- *JSON or TOML for the config file:* FR-058 asks for YAML.

**Not verified**
- v4.0.0 is seven weeks old. If it causes trouble, a move to v3 touches only `yamlfile` and `service/application.go`.
- The bare tag `!` in front of a text in quotation marks, a list, or a group is probably not noticed. The value has the same meaning without it.

## 12. Delivery of records

**Decision.** A record is one JSON object on one line. It goes to stdout, to a file, or by HTTPS.
- **p2p-d:** a question only puts its record into a buffer of at most 64 MiB in memory. The command `send_records` empties the buffer. The scheduler calls it every second (section 19), and the program calls it once more when it stops. The node counts what it loses.
- **p2p-m:** a change writes its record in the same transaction of the database, and loses none. The command `send_log` sends them.

**Rationale**
- A record must not delay a decision (FR-013), and a stopped receiver is fault 11 of SC-002. So a question hands its record over and never waits.
- The log of changes must name every accepted change (FR-048). So the record and the change become valid in one step.
- Nothing sends beside the requests, because no program works in the background (FR-065). The price: a node that crashes loses the records of about the last second.
- Measured in a first test program, with a receiver that never answers: 640,001 records offered, 253,105 kept, 386,896 counted as lost. 99% of the hand-overs took at most 13 to 39 µs, and the longest took 4.6 ms.
- Measured: a Go program dies when the reader of its stdout goes away, except if it ignores the signal SIGPIPE. Both services must ignore it.

**At the stop**, the last call of `send_records` has its own time, after the time of the ports. Measured in a first form with one common time: a single silent connection used all of it, and nothing was left for the records.

**Alternatives considered**
- *Each question writes its own record:* one write for each question, and a slow receiver would delay the answers.
- *Decision records on the disk of the node first:* a full disk would then lose them, and each decision would add writes.
- *A buffer without a limit:* this is what OPA does by default. A receiver that stops could end the node.
- *Kafka or OpenTelemetry in the program:* new dependencies. A collector can read stdout or a file.
- *The log of changes in the storage:* the project owner decided that it is a log.

**Not verified**
- How long the buffer bridges a receiver that does not answer, at full load. Calculated from 261 bytes for each record: at 38,426 questions each second, about 6.7 seconds.
- A receiver of a real product. The tests cover HTTPS, stdout, pipes, files that somebody replaces while p2p writes, and a crash of p2p-m, each time with a receiver of their own.

## 13. Repositories

**Decision.** Two repositories for code, and one for the specification:

| Repository | Holds |
|---|---|
| `p2p-d` | The node `p2p-d`, the program `p2p` for teams, and all shared code. In `pkg/guard` the guard, as a module of its own |
| `p2p-m` | The management service `p2p-m`. In `third_party/p2p-d/` a tracked copy of the shared code |
| `p2p` | The specification, the API files, and the proof over both programs. This covers the comparison with OPA |

**Rationale**
- The code checker of the project owner allows one project and one application code for each repository. p2p has the codes `p-p2pd` and `p-p2pm`. The services also have their own releases, and different people run them.
- p2p-m checks a new bundle with the code of a node before it publishes. Both must therefore share the policy, the contract, and the bundle code. This code belongs to p2p-d, because a node decides what a valid bundle is.
- The real code is in `internal/`. `pkg/` opens it with type names and thin functions. Reason: the checker does not let code inside a module import its own `pkg/`.
- The copy is tracked, because the checker refuses a replacement of a module that leaves the repository. `make shared` makes the copy, and `make shared-check` compares every byte.
- The layers are domain, command, port, adapter, and service, with one file for each operation. This follows the project owner's rules for Go code. It also gives each agent files of its own.
- The domain imports only `internal/common` and a part of the standard library without input and output.
- An adapter never calls another adapter. A command reads from one, and gives the bytes to the other.
- The Go files have no comments, because these rules forbid them. Documentation is Markdown and `Example` tests.

**The guard as a module in the repository `p2p-d`**
- An app then gets no dependency and no Go version of the node (FR-021).
- Measured: the code checker accepts the nested module, but looks only at its comments. It did not even see a type error. `go vet` and `go test` at the root also leave the module out. Both need a run of their own in `pkg/guard`.
- The root module does not name the guard. The copy in p2p-m leaves the guard out.

**The price.** A change of shared code needs two steps: first in p2p-d, then in the copy.

**Alternatives considered**
- *One repository for everything:* this document chose it before. The checker allows only one application code for each repository.
- *A third repository for the shared code:* three releases for one change.
- *The guard as a package of the root module:* every app would take over the Go version and the module list of the node.
- *`go.work`:* the checker refuses it, and it hides a missing `require`.

**Proven since the first version of this page**
- The released version 1.0.6 of the code checker accepts both whole repositories.

## 14. Comparison with OPA

**Decision.** OPA v1.23.3 runs as an unchanged program of its own, and never as a Go dependency. The programs, settings, policies, and questions are in the repository of the specification, and we publish them with the results (principle VII). A check passes only at the unfavourable end of the 95% range (SC-001).

**Rationale**
- SC-001 compares with what a team would really run.
- As a dependency, OPA would bring its modules into our build and could change our versions of others.

**The finished programs.** TLS, passes, and decision records are on, with 4 processors for each system, and three (3) pairs of runs:

| System | Questions per second | Processor time for each | 99% of the answers within, at half of the load that OPA can take |
|---|---|---|---|
| p2p-d | 38,426 | 91 µs | 0.61 ms |
| OPA with `GOGC=400` | 11,609 | 343 µs | 24 ms |
| OPA with the default of Go | 8,709 | 457 µs | 37 ms |

- This is a first measurement, and SC-001 is not proven with it. SC-001 wants ten rounds, and OPA must differ from itself by less than 5%. On our test machine, a virtual machine on the processor of a laptop, OPA differed from itself by up to 36%.
- [proof/RESULTS.md](../../proof/RESULTS.md) has all checks and the times.

**The processor of the test machine slows down.** After a pause, it is fast for about half a minute, and then it does about 70% of the work. A rate that somebody measures directly after a pause is therefore too high. The programs in `proof` warm up for 30 to 40 seconds before they measure.

**Before the programs were finished.** A throwaway server with starlark-go against OPA over HTTP, with 4 processors each, and 5 pairs of runs:

| Policy | OPA, questions per second | Starlark, questions per second | Ratio, 95% range |
|---|---|---|---|
| A role among 100,000 entries | 62,567 | 174,215 | 2.79 (2.75 to 2.83) |
| One of 10,000 small locks | 75,383 | 178,837 | 2.39 (2.35 to 2.43) |
| 1,000 rules as a table | 78,086 | 162,446 | 2.07 (1.94 to 2.21) |
| The same 1,000 rules, one by one | 78,086 | 15,085 | 0.19 (0.18 to 0.21) |
| OPA against itself | 62,412 | 62,518 | 1.00 (0.99 to 1.01) |

- These numbers showed what is possible. The server used `net/http`, and TLS, decision records, and p2p-m were off.
- Long lists of rules lose. The project owner accepted this, and SC-001 does not count it. We publish it all the same.
- The slowest answers of OPA differed by up to 1.5 times from its own. The final runs need a machine without other work.

**Alternatives considered**
- *OPA as a Go library in the same process:* it leaves out the HTTP server, which is a large part of the cost of both.
- *Published numbers of others:* other machines and other policies.

**Not verified**
- SC-001 and SC-002 with ten rounds each, and fault 3 with its hour. [proof/RESULTS.md](../../proof/RESULTS.md) says what ran.
- Two more setups of OPA for 10,000 locks. Preparing them took more than five minutes, so we stopped.

## 15. Tests

**Decision**

| Level | What | Where |
|---|---|---|
| Package | Plain `testing`, beside the code, with fakes written by hand. Fuzz tests for every reader of foreign bytes | each package |
| Samples | The examples and known values of the format documents, word for word | the packages that read or write the format |
| Storage | The stand-ins of section 7 | `objectstore` of p2p-d, `state` of p2p-m, and the commands that use them |
| Database | A real Postgres on the test machine, with a database of its own for each test. Commands and ports use a store in memory with the same rules | `state` of p2p-m |
| Crash | Stop a change, a bundle release, and a save before and after each step, and start again | `state` of p2p-m, `nodedisk` of p2p-d |
| Whole system | Real node, real p2p-m, real guard | the repository of the specification |
| Measurement | SC-001, SC-002, SC-003, SC-005, SC-011 | the same, alone on the machine |

**Tests run on a test machine, and never on the machine where the code is written.**
- A script copies the repository there and runs the command. It gives out a few places, so that many agents together do not overload the machine.
- The test machine has no C compiler, and the race detector needs one. The test programs with the race detector are therefore built on the other machine, and run on the test machine.
- The machine is shared. A test must not depend on its speed. `testing/synctest` lets ten seconds pass without waiting.

**A second agent checks each part.** It did not build the part. It reads the contract first, then the code, then attacks it, and may repair it. Each repair has a test that failed before. What this found so far:

| Part | Found by the second check |
|---|---|
| Client for the storage | The five faults of section 5 |
| Contracts and entries | A valid value of 12,001 bytes against a wide contract took 8.2 seconds. It now takes 0.27 seconds |
| Places for simultaneous decisions | A flood of questions for one lock made questions for another lock wait up to 15 ms at the 99th percentile. Now it is less than 0.07 ms |
| Strict JSON, YAML, and credentials | Numbers such as `+1` were accepted. The bare tag `!` was accepted. A credential with one of two special letters was not hidden |
| Client for the storage, with a real server | The library keeps a derived signing key for the ID of a key only. After a wrong secret with the right ID, it still refused the corrected file, until a restart or midnight |
| Table of a data set | A value that somebody deleted could stay in the memory without a time limit. Now it is overwritten at once |
| Complete node | A node that started without the lock on its folder could replace a newer saved bundle with its older one. A root that arrived damaged one time stayed refused |
| Guard | An app that used its pass as the name of a fact saw the pass in the text of the error |
| Large changes in p2p-m | 100 bodies of 1 MiB with `{}` in them, all at once, used up the memory. Now such a body waits for a place for large changes |
| Both services | A connection that a client opened early and did not use got a 408. The client could take it for the answer to its first question |
| Memory of one decision | Facts and small values of a table did not count. One decision could build up 97 MB with a limit of 4 MiB |
| Contracts | 30 wrong contracts of 1 MiB at the same time needed 2.2 GB, and 100 of them ended a p2p-m with 2 GB. Now p2p-m decodes one large contract at a time, and 300 of them need less than 700 MB. A contract with deep objects stayed in memory with 18 times its size. Now it needs up to six times its size |
| Policy files | A lone carriage return hid a line of code from a person who read the file in a terminal. A tab between lines with spaces put a line into another block than an editor showed. A name could have letters that nobody sees |
| Client for the storage in p2p-m | One failed read could stop all saves for up to a minute. A lost file that could not be written again stopped the repair of other files |
| A save that p2p-m made itself | It was built to end a warning after an outage. If the storage answered reads and refused writes, p2p-m then refused every request. We took it back, so the warning stays until the next change |
| Change of all versions | It did the same work again for each version. With 21 versions, one change of 3,000 entries needed 1.2 s of processor time. Now it needs 0.2 s |

**Rationale**
- Two agents who never talk can each read the same sample. If both pass, their parts fit.
- The tests of a builder prove only what the builder thought of. The builder's own tests passed with all faults in the table.
- Every test that expects a closed block also runs one question with the answer `true`, whose block must run. Without this control, a broken test looks like a safe lock (principle I, SC-004).
- A skipped test, or "no tests to run", does not count as passed.

**Checks of the code.** `gofmt -l`, `go vet`, and the code checker of the project owner. The checker reads the staged files of a repository, and refuses code that breaks the layers of section 13.

**Alternatives considered**
- *A library for assertions or mocks:* one more dependency for a little less text.
- *Containers for each test:* slow, and many agents would share fixed ports.
- *A required percentage of covered lines:* it says nothing about the case that is missing. Each requirement names its test instead.

**Proven since the first version of this page**
- The parts work together. The programs in the folder `proof` of this repository start both services, several nodes, a storage, and a receiver of records as real programs. They ask for every operation, and see every state code of both APIs.
- The 64 fuzz tests ran for one (1) minute each with states of the last day, together about 126 million inputs, and again for 30 seconds each with the finished code.
- On the test machine, all tests of p2p-d take 70 seconds, and those of p2p-m 68 seconds.

## 16. How agents work together

**Decision**
1. The lead writes the contracts first, and then the skeleton of each repository: folders, `go.mod`, domain types, interfaces, and `application.go`. Functions that nobody has built yet stop with `not built yet`, so everything compiles from the start.
2. Each part is one lane, and each lane has a copy of the repository of its own. Many lanes run at the same time.
3. Each lane owns a list of folders, and changes nothing else. If a declaration outside is wrong or missing, the lane makes the smallest change in its copy, and reports it with the reason.
4. In each lane, one agent builds, and a second one checks (section 15).
5. One integrator, the lead, brings the lanes together. For each file it compares three versions: the one that the lane began with, the one of the lane, and the one of the repository now. Nobody else writes into the repositories.
6. A question about a contract goes to the lead. The answer goes into the contract, and not only to the one who asked.
7. Agents never commit.

**Rationale**
- Most trouble comes from two agents who read a format differently, or who change the same file. The contracts and rule 3 prevent both.
- A lane with its own copy can be broken for an hour without disturbing anyone. In one common folder, a package that does not compile stops everyone who imports it.
- Every change of a declaration comes to one place. The integrator sees which other lanes it affects.

**The price.** The lanes grow apart until the integrator joins them. This happened: a lane tested with an older version of the strict JSON reader, which refused a null that the contract allows. And an unchecked state of the storage client was taken over once, before the second check had repaired it. A lane therefore counts as done only after its second check.

**This overrules an older version of this section**, which had one common working tree and four places for tests on the same machine.

**Alternatives considered**
- *One agent for everything:* no misunderstandings, but slow.
- *One common working tree:* no step that joins the lanes, but every half-written file disturbs the others.
- *A commit or a branch for each lane:* the same as a copy, with more steps. Agents would then also write into Git.
- *Agents that agree on formats while they build:* an agreement in a conversation is lost. A document and a sample stay.

**What we learned**
- One test of an agent used all 12 GB of the test machine once. Since then, 5 lanes run at the same time, each with a limit for processors and time.
- Joining the lanes was cheap where each lane owned its folders. It was expensive where two lanes changed the same function, and each such pair needed an agent that knew both.
- The second agent of a lane found real mistakes in nearly every lane, also in lanes whose own tests all passed.

## 17. What must be measured, and what a bad result changes

| Question | When | If the result is bad |
|---|---|---|
| Cost of the guards with the pinned commit, and the 100,000 steps | with the engine, before the default is fixed | Lower costs in the table, or a higher default |
| Memory for each entry of the final block | with the engine | Keep the measured layout with `[]byte` |
| p2p-d against OPA with TLS and records, ten rounds | on a quiet machine | A profile first. The largest part decides what changes |
| 404, 409, and 429 on real R2 and S3 | before the first release | Correct the rules in `storage-format.md`, section 8 |
| SC-005 with the upload after the answer | with the finished p2p-m on Postgres | A new target from the project owner, or a faster upload |
| Changes each second, and the time that a large change holds up the others, with all rules of p2p-m | with the finished p2p-m on Postgres | A lower limit for large changes |
| One run against Garage, which has no conditional PUT | with the finished p2p-m on Postgres | Correct the rules in `storage-format.md`, section 8 |
| Memory of a real node with the content of SC-011, on a quiet machine and with records that wait. The first run needed 895 MB (section 4) | with the proof over both programs | Another memory limit, or smaller compiled policies |
| Time of one PUT and one DELETE to real R2 and S3, for SC-005 | with real storage | More requests at the same time, or larger parts |
| 13 seconds for an empty node with the 40,934 files of SC-011 | with real storage. `proof`, `TestStorage`, gives the time of one request | More downloads at the same time, or larger parts |
| 100 real nodes on one machine (SC-005) | with the proof over both programs, and 17 GB of memory | The test measures how many nodes fit, runs that many, and says that the rest is not proven |
| Fault 3 of SC-002, ten (10) times on each system | with the proof over both programs | It takes 20 hours |
| Security review of passes, signatures, and revisions | before the first release | A new label or a new format number |
| The scheduler with two calls each second, on a busy node | with the finished image | One call that does all due work |

## 18. JSON

**Decision.** `github.com/go-json-experiment/json` v1.27.2 with its package `jsontext`. Only `internal/common/strictjson` imports it. Declarations everywhere else use `json.RawMessage` of the standard library.

**Rationale**
- The old package `encoding/json` is not strict. It takes the last of two equal names, and accepts `OUTPUT` for `output`. Measured: `{"output":false,"OUTPUT":true}` gives `true`. For a permission, this is a hole.
- The library refuses repeated names, and unknown names with one option.
- `jsontext` can write canonical JSON, except for large whole numbers. `strictjson` writes each number itself first (`storage-format.md`, section 2.1).
- The standard library has the same code only from Go 1.27 on, and the services use Go 1.26 (section 1).
- It brings no further module (measured with `go list -deps`).

| Measured with a question of three facts | Time | Allocations | Memory |
|---|---|---|---|
| `strictjson.Decode` | 1.6 to 5.7 µs | 9 | 528 bytes |
| `encoding/json` | 2.3 to 8.6 µs | 21 | 864 bytes |

- The times vary between runs, because the machine was shared. The allocations are stable.
- If the bytes contain the word `null`, `Decode` takes 4.2 to 10.7 µs. Only then does it check where a null stands.
- Canonical JSON is written with 17 to 26 MB each second. A `change_data` of 50 MB thus needs 2 to 3 seconds. This is calculated.

**The risk.** The project calls itself an experiment, and its API can still change. The version is therefore pinned, and one package of ours stands in front of it. An upgrade or the move to the standard library touches only `strictjson`.

**Where `encoding/json` stays:** for writing answers and records, for reading a contract or an entry a second time after `strictjson` has checked its bytes, and in the guard, which has a strict reader of its own.

**What the tests cover.** Repeated names that are written with an escape, half surrogate pairs, bytes after the end, 10,001 levels, and numbers with 1,000,000 digits are all handled as `storage-format.md` says. The canonical form of 60,000 random documents was the same as that of a second program in Python.

**Alternatives considered**
- *Go 1.27 with the standard library:* the code checker does not work with it yet.
- *`GOEXPERIMENT=jsonv2` in Go 1.26:* every build of every user would need this setting.
- *A reader of our own:* the guard has one, for one small answer. For contracts, entries, and bundles it would be much more code.

**Large documents.** Measured with the finished p2p-m on a shared machine, before Postgres, from the request to the answer, so with everything that a save does: a `replace_all` with 100,000 small entries (4 MB) took 4 seconds, and one with 1,000,000 entries (37 MB) took 35 to 41 seconds.

## 19. Periodic work

**Decision.** No program of p2p works in the background (FR-065). Looking for a bundle, sending records, making a bundle release, and deleting files are commands behind a local port. A scheduler in the image calls them, and the program decides what is due. `commands.md`, section 1.8, has the operations.

**One local port**
- Each service has a second listener, only on the loopback interface, without TLS and without a credential.
- A credential for the scheduler would be one more secret, and would protect nothing. Whoever is in the container already has the secrets of the service.
- On the public port, everybody could make a service work. `release_bundle` is the exception. It is also there, because a person can want the release at once. Every change makes the same work, and everybody who can reach p2p-m can create an app.

**The scheduler is `supercronic`**
- It is a cron for containers. It runs without root, and knows seconds.
- An ordinary cron has steps of one minute. A node looks every five seconds by default, and SC-005 gives a change only seconds to reach every node.
- The start script starts the scheduler, and then becomes the service (`exec`). The service thus gets the stop signal itself, and stays up if the scheduler dies.
- Without the image, any other scheduler can make the same calls.

**The program decides what is due, and not the schedule**
- `poll_interval` would otherwise stand in the settings and in the schedule, and the two could contradict each other.
- A call every five seconds would miss every second look, because the last look always began a little later than its call.
- The program also knows what the schedule cannot know, such as a save on the disk of a node that failed and must be tried again.
- Several p2p-m have a scheduler each. The database gives each kind of work to one of them at a time.
- A call for which nothing is due does no work, and gets 200. Of each command, only one call works at a time.

**A dead scheduler must show.** A node would otherwise keep answering from an old bundle, and removed access would stay. After 60 seconds without a call, the health check is degraded.

**What this gives us.** Each piece of periodic work has one address, one state code, and one place in the code. A person can call it by hand and sees why it fails. A test calls it like every other command, and needs no waiting.

**The price**
- Records wait for up to one second, and a crash loses them.
- An installation without the image needs a scheduler of its own.

**Alternatives considered**
- *A goroutine with a timer in the program:* simpler to install, but the project owner decided against work in the background.
- *An ordinary cron with a loop over 60 seconds in a shell script:* it does the same with code of our own.
- *The timers of Kubernetes:* steps of one minute, and a new container for each call.

**Proven since the first version of this page**
- Both images run with their scheduler as the README files say, for about 15 minutes in one test. After the end of the scheduler, the health check was degraded within the 60 seconds, and the service went on.

**Not verified**
- The scheduler and a service together for a day or longer. Fault 3 of SC-002 needs 20 hours.
