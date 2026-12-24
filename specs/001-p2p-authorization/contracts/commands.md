# The three programs and their commands

This document says how a person or a script starts `p2p`, `p2p-m`, and `p2p-d`: arguments, files, output, exit codes, and questions. It fulfils FR-018, FR-047, and parts of FR-014, FR-053, FR-056, FR-057, FR-058, and FR-065.

| Program | Command | Goal | Who runs it, and where |
|---|---|---|---|
| `p2p` | `pass app`, `pass data`, `pass publish` | Make a pass from the secret of an app (FR-017, FR-041, FR-062) | The team of the app, anywhere |
| `p2p` | `credentials` | Make an app for a standalone node (FR-018) | A developer, anywhere |
| `p2p` | `admin-secret` | Make the admin secret of one node (FR-014) | The team that runs p2p, anywhere |
| `p2p` | `signing-key` | Make the key that p2p-m signs with, and its key for checking (FR-057) | The team that runs p2p, anywhere |
| `p2p` | `check` | Check a policy file with its contract (FR-036) | The author of a policy, anywhere |
| `p2p-m` | `serve` | Run the management service | The host of p2p-m |
| `p2p-m` | `init` | Start a new installation, and make the first master key (FR-047) | The host of p2p-m |
| `p2p-m` | `master-key` | Replace the master key (FR-047) | The host of p2p-m |
| `p2p-d` | none | Run a node | The host of the node |

The host commands are `init` and `master-key`. No program of the project has another command.

`p2p` and `p2p-d` are in the repository `p2p-d`, in `cmd/p2p` and `cmd/p2p-d`. `p2p-m` is in the repository `p2p-m`, in `cmd/p2p-m`. A repository has one (1) folder for the code of its programs, so both `cmd/p2p/main.go` and `cmd/p2p-d/main.go` only call `internal/p2p-d/service`. `cmd/p2p-m/main.go` only calls `internal/p2p-m/service`. Each of them then ends with the exit code that it got (section 1.5).

---

## 1. Rules for all commands

### 1.1 Form of a call

```
<program> [<word> [<word>]] [--<option> <value>]...
```

- Words come first, then options. `internal/common/commandline` reads the arguments. No program uses the package `flag`.
- An option has two hyphens in every text and every example. No option has a short form.
- An option that is there two (2) times, an unknown option, an option with one (1) hyphen, an option without its value or with an empty one, `--<option>=<value>` in one argument, an option as the value of another option, a missing word, and a word too many are all usage errors with exit code 2. The text for `p2p-m` and `p2p-d` is in `config.md`, section 9, step 1. For `p2p` it is `p2p: The arguments are wrong. Run p2p --help.`
- `--help` works after every word. It always prints the same usage text for the whole program to stdout, and ends with 0.
- `<program> --version` prints one (1) line to stdout, such as `p2p-m v1.0.0`, and ends with 0. The text comes from `debug.ReadBuildInfo`. Reason: FR-053 needs to know which release runs. Only a build from a clean clone at a commit with a tag gives a release such as `v1.0.0`. Without the tag it is `v0.0.0-<time>-<commit>`, with a changed file it ends with `+dirty`, and without Git it is `(devel)`.
- No environment variable changes what a command does. There are two (2) exceptions, for the services too (`config.md`, section 1):
  - the access of the host to the storage, which the S3 library finds itself if the config names no `credentials_file`
  - `SSL_CERT_FILE` and `SSL_CERT_DIR`, which Go reads. They name other places for the certificate authorities of the host.

Example: `p2p pass app --secret-file /secure/a1.secret --out /secure/a1.pass`

### 1.2 Secrets go in through stdin or a file

- No option and no word takes a secret. Reason: every user of the host can see arguments, and shells save them.
- **An error text never repeats an argument,** except a path that an option names, and only after the check in the next point.
- Before everything else, the program looks at all arguments. If any argument contains `p2p_as_`, `p2p_ap_`, `p2p_dp_`, `p2p_pp_`, `p2p_mk_`, `p2p_ad_`, or `p2p_sk_`, also in the form `--out=p2p_as_...`, capital letters do not count, and the program ends with 2 and this text, with its own name in front: `p2p: A secret must not be an argument. Other people on this host can have seen it. Use stdin or --secret-file.`

A command that needs a secret reads it like this:

1. With `--secret-file <path>` it reads the file. Without this option it reads stdin to its end.
2. If stdin is a terminal, it refuses with 2: `p2p: Send the secret through stdin, or use --secret-file.` Reason: the terminal would show the secret, and a program without another dependency cannot stop that. A terminal is a stdin whose mode has `os.ModeCharDevice`.
3. It reads a maximum of 1,024 bytes. More is an error.
4. It removes exactly one (1) line end from the end, `\n` or `\r\n`. It removes nothing else.
5. The rest must have the prefix that the command wants, and then the 43 characters of `credentials.md`. The check of the characters comes before the decoding. Reason: the base64 package of Go ignores a line end in the middle, also in strict mode.
6. A wrong secret ends the command with 2. The text names the prefix that it wants, and never what it got: `p2p: This is not the secret of an app. It starts with p2p_as_ and has 50 characters.`

**A stdin that a command cannot read,** such as a folder, ends it with 2: `p2p: The input cannot be read.`

**A file that a command must read, and cannot:** it is missing, is a folder, or the user has no right to read it. The command ends with 2: `p2p: The file /secure/a1.secret cannot be read.` This holds for `--secret-file`, `--policy`, and `--contract`. For `p2p-m.yml` and `p2p-d.yml`, `config.md`, section 9, has the text.

### 1.3 Secrets go out through stdout or a new file

- A secret goes to stdout, followed by one (1) `\n`, and nothing else goes to stdout. With `--out <path>` it goes to the file, also with one (1) `\n`, and stdout stays empty.
- `credentials` and `signing-key` also have a public part. It goes to stdout, so `--out` is required there. **A secret and anything else never share a stream or a file.**
- The file is made with `O_CREATE|O_EXCL` and mode 0600. If it exists, the command ends with 4 and changes nothing: `p2p: The file /secure/a1.pass exists already.` The command makes the file before it does anything else, so that a wrong path costs nothing. It writes, calls `Sync`, and closes. Then it checks that the path still leads to the file that it made. If somebody moved or replaced it, the command ends as after a failed write.
- **After every end with another code than 0, the command deletes the file that it made.** This includes an answer other than `yes`. The next call with the same path then works. Only a crash, `kill -9`, or a second signal to a host command (section 1.7) can leave the file.
- If the command cannot make or write the file for another reason, such as a missing folder or a full disk, it ends with 1: `p2p: The file /secure/a1.pass cannot be written.` For `init` and `master-key`, this code holds only before the save. After the save, section 3.2 counts.
- If the command cannot write its result to stdout, it ends with 1: `p2p: The result cannot be written.` For `init` and `master-key` after the save, section 3.2 counts.
- If the host gives no random bytes, the command ends with 1: `p2p: The command could not do its work.`
- Someone who closes stdout before the start, as in `p2p-m init >&-`, sees neither the result nor a mistake. The Go runtime then opens `/dev/null` in its place. `master-key` makes a new key. The same holds for a question and a closed stderr.
- The stdout of a container often goes into a log. Use `--out` there.

### 1.4 What goes where

| Stream | Commands | Services (`p2p-m serve`, `p2p-d`) |
|---|---|---|
| stdout | Only the result that the section of the command names | Only decision records or the log of changes, and only if the config says `stdout` |
| stderr | Questions, progress, errors, as plain text | The log of the service, one (1) JSON object for each line (`records.md`, section 6). A refused start is plain text (`config.md`, section 9) |

- Every error of a command is one (1) line: `<program>: <text>`. The text begins with a capital letter and ends with a period.
- **A host command never sends its record of the log of changes.** It writes the record into the database, together with its change. The operation `send_log` of a running `serve` sends it (section 1.8, and `records.md`, section 3.5). Reason: stdout of `init` and `master-key` holds the master key, and a record must not get lost. The kinds are `installation_created` and `master_key_replaced`.
- No stream ever shows a secret, a pass, a key for the storage, or the value of a setting. The only exception is section 1.3.

### 1.5 Exit codes

One (1) table for all three programs. A script needs only the code.

| Code | Name | Meaning | Did a command change anything? |
|---|---|---|---|
| 0 | `done` | The command did what it says. A service stopped after a signal. | As the command says |
| 1 | `failed` | The program could not start for a reason after the arguments and the config file: the certificate, the signing key, the lock, the access of the host to the storage, the name of the host, a port, or, only for `serve`, the place of `change_log`. The file of `--out` cannot be written. Or something failed that no other code covers. Or a port of a service stopped working by itself. | No |
| 2 | `usage` | The arguments, the config file, or a secret is wrong, or an input file cannot be read. | No |
| 3 | `mistakes` | Only `p2p check`: the policy or the contract has mistakes. | No |
| 4 | `refused` | A rule forbids it now, the person did not answer `yes`, or a signal stopped the command before it changed anything (section 1.7). | No |
| 5 | `storage` | The database or the storage does not answer, or refuses p2p-m. Or the storage has no such bucket. | No |
| 6 | `unknown` | The command began to write, and something is not certain or not complete. | Perhaps. The text says what to run |

- Codes 1 and 2 at the start are the same as in `config.md`, section 9. That section also owns the texts for them, such as `p2p-d: cannot start: /etc/p2p/p2p-d.yml, data_folder: Another p2p-d uses this folder. Stop it first.`
- **A crash of a Go program also gives 2.** stderr then has a line that begins with `panic:` or `fatal error:`. After a crash of a host command, act as after 6. Each host command also catches a panic of its own goroutine after its first write. It then writes `A mistake in p2p:` with the Go type of the value and the stack to stderr, never the value, and ends with the line and the code of 6.
- "No" means: the database has no change of this command. Tables that the command made or updated do not count (section 3.1).
- The port of the command line turns the outcome of a command into its text and its exit code. `main.go` only calls `os.Exit` with this number.

### 1.6 Questions

- Only host commands ask. Each asks exactly one (1) question, before its first write.
- The question goes to stderr. It ends with `Type yes to go on: ` and no line end.
- The answer is the first line of stdin. It counts as yes only if it is exactly `yes`, with `\n` or `\r\n` or the end of the input after it. `y`, `YES`, an empty line, and the end of the input are all no. No ends with 4: `p2p-m: The answer was not yes. Nothing changed.`
- There is no option that skips the question. A script writes the answer into stdin: `echo yes | p2p-m init --out /secure/master-key`.
- If the command cannot write the question, this counts as no, because the person did not see it.
- The question waits without a time limit. No transaction is open meanwhile. After the answer, the command looks at the database again (section 3.2), so a late answer to `init` cannot replace an installation that somebody else made.

### 1.7 Signals during a command

- In this section, a signal is SIGINT, SIGTERM, or SIGHUP. A closed terminal sends SIGHUP.
- Before the answer `yes`, a signal ends a host command with 4: `p2p-m: A signal stopped the command. Nothing changed.`
- After it, the first signal changes nothing, because the command is about to finish. A second signal ends it at once with 6. Before that, the program writes the text of `ErrOutcomeUnknown` for this command to stderr (section 3.2), so that the person knows what to run. The file of `--out` can then stay.
- SIGHUP counts only as the first signal. After the first signal of any kind, the program ignores it. Reason: a closed terminal can send it two (2) times, and this must not cut off a save.
- If two (2) signals come right after each other before the answer, the second one can end the command with 6 before it could end with 4. Nothing changed then.
- A signal while `p2p` waits for its input ends it with 4: `p2p: A signal stopped the command.`

### 1.8 Operations for the scheduler

A service does no periodic work by itself. A scheduler calls these operations at the local port of the service (FR-065). The setting `local_listen` names this port (`config.md`).

| Service | Call | Operation | Function in the state code | How often | What it does |
|---|---|---|---|---|---|
| `p2p-d` | `POST /v1/bundle/pull` | `pull_bundle` | `0004` | every second | Looks for a newer bundle, tries refused policies again, and tries a failed save again. It also looks at the room on the disk if the last look at it is one (1) minute old or older (FR-051, and D20 in `records.md`, section 7.2). On a standalone node it does all of this, except the look for a newer bundle |
| `p2p-d` | `POST /v1/records/send` | `send_records` | `0005` | every second | Sends the decision records that wait in memory |
| `p2p-m serve` | `POST /v1/bundle/release` | `release_bundle` | `000y` | every second | Looks at the root in the storage, and puts a bundle with every change there if something changed |
| `p2p-m serve` | `POST /v1/storage/clean` | `clean_storage` | `000r` | every minute | Deletes files that nothing uses any more, and marks of removed entries that are older than 30 days |
| `p2p-m serve` | `POST /v1/log/send` | `send_log` | `000s` | every second | Sends the log of changes from the database |

- Each operation decides itself what is due. Only one (1) call of an operation works at a time. A further call does not wait. It changes nothing, and gets 200.
- A call has no body and no query. The answer has `state` and `message`, as everywhere:

  | Status | When | Case | `message` |
  |---|---|---|---|
  | 200 | The operation did its work, nothing was due, or another call is at work | `200-01` | `The work is done, or nothing was due.` |
  | 503 | The work failed | `503-02` | `The work failed. The log of the program says why.` |

  Example: `dev/p-p2pd-0004-200-01`
- **`release_bundle` is also an operation of the API** (`p2p-m.openapi.yml`), so on the local port it has the answers of the API, and one (1) more. If another call makes a bundle release at this moment, in this p2p-m or in another one, the call of the scheduler does not wait. It gets 200 with the case `200-04` and the first message of the table above. Only `200-01` says that the storage has every change.
- **Several p2p-m with one database.** Each one has its own scheduler. The database gives each kind of work to one (1) of them at a time. The others change nothing, and get 200.
- **What "the work failed" means.** An operation for which nothing was due always gets 200. If the work leaves a problem that the health check shows, the answer is 503. Examples for `pull_bundle` are a missing root and a root with a lower number. While the storage does not have the last bundle release of p2p-m, `clean_storage` has nothing to do and gets 200, because `release_bundle` reports that problem.

  | Operation | 503 | 200 all the same |
  |---|---|---|
  | `pull_bundle` | The look got no clear answer from the storage. The storage refused the key, or has no bundle at this place. The node refused the bundle, also because it is older than its own. The download was not complete. The save on the disk failed, or it stopped for the next look (`storage-format.md`, section 9.3) | The storage has the bundle that the node uses. The node refused a single policy, because it takes the bundle all the same. The disk has little room (D20) |
  | `send_records` | As `records.md`, section 2.5, says | |
  | `release_bundle` | p2p-m is not ready, also because it stopped (section 3.3). That is `503-02`. The storage could not be read or written, or data does not fit its contract. That is `503-03` | A policy does not load, because a node refuses only this version (FR-052) |
  | `clean_storage` | The database did not answer. A list or a deletion failed | The storage has another root than the last bundle release, so it deletes nothing |
  | `send_log` | As `records.md`, section 3.6, says | |

- The scheduler does not need the answer. It makes the next call at the usual time, also after 503. If it ends a call early, the operation still goes on to its end.
- The local port listens only on the loopback interface. It needs no credential, and it also answers `GET /health`.
- **The address that the scheduler calls.** The lines of the scheduler in the image call `127.0.0.1:8081` for a node and `127.0.0.1:8082` for p2p-m. A container has its own loopback interface, so nobody needs to change this. Who changes `local_listen` in the config file also sets the environment variable `P2P_LOCAL_LISTEN` of the container to the same value. Only the scheduler and the health check of the image read this variable, never the program.
- **A dead scheduler shows in the health check.** If none of these five operations was called for sixty (60) seconds, the service is degraded, with the text in section 3.3 or 4. The time begins when the ports open, and again with each call, also with one that finds another call at work. `GET /health` does not count as a call. The next call ends the problem. Without a scheduler, p2p-m makes a bundle release only when someone asks for it over the API.
- The image starts the scheduler together with the service. Without the image, any other scheduler can make the same calls. The scheduler never writes to the stdout of the container, because only the program may write there (section 1.4).
- `p2p` and the host commands have no port and need no scheduler. The image does not start it for them.

---

## 2. `p2p`, the command for teams

It needs no config file, no network, and no storage. It never contacts p2p-m or a node (FR-017, FR-062). It asks no questions.

### 2.1 `p2p pass app|data|publish`

```
p2p pass <app|data|publish> [--secret-file <path>] [--out <path>]
```

| | |
|---|---|
| Reads | The secret of the app, which starts with `p2p_as_` (section 1.2) |
| Writes | Only the file of `--out` |
| stdout | The pass and `\n`, or nothing with `--out` |
| Exit codes | 0, 1, 2, 4 |

The pass is the prefix plus base64url without padding of `HKDF-SHA256(secret bytes, no salt, info, 32 bytes)`. **The secret bytes are the 32 bytes behind the 43 characters, not the text.** `credentials.md` owns this rule.

| Word | Prefix | Info |
|---|---|---|
| `app` | `p2p_ap_` | `p2p app pass v1` |
| `data` | `p2p_dp_` | `p2p data pass v1` |
| `publish` | `p2p_pp_` | `p2p publish pass v1` |

The same secret always gives the same pass. A new call therefore ends nothing. A pass ends only with its app (FR-044).

Example. The secret here is the bytes 0 to 31. Its output is real, so it is also a test:

```
$ cat a1.secret
p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8
$ p2p pass app < a1.secret
p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU
$ p2p pass data < a1.secret
p2p_dp_Xp3IIYOcBzaDwmENtubie8wj1FTkuBGgPWIS5TfsOA8
$ p2p pass publish --secret-file a1.secret --out a1.publish
$ cat a1.publish
p2p_pp_MF5XdHZ4hKwZybb-linejtVCRfjG2N45bBsDQirjonA
$ echo "$?"
0
```

### 2.2 `p2p credentials`

```
p2p credentials --out <path> [--app <id>]
```

| | |
|---|---|
| Reads | Nothing |
| Writes | The app pass into the file of `--out` |
| stdout | One (1) JSON object on one (1) line, with exactly the fields `app` and `pass_digest`, in this order, and `\n` |
| Exit codes | 0, 1, 2, 4 |

- The object is one (1) item of the list `apps` in the document that a node loads (`PUT /v1/bundle`). It holds nothing that works as a credential (FR-019).
- Without `--app`, the command makes a random ID with the same function of `internal/common/ident` that p2p-m uses. With `--app`, the ID must fit `^app_[a-z0-9]+$`. If not, the command ends with 2, and does not repeat the value: `p2p: The value of --app is not the ID of an app. It begins with app_, and then has only small letters and digits.`
- The command makes 32 random bytes, derives the app pass from them as in section 2.1, and forgets them. There is no secret of this app, because a standalone node has no p2p-m that could accept one.
- `pass_digest` is the SHA-256 of the complete text of the pass, in 64 small hex characters, without the line end.
- For an app pass that exists already, no command is needed: `tr -d '\n' < a1.pass | sha256sum`.

Example. The digest belongs to the app pass in section 2.1. A real call gives random values.

```
$ p2p credentials --app app_k3v9q2m7 --out a1.pass
{"app":"app_k3v9q2m7","pass_digest":"a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f"}
```

### 2.3 `p2p admin-secret`

```
p2p admin-secret [--out <path>]
```

| | |
|---|---|
| Reads | Nothing |
| Writes | Only the file of `--out` |
| stdout | The admin secret and `\n`, or nothing with `--out` |
| Exit codes | 0, 1, 2, 4 |

- It is `p2p_ad_` plus 43 characters from 32 random bytes. Make one (1) for each node (FR-014).
- The file is ready to use as `admin_secret_file` in `p2p-d.yml`. To replace an admin secret, put the new file in the place of the old one with a rename. The node takes it over without a restart (FR-058).

Example:

```
$ p2p admin-secret --out /secure/node-1.admin
$ cat /secure/node-1.admin
p2p_ad_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8
```

### 2.4 `p2p signing-key`

```
p2p signing-key --out <path>
```

| | |
|---|---|
| Reads | Nothing |
| Writes | The private key into the file of `--out` |
| stdout | The key for checking and `\n`, ready to copy into `check_keys` |
| Exit codes | 0, 1, 2, 4 |

- The private key is `p2p_sk_` plus 43 characters from the 32 bytes of the Ed25519 seed, as `credentials.md` says. The file is ready to use as `signing_key_file` in `p2p-m.yml`.
- The key for checking is the 32 bytes of the public key in standard base64 with padding, so 44 characters. It is not secret. Every config file of a node and of p2p-m has it too.
- Make one (1) signing key for each installation (FR-057), and keep a copy outside of the storage.
- If it is lost, make a new one, and follow the order in `config.md`, section 7. The old public key stays in `check_keys` until p2p-m has signed again. Reason: the bundle in the storage and the saved bundles of the nodes still have the old signature.
- For a new signing key of a running installation, follow the order in FR-057. Section 3.3 says what `serve` does with it.

Example. The seed here is the bytes 0 to 31:

```
$ p2p signing-key --out /secure/signing-key
A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=
$ cat /secure/signing-key
p2p_sk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8
```

### 2.5 `p2p check`

```
p2p check --policy <path> --contract <path>
```

| | |
|---|---|
| Reads | The Starlark file and the contract as JSON. Both are required. A policy without data has the contract `{}`. |
| Writes | Nothing |
| stdout | `The policy and its contract are right.` or one (1) line for each mistake |
| Exit codes | 0, 1, 2, 3, and 4 after a signal while it waits for a file, such as a named pipe |

- It runs exactly the check that p2p-m and a node run (FR-036). It calls the same two functions as `publish_policy` and `share_policy`: `contract.Read` for the contract, and then `policy.CheckTogether` for both. They are shared code. They are in the repository `p2p-d`, and p2p-m has an exact copy of them in `third_party/p2p-d/`. The limits for loading are the same too: 10,000 steps plus 10 for each byte of the file, and 4,096 bytes of memory plus 64 for each byte of the file (`policy-file.md`, section 8). No setting changes these limits.
- Code 0 therefore means that p2p-m finds no mistake in this policy and this contract, if its copy of the shared code is from the same release as `p2p`. p2p-m can still refuse the publication for another reason, such as a limit of FR-030.
- A mistake has the same text as an item of `details` in the answer of p2p-m with the case `000f-422-07` or `000j-422-05`. It names the line for the policy. First come the mistakes of the policy, in the order and the number of the stages in `policy-file.md`, section 8. Then come those of the contract, in the order of `data-model.md`, section 9. Together they are a maximum of 100 (`data-model.md`, section 11).
- A control character in a name stands in a line as JSON writes it, such as `\n` or `\u001b`. Reason: a name could otherwise forge a line.
- It runs no sample questions, and it does not say whether a policy decides correctly. Use a standalone node for that.
- A file that is missing or cannot be read is 2, not 3 (section 1.2). An empty policy file is 3.
- It reads a maximum of 1 MiB (1,048,576 bytes) of the contract, like the largest body of p2p-m. A longer one is 3, also if only spaces make it longer: `The contract has more than 262,144 bytes.` It then does not check the policy.
- A contract that is not valid JSON, or has an unknown or repeated field, a wrong type, or null, is 3. p2p-m answers it with 400, case `000f-400-00` or `000j-400-00`, so no item of `details` exists. `contract.Read` then gives a `strictjson.Problem`. p2p-m makes the answer 400 of it, and this command writes only one (1) line and does not check the policy:
  - for the fault `not_json`: `The contract is not valid JSON.`
  - for every other fault: `The contract has a wrong form at <path>.` The path is `Problem.Path`, such as `/roles/value`. If it is empty, the line is `The contract has a wrong form.`

Example:

```
$ p2p check --policy billing.star --contract billing.json
The policy and its contract are right.
$ p2p check --policy broken.star --contract billing.json
Line 1 of the policy: A policy cannot import code with load.
$ echo "$?"
3
```

---

## 3. `p2p-m`, the management service and its host commands

### 3.1 Config and database

```
p2p-m <serve|init|master-key> [--config <path>] ...
```

- `--config` is the path of `p2p-m.yml`. The default is `/etc/p2p/p2p-m.yml`. `config.md` owns the settings and the texts of its mistakes. A wrong file ends every command with 2.
- Every command checks the whole file. Host commands need no certificate and no port. They open only the files of `database_password_file` and `signing_key_file`, and `init` also the one of `bundle.credentials_file`. They do this before they ask. If the signing key does not work, they end with 1. If the password of the database or the key for the storage does not work, they end with 5. Without `bundle.credentials_file`, `init` needs the access of the host to the storage. If its settings cannot be read, it ends with 1 (`config.md`, section 9). If the host gets no access while the command runs, it ends with 5, like after a refused key.
- The signing key must belong to one (1) of the `check_keys`. If not, every command ends with 1. Reason: p2p-m would otherwise sign something that it and the nodes refuse.

**Any number of p2p-m can use one (1) database at the same time (FR-066).**

- Every change first locks the same row of the database. So changes happen one after the other, for all p2p-m together.
- A host command runs beside a running `serve`, also in its container. Nobody has to stop anything.
- After a replacement, every p2p-m refuses the old master key at once (FR-047). Reason: each request reads the hash of the master key from the database.
- `serve` and each host command make the tables if they are missing, and update older ones, before they use them. If two (2) of them begin at the same time, one waits for the other.
- If the tables come from a newer release with another hundred (`database.md`, section 6), a host command ends with 4: `p2p-m: The stored state comes from a newer release. Update p2p-m.` `serve` stays up, and is not ready (section 3.3).
- A bundle belongs to one (1) database. A p2p-m with another database that finds this bundle in its storage stops, and refuses every request (section 3.3).

### 3.2 How a host command looks, asks, and writes

Every host command follows these steps. The sections below only say what is different.

1. Read the config, and the files that section 3.1 names.
2. Look at the database. If it does not answer or refuses p2p-m, the command ends with 5: `p2p-m: The database does not answer, or refuses p2p-m (no_connection). Nothing changed. Check database and database_password_file in the config file, and run the command again.` The parentheses name the cause, with a word of `records.md`, section 6.2. The same word is in the log of `serve`.
3. Refuse. Or show what is there, and ask (section 1.6).
4. Save in one (1) transaction: the change, its record for the log of changes, and the next number. In this transaction, look again at what step 3 needed.
5. **Only after the save**, write the master key to stdout or into the file.

| End | When | Code | Text |
|---|---|---|---|
| none | The database has the change | 0 | The result of the command |
| `ErrNotSaved` | The database did not answer or refused p2p-m, before the end of the transaction. Nothing changed | 5 | The text of step 2 |
| `ErrOutcomeUnknown` | The connection ended while the database ended the transaction | 6 | `p2p-m: It is not certain whether the new key is saved. Run p2p-m master-key to get a master key.` |
| none | The database has the change, but the command cannot show the key | 6 | `p2p-m: Run p2p-m master-key to get a master key.` |

If something else fails before the save, the command ends with 1: `p2p-m: The command could not do its work.`

After each 6, perhaps nobody knows the master key. Another call of `master-key` is safe any number of times. If an `init` with code 6 saved nothing, `master-key` ends with 4 and says that there is no installation yet. Then run `init` again.

### 3.3 `p2p-m serve`

```
p2p-m serve [--config <path>]
```

It asks nothing, and reads nothing from stdin.

**Start, in this order:**

1. Read the config, then the certificate with its private key, then the signing key. Without `bundle.credentials_file`, read the access of the host to the storage. Open the place of `change_log`.
2. If one (1) of these fails, end with the code and the text of `config.md`, section 9. An HTTPS address in `change_log` is not opened here.
3. Look at the root in the storage, for a maximum of 5 seconds. If another p2p-m with the same database has made this look since the start, this counts too. The result never ends the start. Reason: a p2p-m with an older database from a backup must notice this before it answers requests.
4. Open the public port and the local port. If one (1) of them is in use, end with 1. From now on `/health` answers, and every other request reads the database.

Step 3 makes no bundle release. The first call of the scheduler does, about one (1) second after step 4.

**The process stays up when the database or the storage is the problem.** Without the database, it answers 503. The next request after the return of the database works. Without the storage, it accepts changes, and is degraded. The changes go into the storage with the first bundle release that works. Reason: a restart repairs none of these cases.

`records.md`, section 7.3, owns these texts and all others:

| Case after the start | `/health` | Text in `problems` |
|---|---|---|
| The database does not answer, or refuses p2p-m | `not_ready` | `p2p-m cannot use its database.` |
| The database has no installation | `not_ready` | `There is no installation yet. Run p2p-m init on the host.` |
| The tables come from a newer release with another hundred (`database.md`, section 6) | `not_ready` | `The stored state comes from a newer release. Update p2p-m.` No command helps |
| p2p-m stopped, because the storage has a bundle that does not come from this database | `not_ready` | `The storage has a bundle that this p2p-m did not make. If this p2p-m is a copy, stop it. If its state must count, first stop every other p2p-m, and then delete the object root in the storage. It goes on after one (1) minute.` Section 3.6 has the steps |
| The storage does not answer | `degraded` | `p2p-m cannot reach the storage.` p2p-m accepts changes |
| The storage answers 401 or 403, or p2p-m had no usable key for it since the start | `degraded` | `The storage refuses the key of p2p-m.` p2p-m accepts changes |
| For more than thirty-one (31) seconds, no bundle release found or put everything into the storage | `degraded` | `The bundle release is late, so nodes may not have the last changes.` p2p-m accepts changes |
| After a change by hand, an entry does not fit its contract, or a contract is no contract | `degraded` | `p2p-m cannot release a bundle, because data does not fit its contract. The table bundle_release of the database names the place.` `database.md`, section 2, has the statement that shows the place. p2p-m accepts changes, but no node gets one until a person corrects this |
| A version does not load | `degraded` | `p2p-m cannot load one (1) policy.` p2p-m accepts changes, and the bundle release goes on |
| Nobody called an operation for the scheduler for sixty (60) seconds (section 1.8) | `degraded` | `The scheduler no longer calls p2p-m.` p2p-m accepts changes |

**New signing key** (FR-057): if the signature of the newest root does not belong to the signing key that `serve` now has, the next call of `release_bundle` makes a bundle release under the next number, signed with the new key (`config.md`, section 7). Example: `1766390400-4712` becomes `1766390400-4713`, with the same content.

**Stop:**

- SIGTERM or SIGINT, also during the start: it takes no new connection at both ports, ends each connection that waits for its next request, finishes the requests that run, and finishes the bundle release that runs. `clean_storage` ends after its present batch. `send_log` ends after its present try, or after 5 seconds (`records.md`, section 5). The limit for all of this is 20 seconds. Then it ends with 0. Lines of the log of changes that `send_log` has not sent wait in the database.
- Longer than 20 seconds, or a second signal: it ends with 1. A bundle release that did not finish is not lost. The next one does what is missing, also in another p2p-m. A client that stops in the middle of its body can hold the stop for all 20 seconds, and the code is then 1.
- If a port stops working by itself, the whole program ends with 1. The last line of the log names this port. A panic in one (1) request does not end the program (`records.md`, section 5).
- SIGHUP ends `serve` at once, as a crash does, and without a last line in the log. A closed terminal sends it, but Docker, systemd, and Kubernetes do not. No change that got a 200 is lost, because the database has it.
- Give Kubernetes at least 30 seconds as `terminationGracePeriodSeconds`. Docker waits only 10 seconds by default: use `docker stop -t 30`, or `stop_grace_period: 30s` in a compose file.

Exit codes: 0, 1, 2.

Example:

```
$ p2p-m serve
{"time":"2026-12-22T09:00:00.004Z","level":"INFO","msg":"The program starts.","release":"v1.0.0"}
...
^C{"time":"2026-12-22T09:30:00.120Z","level":"INFO","msg":"The program stops.","waiting":0}
$ echo "$?"
0
```

### 3.4 `p2p-m init`

```
p2p-m init [--config <path>] [--out <path>]
```

It starts a new installation. It works only if the database has no installation, and the storage has no bundle (FR-047). After step 2 of section 3.2, it reads the root of the bundle from the storage with GET.

| What is there | Result |
|---|---|
| Tables of a newer release with another hundred (`database.md`, section 6). This row comes first | 4: `p2p-m: The stored state comes from a newer release. Update p2p-m.` |
| An installation in the database, also if p2p-m stopped because of another bundle | 4: `p2p-m: There is an installation already.` |
| No installation, and a root of a bundle in the storage | 4: `p2p-m: This place holds the bundle of an installation. Use another folder, or the database that belongs to it.` |
| No installation, and no root in the storage | It goes on |

**"No root" means only the answer 404 with the code `NoSuchKey`.** `NoSuchBucket`, 403, a timeout, and every other answer end the command with 5: `p2p-m: The storage does not answer, refuses the key, or has no such bucket (bundle, http_status 403). Nothing changed. Check the storage, its keys, and the config file, and run the command again.` Reason: a wrong bucket or key would otherwise look like an empty storage. The parentheses name the place and the cause of `records.md`, section 6.2, with the HTTP status if there is one, such as `(bundle, wrong_certificate)`.

After the `yes`, it does this:

1. It makes the ID of the installation, the master key, and the key for the check value of revisions.
2. It saves the first state: no apps and no locks. The series is the time now in whole seconds since 1970, and the count is 1. Example: `1797926400-1`. If somebody else made an installation since the question, it ends with 4: `p2p-m: There is an installation already.`
3. **Only after the save** it writes the master key to stdout or into the file. Without `--out`, the last line on stderr is `The master key is on stdout. p2p-m never shows it again.`

`init` writes nothing into the storage. The next bundle release of `serve` puts the first bundle there.

Example:

```
$ p2p-m init --out /secure/master-key
Database:  db.example.com:5432, database p2p. No installation.
Bundle:    p2p-bundles, folder dev, at https://ACCOUNT_ID.r2.cloudflarestorage.com. Empty.
This starts a new installation for the environment dev. Type yes to go on: yes
The installation is ready. Its first bundle is 1797926400-1.
The master key is in /secure/master-key. p2p-m never shows it again.
$ echo "$?"
0
```

Exit codes: 0, 1, 2, 4, 5, 6.

### 3.5 `p2p-m master-key`

```
p2p-m master-key [--config <path>] [--out <path>]
```

It makes a new master key and ends the old one at once (FR-047). It does not need the old one. Whoever controls the host can do this.

1. If the tables come from a newer release with another hundred (`database.md`, section 6), it ends with 4: `p2p-m: The stored state comes from a newer release. Update p2p-m.` If the database has no installation, it ends with 4: `p2p-m: There is no installation yet. Run p2p-m init.`
2. It asks.
3. It saves the SHA-256 of the new key in the database, under the next number of the same series. The content of the bundle stays the same.
4. Its record is `master_key_replaced` (FR-048). The record has no ID of a master key.
5. **Only after the save** it writes the new key to stdout or into the file. With `--out`, stderr has two (2) lines in place of the one in the example: `The master key is new since bundle 1766390400-4713.` and `The master key is in /secure/master-key. p2p-m never shows it again.`

It needs only the database, and never looks at the storage. So it also works while the storage is away, and while p2p-m is stopped because of another bundle (section 3.3). The stop stays.

After 6, the old key can have ended although nobody knows the new one. Do what the text says.

Example, without `--out`. stdout has only the last line:

```
$ p2p-m master-key
This ends the master key that works now. Nobody can use it again. Type yes to go on: yes
The master key is new since bundle 1766390400-4713. p2p-m never shows it again.
p2p_mk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8
```

Exit codes: 0, 1, 2, 4, 5, 6.

### 3.6 After a restore of the database

No command is needed for this. The documentation for the team must say these steps (FR-056):

1. Stop every p2p-m before you restore the database. The nodes continue to decide. Reason: a p2p-m that runs can accept changes on the older state, until its next look at the storage.
2. Read the number in the restored database: `SELECT series, count FROM installation;`. Compare `<series>-<count>` with `bundle` in the health check of every node. Do this before step 3. Reason: `master-key` takes a number itself.
   - If a node shows a higher number, read its dump before you go on: `curl --header @admin-header.txt https://node-1.example.com:8443/v1/bundle > dump.json`. The dump shows what is lost.
   - The file `admin-header.txt` has the line `Authorization: Bearer <admin secret>`, so the secret is not an argument.
3. Run `p2p-m master-key`. Reason: the master key of that time works again.
4. Start p2p-m. If it finds a newer bundle in the storage, it stops, and refuses every request. Its health check has the text of section 3.3. The nodes keep their bundle.
5. Go on with step 6 if p2p-m stopped, or if a node showed a higher number in step 2. Otherwise go on with step 7. Reason: a late write can bring an older root back into the storage. p2p-m then sees no difference, and does not stop.
6. Stop every p2p-m that uses another database and writes into this storage. Then delete the object `root` in the place of the bundle. p2p-m waits one (1) minute if it had stopped. Then it begins a new series with the restored state, and every node takes it over. Nobody can undo this.
7. Versions that someone published after the backup are lost. Their teams publish them again, and name the new numbers in their code (FR-056). A new series raises the next version number of every lock by 100, so no number gets another policy. The current version of each lock is again the one of the backup. The owner of each lock checks it (FR-064).
8. Each app that someone deleted since the backup works again, and so does each access that someone removed. Deleted locks, versions, and shared policies are back too. Delete and remove all of them again. The log of changes names them.

- **A copy of the database beside the original:** the p2p-m of the copy finds a bundle that it did not make, and stops. Stop it for good, or give it another place for its bundle. Do not delete the object `root`.
- A backup is a backup of the database. The bundle needs no copy, because p2p-m makes it again.

---

## 4. `p2p-d`, the node

```
p2p-d [--config <path>]
```

- `--config` is the path of `p2p-d.yml`. The default is `/etc/p2p/p2p-d.yml`. `config.md` owns the settings (FR-058).
- It has no words and asks nothing. A node loads and dumps its bundle only over its API (FR-014).

| | |
|---|---|
| Reads | `p2p-d.yml` once at the start. The files with secrets and the certificate when it uses them (`config.md`, section 7). Its data folder. The bundle in the storage, if it is not standalone |
| Writes | Its data folder. Decision records to the place of `records` |
| stdout | Decision records, if `records` is `stdout`. Else nothing |
| stderr | The log of the service |
| Exit codes | 0, 1, 2 |

**Start, in this order:**

1. Read the config. A mistake ends it with 2, with the name of the setting and never its value.
2. Read the certificate and its private key. If there is no pair that fits, end with 1 (FR-058).
3. Take an exclusive lock on the file `<data_folder>/lock` with `flock`, without waiting, and hold it to the end. The file stays there and is empty. The system frees the lock after a crash. If another node has it, end with 1. A node that cannot write to its data folder starts without the lock, and is degraded (FR-051). It tries to take the lock before each later save, and saves nothing without it (`storage-format.md`, section 9.3). Then read the name of the host, and without `bundle.credentials_file` also the access of the host to the storage. If one of them cannot be read, end with 1 (`config.md`, section 9).
4. Read the root of the saved bundle. Its signature must be right, except on a standalone node (FR-057). Reason: step 5 compares the bundle in the storage with the number and the installation of the saved one. Without this, a restart could take over an older bundle (FR-050, FR-051). If the root is missing, if its signature is wrong, or if it names another installation than the file `installation`, the node has no saved bundle, and step 5 compares only with the file `installation`.
5. Look for a newer bundle in the storage for a maximum of `start_wait`, which is 10 seconds by default (FR-053). This is the first run of `pull_bundle`. The start calls it itself. A standalone node leaves this out.
   - `start_wait` ends this run. The node keeps the files that it downloaded completely, and what it already built from them. The next call of `pull_bundle` goes on with the missing ones (`storage-format.md`, section 9.1). This call does not wait for `poll_interval`. Reason: a node with a long `poll_interval` would otherwise stay without its first bundle for this time.
6. If step 5 gave no newer bundle, load the saved bundle with all its files. If a file is missing or wrong, the node reads this file from the storage in the time that is left of `start_wait` (`storage-format.md`, section 9.3). If that fails too, the node has no usable bundle. A standalone node reads nothing from a storage, so there a wrong file always has this result.
   - A node with storage then looks again with the next call of `pull_bundle`, reads the root without a condition, and also takes the bundle that has the same number and the same bytes as the saved root. It still refuses a lower number. Reason: the node would otherwise find nothing new, and stay without a bundle.
7. Open the public port and the local port. If one (1) of them is in use, end with 1. `/health` answers from now on, and the node answers questions from the newest bundle that it has. Without a usable bundle, it is `not_ready` (`records.md`, section 7.2), and a question gets 503, case `0001-503-0c`.

**These cases do not stop the node:**

| Case | `/health` |
|---|---|
| The storage does not answer, refuses the key, or has no bundle, and there is a saved bundle | `degraded` |
| The same, and there is no saved bundle | `not_ready`, bundle `0-0` |
| A standalone node that nobody has loaded yet | `not_ready`, bundle `0-0` |
| The file of the admin secret or of the key for the storage is missing, empty, or incomplete | `degraded`, if there is a bundle |
| The file with the token for the records is missing, empty, or has a wrong form | `degraded`, if there is a bundle. The records wait |
| The place of the records does not work | no problem. Records wait, and `records_lost` counts the lost ones |
| The config names no file for the admin secret | no problem. Every dump gets 401, case `0002-401-02`, and every load gets 401, case `0003-401-02` |
| The bundle is of another installation, or its number is lower | `degraded`, and the node keeps its bundle |
| Nobody called an operation for the scheduler for sixty (60) seconds (section 1.8) | `degraded`, if there is a bundle. The text is `The scheduler no longer calls this node.` |

**Stop:**

- SIGTERM or SIGINT, also during the start: it does these steps, and ends with 0. A second signal ends it with 1.
  1. It takes no new connection at both ports, ends each connection that waits for its next request, and breaks off a `pull_bundle` and a `send_records` that run.
  2. It finishes the decisions, the dump, and the load that run. The ports have a maximum of 6 seconds for this. A request that still runs then can end without an answer, and the exit code is 1. The public port refuses a TLS handshake that begins after the signal. At both ports, a request whose header is not complete has a maximum of 5 seconds from the signal for the rest of it.
  3. It calls `send_records` once more itself. This last call also sends the records of the call that step 1 broke off (`records.md`, section 2.5). It works until the buffer is empty, for a maximum of 3 seconds. A request that still runs and ends in this time still gets its answer. What is left then is lost, and does not change the exit code.
- SIGHUP ends the node at once, as a crash does. A closed terminal sends it, but Docker, systemd, and Kubernetes do not. The saved bundle stays right, and the records that wait in memory are lost.
- Both limits together are less than the 10 seconds that Docker waits. They are no settings (`config.md`, section 10).
- A load balancer can still send a question in the first moments. The guard then tries one (1) new connection (FR-026). In Kubernetes, a `preStop` hook with `sleep` and 5 seconds prevents this.
- If a port stops working by itself, the whole program ends with 1. The last line of the log names this port. A panic in one (1) request does not end the program (`records.md`, section 5).

Example of a standalone node, from nothing to the first bundle (User Story 1):

```
$ p2p admin-secret --out /run/secrets/p2p/admin
$ p2p credentials --app app_k3v9q2m7 --out a1.pass
{"app":"app_k3v9q2m7","pass_digest":"a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f"}
$ p2p-d --config ./p2p-d.yml &
$ curl -s https://localhost:8443/health | jq -r .status
not_ready
$ curl -s -X PUT --header @admin-header.txt --header 'Content-Type: application/json' \
    --data-binary @bundle.json https://localhost:8443/v1/bundle | jq -r .state
dev/p-p2pd-0003-200-01
```

Example of a wrong config file:

```
$ p2p-d
p2p-d: cannot start: /etc/p2p/p2p-d.yml, bundle.bucket: The setting is missing.
$ echo "$?"
2
```

---

## 5. Which file does what

| Command | File of the command type | Group | Function in the state code |
|---|---|---|---|
| `p2p pass` | `cmd_make_pass.go` | `credential` | `0007` of p2p-d |
| `p2p credentials` | `cmd_make_credentials.go` | `credential` | `0008` of p2p-d |
| `p2p admin-secret` | `cmd_make_admin_secret.go` | `credential` | `0009` of p2p-d |
| `p2p signing-key` | `cmd_make_signing_key.go` | `credential` | `000a` of p2p-d |
| `p2p check` | `cmd_check_policy.go` | `policy` | `000b` of p2p-d |
| `p2p-m init` | `cmd_init.go` | `host` | `000u` of p2p-m |
| `p2p-m master-key` | `cmd_master_key.go` | `host` | `000v` of p2p-m |
| `GET /health` of p2p-d | `cmd_check_health.go` | `health` | `0006` of p2p-d |
| `GET /health` of p2p-m | `cmd_check_health.go` | `health` | `000t` of p2p-m |

- The files of `p2p` are in `internal/p2p-d/app/command/v1/<group>/` of the repository `p2p-d`. Those of `p2p-m` are in `internal/p2p-m/app/command/v1/<group>/` of the repository `p2p-m`.
- Each file has one (1) command type with the method `Run`. It does the work of the command. The service package makes the command type, and a port calls `Run`.
- `cmd_check_policy.go` calls the shared function of section 2.5, and only makes lines of its result.
- **The port of the command line of `p2p` is `internal/p2p-d/ports/v1/cli`.** It has the arguments, the usage text, and the search for a secret in the arguments. It turns the outcome of a command into its text and its exit code.
- The command itself reads the secret, writes stdout, and makes and deletes the file of `--out`. It does this through the interfaces `console` and `hostfile` of the domain.
- **`p2p-m` has its own code for the same rules.** Both must pass the same cases: the tests of section 6 for the sections 1.1 to 1.3 run against both programs.
- `p2p-d` and `p2p-m serve` ignore SIGPIPE, so that a closed stdout ends no service. `p2p-d` also sets `debug.SetMemoryLimit` as `config.md`, section 10, says.
- A command asks its question through the interface of the console. It gets no function for this. A test gives a fake, and needs no terminal.
- A command gets the time and the random bytes as dependencies too: `Now func() time.Time` and `Random io.Reader`. The examples in this document are then tests.
- **Every command in the code has a state code**, also the commands of `p2p`, the host commands, and the health check. The table has the numbers of these functions. Their codes never leave the program: no output of the sections 2 and 3 and no answer of `GET /health` shows them (FR-059). A person or a script sees only the texts and the exit codes of this document. The output of the commands of `p2p` and of the host commands also has the outcome of section 1.5, and the exit code comes from it, never from the state code.

## 6. Tests that prove this document

| Test | Proves |
|---|---|
| The three passes of section 2.1 from the secret of section 2.1 | The HKDF input is the bytes, and each info is right |
| A secret in every argument position of every command: exit 2, and the secret is in neither stream | Section 1.2 |
| A secret with a line end in the middle, with 42 and 44 characters, and with a wrong last character: exit 2 | Section 1.2 |
| `--out` with a file that exists: exit 4, and the file is unchanged. A new file has mode 0600 | Section 1.3 |
| `init` and `master-key` with `change_log: stdout`: stdout has exactly one (1) line, and it is the key. `send_log` of `serve` then sends the record | Section 1.4 |
| Each answer except `yes`, and an empty stdin: exit 4, and the database is unchanged | Section 1.6 |
| `init --out` with the answer `no`: exit 4, and the file is gone. The same call with `yes` then works | Section 1.3 |
| `master-key` while two (2) `serve` with one database run: exit 0, and both refuse the old key with the next request | Section 3.1 |
| Three (3) `serve` start with an empty database: the tables are there one (1) time, and each one works after `init` | Section 3.1 |
| `init` against 403, `NoSuchBucket`, and a timeout of the storage: exit 5, and never a new installation | Section 3.4 |
| Each host command without a database, and with a wrong password: exit 5 and the text | Section 3.2 |
| `init` with an installation in the database, and `init` with an empty database and a bundle in the storage: exit 4 and the text of each row | Section 3.4 |
| Two (2) `init` at the same time: one (1) ends with 0, the other one with 4, and the master key of the first one works | Sections 1.6 and 3.4 |
| `master-key` without an installation: exit 4 | Section 3.5 |
| Each row of the table of ends, for each host command: the code and the text | Section 3.2 |
| `p2p check` with a file that needs more than the limits for loading, and with one just below: 3 and 0, as p2p-m and a node decide | Section 2.5 |
| A contract that is not JSON, one with an unknown field, and one with null: 3, and exactly one (1) line | Section 2.5 |
| A kill at each step of each host command: the database has the whole change with its record, or nothing of it | Section 3.2 |
| A bundle of another installation in the place of `bundle`: `serve` stops, writes nothing, and the bundle is unchanged | Section 3.3 |
| An older root in the storage: `serve` sends its own again. A missing root after the first bundle release: `serve` begins a new series. If it had stopped, it waits one (1) minute first | Section 3.3 |
| The same option two (2) times, an option with one (1) hyphen, and an option as the value of another option: exit 2 | Section 1.1 |
| `--help` after every word: the same text, and exit 0 | Section 1.1 |
| A signal while `p2p` waits for its input: exit 4 and the text | Section 1.7 |
| `p2p check` with a line end and with U+001B in a name: each mistake is one (1) line, with `\n` and `\u001b` | Section 2.5 |
| An input file that is missing, is a folder, or has no right to read: exit 2 and the text. `--out` in a missing folder: exit 1 and the text. `--app App_1`: exit 2, and `App_1` is in neither stream | Sections 1.2, 1.3, and 2.2 |
| Tables with a number of the next hundred: each host command ends with 4 and changes nothing, and `serve` is not ready. Tables with a higher number of the same hundred: both work | Sections 3.1 and 3.3 |
| Another `init` ends while the question waits: exit 4, and the other installation stays | Section 3.4 |
| A database from a backup, with the bundle of the time after it: `serve` stops and says so, `master-key` works, and one (1) minute after the object `root` is gone, every node takes the new series | Section 3.6, FR-056 |
| A clock of the database that is ten (10) years behind: the new series is still higher than the one before | Section 3.6 |
| After the new series, every lock gets its next version number plus 100 | FR-056 |
| A revision from before the new series: 409, case `000i-409-06` | FR-056 |
| Two (2) calls of the same operation at the same time: the second one gets 200 at once and changes nothing | Section 1.8 |
| No call of an operation for sixty (60) seconds, but calls of `GET /health` at the local port: `degraded` with the text. After the next call the problem is gone | Sections 1.8, 3.3, and 4 |
| A restart of a node while the storage has an older bundle than the saved one: the node keeps the saved bundle, and is `degraded` | Section 4, FR-050 |
| A saved bundle with a right root and a wrong file, and a storage that has the same bundle but answers only after the start: the node becomes `healthy` without a restart | Section 4 |
| A first download that needs longer than `start_wait`, with a `poll_interval` of one (1) hour: the next call of `pull_bundle` completes it | Section 4 |
| A stop of a node while `send_records` runs, and one (1) question that ends after the stop began: the receiver gets the record of this question too | Section 4 |
| A stop of a node while its receiver does not answer: exit 0 within 10 seconds | Section 4 |
| A stop of a node while a request does not end: no answer, and exit 1 within 10 seconds | Section 4 |
| A stop of `serve` while `clean_storage` has many batches, and one while a bundle release runs: exit 0 within 20 seconds | Section 3.3 |
| Two (2) calls of `release_bundle` at the local port at the same time, in one (1) p2p-m and in two (2): one makes the bundle release, and the other one gets 200 with the case `200-04` at once | Section 1.8 |
