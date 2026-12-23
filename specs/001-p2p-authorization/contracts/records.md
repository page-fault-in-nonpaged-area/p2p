# Records, logs, and health

This document fixes four things.

| Thing | Program | For whom | Where it goes | Chapter |
|---|---|---|---|---|
| Decision records | p2p-d | auditors, tools | the place in the setting `records` | 2 |
| Log of changes | p2p-m | auditors, tools | the place in the setting `change_log` | 3 |
| Logs for people | both | the team that runs p2p | stderr | 6 |
| Health answers | both | monitoring | `GET /health` | 7 |

The two API files win over this document. "Record" means a line of chapter 2 or 3. "Log line" means a line of chapter 6. All JSON lines in this document are complete and valid.

## 1. Form of every record

1. A record is one JSON object on one line, in UTF-8, ended by one `\n`. There is no `\r`, no blank line, and no space outside of texts.
2. The fields have the order of the tables in chapters 2 and 3. A reader must not depend on it. Tests do.
3. A field without a value is left out. No record has `null`, an empty text, or an empty list. A field is always there if its table says "always".
4. A reader must accept fields and kinds that it does not know. A field never gets another meaning or type later.
5. A time is RFC 3339 in UTC with exactly three digits after the second. Example: `2026-12-22T09:05:00.123Z`.
6. A number is an integer. A duration is in microseconds, and its name ends with `_us`.
7. A bundle number is a text, as in the API. Example: `1766390400-4711`.
8. The JSON text is what the `Encoder` of `encoding/json` writes after `SetEscapeHTML(false)`. It does not escape `<`, `>`, and `&`.

### 1.1 IDs of records

An ID is a prefix and 26 characters: ten for the time in milliseconds since 1970, and sixteen for 80 random bits. The alphabet is `0123456789abcdefghjkmnpqrstvwxyz`, most significant character first.

| Prefix | Records | Example |
|---|---|---|
| `dec_` | `decision` and `refusal`. The same text is `decision_id` in the answer. | `dec_01maefycpv4tff59tdwh9edd1r` |
| `rec_` | every other record of a node | `rec_01maefydjacp69bsgayp9vt16f` |
| `chg_` | every record of p2p-m | `chg_01maegsvspdnv8g7phcaq2xcam` |

- The random bits come from `rand.Uint64()` of `math/rand/v2`. This function is safe for simultaneous calls, and the runtime seeds it. An ID is not a secret.
- The examples in the API have only two characters after the time. Two decisions in the same millisecond would then often get the same ID, so the ID is longer. The API sets no length.
- A reader removes duplicates by `id`. For p2p-m it uses `id` and `part` together (chapter 3.4).

### 1.2 What never appears in a record

| Never | Requirement or reason |
|---|---|
| A secret, a pass, the master key, an admin secret, a digest of one of them, or an ID of a secret | FR-013, FR-048 |
| The value of a fact | FR-013 |
| The key or the value of an entry in a record of a node | FR-013. The keys in the log of changes are the only exception. |
| The value of an entry in the log of changes | FR-048 |
| The output of a policy, if it is not `true` or `false` | It can hold data. |
| The text of an error from Starlark, or `message` and `details` of an answer | They can hold entries or keys. |
| Names, descriptions, texts of metadata, and the reason of a request for access | They are free text. The ID is enough. |
| The access that an app had before | The record before it shows it. |
| Who read something in p2p-m, and refused requests of p2p-m | Reads are not recorded. Refusals are only counted (FR-048). |
| The network address of the other side | Behind a load balancer it says nothing. |

### 1.3 Mask

Callers, names of facts, keys of entries, and keys of metadata come from outside. Someone can put a credential into them by mistake (SC-008).

- Before a program writes such a text, it replaces every match of `(?i)p2p_[a-z]{2}_[a-z0-9_-]*` with `p2p_[hidden]`. This is the rule of `credentials.md`, section 3. Capital letters do not count.
- Examples: `p2p_ap_Zm9vYmFy` and `P2P_AP_Zm9vYmFy` both become `p2p_[hidden]`.
- The mask comes before every cut (chapter 2.3).
- One function does this everywhere, for records, log lines, and messages: `credential.Hide(text string) string`. It belongs to the code that p2p-d shares with p2p-m. No other code masks a text.

## 2. Decision records of a node

A node makes exactly one record for each of these events (FR-013, FR-014).

| `kind` | Event | Counts in the health check |
|---|---|---|
| `decision` | A question got the output of a policy. | `decisions` |
| `refusal` | A question got an error. | `refused` |
| `dump` | A dump with the right admin secret. | neither |
| `load` | A load with the right admin secret, also a refused one. | neither |
| `admin_secret_refused` | A dump or a load got 401. | neither |

A question is a `POST /v1/decisions` that the node received completely enough to answer. These things get no record and no count: `GET /health`, an operation of the local port, an unknown path or method (a plain 404 or 405 without a body and without a state code), a request that gets a plain 400, 408, or 431 (`credentials.md`, section 9), and a connection that fails before a request.

A request that a mistake in p2p ends (chapter 5) gets no record either, because it has no answer and no value for `result`. If it is a question, it counts in `refused`. One case is different: if the command had already offered the record of the request, this record and its count stay, and `refused` does not go up again.

### 2.1 Fields of `decision` and `refusal`

| Field | Type | Meaning | There |
|---|---|---|---|
| `kind` | text | `decision` or `refusal` | always |
| `id` | text | `decision_id` of the answer | always |
| `time` | time | When the node finished reading the question, or stopped reading it. | always |
| `node` | text | The host name that the node read at its start. In Kubernetes this is the name of the pod. | always |
| `app` | text | ID of the app. | if the app pass is right |
| `lock` | text | The lock in the question. | if the form of the question is right |
| `asked_current` | boolean | The question asked for `current`. | if the form of the question is right |
| `version` | number | The version that decided. In a refusal, the version that the node looked for. | see 2.2 |
| `caller` | text | The caller in the question. | if the form of the question is right |
| `result` | text | See below. Always a text, never a boolean. | always |
| `line` | number | The line of the policy file where it stopped, counted from 1. | only with `policy_failed`, and there always |
| `hidden_facts` | list of texts | Names of facts that the policy did not see, sorted bytewise (FR-007). | see 2.2, if there is one |
| `bundle` | text | The bundle that the node used for this question. `0-0` without a bundle. | always |
| `duration_us` | number | From `time` until the answer is ready to send. It includes the wait for a free place, and leaves out the network. | always |
| `cut` | list of texts | Names of the fields that are not complete (2.3). | if something was cut |

`result` has one of these values.
- In a `decision`: `true`, `false`, or `other_output`. `other_output` stands for everything else, also for the text "true".
- In a `refusal`: the word that the table in 2.2 gives for the state code of the answer. It is the name of the cause, as `x-causes` in the API file gives it. The answer itself does not have this word.

`line` with `policy_failed`: if the policy returned something that is not allowed as an output, `line` is the line of `def evaluate`. If the code that runs the policy panics, it is this line too.

### 2.2 Which fields each answer has

The node checks a question in this order: bundle, app pass, form, lock, access of the app, version, policy loaded, facts, free place, run. The first check that fails gives the answer. `kind`, `id`, `time`, `node`, `result`, `bundle`, and `duration_us` are always there, so this table leaves them out.

| State code ends with | `result` | `app` | `lock`, `asked_current`, `caller` | `version` | `hidden_facts` | `line` |
|---|---|---|---|---|---|---|
| `0001-200-01` | `true`, `false`, `other_output` | yes | yes | yes | if any | no |
| `0001-503-0c` | `node_not_ready` | no | no | no | no | no |
| `0001-401-02` | `app_not_proven` | no | no | no | no | no |
| `0001-400-00` | `bad_request` | yes | no | no | no | no |
| `0001-404-04` | `lock_unknown` | yes | yes | if a number was asked | no | no |
| `0001-403-03` | `app_not_associated` | yes | yes | if a number was asked | no | no |
| `0001-404-05` | `version_not_found` | yes | yes | yes | no | no |
| `0001-404-0d` | `version_not_found` | yes | yes, `asked_current` is `true` | no | no | no |
| `0001-422-08` | `policy_not_loaded` | yes | yes | yes | no | no |
| `0001-422-06` | `fact_missing_or_wrong` | yes | yes | yes | if any | no |
| `0001-429-0b` | `node_overloaded` | yes | yes | yes | if any | no |
| `0001-422-07` | `data_set_unavailable` | yes | yes | yes | if any | no |
| `0001-422-09` | `policy_failed` | yes | yes | yes | if any | yes |
| `0001-422-0a` | `limit_reached` | yes | yes | yes | if any | no |

- A question with a wrong form gives nothing from its body, because the node did not accept the body.
- A question without a right app pass gives nothing from its body, because the node does not read it.

Examples, one for each row:

```jsonl
{"kind":"decision","id":"dec_01maefycpv4tff59tdwh9edd1r","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"true","bundle":"1766390400-4711","duration_us":41}
{"kind":"decision","id":"dec_01maefycpv1head8x4a1jh69re","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":true,"version":2,"caller":"43","result":"false","hidden_facts":["month"],"bundle":"1766390400-4711","duration_us":38}
{"kind":"decision","id":"dec_01maefycpvh4qx4fr84g98pbsk","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":3,"caller":"42","result":"other_output","bundle":"1766390400-4711","duration_us":44}
{"kind":"refusal","id":"dec_01maefycpvjmrnv7e9z0c1ht0h","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","result":"node_not_ready","bundle":"0-0","duration_us":3}
{"kind":"refusal","id":"dec_01maefycpvg7kyhrjxjg7dj13n","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","result":"app_not_proven","bundle":"1766390400-4711","duration_us":4}
{"kind":"refusal","id":"dec_01maefycpv2r00k6agv0vfcxec","time":"2026-12-22T09:05:00.123Z","node":"p2p-d-0","app":"app_k3v9q2m7","result":"bad_request","bundle":"1766390400-4711","duration_us":12}
{"kind":"refusal","id":"dec_01maefyd1q27h6p3amkdqg6stt","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_z9z9z9z9","asked_current":false,"version":1,"caller":"42","result":"lock_unknown","bundle":"1766390400-4711","duration_us":9}
{"kind":"refusal","id":"dec_01maefyd1qhm8hee7qv4ysr5s4","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":true,"caller":"42","result":"app_not_associated","bundle":"1766390400-4711","duration_us":9}
{"kind":"refusal","id":"dec_01maefyd1qtep0y8expspatjh6","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":9,"caller":"42","result":"version_not_found","bundle":"1766390400-4711","duration_us":10}
{"kind":"refusal","id":"dec_01maefyd1qya61zcbw4e8c34pf","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":true,"caller":"42","result":"version_not_found","bundle":"1766390400-4711","duration_us":10}
{"kind":"refusal","id":"dec_01maefyd1qm2ft2w5k70wjcc2s","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":4,"caller":"42","result":"policy_not_loaded","bundle":"1766390400-4711","duration_us":10}
{"kind":"refusal","id":"dec_01maefyd1q1zbf578dn6akyj7h","time":"2026-12-22T09:05:00.471Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"fact_missing_or_wrong","hidden_facts":["organisation"],"bundle":"1766390400-4711","duration_us":14}
{"kind":"refusal","id":"dec_01maefydja72cfktytsg6b3rmw","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"node_overloaded","bundle":"1766390400-4711","duration_us":50012}
{"kind":"refusal","id":"dec_01maefydjavf28x0cq7r5ysnxg","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"data_set_unavailable","bundle":"1766390400-4711","duration_us":31}
{"kind":"refusal","id":"dec_01maefydjadd64m8ynjrh1ffnd","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"policy_failed","line":5,"bundle":"1766390400-4711","duration_us":35}
{"kind":"refusal","id":"dec_01maefydja3rkrmtk3xgjevsn4","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_b7x4t1n8","asked_current":false,"version":1,"caller":"42","result":"limit_reached","bundle":"1766390400-4711","duration_us":100204}
```

### 2.3 Cuts

A question can have 64 KiB, and an app chooses the lock, the caller, and the names of facts. An unknown lock can also be a very long text. The node therefore cuts these fields.

| Field | Limit | Rule |
|---|---|---|
| `lock` | 128 bytes | Keep the first 128 bytes. The form allows only ASCII. |
| `caller` | 1,024 bytes of UTF-8 | Keep the longest beginning that fits and ends between two characters. |
| `hidden_facts` | 32 names, 128 bytes each | Keep the first 32 names after sorting. Cut each name like the caller. |

If the node cut something, `cut` names the fields, in the order `lock`, `caller`, `hidden_facts`. A line of a node is thus never longer than 32 KiB with its `\n`. Example:

```jsonl
{"kind":"refusal","id":"dec_01maefydjahxpmxy5a7292esjr","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","app":"app_k3v9q2m7","lock":"lock_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz","asked_current":false,"version":1,"caller":"42","result":"lock_unknown","bundle":"1766390400-4711","duration_us":9,"cut":["lock"]}
```

### 2.4 Fields of `dump`, `load`, and `admin_secret_refused`

| Field | `dump` | `load` | `admin_secret_refused` |
|---|---|---|---|
| `kind`, `id`, `time`, `node` | always | always | always |
| `operation` | no | no | `dump` or `load`, always |
| `result` | `dumped` | see below | no |
| `bundle` | the dumped bundle | the bundle that the node uses after this request | the bundle that the node uses |

| State code ends with | Record | `result` |
|---|---|---|
| `0002-200-01` | `dump` | `dumped` |
| `0002-401-02` | `admin_secret_refused`, `operation` is `dump` | none |
| `0003-200-01` | `load` | `loaded` |
| `0003-200-06` | `load` | `loaded_not_saved` |
| `0003-400-00` | `load` | `bad_request` |
| `0003-401-02` | `admin_secret_refused`, `operation` is `load` | none |
| `0003-409-03` | `load` | `pulls_from_storage` |
| `0003-412-04` | `load` | `bundle_outdated` |
| `0003-422-05` | `load` | `check_failed` |

- `admin_secret_refused` also covers a missing secret and a node that has none, because the answer is the same.
- The node makes the record of a dump before it sends the first byte of the dump. Someone who breaks the connection cannot hide the dump.
- A load that waits while the program stops changes nothing, and has no record.
- The node checks the admin secret before it reads the body of a load.
- `time` is when the node checked the admin secret.

```jsonl
{"kind":"dump","id":"rec_01maefydjacp69bsgayp9vt16f","time":"2026-12-22T09:05:01.002Z","node":"p2p-d-0","result":"dumped","bundle":"1766390400-4711"}
{"kind":"load","id":"rec_01maefyf5g5s2ax5xtjk8eva1f","time":"2026-12-22T09:05:02.640Z","node":"dev-1","result":"loaded","bundle":"1766390400-4712"}
{"kind":"load","id":"rec_01maefyf5gj8x99rxzj4d63pz2","time":"2026-12-22T09:05:02.640Z","node":"dev-1","result":"loaded_not_saved","bundle":"1766390400-4713"}
{"kind":"load","id":"rec_01maefyf5gbxak062grphrzna7","time":"2026-12-22T09:05:02.640Z","node":"dev-1","result":"check_failed","bundle":"1766390400-4713"}
{"kind":"admin_secret_refused","id":"rec_01maefyf5gps68re7v54cf2dej","time":"2026-12-22T09:05:02.640Z","node":"dev-1","operation":"dump","bundle":"1766390400-4713"}
```

### 2.5 From the decision to the receiver

A question only puts its record into a buffer in memory. The command `send_records` empties this buffer into the place in the setting `records`. The scheduler calls it every second at `POST /v1/records/send` of the local port (`commands.md`, section 1.8, and FR-065). Nothing else writes to this place.

**Into the buffer**

1. The command of the request (`ask`, `dump_bundle`, or `load_bundle`) makes the line and hands it to the buffer before the port sends the answer (for a dump, before the first byte). A port never makes a record.
   - Every request of these three operations therefore reaches the command, also one with a wrong form or a wrong credential. The only exception is a request that gets a plain 400, 408, or 431 (`credentials.md`, section 9).
   - For a question, the port reads the body first, up to the limit of its size, and gives the command the header and the bytes. For a load, it gives the command a reader that nobody has read. In both cases the command checks the credential before it looks at the body. A question with a wrong credential therefore gets 401, also if its body is too large. If the body is wrong, the state code is the one for a wrong form, and `result` is `bad_request`.
2. The hand-over is `Offer(kind, line) bool`. It copies the line into memory and never waits for a write, a network, or a receiver. A lock may protect only this copy, and the moment in which `send_records` takes lines out or removes them. Under this lock, `send_records` only notes which bytes it takes, and copies no lines. No write happens under this lock. FR-013: the recording must not delay a decision.
3. The buffer counts the bytes of all lines that no receiver has accepted yet. This includes the batch that is on its way.
4. `Offer` refuses a `dump` or a `load` if the buffer would go over 64 MiB. It refuses every other kind if the buffer would go over 63 MiB. The last MiB is for `dump` and `load`, because anyone can fill the rest with wrong passes and so hide a dump.
5. A refused record is lost, and the counter goes up (chapter 2.6). Records that already wait stay. Nothing is overwritten.
6. The node allocates the buffer in blocks of at most 4 MiB, keeps at most two empty blocks, and gives the rest back. It uses a block again only when no try reads it any more. An HTTP client can still read the body for a moment after the answer.

**Out of the buffer**

1. Only one call of `send_records` works at a time. A call that finds another one at work ends at once. The place of the working call becomes free at its end, also after a panic.
2. A call takes the oldest lines, at most 4 MiB (4,194,304 bytes) in whole lines, as one batch. It does not wait until a batch is full. A cut can make batches smaller (chapter 4.4).
3. It sends one batch at a time, so the order stays. The order is the order of the hand-over, not of `time`.
4. The lines leave the buffer only when the receiver accepted them, or when the call gives them up (chapter 4.4).
5. The call ends when the buffer is empty, or when a try fails and chapter 4.4 says so. After one second it begins no new batch. A try that runs at this moment goes on to its own end. For HTTPS, this is at most 10 seconds (chapter 4.3).
6. The call goes on if the scheduler goes away in the meantime.
7. When the program stops, it breaks off a call that is at work. The records of its batch that nobody accepted go back into the buffer, and the last call sends them. A receiver can thus get a record two times.
8. The program itself makes this last call. It first waits for the end of a call that is still at work. It has no limit of one second. The wait and the call together have the limit of `commands.md`, section 4. Then the program breaks off the try, or gives up a write that hangs. If a try ends this call, or its time is over, the lines that still wait are lost.

| The call | Status |
|---|---|
| Its last try was accepted, or nothing waited | 200 |
| Another call is at work | 200 |
| Its last try was not accepted. Or it could not try, because the file cannot be opened, or because the token is unusable since the start (chapter 4.1, cause `other`). Or it gave up its last batch (chapter 4.4). `send_log` has more cases (chapter 3.6) | 503 |

**Does this lose records at full load (SC-001)?** The first example in 2.2 has 261 bytes. With IDs of 26 characters for the app and the lock, it has 297 bytes.

| Questions in a second | Records in a second | The 63 MiB hold | The receiver must accept 4 MiB within |
|---|---|---|---|
| 10,000 | 3 MB | 22 seconds | 706 ms |
| 100,000 | 30 MB | 2.2 seconds | 70 ms |
| 174,000, the rate of the test server | 52 MB | 1.3 seconds | 40 ms |

- Up to one second passes between two calls. The buffer must hold the records of this time.
- The last column has the speed at which a call empties the buffer within its one second. This is two times the speed at which records arrive, because new ones arrive during the call.
- The test server made no records, so the rate with records is not known. The first check of SC-001 must measure it.

### 2.6 How a node counts records

| Counter in `/health` | Goes up |
|---|---|
| `decisions` | by 1 for each `decision` that a command offers, also if the buffer refuses it |
| `refused` | by 1 for each `refusal` that a command offers, also if the buffer refuses it, and by 1 for each question that a mistake in p2p ended before the command offered its record (chapter 5) |
| `records_lost` | by 1 for each record of any kind that the buffer refused, and by the number of lines that `send_records` gave up |

- All three start at 0 at each start of the node.
- At every moment: offered = accepted by the receiver + waiting + lost.
- A record that a crash destroys is not counted, because the count is gone too. `started_at` in the health check shows the restart.
- A lost record does not make a node degraded. FR-055 does not name it as a reason.

## 3. Log of changes of p2p-m

p2p-m makes one record for each accepted change (FR-048).

- "Accepted" means that a save put the change into a new root of the own part. A request that changes nothing has no record.
- `metrics.changes` in the health check goes up by 1 for each such change, also for one that p2p-m completes later. p2p-m counts the different values of `id` in the `.open` file at the moment when it renames this file to `.ready` (3.5). Each change thus counts exactly one time, also if the save ended before the rename. The commands of the host run in another program, so they do not count.

### 3.1 Fields

| Field | Type | Meaning | There |
|---|---|---|---|
| `kind` | text | See 3.2. | always |
| `id` | text | ID of the change. All parts of one change have the same. | always |
| `part`, `parts` | number | This is line `part` of `parts`. Both count from 1. | only if a change needs more than one line |
| `time` | time | When the save applied the change. | always |
| `credential` | text | `app_secret`, `data_pass`, `publish_pass`, `master_key`, `none` (creation of an app), or `host` (a command on the host) | always |
| `by_app` | text | The app of the credential. | with `app_secret`, `data_pass`, `publish_pass` |
| `bundle` | text | The number of the save that holds the change. A node with this number or a higher one in the same series has it. | always |
| `app`, `lock`, `version`, `data_set`, `shared_policy` | text, `version` is a number | What the change was about. | see 3.2 |
| `access` | text | `use`, `read`, `read_write`, or `owner` | see 3.2 |
| `metadata_key` | text | Key of the pair of the metadata. | see 3.2 |
| `action` | text | `set` or `removed` | with `metadata_key` |
| `locks` | list of texts | Locks where the access of a deleted app ended, sorted. | see 3.2 |
| `shared_policies` | list of texts | Shared policies that went with a deleted app, sorted. | see 3.2 |
| `replace_all` | boolean | The value of `replace_all` in the request. | see 3.2 |
| `added`, `changed`, `removed` | list of keys | Keys of entries. Each key is a list of texts, as in the API. | see 3.2 |
| `unsure` | boolean | Always `true`. p2p-m cannot say whether this change ever counted (3.5). | only then |

### 3.2 Kinds

The column "Case" names the state codes with a record. "-" means a command on the host. All other cases of the same operation have no record.

| `kind` | Operation | Case | Own fields |
|---|---|---|---|
| `app_created` | `create_app` | `0001-201-01` | `app` |
| `app_changed` | `update_app` | `0002-200-01`, and `0002-200-08` if the pair was there | `app`, `metadata_key`, `action` |
| `app_deleted` | `delete_app` | `0003-200-01` | `app`, `locks` and `shared_policies` if there are any |
| `lock_created` | `create_lock` | `0006-201-01` | `lock`. If `by_app` is there, this app owns the lock. No `access_set` follows. |
| `lock_changed` | `update_lock` | `0007-200-01`, and `0007-200-08` if the pair was there | `lock`, `metadata_key`, `action` |
| `lock_deleted` | `delete_lock` | `0008-200-01` | `lock` |
| `access_requested` | `set_access` | `000c-200-02` | `lock`, `app`, `access` that the app asks for |
| `access_set` | `set_access` | `000c-200-01` | `lock`, `app`, `access` that it has now |
| `access_ended` | `end_access` | `000d-200-01` | `lock`, `app` |
| `version_published` | `publish_policy` | `000f-201-01` | `lock`, `version` |
| `version_deleted` | `delete_policy` | `000g-200-01` | `lock`, `version` |
| `current_version_set` | `set_current_version` | `000p-200-01` | `lock`, `version` |
| `current_version_cleared` | `set_current_version` | `000p-200-03` | `lock` |
| `data_changed` | `change_data` | `000i-200-01`, `000i-200-0b`, `000i-200-0c` | see 3.3 |
| `policy_shared` | `share_policy` | `000j-201-01` | `shared_policy` |
| `shared_policy_deleted` | `delete_shared_policy` | `000m-200-01` | `shared_policy` |
| `installation_created` | `p2p-m init` | - | none |
| `master_key_replaced` | `p2p-m master-key` | - | none |
| `state_taken_over` | `p2p-m take-over` | - | none. `bundle` is the first number of the new series. Its count is the kept count plus 1, and not 1. |
| `state_put_back` | `p2p-m put-back` | - | none. `bundle` as for `state_taken_over`. |

- No record for `000c-200-0c`, `000f-200-02`, `000p-200-02`, `000j-200-02`, and for every operation that only reads.
- A case in the table has no record either if the save changed nothing. Examples: the pair already has this text, the app repeats a request with the same access and reason, an owner sets the access that the app has while no request waits.
- The deletion of an app names no waiting requests. The deletion of a lock names only the lock.
- Each example below stands for itself. In the last two, the command ran at 1797931274, which is the time in the record, and kept the state `1766390400-4714`.

```jsonl
{"kind":"app_created","id":"chg_01maegsvspdnv8g7phcaq2xcam","time":"2026-12-22T09:20:00.310Z","credential":"none","bundle":"1766390400-4712","app":"app_k3v9q2m7"}
{"kind":"app_changed","id":"chg_01maegsvspewrn0tzjxz3fgxrr","time":"2026-12-22T09:20:00.310Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4712","app":"app_k3v9q2m7","metadata_key":"team","action":"set"}
{"kind":"app_deleted","id":"chg_01maegsvspeg1yrsn7gyayereh","time":"2026-12-22T09:20:00.310Z","credential":"master_key","bundle":"1766390400-4712","app":"app_t5m8c3w1","locks":["lock_b7x4t1n8"],"shared_policies":["policy_m4t8z1c6"]}
{"kind":"lock_created","id":"chg_01maegsvsp7yc4sfc7nne91aar","time":"2026-12-22T09:20:00.310Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4712","lock":"lock_b7x4t1n8"}
{"kind":"lock_changed","id":"chg_01maegsvsppbrjw19hkb5nrx17","time":"2026-12-22T09:20:00.310Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4712","lock":"lock_b7x4t1n8","metadata_key":"repository","action":"removed"}
{"kind":"lock_deleted","id":"chg_01maegsvsp2kt3wz8vzf3t5th0","time":"2026-12-22T09:20:00.310Z","credential":"master_key","bundle":"1766390400-4712","lock":"lock_b7x4t1n8"}
{"kind":"access_requested","id":"chg_01maegw3rqgssmsq90ap9gtvnf","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_p6r2d9h4","bundle":"1766390400-4713","app":"app_p6r2d9h4","lock":"lock_b7x4t1n8","access":"read"}
{"kind":"access_set","id":"chg_01maegw3rqazqe0282rxzbzwg6","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","app":"app_p6r2d9h4","lock":"lock_b7x4t1n8","access":"read"}
{"kind":"access_ended","id":"chg_01maegw3rq96v75spc7axbsv90","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","app":"app_p6r2d9h4","lock":"lock_b7x4t1n8"}
{"kind":"version_published","id":"chg_01maegw3rq2ayznv5x72dy9f7w","time":"2026-12-22T09:21:14.007Z","credential":"publish_pass","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":2}
{"kind":"version_deleted","id":"chg_01maegw3rqdc5863g7qgf3k3rg","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":1}
{"kind":"current_version_set","id":"chg_01maegw3rqay8c3mzwzwn3nx6m","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":2}
{"kind":"current_version_cleared","id":"chg_01maegw3rq0000000000000001","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","lock":"lock_b7x4t1n8"}
{"kind":"policy_shared","id":"chg_01maegw3rq0000000000000002","time":"2026-12-22T09:21:14.007Z","credential":"app_secret","by_app":"app_k3v9q2m7","bundle":"1766390400-4713","shared_policy":"policy_m4t8z1c6"}
{"kind":"shared_policy_deleted","id":"chg_01maegw3rq0000000000000003","time":"2026-12-22T09:21:14.007Z","credential":"master_key","bundle":"1766390400-4713","shared_policy":"policy_m4t8z1c6"}
{"kind":"installation_created","id":"chg_01maegw3rq0000000000000004","time":"2026-12-22T09:21:14.007Z","credential":"host","bundle":"1797931274-1"}
{"kind":"master_key_replaced","id":"chg_01maegw3rq0000000000000005","time":"2026-12-22T09:21:14.007Z","credential":"host","bundle":"1766390400-4714"}
{"kind":"state_taken_over","id":"chg_01maegw3rq0000000000000006","time":"2026-12-22T09:21:14.007Z","credential":"host","bundle":"1797931274-4715"}
{"kind":"state_put_back","id":"chg_01maegw3rq0000000000000007","time":"2026-12-22T09:21:14.007Z","credential":"host","bundle":"1797931274-4715"}
```

### 3.3 `data_changed`

Own fields: `lock`, `version`, `data_set`, `replace_all`, and then `added`, `changed`, and `removed`, each only if it has a key. The second-to-last example below has the field `unsure` of 3.5.

- One line is about one version. A change over several versions (`all_versions`) has at least one line for each version where a key was added, changed, or removed. The lines follow the version number upwards.
- If no key changed in any version, but the save stored the change, there is one line with the version from the request and without keys. Examples: `remove` named a key that no version had, or `replace_all` filled a data set with no entries.
- `added`: the key was not there before. `changed`: it was there with another value. `removed`: it is gone. An entry that is the same as before is in no list.
- Keys are sorted part by part, bytewise.

```jsonl
{"kind":"data_changed","id":"chg_01maegw3rq0000000000000008","part":1,"parts":2,"time":"2026-12-22T09:21:14.007Z","credential":"data_pass","by_app":"app_p6r2d9h4","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":1,"data_set":"roles","replace_all":false,"removed":[["acme","43"]]}
{"kind":"data_changed","id":"chg_01maegw3rq0000000000000008","part":2,"parts":2,"time":"2026-12-22T09:21:14.007Z","credential":"data_pass","by_app":"app_p6r2d9h4","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":2,"data_set":"roles","replace_all":false,"added":[["acme","44"],["acme","45"]],"changed":[["acme","42"]],"removed":[["acme","43"]]}
{"kind":"data_changed","id":"chg_01maegw3rq000000000000000a","time":"2026-12-22T09:21:14.007Z","credential":"master_key","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":2,"data_set":"roles","replace_all":false,"removed":[["acme","46"]],"unsure":true}
{"kind":"data_changed","id":"chg_01maegw3rq0000000000000009","time":"2026-12-22T09:21:14.007Z","credential":"data_pass","by_app":"app_p6r2d9h4","bundle":"1766390400-4713","lock":"lock_b7x4t1n8","version":2,"data_set":"roles","replace_all":false}
```

### 3.4 Long changes

- A line has at most 256 KiB with its `\n`. p2p-m fills a line with items of its lists until the next item would not fit, and then starts the next line. The order is `added`, `changed`, `removed`, or `locks`, `shared_policies`.
- Every line repeats all fields that are not lists.
- A line that holds a list has at least one item. One key that is longer than 256 KiB alone makes a longer line. p2p-m cuts no key, because FR-048 wants every key.
- p2p-m knows `parts` before it writes the first line.
- The mark `"unsure":true` of section 3.5 comes later, so a line with it can be 14 bytes longer.

### 3.5 No change without a record

p2p-m must not lose a record, so it writes the lines to its disk before the change. They are in `<data_folder>/log/`. One file holds the lines of all changes that one save puts into its root.

File name: `<series>-<count with 20 digits>-<SHA-256 of the new root of the own part>.open` or `.ready`.
Example: `1766390400-00000000000000004713-06e7f7e73fe3b3e06012edb2be2141e8e13ee1ba1b54dbe60ada2e5ab8fa64bb.ready`

p2p-m creates the folder `log/` with the rights 0700, and each file with 0600.

Sequence of a save for each root. It shows only the steps that matter for records. All new files that the roots name are already on the disk and in the storage before step 2 (`commands.md`, section 3.2, step 6).
1. Build the root of the own part, and take its SHA-256.
2. Write the `.open` file, sync it, and sync the folder.
3. Write and sync `pending`.
4. Put the root of the own part, and then the root of the bundle, into the storage.
5. Write `root` in the data folder. Then rename `.open` to `.ready`, and sync the folder.
6. Delete `pending`, and answer the requests.

The lines are thus durably on the disk before the change counts. The save never sends them, and it never waits for the receiver.

A root without a change has no `.open` file. Example: the root that p2p-m writes again after a new signing key.

If step 2 or 3 fails, nothing was saved. The save deletes its own `pending` if it is there, or puts the old one back, syncs the folder, and then deletes its own `.open` file. The requests get 503 `not_ready`, and p2p-m is not ready (chapter 7.3). If the save cannot take `pending` back, the `.open` file stays, and the answer is 504 (`storage-format.md`, section 8.4).

**Only the save itself and the first comparison after the start of p2p-m delete an `.open` file.** A command on the host counts as a save here. During a running save, an `.open` file without `pending` is right. p2p-m applies the rows with `pending` in the first comparison after its start, and in later work that has the turn (`storage-format.md`, section 8.1). `send_log` needs no turn. It touches only `.ready` files.

| p2p-m finds | It does |
|---|---|
| A `.ready` file | `send_log` sends it, oldest name first, and deletes it after the receiver accepted all of it (3.6). |
| An `.open` file at its start, and no `pending` with this SHA-256 | It deletes the file. The storage never got this root. |
| An `.open` file, and `pending` has the same SHA-256 | It completes the change (FR-056) and goes on with step 5. The record keeps its `id` and its `time`. |
| The same, but the storage has another state, so a person must decide | The file stays `.open` until `take-over` or `put-back` runs. See below. |
| `pending`, and no `.open` file with its SHA-256 | It completes the change (FR-056) and goes on with step 5. There is no `.open` file to rename then. Either step 5 was done before, and writing the same `root` again changes nothing, or this root holds no change. |

- A command on the host (`init`, `master-key`, `take-over`, `put-back`) takes the same six steps with its own root and its own record. It sends nothing. `send_log` sends the `.ready` file after the next start of `p2p-m serve`. This works for every form of `change_log`, and stdout of a command stays free for the master key.
- `take-over` and `put-back` replace an old `pending`. They first copy the lines of its `.open` file into their own `.open` file, before their own record.
  - If the root whose content the command keeps has the SHA-256 of the old `.open` file, the lines stay as they are.
  - If not, each of these lines gets `"unsure":true` as its last field. The requests got `outcome_unknown`, so nobody knows more.
  - The old `.open` file stays until step 5 of the command. If the command stops before and puts the old `pending` back, it does this first, and then deletes its own `.open` file.
  - If the old `pending` is longer than 3 MiB or has a wrong form, the command does not know which `.open` file belongs to it. It then copies no lines, and the next start deletes this `.open` file. If `pending` counts as damaged for another reason (`storage-format.md`, section 8.2), the command copies its lines as above.
  - The command puts the old `pending` back with the same bytes, also if it was damaged. Only one longer than 3 MiB does not come back.
- If the save knows that the storage did not take the root of the own part (case "refused" in `storage-format.md`, section 8.4), it answers every request in it with 503. Before that, it deletes `pending`, syncs the folder, and only then deletes the `.open` file. In the other order, a crash in between leaves a `pending` that the next start completes without a record. If the save cannot take `pending` back, the `.open` file stays too, and the answer is 504.
- After a 504, `pending` and the `.open` file both stay.
- If both roots are saved, and only step 5 or the deletion of `pending` fails, the answer is a success (`storage-format.md`, section 8.1). `pending` stays, and `compare_state` finishes these steps later. The record is not lost.
- The folder has no size limit of its own. If the disk is full, p2p-m accepts no change.
- If the host is lost, the records that wait there are lost too. The changes themselves are in the storage (FR-049).

### 3.6 Sending the log of changes

The command `send_log` sends the `.ready` files to the place in the setting `change_log`. The scheduler calls it every second at `POST /v1/log/send` of the local port (FR-065). Nothing else writes to this place.

- The rules 1 to 6 of "Out of the buffer" in 2.5 hold here too, with the `.ready` files in place of the buffer. The statuses are the same. The rules 7 and 8 do not hold: p2p-m makes no last call when it stops, because the files stay on the disk. A call that runs at the stop begins no new batch.
- It works only while p2p-m holds the lock on the data folder (`config.md`, section 8). Without the lock, the files can belong to another process. The call then sends nothing, and ends with 503.
- It sends the files one after the other, oldest name first. A batch has lines of one file only. A single line over 4 MiB is a batch of its own.
- p2p-m keeps in memory the name of the oldest file, and how many of its bytes the receiver has accepted. The next batch, also of a later call, begins there. When the receiver has accepted all of the file, the call deletes the file and syncs the folder.
- If it cannot read or delete a file, the call ends with 503. If only the deletion failed, the next call does not send the file again. It only tries the deletion again.
- It never gives up a line, and never counts a record as lost.
- With the lock, it also works while p2p-m is not ready, because these changes are already saved.
- After a crash or a restart, it sends a file again from its beginning. A receiver can thus get a line two times, and never zero times.
- M9 (chapter 7.3) takes the age of a file from the field `time` of its first line. It needs no other clock, also after a restart. A file that cannot be read, or whose first line has no time, counts as very old, so M9 shows at once.
- If someone deletes a `.ready` file that waits, the call ends with 503 and writes the line about a file of the log of changes (chapter 6.3). The next call goes on with the next file.

## 4. Where records go

### 4.1 Settings

| Program | Setting | Default |
|---|---|---|
| p2p-d | `records` | `stdout` |
| p2p-m | `change_log` | `stdout` |

Both settings take exactly these three forms.

| Form | Example | Rule |
|---|---|---|
| The word `stdout` | `records: stdout` | |
| An absolute path | `records: /var/log/p2p/decisions.jsonl` | The kind "Path" in `config.md`. |
| An HTTPS address | `records: https://logs.example.com/p2p/decisions` | Begins with `https://` and has a host. No user, password, query, or fragment, because the config file must not hold a secret (FR-058). |

- Everything else is a wrong value. The program refuses to start and names the setting, but not its value. `http://` is a wrong value too (FR-020).
- `records_token_file` and `change_log_token_file` are optional. Each names a file with one token of 1 to 4,096 visible ASCII characters. The rule for a file with one line in `config.md`, section 6, holds: the program removes one line end at the end, and nothing else. The program sends `Authorization: Bearer <token>`. Each call of `send_records` or `send_log` looks at the file (`config.md`, section 7), and the program keeps the last token with the right form. An answer 401 or 403 does not change the token. A token file without an HTTPS address is a wrong setting. A token file that is unusable at the start does not stop the start. The records then wait as if the receiver did not answer, and the program is degraded (`config.md`, section 7).
- A node starts even if it cannot open the file. Its records then wait, and are lost when the buffer is full. `p2p-m serve` refuses to start if it cannot open the file (`config.md`). Both start if an HTTPS receiver does not answer.

### 4.2 stdout and file

| Point | Rule |
|---|---|
| Accepted | The operating system took all bytes of the batch. For the log of changes in a file, also after a sync of the file. |
| Write | One write for each batch. After a short write, go on with the next byte, also in the next call, so no line comes two times. If the path names another file by then, begin with the whole line there. The log of changes then begins with the first line that no sync covered. |
| A write that hangs | It has no time limit, and nothing can stop it. It blocks only this call. The next calls find a call at work and answer 200. Questions and changes go on, because they never write. |
| Open | Append, create if it is missing, rights `0600`. The folder must exist. |
| Rotation | The file stays open between calls. At the start of each call, compare the file at the path with the open file. If it is another one or gone, close and open again. p2p never renames, shortens, or deletes the file. |
| Half a line after a crash | When a program opens a file that is not empty and does not end with `\n`, it first writes `\n`. A reader skips a line that is not valid JSON. |
| Sync of decision records | None. A power failure can cost the last seconds. |
| Sync of the log of changes in a file | The path in `change_log` must name a regular file or a new file, because only a regular file can be synced (`config.md`, section 9). `send_log` refuses everything else at this path, also while p2p-m runs. After all bytes of each batch. If the sync fails, the call ends. The next call writes every line again that no sync covered. A line can thus come two times. |
| Closed pipe | Both programs ignore the signal SIGPIPE. Without this, Go ends the program when the reader of stdout goes away. |
| Error | The call ends. The next call tries again (4.4). |

### 4.3 HTTPS

| Point | Rule |
|---|---|
| Request | `POST` to exactly this address, `Content-Type: application/x-ndjson`, with `Content-Length`, no compression. The body is the batch. |
| `User-Agent` | `p2p-d/<release>` or `p2p-m/<release>` |
| Certificate | Checked against the roots of the host. `SSL_CERT_FILE` and `SSL_CERT_DIR` can name other places for them (`config.md`, section 1). No setting turns this off (FR-020). |
| Accepted | Any status from 200 to 299 that comes before the try has ended. The status alone decides. The call reads at most 64 KiB of the answer and ignores it, also if the answer breaks off. |
| Redirect | Not followed. It counts as an error. |
| Proxy | None (`config.md`, section 1). |
| Time limit | 10 seconds for one try, from the start of the connection to the end of the answer. After the status, the limit only ends the reading. A status that comes after the limit, or after a stop of the call, does not count. The lines wait and are sent again. |
| Next try after an error | It begins with the same line, but the batch can have another length. The receiver can thus get a line two times. |

### 4.4 What happens after an error

The first row that fits counts.

| Answer or event | `send_records` | `send_log` |
|---|---|---|
| 413 and the batch has more than one line | Cut. The call goes on. | same |
| 413 for one line | Give up this line. It is lost. The call goes on. | The call ends. |
| 408, 504, or the time limit after the connection stands, and the batch has more than one line and more than 64 KiB (65,536 bytes) | Cut. The call ends. | same |
| 400, 415, 422 | Give up the batch. All its lines are lost. The call goes on. | The call ends. |
| Everything else: no connection, time limit, write error, 3xx, 401, 403, 404, 408, 409, 429, 5xx, and every other status | The call ends. | The call ends. |

- **After the end of a call, all lines that nobody accepted or gave up still wait.** The next call begins with the oldest of them. The scheduler calls after one second, so no other delay exists. Ignore `Retry-After`.
- **A cut** halves the largest size of a batch: the new size is half of the bytes of the batch that failed. A single line that is longer is a batch of its own. The size also holds for the next calls. One minute after the last cut, or as soon as `send_records` gives up a line, it is 4 MiB again. Reason for the 64 KiB: an ordinary outage does not cut everything into single lines.
- "The call goes on" does not change the limit of one second for a new batch (2.5).
- A node gives up such a batch because the receiver will never take it, and it would block all later ones. p2p-m does not, because every change needs its record. Its health check shows the problem after five minutes.

### 4.5 When the receiver stops (fault 11 of SC-002)

| Time | p2p-d | p2p-m |
|---|---|---|
| At once | Decisions go on without a delay. Records wait in memory. Only the call of `send_records` waits for the receiver. | Changes go on. Records wait on the disk. Only the call of `send_log` waits for the receiver. |
| Later | At 63 MiB, new records are lost and counted. | After 5 minutes, p2p-m is degraded. If the disk is full, it is not ready. |
| The receiver is back | The oldest waiting record comes first. | The same. Nothing is missing. |

## 5. Stop and crash

| Event | p2p-d | p2p-m |
|---|---|---|
| Ordinary stop (SIGTERM, SIGINT) | The program breaks off a call of `send_records` that runs, and the running questions end. Then it calls `send_records` once more (rules 7 and 8 in 2.5). `commands.md`, section 4, has the steps and their limits. What is left then is lost. The node writes the number into a log line, because nobody can read the health check any more. | The save that runs ends. A call of `send_log` that runs ends its try, for at most 5 seconds, and begins no new batch. Both together have 20 seconds. The rest waits on the disk. |
| A write to stdout or a file hangs | It cannot be stopped. It blocks one call of `send_records`, and no question (4.2). At a stop, the program gives it up when the time for the last call is over, and ends. | The same with `send_log`, but after its 5 seconds, and no change waits. |
| The scheduler stops calling | Decisions go on. Records wait in memory, and are lost when the buffer is full. The node looks for no newer bundle. It is degraded after 60 seconds (D27). | Changes go on. Records wait on the disk. No file leaves the storage. The regular comparison comes only with a request: when the last one began more than two times `compare_interval` ago, the next request to the public port makes it (`storage-format.md`, section 8.5). Until then, a p2p-m that is not ready stays not ready. p2p-m has the text M20 after 60 seconds. |
| A port stops working by itself | The program does the steps of an ordinary stop, with the same limits. A node thus sends its last records. Then it writes the log line "A port stopped by itself." as its last line, and ends with 1 (`commands.md`). | same |
| Crash or power failure | Everything in memory is lost, usually the last second. Nobody counts it. | Nothing is lost. A line can come two times. |
| A mistake in p2p: a panic in a request, outside of a policy run | The node cuts the connection without an answer, and goes on. It writes the log line "A mistake in p2p.", and a question counts in `refused`. There is no state code and no record, except for a record that the command had already offered (chapter 2). The guard then has no decision. | p2p-m cuts the connection without an answer, and goes on. It writes the same line, and the request counts in `metrics.refused`, except after its time ended (chapter 7.3). If the save already took the change of this request, the change keeps its record. |
| The same in a request that leads a save, outside of the check of one single change | - | Only this request loses its connection. Every other request of this save gets 503 `not_ready` if the save has not begun to write `pending`, and 504 `outcome_unknown` after that. The next waiting work then gets the turn (`storage-format.md`, section 8.1). |
| The same in an operation of the local port | The program cuts the connection, writes the same line, and goes on. Nothing counts. The next call works. | same |
| The same in a call that the program makes itself, at its start or its stop | The program writes the same line, treats the call as failed, and goes on with its start or its stop. After the first `pull_bundle`, the scheduler's next call does the work again. | p2p-m makes no such call. |
| A panic while a policy runs | An ordinary refusal with `policy_failed`. | - |
| A panic during the check of a policy file | A problem of this file (`policy-file.md`, section 11). The program goes on. | same |

A question whose answer never arrived can still have a record. An answer without a record is possible only if the record was lost or the node crashed.

## 6. Logs for people

### 6.1 Form

- Log lines go to stderr, never to stdout, because stdout can hold records.
- The form is `slog.JSONHandler`, one JSON object on each line: `time`, `level`, `msg`, and then attributes. The time has the form of chapter 1. `slog` writes local time with nine digits by itself, so a `ReplaceAttr` turns `time` into a text with the layout `2006-01-02T15:04:05.000Z` in UTC.
- `msg` is a fixed sentence from 6.3. Everything that varies is an attribute.
- The setting `log_level` takes `error`, `warn`, `info`, or `debug`. The default is `info`.
- No library writes into this log. The program turns off the standard logger of Go at its start. Reason: the HTTP library writes the bytes of a broken connection into it, and these can be entries of a team.
- The program writes each line straight to stderr. One line is one write. There is no goroutine, no queue, and no waiting time at the stop. Reason: lines are rare, and every other program works like this. A line for a question exists only at `debug`.
- The decision records are different. `send_records` writes them, so a blocked stdout never stops a question (2.5).

```json
{"time":"2026-12-22T09:05:00.123Z","level":"WARN","msg":"A problem began.","problem":"The node cannot save its bundle, because the disk is full."}
{"time":"2026-12-22T09:07:10.004Z","level":"INFO","msg":"A problem ended.","problem":"The node cannot save its bundle, because the disk is full."}
{"time":"2026-12-22T09:07:11.310Z","level":"INFO","msg":"The node uses a new bundle.","bundle":"1766390400-4712","bytes":18874368,"duration_us":184220}
{"time":"2026-12-22T09:07:12.000Z","level":"WARN","msg":"A policy does not load.","lock":"lock_b7x4t1n8","version":4,"line":6}
```

### 6.2 What is masked, and what never appears

1. Only the attributes in 6.3 are allowed. A test fails if the code uses another one.
2. Every text goes through `credential.Hide` (1.3), and is then cut after 1,024 bytes, between two characters.
3. No log line holds the text of an error from another package. The program turns an error into `cause`, which has one of these values: `timeout`, `no_connection`, `wrong_certificate`, `wrong_clock`, `http_status`, `disk_full`, `no_permission`, `not_found`, `io`, `wrong_form`, `wrong_signature`, `other`. Reason: errors of YAML, JSON, Starlark, and HTTP can hold values.
4. No log line holds a header, a body, a query, a path of a request, a setting's value, a caller, a fact, a key, or an address of the storage or the receiver.
5. The switches of the storage library that log requests stay off, also at `debug`.
6. The errors of connections that the HTTP server reports by itself become one line at `debug` without their text: "A connection failed." with `count`, at most once each second. An error within the same second only raises `count` for the next line.
7. Every goroutine catches a panic at its root. A goroutine that a request starts for a part of its work hands the panic to the request. The line "A mistake in p2p." names the Go type of the value and the stack, never the value. Chapter 5 says what happens then.

### 6.3 Lines

"Both" means p2p-d and p2p-m. A line for each question exists only at `debug`.

| Level | `msg` | Attributes | Program |
|---|---|---|---|
| INFO | The program starts. | `release`, `standalone` (p2p-d) | both |
| INFO | The program stops. | `lost` (p2p-d), `waiting` (p2p-m) | both |
| INFO | The program listens. | `address`, the real one, also with port 0. One line for each of the two ports | both |
| ERROR | A port stopped by itself. | `address`. This is the last line. | both |
| WARN | A problem began. | `problem` | both |
| ERROR | A problem began. | `problem`, if the status is now `not_ready` | both |
| INFO | A problem began. | `problem`, for M1 (section 7.3). Reason: it comes at every normal start | p2p-m |
| INFO | A problem ended. | `problem` | both |
| INFO | The node uses a new bundle. | `bundle`, `bytes`, `duration_us` | p2p-d |
| WARN | A policy does not load. | `lock`, `version`, and `line`. `line` is the number in the first text of `snapshot.Refused.Problems` that begins with `Line `. Without such a text, it is left out | both |
| WARN | The receiver of the records does not accept them. | `cause`, `status`, `waiting` | both |
| WARN | The storage did not do what the program needs. | `storage`, `cause`, `status` | both |
| WARN | A file of the log of changes cannot be read or deleted. | `cause` | p2p-m |
| WARN | The cleaning of a storage failed. | `storage`, `cause` | p2p-m |
| WARN | Records are lost. | `lost` since the last such line, at most one line in 10 seconds. The last call before the end does not wait for this time | p2p-d |
| INFO | The receiver of the records accepts them again. | `lost` or `waiting` | both |
| INFO | A file with a secret was read again. | `setting` | both |
| INFO | The storage has a new state. | `bundle`, `changes`, `duration_us` | p2p-m |
| WARN | An unfinished change was completed. | `bundle`, `changes` | p2p-m |
| ERROR | A mistake in p2p. | `type`, `stack` | both |
| DEBUG | A request ended. | `operation`, `state`, `duration_us` | both |
| DEBUG | A connection failed. | `count` | both |
| DEBUG | A look for a newer bundle ended. | `status`, `duration_us` | p2p-d |

- A refused start is not a line of this kind. It is plain text on stderr (`config.md`, section 9, and `commands.md`).
- `problem` is the exact text from chapter 7. A text in the health check always has a line at its begin and at its end. The program compares the texts with those of the last time at each health check, after each operation of the local port, after each comparison that a request to p2p-m began (`storage-format.md`, section 8.5), after each load, and after each save.
- If one problem ended and another one began since the last comparison, the line about the end comes first. A comparison never writes a line about a problem that a later comparison already reported.
- `status` is the HTTP status of the storage or the receiver. Without an answer, such as after a timeout, it is left out.
- `waiting` is the number of lines that the receiver has not accepted. For p2p-m, these are the lines in all `.ready` files.
- `lost` in "The program stops." is the number of lines that still waited after the last call of `send_records`. In "The receiver of the records accepts them again.", it is the number of records lost since the receiver stopped accepting them.
- "The receiver does not accept" comes at the first failed try, and at most once every minute, also if the receiver came back in between. "The receiver accepts again" comes only after such a line. The line about a file of the log of changes follows the same rule.
- "Records are lost" comes from `send_records`, also from a call that finds another one at work. It thus also comes while a call hangs.
- `setting` is the name of a setting, such as `bundle.credentials_file`.
- `storage` is `bundle` or `own_part`. A call of `clean_storage` writes its line one time for each storage in which a list, a deletion, or the upload of a missing file failed.
- "The storage did not do what the program needs" says why D6, D7, D8, D14, M3, M4, or M21 is there. It comes when a look, a comparison, or a save fails because of the storage, and at most once every minute for each storage. `cause` and `status` are those of the request that ended it. The cause `wrong_clock` means that the storage refused the time of the request. The clock of the host is then wrong by many minutes, and the key can be right. The program uses the time of the storage for its next requests, so the problem can end by itself although the clock is still wrong. The cause `wrong_form` means that a file had wrong bytes, or that the answer for the root had no `ETag`. `other` means that the program had no usable key.
- "A request ended" has no `state` if the answer has no state code: `GET /health`, an unknown path or method, a request that a mistake in p2p ended, and a request of p2p-m that got no answer, because its time ended. A request whose client went away can have a `state`, because the HTTP library does not tell p2p-m about it. `operation` is left out for an unknown path or method.

In each program, one place in the code holds all of this. It knows every line and every attribute of the table.

## 7. Health answers

### 7.1 Rules for both programs

- The status `not_ready` gives HTTP 503. `healthy` and `degraded` give HTTP 200. The header `Cache-Control: no-store` is always there.
- `healthy` has an empty list `problems`. The other two have at least one text.
- `problems` holds each text at most once, in the order of the tables below. Someone who reads the answer again can compare it.
- If one text of the kind `not_ready` applies, the status is `not_ready`. Texts of the kind `degraded` stand after it, if they also apply.
- A problem ends by itself when its reason ends. Nobody confirms it.
- The answer names no app, no lock, no caller, no path, and no place in the storage (FR-055).
- Times are RFC 3339 in UTC with whole seconds. Example: `2026-12-22T09:00:00Z`.
- The program answers `/health` as soon as it listens, also before it has a bundle or has compared its state. The public port and the local port give the same answer.
- A text that depends on the time is judged at each health check. It thus appears and ends also if the scheduler is silent.

### 7.2 p2p-d

**Fields**

| Field | Value | Left out |
|---|---|---|
| `status`, `problems`, `pulls_from_storage`, `metrics` | as in the API | never |
| `bundle` | The bundle in use, or `0-0`. | never |
| `bundle_saved_at` | The time in the root of the bundle. On a standalone node, the time of the load. | if `bundle` is `0-0` |
| `storage_last_reached_at` | The last time since the start that the storage had something at the place of the bundle. The answers 200 and 304 both count, also if the node then refused the bundle. | on a standalone node, and until the first time |
| `certificate_expires_at` | The end of the certificate that the node uses now. | never |
| `metrics.locks` | Locks in the bundle in use, also those without a policy. | never |
| `metrics.decisions`, `refused`, `records_lost` | Chapter 2.6. | never |

**Texts with the status `not_ready`.** Exactly one of them applies while the node has no bundle in use.

| # | Text | Appears | Ends |
|---|---|---|---|
| D1 | `The node is starting, and looks for a bundle.` | The first look read a root that the node can take, but `start_wait` ended it (10 seconds by default, FR-053) before the first download was complete. The calls of `pull_bundle` go on with this download, and the node has no usable saved bundle. Also if a mistake in p2p ended the first look. | when this download is complete or fails |
| D2 | `The node has no saved bundle, and it cannot read a bundle from the storage.` | After the first look, if no saved bundle is there, and D1 does not apply. | with the first usable bundle |
| D3 | `The saved bundle is damaged, and the node cannot read a bundle from the storage.` | After the first look, if a saved bundle is there, but its signature or a file is wrong, or it belongs to another installation than the file `installation` names, and D1 does not apply. | same |
| D4 | `The node has no bundle. Load one.` | A standalone node without a saved bundle. | with the first load |
| D5 | `The saved bundle is damaged. Load a bundle.` | A standalone node whose saved bundle is damaged. | same |

**Texts with the status `degraded`**

| # | Text | Appears | Ends |
|---|---|---|---|
| D6 | `The node cannot reach the storage.` | A look for a bundle got no answer, 429, 5xx, or an answer that no other row names, such as 301. Not together with D2 or D3, because they say it already. | A look gets 200 or 304. |
| D7 | `The storage refuses the key of the node.` | A look got 401 or 403, or the host could not get its own access to the storage. Or the config file names a key file, and since its start the node had no usable key. It then sends no request, and D23 applies too. | same |
| D8 | `The storage has no bundle at this place.` | A look got 404 for the root, also if the bucket is missing. | same |
| D9 | `The node refused a bundle, because its signature is wrong.` | The newest root in the storage has no valid signature. The usual reason after a change of the settings: `bundle` names the place of another installation, and each installation has its own signing key. | The node takes over a bundle, or the storage has the bundle in use again. |
| D10 | `The node refused a bundle, because it belongs to another installation.` | FR-050 | same |
| D11 | `The node refused a bundle, because it is older than its own.` | FR-050: an earlier series, or a lower count in the same series. | same |
| D12 | `The node refused a bundle, because it has the number of its own bundle, but other content.` | FR-050 | same |
| D13 | `The node refused a bundle, because this release cannot read it.` | The format version is unknown, or the content has a wrong form. | same |
| D14 | `The node refused a bundle, because a part of it is missing or damaged.` | A file is missing or refused (404 or 403) after one new read of the root, or its SHA-256 or size is wrong. | same |
| D15 | `The node cannot load one (1) policy.` or `The node cannot load <n> policies.` | A version in the bundle in use has no program (FR-052). `<n>` is the number of versions, such as 12. | All versions load. |
| D16 | `The node cannot save its bundle, because the disk is full.` | Saving failed with "no space" or "over quota". | A bundle is saved. |
| D17 | `The node cannot save its bundle.` | Saving failed for another reason. Or the node does not hold the lock on its data folder, because it cannot write there, or because another process holds the lock (`storage-format.md`, section 9.3). | same |
| D18 | `The node cannot read its saved bundle.` | Reading back what it wrote failed (FR-051). | A bundle is saved and read back. |
| D19 | `The saved bundle is not the same as the bundle that the node uses.` | What it read back differs from what it wrote. | same |
| D20 | `The disk has less room than two (2) times the size of the bundle.` | Checked after each save of a bundle, and once every minute by `pull_bundle` (FR-051). | The room is there again. |
| D21 | `The certificate of the node has less than ten (10) percent of its lifetime left.` | Remaining time < 10 percent of the time from its begin to its end. | A new certificate is in use. |
| D22 | `The certificate of the node has expired.` | In place of D21 after its end. At the exact time of the end, D21 still applies. | same |
| D23 | `The node cannot use the file with the key for the storage.` | The file is named, but missing, empty, or incomplete (FR-058). | The file is right. |
| D24 | `The node cannot use the files with its certificate.` | A file is missing, the two do not fit together, or the certificate is not valid yet. | same |
| D25 | `The node cannot use the file with its admin secret.` | The file is named, but missing, empty, or incomplete. | same |
| D26 | `The node cannot use the file with the token for its records.` | same | same |
| D27 | `The scheduler no longer calls this node.` | For sixty (60) seconds, nobody called an operation of the local port (FR-065). The time begins when the node opens this port. `GET /health` does not count. | with the next call |
| D28 | `A look for a new bundle has lasted more than thirty (30) seconds.` | The storage is slow, or a download hangs. The node decides with the bundle that it has. The time begins with the look, and does not include saving. | This look ends. |

- A node that starts while D6, D7, or D8 applies, and has a saved bundle, is degraded and answers.
- D2 and D3 apply with D7 to D14, if one of them is the reason. D2 and D3 then come first.
- D11 or D12 while p2p-m is healthy: someone restored the storage and p2p-m from a backup. A person then stops p2p-m, and runs `take-over` or `put-back` (`commands.md`, section 3.6). Without this, the text ends after some changes, but apps and access that someone removed since the backup work again.
- D15 counts versions, not policies. Two (2) versions with the same file count two (2) times.
- Without storage, D6 to D14, D23, and D28 never apply. D27 applies on every node.
- No text exists for lost records or for a receiver that stopped. `records_lost` shows it (chapter 2.6).

```json
{
  "status": "degraded",
  "problems": [
    "The node cannot reach the storage.",
    "The certificate of the node has less than ten (10) percent of its lifetime left."
  ],
  "pulls_from_storage": true,
  "bundle": "1766390400-4711",
  "bundle_saved_at": "2026-12-22T09:00:00Z",
  "storage_last_reached_at": "2026-12-22T09:05:00Z",
  "certificate_expires_at": "2026-12-29T00:00:00Z",
  "metrics": {"started_at": "2026-12-22T09:00:00Z", "locks": 57, "decisions": 112166, "refused": 23, "records_lost": 0}
}
```

```json
{
  "status": "not_ready",
  "problems": ["The node has no bundle. Load one."],
  "pulls_from_storage": false,
  "bundle": "0-0",
  "certificate_expires_at": "2027-03-22T00:00:00Z",
  "metrics": {"started_at": "2026-12-22T09:05:00Z", "locks": 0, "decisions": 0, "refused": 8, "records_lost": 0}
}
```

### 7.3 p2p-m

**Fields.** With `healthy` and `degraded`, every field is there. With `not_ready`, only `status` and `problems` are there, because p2p-m cannot vouch for the rest.

| Field | Value |
|---|---|
| `bundle` | The number in the root of the bundle that p2p-m last wrote or compared. |
| `storage_last_written_at` | The time in this root. It is also right after a restart. |
| `certificate_expires_at` | The end of the certificate that p2p-m uses now. |
| `metrics.apps`, `metrics.locks` | All of them, also locks without a policy or an owner. |
| `metrics.bundle_bytes` | Size of the root of the bundle and of every file under it, each file once. The limit for the whole bundle uses the same number (FR-030). |
| `metrics.changes` | Chapter 3. |
| `metrics.refused` | Requests that got an error, except `outcome_unknown`, and requests that a mistake in p2p ended (chapter 5). Each request counts at most one time. `GET /health`, an unknown path or method, a request that gets a plain 400, 408, or 431, an operation of the local port, and a request that got no answer or a late one, because its time ended, do not count. A mistake in p2p after this time does not count either. A request whose client went away can count, because the HTTP library does not tell p2p-m about it. |

**Texts with the status `not_ready`.** p2p-m refuses every request (FR-056).

| # | Text | Appears | Ends |
|---|---|---|---|
| M1 | `p2p-m is starting, and compares its state with the storage.` | From the start to the end of the first comparison. | with the comparison |
| M2 | `There is no installation yet. Run p2p-m init on the host.` | p2p-m and both places in the storage are empty. | after `init` |
| M3 | `p2p-m cannot reach the storage.` | The last comparison, or a save whose end is not known, got no answer, 429, 5xx, or an answer that no other row names, such as 404 for a missing bucket. After a save that surely changed nothing, M21 stands here alone. | The next comparison finds the same state. |
| M4 | `The storage refuses the key of p2p-m.` | It got 401 or 403, or the host could not get its own access to the storage. Or p2p-m had no usable key for one of the two places since its start. It then sends no request to this place, and M13 or M14 applies too. | same |
| M5 | `p2p-m completes an unfinished change.` | `pending` is there, and nobody else changed the storage. | The change is complete. |
| M6 | `The signature in the storage is wrong. Check own_part and check_keys in the config file, or run p2p-m put-back on the host.` | No check key fits the root of the own part. The usual reason after a change of the settings: `own_part` names the place of another installation, and each installation has its own signing key. If the copy on the host has the same signature, `put-back` refuses it, too. The old key is then missing in `check_keys`. | after the command, or with the right `check_keys` |
| M7 | `The copy of p2p-m and the storage differ. Run p2p-m take-over or p2p-m put-back on the host.` | Every other difference, also if only one of the two is there, or if the root of the bundle does not fit the own part. | after a command, or if both are the same again |
| M7a | `The stored state comes from a newer release. Update p2p-m.` | The own part in the storage, the copy on the host, or `pending` has a right signature and a higher `format` than this release knows (row 10 in `storage-format.md`, section 8.5). It comes before M5, M6, and M7. No command helps. | after the update |
| M8 | `p2p-m cannot write to its data folder.` | Writing a part, `pending`, or a file of the log failed, for example because the disk is full. Or p2p-m could not read its root or `pending` there. Or the small test write of the first comparison after the start failed, or another process holds the lock on the data folder (`config.md`, section 8). p2p-m tries again at the times below. `clean_storage` cleans the disk also while p2p-m is not ready, and then tries again, but only if the comparison finds the same state and `pending` is not there (`storage-format.md`, section 8.7). | A write works, and p2p-m holds the lock. |

**Texts with the status `degraded`.** p2p-m accepts changes.

| # | Text | Appears | Ends |
|---|---|---|---|
| M9 | `Records of changes have waited for more than five (5) minutes.` | The oldest `.ready` file is older than that. | No file is that old. |
| M10 | `p2p-m has not deleted old files from the storage for one (1) hour.` | A file that must go has waited for its deletion for more than one hour (FR-037, and `storage-format.md`, section 8.7). The health check finds this itself, from the state in memory. It does not depend on a call of `clean_storage`. | No file has waited that long. |
| M11 | `The certificate of p2p-m has less than ten (10) percent of its lifetime left.` | as D21 | as D21 |
| M12 | `The certificate of p2p-m has expired.` | as D22 | as D22 |
| M13 | `p2p-m cannot use the file with the key for the bundle.` | as D23. p2p-m keeps the last key that worked. | as D23 |
| M14 | `p2p-m cannot use the file with the key for its own part.` | same | same |
| M15 | `p2p-m cannot use the files with its certificate.` | as D24 | as D24 |
| M16 | `p2p-m cannot use the file with its signing key.` | as D23. p2p-m keeps the last key that worked. | as D23 |
| M17 | `The new signing key does not belong to a key in check_keys.` | The file has a right key, but its public key is not in `check_keys`. | The file has a key that belongs to `check_keys`. |
| M18 | `p2p-m cannot use the file with the token for its log of changes.` | as D26 | as D26 |
| M19 | `p2p-m cannot load one (1) policy.` or `p2p-m cannot load <n> policies.` | A version in the bundle has no program in p2p-m, as in D15. p2p-m stops no change because of it (`storage-format.md`, section 8.1). Example: a version from another release, after `take-over`. p2p-m tries it again at its start and with each save. | All versions load, or the version is deleted. |
| M20 | `The scheduler no longer calls p2p-m.` | For sixty (60) seconds, nobody called an operation of the local port (FR-065). The time begins when p2p-m opens this port. `GET /health` does not count. | with the next call |
| M21 | `The storage did not save the last change of p2p-m.` | The last save changed nothing, because the storage refused a file or the root of the own part, or did not answer. The files that p2p-m uploads before the save of a large change count too. Example: a key that can read, but not write. p2p-m tries to save each further change. | A save succeeds. p2p-m makes one itself, without a change, after the next comparison that finds the same state (`storage-format.md`, section 8.4). |
| M22 | `A save or a comparison has lasted more than thirty (30) seconds.` | The storage is slow, or a request hangs. Changes wait for their answer. | It ends. |

At most one of M1 to M7a applies. The first one that fits counts, but M7a comes before M5, M6, and M7.

**When p2p-m looks or tries again.** The scheduler calls the command `compare_state` every second, and the command decides what is due. It looks after each `compare_interval`, which is one (1) minute by default. It looks sooner after a save that left `pending`, after a look that could not read the storage (M3 and M4), and while it cannot write to its data folder (M8): after 1, 2, 4, 8, 16, and 32 seconds, and then after each `compare_interval` (`storage-format.md`, sections 8.4 and 8.5). If nobody calls the command, the next request to the public port makes the comparison after two times `compare_interval` (`storage-format.md`, section 8.5). A person who runs a command stops `p2p-m serve` first.

```json
{
  "status": "degraded",
  "problems": ["Records of changes have waited for more than five (5) minutes."],
  "bundle": "1766390400-4712",
  "storage_last_written_at": "2026-12-22T09:20:00Z",
  "certificate_expires_at": "2027-03-22T00:00:00Z",
  "metrics": {"apps": 42, "locks": 57, "bundle_bytes": 18874368, "started_at": "2026-12-22T09:00:00Z", "changes": 5210, "refused": 17}
}
```

```json
{
  "status": "not_ready",
  "problems": ["p2p-m cannot reach the storage."]
}
```

## 8. Tests that must exist

| Test | Proves |
|---|---|
| Every line in this document decodes strictly into its Go type and encodes to the same bytes. | chapters 1 to 3 |
| Each of the 14 cases of `ask` gives exactly one record with the fields of 2.2. | FR-013 |
| A stored state with a newer `format`, on each side alone and on both: M7a, no text of M5 to M7, and no name of a command. | chapter 7.3 |
| A receiver that never answers: `Offer` returns at once, and offered = accepted + waiting + lost. | fault 11 of SC-002 |
| A pipe that nobody reads: one call of `send_records` hangs, the next calls answer 200 at once, and questions get their answers in the usual time. The same with `send_log` and changes. | fault 11 of SC-002 |
| 100,000 records of 297 bytes arrive in one second without a call of `send_records`. None is lost, and the next calls send all of them. | FR-013 |
| A sync of the file in `change_log` fails: the next call writes the same lines again, and no line is missing. | chapter 4.2 |
| p2p-m without the lock on its data folder: `send_log` sends and deletes nothing, and answers 503. | chapter 3.6 |
| Both roots are saved, but the rename to `.ready` fails: after `compare_state` finished it, `metrics.changes` went up by exactly 1 for this change. | chapter 3 |
| A stop while a write hangs: the program ends within its time limit, and names the lost records. | chapter 5 |
| A stop while a try of `send_records` runs: the last call sends the records of this try again, and none is lost. | chapter 2.5 |
| No call for 60 seconds: D27 or M20. The next call ends it. | chapter 7 |
| A flood of wrong passes fills the buffer, and a dump still gets its record. | FR-014 |
| The reader of stdout closes the pipe, and the node goes on. | SC-002 |
| p2p-m is killed after each of the six steps in 3.5, and after each deletion when the storage refuses the root. After the start, every change in the storage has its record, and no record is about a change that got 503. | FR-048 |
| A pass as caller, as name of a fact, as key of an entry, and as key of metadata, in small and in capital letters, is masked in every record and log line at `debug`. | SC-008 |
| A panic in a request of each program, before the command offers a record: no answer, one log line, `refused` goes up by 1, no record, and the next request works. | chapter 5 |
| A receiver needs more than ten seconds for 4 MiB, but not for 64 KiB. The batches get smaller over several calls until it accepts them. | 4.4 |
| The health texts of the API examples are in the tables, word for word. | FR-055 |
