# The three programs and their commands

This document says how a person or a script starts `p2p`, `p2p-m`, and `p2p-d`: arguments, files, output, exit codes, and questions. It fulfils FR-018, FR-047, FR-056, and parts of FR-014, FR-053, FR-057, FR-058, and FR-065.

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
| `p2p-m` | `take-over` | Keep what the storage holds (FR-056) | The host of p2p-m |
| `p2p-m` | `put-back` | Keep the copy on this host, and put it into the storage (FR-056) | The host of p2p-m |
| `p2p-d` | none | Run a node | The host of the node |

The host commands are `init`, `master-key`, `take-over`, and `put-back`. No program of the project has another command.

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
- **A host command never sends its record of the log of changes.** It writes the record into `<data_folder>/log/`. The operation `send_log` of `serve` sends it after the next start of `serve` (section 1.8, and `records.md`, section 3.5). Reason: stdout of `init` and `master-key` holds the master key, and a record must not get lost. The kinds are `installation_created`, `master_key_replaced`, `state_taken_over`, and `state_put_back`.
- No stream ever shows a secret, a pass, a key for the storage, or the value of a setting. The only exception is section 1.3.

### 1.5 Exit codes

One (1) table for all three programs. A script needs only the code.

| Code | Name | Meaning | Did a command change anything? |
|---|---|---|---|
| 0 | `done` | The command did what it says. A service stopped after a signal. | As the command says |
| 1 | `failed` | The program could not start for a reason after the arguments and the config file: the certificate, the signing key, the lock, the access of the host to the storage, the name of the host, a port, or, only for `serve`, the place of `change_log`. The file of `--out` cannot be written. Or something failed that no other code covers, such as a full disk before the first root. Or a port of a service stopped working by itself. | No |
| 2 | `usage` | The arguments, the config file, or a secret is wrong, or an input file cannot be read. | No |
| 3 | `mistakes` | Only `p2p check`: the policy or the contract has mistakes. | No |
| 4 | `refused` | A rule forbids it now, the person did not answer `yes`, or a signal stopped the command before it changed anything (section 1.7). | No |
| 5 | `storage` | The storage does not answer, refuses the key, or has no such bucket. Or a save changed nothing for another reason than a full disk. | No |
| 6 | `unknown` | The command began to write, and something is not certain or not complete. | Perhaps. The text says what to run |

- Codes 1 and 2 at the start are the same as in `config.md`, section 9. That section also owns the texts for them, such as `p2p-m: cannot start: /etc/p2p/p2p-m.yml, data_folder: Another p2p-m uses this folder. Stop it first.`
- **A crash of a Go program also gives 2.** stderr then has a line that begins with `panic:` or `fatal error:`. After a crash of a host command, act as after 6. Each host command also catches a panic of its own goroutine after its first write. It then writes `A mistake in p2p:` with the Go type of the value and the stack to stderr, never the value, and ends with the line and the code of 6.
- **Code 1 has one (1) exception.** If `take-over` or `put-back` saved the state, but cannot write the number to stdout, the code is 1, and the new state counts.
- "No" means: no root in the storage and no `root` or `pending` on the host is different. New files in `parts/` that no root names do not count. The operation `clean_storage` of `serve` deletes them (section 1.8). An earlier change that `master-key` completed does not count either (section 3.5).
- The port of the command line turns the outcome of a command into its text and its exit code. `main.go` only calls `os.Exit` with this number.

### 1.6 Questions

- Only host commands ask. Each asks exactly one (1) question, before its first write.
- The question goes to stderr. It ends with `Type yes to go on: ` and no line end.
- The answer is the first line of stdin. It counts as yes only if it is exactly `yes`, with `\n` or `\r\n` or the end of the input after it. `y`, `YES`, an empty line, and the end of the input are all no. No ends with 4: `p2p-m: The answer was not yes. Nothing changed.`
- There is no option that skips the question. A script writes the answer into stdin: `echo yes | p2p-m init --out /secure/master-key`.
- If the command cannot write the question, this counts as no, because the person did not see it.
- The question waits without a time limit. The writes after it have a condition (section 3.2), so a late answer cannot overwrite something newer.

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
| `p2p-m serve` | `POST /v1/state/compare` | `compare_state` | `000q` | every second | Compares p2p-m with the storage, and finishes a save that did not end |
| `p2p-m serve` | `POST /v1/storage/clean` | `clean_storage` | `000r` | every minute | Deletes files that nothing uses any more |
| `p2p-m serve` | `POST /v1/log/send` | `send_log` | `000s` | every second | Sends the log of changes from the data folder |

- Each operation decides itself what is due. Only one (1) call of an operation works at a time. A further call does not wait. It changes nothing, and gets 200.
- A call has no body and no query. The answer has `state` and `message`, as everywhere:

  | Status | When | Case | `message` |
  |---|---|---|---|
  | 200 | The operation did its work, nothing was due, or another call is at work | `200-01` | `The work is done, or nothing was due.` |
  | 503 | The work failed | `503-02` | `The work failed. The log of the program says why.` |

  Example: `dev/p-p2pd-0004-200-01`
- **What "the work failed" means.** An operation for which nothing was due always gets 200. If the work leaves a problem that the health check shows, the answer is 503. Examples for `pull_bundle` are a missing root and a root with a lower number. While the copy and the storage of p2p-m are not the same, `clean_storage` has nothing to do and gets 200, because `compare_state` reports that problem.

  | Operation | 503 | 200 all the same |
  |---|---|---|
  | `pull_bundle` | The look got no clear answer from the storage. The storage refused the key, or has no bundle at this place. The node refused the bundle, also because it is older than its own. The download was not complete. The save on the disk failed, or it stopped for the next look (`storage-format.md`, section 9.3) | The storage has the bundle that the node uses. The node refused a single policy, because it takes the bundle all the same. The disk has little room (D20) |
  | `send_records` | As `records.md`, section 2.5, says | |
  | `compare_state` | The comparison was not possible, or its result is not "same". A save in `pending` could not be finished | This call finished the save in `pending` |
  | `clean_storage` | A list, a deletion, or the upload of a missing file failed | The comparison before a batch is not "same", so it deletes nothing |
  | `send_log` | As `records.md`, section 3.6, says | |

- The scheduler does not need the answer. It makes the next call at the usual time, also after 503. If it ends a call early, the operation still goes on to its end.
- The local port listens only on the loopback interface. It needs no credential, and it also answers `GET /health`.
- **The address that the scheduler calls.** The lines of the scheduler in the image call `127.0.0.1:8081` for a node and `127.0.0.1:8082` for p2p-m. A container has its own loopback interface, so nobody needs to change this. Who changes `local_listen` in the config file also sets the environment variable `P2P_LOCAL_LISTEN` of the container to the same value. Only the scheduler and the health check of the image read this variable, never the program.
- **A dead scheduler shows in the health check.** If none of these five operations was called for sixty (60) seconds, the service is degraded, with the text in section 3.3 or 4. The time begins when the ports open, and again with each call, also with one that finds another call at work. `GET /health` does not count as a call. The next call ends the problem. p2p-m still compares with the storage, at a request to its public port (`storage-format.md`, section 8.5).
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
- If it is lost, make a new one, and follow the order in `config.md`, section 7. The old public key stays in `check_keys` until p2p-m has signed again. Reason: the stored state and the saved bundles of the nodes still have the old signature.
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

### 3.1 Config and lock

```
p2p-m <serve|init|master-key|take-over|put-back> [--config <path>] ...
```

- `--config` is the path of `p2p-m.yml`. The default is `/etc/p2p/p2p-m.yml`. `config.md` owns the settings and the texts of its mistakes. A wrong file ends every command with 2.
- Every command checks the whole file. Host commands need no certificate and no port. They open only the files of `bundle.credentials_file`, `own_part.credentials_file`, and `signing_key_file`. They do this before they ask. If the signing key does not work, they end with 1. If a key for the storage does not work, they end with 5. Without such a file, they need the access of the host to the storage. If its settings cannot be read, they end with 1 (`config.md`, section 9). If the host gets no access while the command runs, it ends with 5, like after a refused key.
- The signing key must belong to one (1) of the `check_keys`. If not, every command ends with 1. Reason: p2p-m would otherwise sign something that it and the nodes refuse.
- `data_folder` is made with mode 0700 if it is missing.

**Only one (1) process of p2p-m uses a data folder at a time.**

- `serve` and each host command take an exclusive lock on the file `<data_folder>/lock` with `flock`, without waiting, and hold it to their end. The file stays there and is empty. The system frees the lock after a crash.
- If the lock is taken, the command ends with 1: `p2p-m: cannot start: /etc/p2p/p2p-m.yml, data_folder: Another p2p-m uses this folder. Stop it first.`
- So a person stops `serve`, runs a host command, and starts `serve` again. Reason: a second program that writes the root makes the running `serve` differ from the storage, and it then refuses every request (FR-056). It also means that nobody accepts the old master key after a replacement (FR-047).
- The nodes answer during this time (FR-053). Only changes wait.
- The lock does not reach another host. There, the comparison and the condition on every write protect the storage (FR-049).

### 3.2 How a host command looks, asks, and writes

Every host command follows these steps. The sections below only say what is different.

1. Read the config. Take the lock.
2. Read the root of the own part and the root of the bundle from the storage with GET, and remember both ETags.
   - **"Missing" means only the answer 404 with the code `NoSuchKey`.** `NoSuchBucket`, 403, a timeout, and every other answer are not "missing". They end the command with 5: `p2p-m: The storage does not answer, refuses the key, or has no such bucket (own_part, http_status 403). Nothing changed. Check the storage, its keys, and the config file, and run the command again.` Reason: a wrong bucket or key would otherwise look like an empty storage.
   - **The parentheses name the place and the cause.** The place is `own_part` or `bundle`. The cause is one of `records.md`, section 6.2, with the HTTP status if there is one, such as `(bundle, wrong_certificate)`. The same words are in the log of `serve`.
3. Read `root` and `pending` in the data folder. If step 2 or 3 fails for another reason than the storage or a full disk, such as a data folder that cannot be read, the command ends with 1: `p2p-m: The command could not do its work.`
4. Refuse. Or load the policies of the state that stays, by the rule in step 5, show what is there, and ask (section 1.6). `init` has nothing to load.
5. Build the new state. **Rule for a version that does not load:** the command loads the bundle with the code of a node. For each version that does not load, it writes one (1) line to stderr and goes on, because a node refuses only this version (FR-052). The lines are sorted by lock and then by number, and stand before the question of step 4: `p2p-m: Version 4 of the lock lock_b7x4t1n8 does not load. Nodes refuse this version.` `serve` also goes on with a version that its save does not add (`storage-format.md`, section 8.1), and writes a line of its log.
6. Write in this order, with the same code as a save of `serve`:
   1. all files that the new roots name, in both places of the storage and in the data folder
   2. the `.open` file with the record of this command (`records.md`, section 3.5)
   3. `pending`
   4. the root of the own part
   5. the root of the bundle
   6. `root` in the data folder, then rename `.open` to `.ready`, then delete `pending`
   - `pending` comes after the files. Reason: whoever completes it later then only has to write roots. A failure before it changed nothing.
   - `pending` holds both new roots, and for each of the two places the SHA-256 of the root that the command saw, or the word `missing`. Reason: only this shows whether somebody else changed the storage since (FR-056).
   - Each root has the condition of step 2: `If-Match` with the ETag that the person saw, or `If-None-Match: *` if it was missing.
   - The rules for sending again, and the cases "refused" and "unclear", are those of every save (`storage-format.md`, sections 8.3 and 8.4). Only the later tries after 1, 2, 4, and more seconds belong to `serve` alone. A command ends after the first try of its save.
   - In the case "refused" at the first root, nothing changed. The code of the save then puts the old `pending` back, or deletes the new one, and after that deletes the new `.open` file (`records.md`, section 3.5).
7. Write the result to stdout. If both roots are saved and only step 6.6 failed, the save counts all the same. The command then also writes its result and ends with 0, and `serve` finishes step 6.6 from `pending` at its start. Reason: `init` and `master-key` must show the key that works now.

The steps 6.1 to 6.6 are one (1) call of `Commit` (the interface `installation.Host` in p2p-m). Its errors become these codes:

| Error of `Commit` | When | Code | Text |
|---|---|---|---|
| none | Both roots are saved, also if step 6.6 failed | 0 | The result of the command |
| `ErrStorageChanged` | The own part in the storage has another root than in step 2. Nothing changed | 4 | `p2p-m: Someone changed the storage while you read this. Nothing changed. Run the command again.` |
| `ErrDiskFull` | The disk of the host is full. Nothing changed | 1 | `p2p-m: The disk with the data folder is full. Nothing changed.` |
| `ErrNotSaved` | A file could not be saved, or the storage refused the first root, for example with 301, 400, 401, 403, or a third 429 (`storage-format.md`, section 8.4). Nothing changed | 5 | `p2p-m: The new state could not be saved (bundle, http_status 403). Nothing changed. Check the storage, its keys, and the data folder, and run the command again.` The parentheses are those of section 3.2, step 2. They are missing if the storage was not the reason |
| `ErrBundleChanged` | The own part is saved, but someone else changed the root of the bundle | 6 | `take-over` and `put-back`: `p2p-m: Someone changed the bundle at the same time. Run the same command again.` `init` and `master-key`: `p2p-m: Someone changed the bundle at the same time. Run p2p-m take-over, and then p2p-m master-key.` |
| `ErrOutcomeUnknown` | Every other end after the first root was sent, and before both roots are saved. This includes a refused second root. If a save that changed nothing cannot take its `pending` back, it also ends with this error, and not with one of the rows above | 6 | `take-over` and `put-back`: `p2p-m: It is not certain whether the new state is saved. Start p2p-m serve. It completes the command.` `init` and `master-key`: `p2p-m: It is not certain whether the new key is saved. Run p2p-m master-key to get a master key.` |

An old `pending` is a change that nobody got an answer for. `take-over` and `put-back` replace it with their own in step 6, and keep the lines of its record as `records.md` says. `serve` can therefore never complete it later. `master-key` completes it first, by the rule of FR-056.

### 3.3 `p2p-m serve`

```
p2p-m serve [--config <path>]
```

It asks nothing, and reads nothing from stdin.

**Start, in this order:**

1. Read the config, then the certificate with its private key, then the signing key. Take the lock. Without a `credentials_file`, read the access of the host to the storage. Open the place of `change_log`.
2. If one (1) of these fails, end with the code and the text of `config.md`, section 9. A data folder that it cannot write to does not end it. It is then not ready (`config.md`, section 8), and `compare_state` takes the lock as soon as a write works. If another process has the lock by then, it stays not ready. An HTTPS address in `change_log` is not opened here.
3. Open the public port and the local port. If one (1) of them is in use, end with 1. From now on `/health` answers. Every other request to the public port gets 503 until step 6 is done.
4. Complete a change in `pending`, if nobody else changed the storage since (FR-056).
5. Compare the copy on the host with the storage: the SHA-256 of the two root files of the own part. Then compare the SHA-256 of the root of the bundle with the field `bundle` in the root of the own part (`storage-format.md`, section 8.5, and FR-049).
6. If all of this fits, load everything and accept requests.

The steps 4 to 6 are the first run of `compare_state`. The program does not begin it itself (FR-065). The first call of the scheduler does, about one (1) second after step 3. If a request to the public port comes first, it begins the comparison, and waits for its result (`storage-format.md`, section 8.5).

**The process stays up when the storage is the problem.** It then answers 503. If it cannot read the storage, cannot write to its data folder, or has an unfinished save in `pending`, `compare_state` looks again after 1, 2, 4, 8, 16, and 32 seconds. After these, and in all other cases, it looks again after each `compare_interval` (`storage-format.md`, sections 8.4 and 8.5). Reason: a restart repairs none of these cases.

`records.md`, section 7.3, owns these texts and all others:

| Case after the start | `/health` | Text in `problems` |
|---|---|---|
| The storage does not answer | `not_ready` | `p2p-m cannot reach the storage.` |
| The storage answers 401 or 403, or p2p-m had no usable key for it since the start | `not_ready` | `The storage refuses the key of p2p-m.` |
| Copy and storage are both empty | `not_ready` | `There is no installation yet. Run p2p-m init on the host.` |
| Both are there and differ, or only one (1) is there | `not_ready` | `The copy of p2p-m and the storage differ. Run p2p-m take-over or p2p-m put-back on the host.` |
| The own part is right, but the root of the bundle is missing, or is not the one that the field `bundle` of the own part names | `not_ready` | The same text as for a difference. `take-over` repairs it |
| p2p-m cannot write to its data folder | `not_ready` | `p2p-m cannot write to its data folder.` |
| The signature of the own part in the storage is wrong | `not_ready` | `The signature in the storage is wrong. Check own_part and check_keys in the config file, or run p2p-m put-back on the host.` |
| The own part in the storage, the copy, or `pending` has a higher `format` than this release knows | `not_ready` | `The stored state comes from a newer release. Update p2p-m.` No command helps |
| A version does not load, but this save does not add it | `degraded` | `p2p-m cannot load one (1) policy.` p2p-m accepts changes |
| Nobody called an operation for the scheduler for sixty (60) seconds (section 1.8) | `degraded` | `The scheduler no longer calls p2p-m.` p2p-m accepts changes |

**New signing key** (FR-057): if the signature of at least one (1) of the two newest roots does not belong to the signing key that `serve` now has, `serve` saves its state again under the next number, signed with the new key. The first run of `compare_state` does this at the start. While `serve` runs, the next save or the next call of `compare_state` does it, whichever comes first (`config.md`, section 7). Example: `1766390400-4712` becomes `1766390400-4713`, with the same content.

**Stop:**

- SIGTERM or SIGINT, also during the start: it takes no new connection at both ports, ends each connection that waits for its next request, finishes the requests that run, and finishes the save that runs, also one that `compare_state` completes. `clean_storage` ends after its present batch. `send_log` ends after its present try, or after 5 seconds (`records.md`, section 5). The limit for all of this is 20 seconds. Then it ends with 0. Lines of the log of changes that `send_log` has not sent wait in the data folder.
- Longer than 20 seconds, or a second signal: it ends with 1. A save that did not finish is in `pending`, and the next start completes it. A client that stops in the middle of its body can hold the stop for all 20 seconds, and the code is then 1.
- If a port stops working by itself, the whole program ends with 1. The last line of the log names this port. A panic in one (1) request does not end the program (`records.md`, section 5).
- SIGHUP ends `serve` at once, as a crash does, and without a last line in the log. A closed terminal sends it, but Docker, systemd, and Kubernetes do not. Nothing is lost: the next start completes a save in `pending`.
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

It starts a new installation. It works only if the copy and the storage are both empty (FR-047).

| What is there | Result |
|---|---|
| A root on the host or in the storage, or `pending`, with a right signature and a higher `format` than this release knows. This row comes first | 4: `p2p-m: The stored state comes from a newer release. Update p2p-m.` |
| No `root` and no `pending` on the host, and both roots are missing in the storage | It goes on |
| `root` on the host, nothing in the storage | 4: `p2p-m: This host has a copy, but the storage is empty. Run p2p-m put-back.` |
| Nothing on the host, own part in the storage | 4: `p2p-m: The storage holds an installation. Run p2p-m take-over.` |
| Nothing on the host, only a bundle in the storage | 4: `p2p-m: This place holds the bundle of an installation, but not its own part. Restore the own part, or use another folder.` |
| Both are there | 4: `p2p-m: There is an installation already.` |
| `pending` on the host and no `root` | 4: `p2p-m: An earlier init did not finish. Run p2p-m master-key.` |

After the `yes`, it does this:

1. **It tests that the storage can refuse a write** (FR-049), in the place of the own part and in the place of the bundle. It writes `probe/<16 random characters>` with `If-None-Match: *`. After 1,100 ms it writes the same name again with the same condition, and must get 412. After another 1,100 ms it writes with `If-Match: "0"`, and must get 412. Then it deletes the object. A write that gets 429 or no clear answer is sent again as in `storage-format.md`, section 8.3. After five (5) sends without a clear answer, the command ends with 5. If the storage accepts a write that it must refuse, the command ends with 4: `p2p-m: This storage does not check conditions on a write, so p2p cannot use it.` A 412 for the first write of a new name counts as written only after an unclear send of the same write. Without one, the storage does not check conditions rightly, and the command ends with 4 and the same text. The wait is there because R2 takes only one (1) write each second for a name.
2. It makes the ID of the installation, the master key, and the key for the check value of revisions.
3. It saves the first state: no apps and no locks. The series is the time now in whole seconds since 1970, and the count is 1. Example: `1797926400-1`.
4. **Only after the save** it writes the master key to stdout or into the file. Without `--out`, the last line on stderr is `The master key is on stdout. p2p-m never shows it again.`

If the command cannot show the key after the save, it ends with 6 and says: `p2p-m: Run p2p-m master-key to get a master key.` After each 6, nobody knows the master key. The text says what to run (section 3.2). `master-key` completes the change in `pending`, if nobody else changed the storage, and makes a new key.

Example:

```
$ p2p-m init --out /secure/master-key
Bundle:    p2p-bundles, folder dev, at https://ACCOUNT_ID.r2.cloudflarestorage.com. Empty.
Own part:  p2p-own, folder dev, at https://ACCOUNT_ID.r2.cloudflarestorage.com. Empty.
Host:      /var/lib/p2p-m. Empty.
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

1. If a root or `pending` has a higher `format` than this release knows, it ends with 4: `p2p-m: The stored state comes from a newer release. Update p2p-m.` Else it completes a change in `pending`, if nobody else changed the storage since (FR-056). If it cannot complete it, it ends with 6: `p2p-m: An earlier change is not complete. Run the command again.` If it completed the change, it writes `An earlier change is complete now.` to stderr, before its question. If `Nothing changed.` comes after this line, it speaks only about the new master key.
2. It compares the copy with the storage. If both are empty, it ends with 4: `p2p-m: There is no installation yet. Run p2p-m init.` If one of the two sides has a wrong signature, it ends with 4 and the text of section 3.6 for this side. If both have one, the text is the one for the own part in the storage. If they differ, it ends with 4: `p2p-m: The copy of p2p-m and the storage differ. Run p2p-m take-over or p2p-m put-back first.`
3. It asks.
4. It saves the SHA-256 of the new key in the own part, under the next number of the same series. The content of the bundle stays the same.
5. Its record is `master_key_replaced` (FR-048). The record has no ID of a master key. `send_log` sends it after the next start of `serve`.
6. **Only after the save** it writes the new key to stdout or into the file. With `--out`, stderr has two (2) lines in place of the one in the example: `The master key is new since bundle 1766390400-4713.` and `The master key is in /secure/master-key. p2p-m never shows it again.`

After 6, the old key can have ended although nobody knows the new one. Do what the text says. Another call of `master-key` is safe any number of times.

Example, without `--out`. stdout has only the last line:

```
$ p2p-m master-key
This ends the master key that works now. Nobody can use it again. Type yes to go on: yes
The master key is new since bundle 1766390400-4713. p2p-m never shows it again.
p2p_mk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8
```

Exit codes: 0, 1, 2, 4, 5, 6.

### 3.6 `p2p-m take-over` and `p2p-m put-back`

```
p2p-m take-over [--config <path>] [--highest-on-nodes <number>]
p2p-m put-back  [--config <path>] [--highest-on-nodes <number>]
```

| | `take-over` | `put-back` |
|---|---|---|
| Keeps | The own part in the storage | The copy on this host |
| Replaces | The copy on this host, and the bundle in the storage | The own part and the bundle in the storage |
| Use it when | p2p-m runs on a new host, or its host came back from a backup | The storage is empty or damaged, or someone put an older state there |

Both can run at any time, also when the two sides are equal. After a team restores both sides from a backup, it must run one (1) of them before anyone changes anything (FR-056).

#### Two calls

FR-056 wants the command to show its numbers before the person says which number the nodes have. So the option decides:

1. **Without `--highest-on-nodes`**, the command shows both sides, says what to do next, and ends with 4. It asks nothing and changes nothing. The code is not 0, so that a script does not take this for success.
2. **With `--highest-on-nodes`**, it shows both sides again, asks, and acts.

`--highest-on-nodes` is the highest `bundle` in the health checks of all nodes. It has the form `^[0-9]{1,16}-[0-9]{1,16}$`, such as `1766390400-4712`. Each of the two (2) numbers is at most 9007199254740991, and has no zero in front, except for `0` itself. Everything else is a usage error with code 2: `p2p-m: The value of --highest-on-nodes is wrong. It has the form of a bundle number, such as 1766390400-4712.` The command looks at the value after the config file, the signing key, and the lock. If the value is so high that no higher bundle number is possible, the command ends with 4: `p2p-m: No bundle number above the highest one is possible. Nothing changed. Check the value of --highest-on-nodes.` If there is no node, or no node has a bundle, it is `0-0`, which is also what such a node shows.

#### What the command shows

It reads every file of the side that it keeps, and checks its SHA-256 and its size. It shows the number of the **own part**, never only the number of the bundle. Reason: a thief can put back an old own part under a new bundle, and an ended secret would then work again.

| State of a side | Meaning | `take-over`, own part in the storage | `put-back`, own part in the storage | `put-back`, copy on the host |
|---|---|---|---|---|
| a number | The signature and all files are right | keeps it | replaces it | keeps it |
| `empty` | No root | refuses | replaces it | refuses |
| `no apps, locks, or shared policies` | A root with a right signature, and nothing in it | keeps it | replaces it | refuses. Reason: a new p2p-m would wipe every node |
| `wrong signature` | No key in `check_keys` fits, or the file is not readable | refuses | replaces it | refuses |
| `damaged, 3 files` | The root is right, but files are missing or wrong | refuses | replaces it | refuses |
| `newer format` | The signature is right, but `format` is higher than this release knows | refuses | refuses | refuses |
| `another installation` | The ID in the root is not the ID on the other side. For the storage, this counts also if the signature is wrong, as long as the ID can be read | refuses | refuses | refuses |

- **`newer format` on any side, in the bundle in the storage, or in `pending`, stops both commands**, also if it is not the side that the command keeps. The text names no other command: `p2p-m: The stored state comes from a newer release. Update p2p-m.` Reason: the older release cannot say what it would replace, and the newer release goes on without help.
- `take-over` can work with any other copy on the host, except one of another installation. To replace that one, a person moves the data folder away first. If the two sides belong to two (2) installations, both commands refuse before they show the sides. If `take-over` finds an own part with a right signature, the text is `p2p-m: The copy on this host belongs to another installation. Check own_part in the config file, or move the data folder away first.` In every other case it is `p2p-m: The own part in the storage belongs to another installation. Check own_part in the config file.`
- **The root of the bundle counts too.** If it names another installation than the side that the command keeps, both commands refuse, also if its signature is wrong: `p2p-m: The place of the bundle belongs to another installation. Check bundle in the config file.` Reason: `bundle` and `own_part` are separate settings, and a wrong bucket would otherwise replace the bundle of others. No other state of the bundle is a problem, except a newer format and a root longer than 1 MiB, because both commands make the bundle again.
- If a person has checked the bucket, and the root of another installation is there by mistake or by an attack, the person deletes this one object by hand, and runs the command again. No option does this. The person does the same with a root in the storage that is longer than 1 MiB, because no command can replace it (`storage-format.md`, section 8.8).
- "Refuses" is code 4. The text names the side and the state, such as `p2p-m: The own part in the storage is damaged. 3 files are missing or wrong. Run p2p-m put-back, or restore a backup.`
- The end of this text names what can help, in this order:
  1. `check own_part and check_keys in the config file`, if the own part has a wrong signature. Else `check check_keys in the config file`, if the copy has one
  2. the first one of these that fits:
     - `run p2p-m put-back` or `run p2p-m take-over`, if this other command can use its side
     - `run p2p-m master-key`, if it can complete the change in `pending`, such as after an `init` that did not finish
     - `run p2p-m init`, if nothing is there
     - `move the data folder away and run p2p-m init`, if only an empty copy is there
  3. `restore a backup`, always

  Example: `p2p-m: The own part in the storage has a wrong signature. Check own_part and check_keys in the config file, run p2p-m put-back, or restore a backup.`

#### What the new state is

"Kept" is the number of the side that the command keeps. "Seen" is all numbers that the command knows: each side and the bundle in the storage if its signature is right, `pending`, and `--highest-on-nodes`. Numbers compare by series first and then by count, as whole numbers and never as texts.

| Part of the state | Rule | Example |
|---|---|---|
| Series | The highest of: the time now in whole seconds since 1970, and each seen series plus one (1). Reason: a node refuses a lower series, and the clock of the host can be wrong | seen `1766390400`, now `1797931200`, so `1797931200` |
| Count | The kept count plus one (1). It does not start again at 1. Reason: entries note the count of their last change, and these notes stay comparable | kept `4698`, so `4699` |
| Next version number of each lock | Plus one hundred (100) if any seen number is higher than the kept number, or if both sides have the same number, but not the same content. This includes a lock without a version. Else unchanged | next `3` becomes `103` |
| Highest version number of each lock, in the bundle | Unchanged. Reason: nobody ever had the numbers that p2p-m skips | stays `2` |
| Versions, data, apps, access, requests, shared policies | Exactly as in the kept state. All numbers of versions stay | |
| Master key | The one of the kept state | After a restore, the key of that time works again. Always run `p2p-m master-key` then |
| ID of the installation | The one of the kept state | |
| Signature | The signing key that the config names now | |

FR-056 asks for the skip only when a node has a higher number. This rule also skips when the other side is higher. Reason: a team can already have a version number as an answer, although no node had it yet.

**Revisions:** p2p-m refuses every revision whose series is not the series of now, with 409, case `000i-409-06`. So nobody can use a revision from before the command.

**Files:** the command does not trust that a file in the storage is right because its name is there.

1. It writes every file that the new roots name with `If-None-Match: *`.
2. After 412, it reads the file and compares the SHA-256.
3. If it is wrong, it writes the file again with `If-Match` and the ETag that it just read.
4. After every other answer, `storage-format.md`, section 8.3, says whether it sends the file again.

`take-over` leaves out the files of the own part that it has just checked. It first writes them into `parts/` of the data folder.

#### Example of `take-over`

p2p-m came back from a backup of its host. The storage is newer, and is the right side.

```
$ p2p-m take-over
Copy on this host:         1766390400-4698, saved 2026-12-21T18:02:11Z, 41 apps, 55 locks, 3 shared policies
Own part in the storage:   1766390400-4712, saved 2026-12-22T09:04:57Z, 42 apps, 57 locks, 3 shared policies
take-over keeps:           1766390400-4712
Compare these numbers with "bundle" in the health check of every node.
If a node shows a higher number than the one that you keep, dump this node first. The dump shows what is lost.
Then run this command again with --highest-on-nodes and the highest number of all nodes. Nothing changed.
$ echo "$?"
4
$ curl -s https://node-1.example.com:8443/health | jq -r .bundle
1766390400-4712
$ p2p-m take-over --highest-on-nodes 1766390400-4712
Copy on this host:         1766390400-4698, saved 2026-12-21T18:02:11Z, 41 apps, 55 locks, 3 shared policies
Own part in the storage:   1766390400-4712, saved 2026-12-22T09:04:57Z, 42 apps, 57 locks, 3 shared policies
Highest on the nodes:      1766390400-4712
take-over keeps:           1766390400-4712
New bundle:                1797931200-4713
Lost:                      nothing
If another p2p-m uses this storage, stop it for good first. It refuses every request after this command.
Every node takes over the new bundle. Nobody can undo this. Type yes to go on: yes
p2p-m keeps the state of the storage. Start p2p-m serve now.
1797931200-4713
```

Only the last line is on stdout: the new number and `\n`.

#### Example of `put-back`

The storage came back from a backup of yesterday. A node has a number that neither side has, because the host is also a little behind.

```
$ p2p-m put-back --highest-on-nodes 1766390400-4712
Copy on this host:         1766390400-4710, saved 2026-12-22T08:58:40Z, 42 apps, 57 locks, 3 shared policies
Own part in the storage:   1766390400-4698, saved 2026-12-21T18:02:11Z, 41 apps, 55 locks, 3 shared policies
Highest on the nodes:      1766390400-4712
put-back keeps:            1766390400-4710
New bundle:                1797931200-4711
Lost:                      every change after 1766390400-4710
                           The next version number of every lock goes up by 100.
                           Teams that published a version since then publish it again, and name its new number.
                           Access that someone removed since then works again.
                           The master key of that state works again. Run p2p-m master-key before p2p-m serve.
If another p2p-m uses this storage, stop it for good first. It refuses every request after this command.
Every node takes over the new bundle. Nobody can undo this. Type yes to go on: yes
p2p-m put its copy into the storage. Start p2p-m serve now.
1797931200-4711
```

- `Lost` says `nothing` if no seen number is higher than the kept number, and the two sides do not have the same number with other content. Else it has the five (5) lines above. It counts only numbers that p2p-m can prove.
- If p2p-m knows no number except the kept one, because the other side, the bundle in the storage, and `pending` have none and `--highest-on-nodes` is `0-0`, `Lost` has these two (2) lines: `unknown. p2p-m knows no other number. After a backup, every later change is lost.` and `After a backup, the master key of that time works again. Run p2p-m master-key before p2p-m serve.` Reason: nobody can check the word `nothing` then.
- If `pending` holds a change, one more line comes after the two sides: `Not finished:              1766390400-4711, a change that nobody got an answer for`. If the number cannot be read, because `pending` is damaged, the line has the word `damaged` in its place.
- If both sides have the same number, but not the same content, the next line is `The two sides have the same number, but not the same content.`
- If the side that goes away has a wrong signature, the next line is `The side with the wrong signature can be newer, or belong to another installation. Its changes are then lost. Check own_part, data_folder, and check_keys in the config file first.`

Exit codes of both: 0, 1, 2, 4, 5, 6. After 6, the text says what to do (section 3.2). `p2p-m serve` can complete the command, because `pending` holds its new roots. If its health check says that the two sides differ, run the same command again.

#### What the documentation for the team must say

1. Stop `serve`. Run the command without the option. Compare both numbers with every node.
2. Read the dump of a node with a higher number before you go on: `curl --header @admin-header.txt https://node-1.example.com:8443/v1/bundle > dump.json`. The file `admin-header.txt` has the line `Authorization: Bearer <admin secret>`, so the secret is not an argument.
3. Versions that someone published after the kept state are lost. Their teams publish them again, and name the new numbers in their code (FR-056). The current version of each lock is again the one of the kept state. The owner of each lock checks it (FR-064).
4. After a restore, the old master key works again. So does each app that someone deleted since the backup, and each access that someone removed. Deleted locks, versions, and shared policies are back too. Always run `p2p-m master-key` next, and then delete and remove all of them again. The log of changes names them. Also run it after a `take-over` that follows an `init` with code 6, because nobody knows the master key then.
5. A backup with an old signature needs the old key in `check_keys` (FR-057).
6. Never run p2p-m on the old host again, or delete its data folder first. If it runs, it differs from the storage and refuses every request. Do not run `take-over` or `put-back` there, because the good p2p-m then refuses every request.
7. A backup is a copy of the complete folder of `own_part`, made while p2p-m is stopped. Reason: during a change, the copy could get a root without its files. The nodes go on meanwhile. The bundle needs no copy, because both commands make it again.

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
3. Take the lock on `<data_folder>/lock`, as in section 3.1. If another node has it, end with 1. A node that cannot write to its data folder starts without the lock, and is degraded (FR-051). It tries to take the lock before each later save, and saves nothing without it (`storage-format.md`, section 9.3). Then read the name of the host, and without `bundle.credentials_file` also the access of the host to the storage. If one of them cannot be read, end with 1 (`config.md`, section 9).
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
| `p2p-m take-over` | `cmd_take_over.go` | `host` | `000w` of p2p-m |
| `p2p-m put-back` | `cmd_put_back.go` | `host` | `000x` of p2p-m |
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
| `init` and `master-key` with `change_log: stdout`: stdout has exactly one (1) line, and it is the key. After the next start of `serve`, `send_log` sends the record | Section 1.4 |
| Each answer except `yes`, and an empty stdin: exit 4, and the storage is unchanged | Section 1.6 |
| `init --out` with the answer `no`: exit 4, and the file is gone. The same call with `yes` then works | Section 1.3 |
| A kept state with one (1) version that does not load, for `master-key`, `take-over`, and `put-back`: the exact line is on stderr before the question, and the command ends with 0 | Section 3.2 |
| A host command while `serve` runs: exit 1 | Section 3.1 |
| `init` against 403, `NoSuchBucket`, and a timeout: exit 5, and never a new installation | Section 3.2 |
| `init` against a storage that ignores conditions: exit 4 | Section 3.4 |
| Each row of the table for the errors of `Commit`, for each host command: the code, the text, and what is left of `pending` and the `.open` file | Section 3.2 |
| Both roots are saved, and then every write to the data folder fails: `init` and `master-key` still show the key, and end with 0 | Section 3.2 |
| `p2p check` with a file that needs more than the limits for loading, and with one just below: 3 and 0, as p2p-m and a node decide | Section 2.5 |
| A contract that is not JSON, one with an unknown field, and one with null: 3, and exactly one (1) line | Section 2.5 |
| A stop after each single write of each host command, then `serve` or the command again: the state is complete, and no root names a missing file | Section 3.2 |
| A bundle of another installation in the place of `bundle`: both commands refuse, and the bundle is unchanged | Section 3.6 |
| Equal own parts, but an older or missing root of the bundle: `serve` is not ready | Section 3.3 |
| The same option two (2) times, an option with one (1) hyphen, and an option as the value of another option: exit 2 | Section 1.1 |
| `--help` after every word: the same text, and exit 0 | Section 1.1 |
| A signal while `p2p` waits for its input: exit 4 and the text | Section 1.7 |
| `p2p check` with a line end and with U+001B in a name: each mistake is one (1) line, with `\n` and `\u001b` | Section 2.5 |
| An input file that is missing, is a folder, or has no right to read: exit 2 and the text. `--out` in a missing folder: exit 1 and the text. `--app App_1`: exit 2, and `App_1` is in neither stream | Sections 1.2, 1.3, and 2.2 |
| A root with a right signature and a higher `format` than this release knows, on the host, in the storage, and in `pending`: each host command ends with 4, changes nothing, and names no other command | Sections 3.4 to 3.6 |
| The storage changes while the question waits: exit 4, and the change of the other side stays | Section 3.2 |
| `take-over` and `put-back` for every row of the table of states | Section 3.6 |
| A clock that is ten (10) years behind: the new series is still higher than every seen series | Section 3.6 |
| A node with bundle X takes the result of each command for every X up to `--highest-on-nodes` | FR-050, FR-056 |
| `--highest-on-nodes` one (1) higher than the kept number: every lock gets its next version number plus 100. Equal: none does | FR-056 |
| `put-back` with a wrong file under a right name in the storage: the file is right afterwards | Section 3.6 |
| A revision from before the command: 409, case `000i-409-06` | FR-056 |
| Two (2) calls of the same operation at the same time: the second one gets 200 at once and changes nothing | Section 1.8 |
| No call of an operation for sixty (60) seconds, but calls of `GET /health` at the local port: `degraded` with the text. After the next call the problem is gone | Sections 1.8, 3.3, and 4 |
| A restart of a node while the storage has an older bundle than the saved one: the node keeps the saved bundle, and is `degraded` | Section 4, FR-050 |
| A saved bundle with a right root and a wrong file, and a storage that has the same bundle but answers only after the start: the node becomes `healthy` without a restart | Section 4 |
| A first download that needs longer than `start_wait`, with a `poll_interval` of one (1) hour: the next call of `pull_bundle` completes it | Section 4 |
| A stop of a node while `send_records` runs, and one (1) question that ends after the stop began: the receiver gets the record of this question too | Section 4 |
| A stop of a node while its receiver does not answer: exit 0 within 10 seconds | Section 4 |
| A stop of a node while a request does not end: no answer, and exit 1 within 10 seconds | Section 4 |
| A stop of `serve` while `clean_storage` has many batches: exit 0 within 20 seconds | Section 3.3 |
