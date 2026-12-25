# Form of everything in the storage and on disks

This document fixes every byte that p2p writes into the storage and into the data folder of a node. It also fixes the numbers, the revisions, and the order of a bundle release. The state of p2p-m is in the tables of `database.sql`, and `database.md` explains them. The document of `GET /v1/bundle` and `PUT /v1/bundle` is not part of it, because `contracts/p2p-d.openapi.yml` fixes that one.

Other documents own what they are named for: `config.md` the settings, `credentials.md` keys and digests, `commands.md` the words of the commands, `records.md` the log of changes and the health texts, `policy-file.md` policies, contracts, and numbers.

Two repositories hold the code. A node decides what a valid bundle is, so the shared part belongs to `p2p-d`, and p2p-m uses a copy of this code.

| Belongs to | What | Sections |
|---|---|---|
| `p2p-d`, shared with p2p-m | Canonical JSON, the envelope with its signature, the payload and the shards of the bundle, policy files, contracts, parts and their cuts, the checks of the content, the document of a dump and a load (`contracts/p2p-d.openapi.yml`) | 2, 3.1, 3.2, 4, 5, 9.2, 11 |
| `p2p-d` alone | The data folder of a node, the pull, the standalone node | 1.3, 1.4, 9.1, 9.3, 10 |
| `p2p-m` alone | The way from the tables to the bundle, the numbers and revisions, the bundle release, the removal of files | 1.2, 3.3, 6, 7, 8 |

Section 1.1 holds for both programs. The client for the storage is shared code too.

Words such as `not_ready`, `outcome_unknown`, and `outdated` are the names of causes in the API files (`x-causes`). An answer does not contain them. Its state code says the cause.

Words:

- **Root**: the one file with a fixed name. It names all other files, directly or through a shard.
- **File**: everything else. Its name is the SHA-256 of its bytes, so nobody ever changes it.
- **Shard**: a file with the apps and locks whose ID falls into one (1) of 256 groups.
- **Part**: a file with entries of one (1) data set.
- **Reference**: `{"sha256":"<64 small hex>","size":<bytes>}`. It names a file.
- **Number N of a change**: the count that the change gets (section 7.1).
- **Bundle release**: it brings every change up to a number into the storage, as one (1) signed bundle (section 8).
- **By hand**: with SQL, and not through p2p-m (`database.md`).

All hashes, sizes, and signatures here are real. A program made them, and a second program in another language checked them against this text. The keys are for tests only.

## 1. Names

### 1.1 Storage

p2p uses one (1) bucket, and only for the bundle (FR-049). `<folder>` is the setting `bundle.folder`.

| Object | Written | Changed |
|---|---|---|
| `<folder>/root` | by each bundle release that has something new | replaced |
| `<folder>/parts/<first two hex>/<sha256>` | if a new root needs it | never |

Example: `dev/parts/01/0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150`.

- Shards, parts of data, policy files, and contracts all lie in `parts/`. The name does not say what a file is. The reference that leads to it says so.
- p2p writes each object with one (1) PUT, never as a multipart upload. `Content-Type` is `application/octet-stream`. p2p sets no other metadata. A node reads only the `ETag` of a root, and p2p-m reads only the age of a file (section 8.7).
- A node uses the `ETag` that the storage returns. It never computes one, and never writes one to a disk.
- No write has a condition. The storage must be able to read, write, delete, and list objects, and nothing more.
- p2p does not compress files. The hash, the size, and the limits then all speak about the same bytes.

The team must set up the bucket like this:

| Rule | Reason |
|---|---|
| No versioning, no object lock, no retention | Deleted entries must be gone within one (1) hour (FR-037) |
| No rule that deletes objects by age | Files of the newest root can be years old |
| No cache and no custom domain with a cache in front | A node must see a new root at once |
| The key of a node can only read and list | FR-049. Without the right to list, S3 answers 403 in place of 404 |

### 1.2 Host of p2p-m

p2p-m keeps its whole state in its database, and nothing on the disk of its host. The only exception is a log of changes in a file, if `change_log` names one (`records.md`, section 4.1).

### 1.3 Data folder of a node

```
<data_folder>/lock                             empty, held with flock
<data_folder>/installation                     the ID of the installation and one \n
<data_folder>/bundle/root                      the root of the bundle, byte for byte as in the storage
<data_folder>/bundle/parts/<2 hex>/<sha256>    all files that this root names
<data_folder>/standalone/root                  section 10
<data_folder>/standalone/parts/<2 hex>/<sha256>
<data_folder>/tmp/                             half-written files. Emptied at each start, after the lock is taken
```

A node with storage uses only `installation` and `bundle/`. A standalone node uses only `standalone/` (FR-015).

### 1.4 How a program writes a file to a disk

1. Write it into `tmp/` under a random name, with mode 0600. Folders have mode 0700.
2. Sync the file.
3. Read it back, and compare the SHA-256 (FR-051).
4. Rename it to its name.
5. Sync the folder of its new name.

Up to thirty-two (32) files can go through these steps at the same time. A root goes alone, after step 5 of every file that it names. The folder of a part can be synced after each file, or one (1) time after all files and before the root. Both ways are safe.

## 2. Rules for every file

### 2.1 Canonical JSON

Every file except a policy file is JSON, and p2p writes it in exactly one (1) way. Reason: equal content then has an equal name, and is stored one (1) time (FR-063).

The form is RFC 8785, except for numbers:

1. UTF-8, no byte order mark, no spaces, no line end after the last byte.
2. The names in an object are sorted by their UTF-16 code units. For ASCII names, this is the order of the bytes.
3. In a text, only `"`, `\`, and the characters U+0000 to U+001F are escaped. The short forms are `\b \t \n \f \r`. The others are `\u001f`, with small hex letters. `/`, `<`, and `é` stay as they are.
4. No text is changed, also not to another form of the same accent.
5. A number that p2p counts itself is a whole number from 0 to 9007199254740991.
6. A number inside the value of an entry has the form of `policy-file.md`, section 6. It stays whole or not whole.

| Sent | Stored | Why |
|---|---|---|
| `9007199254740993` | `9007199254740993` | A whole number keeps all digits. RFC 8785 would round it |
| `-0` | `0` | |
| `-0.0` | `-0.0` | It is not whole, so it keeps its sign |
| `1.0` | `1.0` | RFC 8785 would make it a whole number |
| `1.50` | `1.5` | |
| `1e3` | `1000.0` | |
| `2500000.0` | `2.5e+06` | This is what `strconv` gives |
| `1e400` | refused with `check_failed` | It does not fit into 64 bits. `Canonicalize` of `jsontext` would quietly store another number |

In Go, only `internal/common/strictjson` does this, with `github.com/go-json-experiment/json/jsontext`. It first writes each number again by rule 6, and then calls `jsontext.Value.Canonicalize` with `CanonicalizeRawInts(false)` and `CanonicalizeRawFloats(false)`. A standalone node does the same with a loaded document, so that both kinds of nodes give the same answers.

### 2.2 Order, time, and optional fields

- A list of things with an ID is sorted by this ID, bytewise. Each ID is there one (1) time. Versions are sorted by number.
- An object is used as a map only where people choose the names: data sets and metadata.
- A time is UTC with whole seconds: `2026-12-22T09:00:00Z`. Whoever puts a time into a file cuts it.
- A field that a table here calls optional is left out if it does not apply. It is never `null` and never empty. Every other field is always there, also if it is `[]`, `{}`, `0`, or `false`.

### 2.3 Reading

- A reader first checks the size, then the SHA-256, and only then reads the JSON. It stops a download that is longer than the size in the reference.
- A root has a maximum of 1 MiB (1,048,576 bytes). A reader refuses a longer one.
- A reader refuses unknown fields, repeated fields, and wrong types. A new field therefore needs a new format (section 11).
- A reader does **not** check whether the JSON is canonical, or where a data set is cut. It checks the order and the counts (section 9.2). Reason: a later release can then cut in another way without a new format.

## 3. Root

### 3.1 Envelope

A root is a DSSE envelope, version 1.0.2, in canonical JSON:

| Field | Type | Value |
|---|---|---|
| `payload` | text | The bytes of the payload in standard base64 with padding |
| `payloadType` | text | `application/vnd.p2p.bundle.v1+json` |
| `signatures` | list with exactly one (1) object | `keyid`: the SHA-256 of the 32 bytes of the public key, 64 small hex. `sig`: the 64 bytes of the Ed25519 signature in standard base64 with padding |

The signature is over these bytes, where LEN is the number of bytes as a decimal number:

```
"DSSEv1" SP LEN(payloadType) SP payloadType SP LEN(payload) SP payload
```

- A reader checks the signature over the decoded bytes of `payload`, before it parses them.
- It tries each key in `check_keys`. `keyid` helps only people. It decides nothing.
- It accepts exactly one (1) `payloadType` for each place.
- Ed25519 gives the same signature for the same bytes. Equal payloads with an equal key are equal files.

### 3.2 Payload of the bundle

| Field | Type | Meaning |
|---|---|---|
| `format` | number | Format of this root and of every file under it. Now `1` |
| `installation` | text, `^installation_[a-z0-9]+$` | ID of the installation (FR-047) |
| `series` | number, 1 or more | First part of the bundle number |
| `count` | number, 1 or more | Second part of the bundle number |
| `saved_at` | time | When p2p-m built this root |
| `shards` | list of exactly 256 references | Shard 0 first |

The number in the API is `<series>-<count>` without leading zeros. Example: `1766390400-4711`.

The ID of an installation is `installation_` and 26 characters in the form that `records.md` gives for its IDs. `p2p-m init` makes it.

### 3.3 One number has one content

- p2p-m stores the complete root file in its database before it sends it (section 8.2). Every p2p-m and every new try then sends exactly these bytes.
- Two (2) different roots with one (1) number thus never leave one database. Section 8.5 says what happens if two databases write to one storage.

### 3.4 Example

The test key has the bytes 0 to 31 as its seed. Its check key is `A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=`.

Payload of the bundle `1766390400-4711`, 22,678 bytes, SHA-256 `74d4ded49996212379d9a80bb71c25bbcfd262cf93825af0369ceb0a34dcd859`. `<shard 0>` to `<shard 255>` stand for references:

```
{"count":4711,"format":1,"installation":"installation_01maefycpv7q2m9x4t6b8n1c3d","saved_at":"2026-12-22T09:00:00Z","series":1766390400,"shards":[<shard 0>,<shard 1>,...,<shard 255>]}
```

These shards are not empty. Every other one is `{"sha256":"eacbe1d8c5cb2bed7c065de6428ba3c1f6ffaca675eeaba5efa35da39d0e917f","size":22}`:

| Shard | Holds | Reference |
|---|---|---|
| 31 | `app_k3v9q2m7` | `{"sha256":"4c4383284a4446fdc0734356150dca47cef1a087ac4fac9055f074c1879fa256","size":125}` |
| 108 | `lock_b7x4t1n8` | `{"sha256":"bd044a8d0130a1dc01712102e00dd554a5aa5695e91598fd620bcb52d5c2bc3c","size":717}` |
| 109 | `app_w8d5r1z6` | `{"sha256":"0d4ec98913c480569b7903cf091e864654f581740dc1b0e0ec45e1fdfd065b5b","size":125}` |

The root file, 30,494 bytes, SHA-256 `36a64ffc963870db4f637a173b35171563e8fc0de3ee2adf92cec24da2aca6ef`:

```
{"payload":"eyJjb3VudCI6NDcxMSwiZm9ybWF0IjoxLCJpbnN0...N2YiLCJzaXplIjoyMn1dfQ==","payloadType":"application/vnd.p2p.bundle.v1+json","signatures":[{"keyid":"56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c","sig":"PC2nmeudhlQjbYGCIs04X2OWYCN0BbM+gOil/AQJPaNxNnEF7lfd/cOXx2Fo5vLSUmvPE7RjU/uwRfF81TbCDw=="}]}
```

## 4. Shard of the bundle

**Number of the shard:** the first byte of the SHA-256 of the complete ID, as a number from 0 to 255. This applies to `app_` and `lock_` IDs.

| ID | SHA-256 begins with | Shard |
|---|---|---|
| `app_k3v9q2m7` | `1fa82519` | 31 |
| `app_w8d5r1z6` | `6d08ba2b` | 109 |
| `lock_b7x4t1n8` | `6cc7b0c4` | 108 |

A shard has two (2) fields, `apps` and `locks`.

Item of `apps`:

| Field | Type | Meaning |
|---|---|---|
| `app` | text | ID |
| `pass_digest` | text, 64 hex | SHA-256 of the app pass |

Item of `locks`:

| Field | Type | Meaning |
|---|---|---|
| `lock` | text | ID |
| `associations` | sorted list of IDs of apps | Every app with `use` or more, also owners |
| `current_version` | number, optional | It is left out if no version is current (FR-064) |
| `highest_version` | number | Highest number that the lock ever had, or 0 |
| `versions` | list | Can be empty |

Item of `versions`:

| Field | Type | Meaning |
|---|---|---|
| `version` | number | |
| `file` | reference | Policy file |
| `contract` | reference | Contract |
| `data` | object | From the name of a data set to its list of parts |

- **A data set that nobody has filled is not in `data`.** A filled data set without entries is there with `[]` (FR-034).
- An app and its locks usually lie in different shards.
- An empty shard is `{"apps":[],"locks":[]}`. All empty shards are thus one (1) file. A shard does not hold its own number for this reason.

Item of a list of parts:

| Field | Type | Meaning |
|---|---|---|
| `first` | list of texts | Key of the first entry |
| `entries` | number, 1 or more | Entries in the part. p2p-m writes a maximum of 4,096 (section 5.4). A reader accepts more (section 2.3) |
| `sha256`, `size` | as in a reference | The part |

Example, shard 108 with the lock, 717 bytes, `parts/bd/bd044a8d0130a1dc01712102e00dd554a5aa5695e91598fd620bcb52d5c2bc3c`:

```json
{"apps":[],"locks":[{"associations":["app_k3v9q2m7","app_w8d5r1z6"],"current_version":1,"highest_version":2,"lock":"lock_b7x4t1n8","versions":[{"contract":{"sha256":"feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be","size":214},"data":{"roles":[{"entries":2,"first":["acme","42"],"sha256":"4fd361ff837538402376da423b4736141fc644d25e0157cd55fd555815910b43","size":74}]},"file":{"sha256":"0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150","size":217},"version":1},{"contract":{"sha256":"feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be","size":214},"data":{},"file":{"sha256":"0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150","size":217},"version":2}]}]}
```

Version 2 has the same file and the same contract as version 1, so it names the same two (2) files (FR-063). Nobody has filled its data set, so `data` is empty.

Example, shard 31 with an app, 125 bytes, `parts/4c/4c4383284a4446fdc0734356150dca47cef1a087ac4fac9055f074c1879fa256`:

```json
{"apps":[{"app":"app_k3v9q2m7","pass_digest":"a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f"}],"locks":[]}
```

## 5. Policy files, contracts, and data

### 5.1 Policy file

The file has exactly the bytes that someone sent (FR-035). It is valid UTF-8, because `policy-file.md` refuses everything else. A dump can then carry it as a text.

Example, 217 bytes with one (1) line end after the last line, `parts/01/0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150`:

```python
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
```

### 5.2 Contract

A contract is the JSON object of the schema `Contract`, as canonical JSON.

- **`"optional": false` is left out before the file is written.** A missing `optional` means the same, and the examples of the API show it this way. Two (2) contracts that differ only there are thus equal.
- Two (2) contracts are equal if their files are equal. Two (2) contracts of one (1) data set are equal if the canonical JSON of these parts is equal, also the words (FR-035, FR-039).
- A policy without data has the contract `{}`, 2 bytes.

Example, 214 bytes, `parts/fe/feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be`:

```json
{"roles":{"description":"Who has which role. The organization is the ID from the billing system, and the user is the customer number.","key":["organization","user"],"value":{"items":{"type":"text"},"type":"list"}}}
```

### 5.3 Part of a data set

A part is an object with one (1) field, `entries`. It is a list, and each entry is a list with its key and its value. Reason for lists: with the field names `key` and `value`, one million entries would need 14 MB more.

Example, 74 bytes, `parts/4f/4fd361ff837538402376da423b4736141fc644d25e0157cd55fd555815910b43`:

```json
{"entries":[[["acme","42"],["billing-admin"]],[["acme","43"],["viewer"]]]}
```

**Order of entries.** Keys are compared text by text, and each text by its UTF-8 bytes. The first text that differs decides. This is the order in which a policy sees them (FR-004). It is not the order of the JSON texts:

| Order | Key | Reason |
|---|---|---|
| 1 | `["a","z"]` | The first text `a` is the start of `a!`, so it is smaller |
| 2 | `["a!","b"]` | As JSON text it would come first, because `!` is smaller than `"` |
| 3 | `["é","a"]` | `é` is the bytes C3 A9 |

**Equal parts are one (1) file**, also if they belong to different versions or locks. This does not break "locks must not share data" (FR-063). The bytes never change, and a change at one lock only makes this lock name another file.

### 5.4 Where a data set is cut

Go through the sorted entries from the first to the last. An entry begins a new part if one (1) of these statements is true:

1. It is the first entry.
2. **Its key is a cut key.** The SHA-256 of the canonical JSON of the key begins with ten (10) zero bits. In code: `h[0] == 0 && h[1] & 0xC0 == 0`.
3. The part so far has 4,096 entries.

Values and marks have no influence. About one (1) of 1,024 keys is a cut key.

| Change | What gets a new name |
|---|---|
| A value | Exactly one (1) part |
| A new or a removed key | Usually one (1) part. The search for new cuts ends at the next cut key |
| The new key is a cut key | The part becomes two (2) |
| Someone removes a cut key that begins a part | The part joins the one before it |
| A part before the change has 4,096 entries | All parts up to the next cut key |

How to change a data set: take all parts from the last cut key at or before the first changed key up to the next cut key after the last changed key. If the first entry of these parts is a cut key that goes away, also take the parts back to the cut key before it. Change the entries, and cut again. A test compares the result with a cut of the complete data set. Both must be the same.

In a set of 1,000,000 entries, 300 random new keys changed one (1) part in 279 cases and two (2) parts in 21 cases.

### 5.5 Worked example

The data set has 12,000 entries. The keys are `["org_47","00000"]` to `["org_47","11999"]`, and each value is `["viewer"]`. It has 8 parts:

| Part | `first` | SHA-256 of the key begins with | Entries | Size | SHA-256 of the part |
|---|---|---|---|---|---|
| 1 | `["org_47","00000"]` | `38757221` | 1,524 | 48,781 | `badcfcc89a6a4250d9d95bb3a6dc3a82c0656f5e3d6a991d1e2b6d148dbcea0b` |
| 2 | `["org_47","01524"]` | `000b2cce`, a cut key | 1,153 | 36,909 | `caf1b70faa3c2415a441a6aa00a137b35c4e96e698b415053613af66395d0aac` |
| 3 | `["org_47","02677"]` | `002ea3ad`, a cut key | 4,096 | 131,085 | `babb34078537d1227103e0e16f7af09fe313e34a65184f9aa5fec02d66788e6f` |
| 4 | `["org_47","06773"]` | `fcc84fa0` | 2,195 | 70,253 | `b31efb6f7cd75da8f12aa223006cfd11e4224b2616b7faeae2415e968820ae6a` |
| 5 | `["org_47","08968"]` | `0012419d`, a cut key | 56 | 1,805 | `2545a665740878e8dc624cbc1d440115a545783129a404fd319929b0bbf9415e` |
| 6 | `["org_47","09024"]` | `003ebea5`, a cut key | 1,382 | 44,237 | `df236c9606141aa23642318d7969cc73098bd72dd1e5ead316d9e107b3d8b826` |
| 7 | `["org_47","10406"]` | `0021ccdf`, a cut key | 142 | 4,557 | `3c7eb181190d9b6ab00f54f19c77ca00e22ac3dc65a345d8d4b8e5611d656c5c` |
| 8 | `["org_47","10548"]` | `003aa30f`, a cut key | 1,452 | 46,477 | `37df195f7088cfd69272c70e022d264e3156a84ad7966d5f2c767044250709aa` |

Part 4 begins without a cut key, because part 3 is full.

| Change | Before | After |
|---|---|---|
| `["org_47","00007"]` gets the value `["billing-admin"]` | `["org_47","00000"]`: 1,524 entries, `badcfcc89a6a...` | `["org_47","00000"]`: 1,524 entries, `26d1b9b25765...` |
| New entry `["org_47","06673a"]` with the value `["viewer"]`. Part 3 is full, so its last entry moves on | `["org_47","02677"]`: 4,096 entries, `babb34078537...`<br>`["org_47","06773"]`: 2,195 entries, `b31efb6f7cd7...` | `["org_47","02677"]`: 4,096 entries, `de6e65581dfa...`<br>`["org_47","06772"]`: 2,196 entries, `001da3ce0c6e...` |
| The cut key `["org_47","01524"]` goes. Parts 1 and 2 join | `["org_47","00000"]`: 1,524 entries, `badcfcc89a6a...`<br>`["org_47","01524"]`: 1,153 entries, `caf1b70faa3c...` | `["org_47","00000"]`: 2,676 entries, `fa206b3605fd...` |

## 6. From the tables to the bundle

The bundle is a pure function of the tables in `database.sql` at one (1) moment. A test makes it two (2) times and compares the bytes.

| Bundle | From the tables |
|---|---|
| Root: `installation`, `series`, `count` | `id`, `series`, and `count` of `installation` |
| App: `app`, `pass_digest` | `id` and `app_pass_digest` of `apps` |
| Lock: `lock`, `current_version`, `highest_version` | `id`, `current_version`, and `highest_version` of `locks` |
| `associations` | every `app_id` that `associations` has for the lock. A row in `association_requests` never counts |
| Version: `version` | `version` of `policy_versions` |
| `file`, and the policy file | `content` of the row in `policy_files` that `policy_sha256` names |
| `contract`, and the contract | `contract` of `policy_versions`, in the form of section 5.2 |
| `data` | every row of `policy_data` with `filled`. Without entries, the list of parts is `[]` |
| Part | `key` and `value` of the rows in `policy_data_entries`, in the order of section 5.3 and with the cuts of section 5.4 |

- Everything else stays in the database: names, descriptions, metadata, waiting requests, shared policies, marks of removed keys, and all other digests (FR-019, FR-049). A node never sees it.
- A data set that nobody has filled can have single entries. The bundle leaves out the whole data set.
- p2p-m writes a contract and a value in canonical form (section 2.1). A space or another order of fields that a person wrote by hand thus changes nothing in the bundle.
- `highest_version` and `next_version` of a lock are two (2) numbers. A publication gives the version the number `next_version`. Then `highest_version` is this number, and `next_version` is one (1) more. A new series adds one hundred (100) to `next_version`, although nobody ever had the numbers in between (section 8.8). The highest version is 9007199254740990, and `next_version` is never higher than 9007199254740991 (section 2.1).
- **A person can add a version with a number above `highest_version` by hand.** Then the highest number that exists counts as `highest_version`, and `next_version` is at least one (1) more. p2p-m does this each time it loads a lock, and each time it makes a bundle. So such a version does not stop the bundle release.

## 7. Numbers and revisions

### 7.1 Bundle number

| Event | Series | Count |
|---|---|---|
| `init` | the time now in whole seconds since 1970 | 1 |
| Each change, also one that the bundle does not show, such as a pair of the metadata | stays | plus 1 |
| Changes by hand | stays | plus 1 for each transaction |
| A new signing key (section 8.9) | stays | plus 1 |
| A new series (section 8.8) | the higher one of the time now and the series before it plus 1 | plus 1 |

- **The count never starts again**, also not in a new series. Reason: entries note only the count of their change. After a restart at 1, old notes would look newer than new revisions.
- Numbers compare by series first, then by count, as whole numbers.
- A refused request and a request that changes nothing use no number.
- **A root has every change up to its number.** One (1) bundle release brings all waiting changes at once, also if the bundle then has the same shards as before. The health checks can then be compared (FR-055).

### 7.2 What a change writes into the tables

N is the number of the change. A mark is a row in `removed_entries`. The first column of numbers is `changed` in `policy_data_entries`. The other four are columns of `policy_data`.

| Change | `changed` of an entry | Marks | `all_changed` | `changed` | `forgotten` | `filled` |
|---|---|---|---|---|---|---|
| `put`, also with the same value | N | the mark of this key goes | stays | N | stays | stays |
| `remove`, also of a key that is not there | the entry goes | new mark with N and the time | stays | N | stays | stays |
| `replace_all` | has no effect | all marks go | N | N | 0 | `true` |
| Publication without a copy | no entries | none | N | N | 0 | `false` |
| Publication with `copy_data`, for each copied data set | the same entries as in the newest version. The number has no effect | have no effect | N | N | 0 | `true` |

- "Has no effect" means that the number is not higher than `all_changed`. Statement 3 of section 7.3 then refuses every older revision before anyone looks at the key.
- Each of these changes also sets `revision` to N, in every version of the lock that has a data set with this name. The deletion of a version does the same for each of its data sets that another version still has.
- Each change has its own N. p2p-m makes the changes of all p2p-m one after the other, and checks each one against the result of those before it.
- **Marks stay for thirty (30) days, but a data set of a version has a maximum of 100,000 marks.** `clean_storage` deletes the marks that are older (section 8.7). If more are left than this maximum, it deletes those with the lowest numbers, and among equal numbers those whose key comes first, until the rest fits. It sets `forgotten` to the highest number among all deleted marks if that is higher. This uses no number.
  - Between two (2) cleanings, a data set can have more marks.
  - In the table above, "stays" in the column `forgotten` does not count for this.
- Reason for the maximum: marks count in no limit. `forgotten` keeps the rule of FR-040: p2p-m then refuses an old revision for a key without an entry and without a mark, and the writer reads the revision again. Too many marks never refuse a removal. But statement 6 of section 7.3 holds for `remove` too, so a removal with an old revision can get `outdated` because of a higher `forgotten`.
- **A change by hand writes none of these numbers and no mark.** If it touches `policy_versions`, `policy_data`, or `policy_data_entries`, its number goes into `changed_by_hand` of the installation. Statement 7 of section 7.3 then refuses every revision from before it.

### 7.3 Revision

A revision is `rev_` and 52 characters of base 32 (RFC 4648, small letters, no padding) of these 32 bytes:

| Bytes | Content |
|---|---|
| 0 to 7 | series, big-endian |
| 8 to 15 | count, big-endian. It is the higher one of two (2) numbers: `revision` of the data set, and `changed_by_hand` of the installation |
| 16 to 31 | the first 16 bytes of HMAC-SHA256 with `revision_key` over the canonical JSON of `["p2p revision v1", lock, data set, series, count]` |

`revision_key` has 32 random bytes. `p2p-m init` makes them, and they never change. Example with a key that has the bytes 64 to 95:

```
input     ["p2p revision v1","lock_b7x4t1n8","roles",1766390400,4711]
revision  rev_aaaaaadjjd5iaaaaaaaaaaasm46dfecn56ughfj3zvrschh3us6q
```

p2p-m checks a change that names a revision with the count R, in this order. The first statement that is true refuses it with `outdated`:

1. The text fits `^rev_[a-z0-9]+$`, but does not have 52 characters of base 32 after `rev_`, or its check value is wrong for this lock and this data set. A text that does not fit the pattern never comes here, because it is `bad_request` in step 4 of `credentials.md`, section 9. Examples: `abc` gives `000i-400-00`, and `rev_abc` gives `000i-409-06`.
2. Its series is not the series of now.
3. In one (1) of the covered versions, `all_changed` is higher than R.
4. It is a `replace_all`, and in one (1) of the covered versions `changed` is higher than R.
5. It is a `replace_all`, one (1) of the covered versions is not filled, and `revision` of the data set is higher than R.
6. It is no `replace_all`, and for one (1) of its keys the last number is higher than R. The last number is `changed` of the entry or of the mark. A key without an entry and without a mark has `forgotten`.
7. `changed_by_hand` of the installation is higher than R.

Example: a program read the revision with 4711. Someone else then removed `["acme","43"]` with the change 4712. The program sends `put` for this key. Its mark has 4712, so p2p-m refuses the change. A `put` for `["acme","50"]` works.

## 8. How p2p-m releases a bundle

### 8.1 When p2p-m makes a bundle release

**A change does not wait for the storage.** It is one (1) transaction in the database, and takes the next number first. All p2p-m make their changes one after the other. p2p-m answers a change as soon as the database has it (FR-049).

A bundle release then brings every change up to a number into the storage. Three (3) callers begin one:

| Caller | What it does |
|---|---|
| The scheduler, every second, at the local port of each p2p-m | It makes a bundle release if one is due. One is due if changes wait, or if the last look at the storage that found everything right is five (5) seconds old. If another call already works in this p2p-m, it ends at once with a success |
| `POST /v1/bundle/release` | N is the number of the newest change when the call begins. If the storage has every change up to N, and the own signing key signed the root, the answer is 200 at once. Otherwise the call makes a bundle release itself, and answers when it is done. If another call already works, this one waits for a maximum of thirty (30) seconds |
| `serve`, before it opens its ports | It only looks at the storage and judges what is there (section 8.5), for a maximum of five (5) seconds. Then it opens its ports in any case. Reason: a p2p-m with an older database from a backup would otherwise accept changes before anyone looked |

- **Only one (1) bundle release works at a time, for all p2p-m together.** It holds a lock on the row of the table `bundle_release`. If its p2p-m dies or hangs, or if its machine disappears, the database gives the lock back after a maximum of fifteen (15) seconds, and any other p2p-m goes on. There is one (1) exception, see `database.md`, section 8.
- One (1) call works for a maximum of one (1) hour. It goes on to its end, also if its caller goes away. Reason: a large bundle needs this time on a slow line, and each single request and each answer of the database has its own shorter limit.
- When p2p-m stops, a bundle release that runs can end within the twenty (20) seconds of the stop (`commands.md`, section 3.3). If it is cut, nothing is lost (section 8.6).
- `POST /v1/bundle/release` answers 503 `not_released` if its own try fails, or if the thirty (30) seconds are over. The changes stay in the database, and the next call of the scheduler tries again.

### 8.2 Steps

A bundle release first sends the newest root that the database already has. If changes still wait, it builds a new root, and then sends this one.

**Send**

1. Take the lock on `bundle_release`. If another p2p-m has it, end.
2. Read the root of the storage. If this fails, note the problem, and end.
3. Judge this root with section 8.5. If p2p-m would stop, and no key in `check_keys` accepts the signature, it waits one (1) second, reads the root again, and judges this answer. Reason: an answer can arrive damaged one (1) time. A root that is missing at this second look does not begin a new series.
4. If the storage must get the root of the database, send it (section 8.4). If this fails, note the problem, and end.
5. Note that the storage has every change up to the number of this root (`released`), and that no problem is there. If p2p-m just sent the root, or if no change waits, also note the time (`done_at`).

**Build**

1. Take the lock again. End if another p2p-m has it, if another root came into the database since "Send", or if p2p-m stopped (section 8.5).
2. Read the number N of the newest change and all tables at one (1) moment. Make the 256 shards from them (section 6). Check each changed shard and its files with the code of a node (section 9.2).
3. Upload every file that the new root names and the old one does not (section 8.3). If the database has no old root, or if the storage lost one of its shards, upload every file.
4. Sign the new root with the number N, and store its bytes in the database (`root` and `built`).

- **From step 4 on, the number N has its content for ever** (section 3.3). The storage gets the root only after that.
- The problem of a stop (section 8.5) stays, also if step 2 of "Send" fails. The problem `wrong_content` stays until "Build" makes a new root.
- **A version whose policy does not load stops nothing.** Only this version is refused on the nodes (FR-052). p2p-m loads every policy at the first build of a process and after a change by hand, and shows in its health check how many do not load (M19 in `records.md`, section 7.3).
- **An entry that does not fit its contract, or a contract that is no contract, stops the bundle release.** Only a change by hand can bring one, because p2p-m checks every request. p2p-m notes the lock, the version, the data set, and the key in `problem_detail` of the table `bundle_release`. The health check only says that there is such a place (M26 in `records.md`, section 7.3). p2p-m still accepts changes, but no node gets any of them until someone corrects the entry or the contract. The next bundle release then brings everything.
- A bundle that a node refuses as a whole (section 9.2) never leaves p2p-m. The health check then says that the bundle release is late (M25).
- Each new root also gives the exact size of the bundle, with each file one (1) time. Step 4 writes it into `bundle_bytes`, and the limit on the whole bundle uses it (FR-030). If a newer change came during "Build", the next bundle release writes the exact size. Until then, p2p-m adds an estimate for each change (`data-model.md`, section 16).
- p2p-m waits a maximum of one (1) minute for each answer of the database during a bundle release. A connection that is silent then ends, and the next call goes on.

### 8.3 Upload of a file

PUT without a condition, sixty-four (64) files at the same time.

| Answer | Meaning | What p2p-m does |
|---|---|---|
| 200 | Written | Goes on |
| 429 | Too many requests | Waits one (1) second, and sends it again |
| 401, 403 | The key does not work | Ends the bundle release with the problem `key_refused` |
| 409, 5xx, 201 to 299, timeout, no connection | Unclear | Waits, and sends it again. The four (4) pauses are 100, 200, 400, and 800 ms |
| Every other answer, such as 400, 301, or 404 | The storage refuses the request | Ends the bundle release with the problem `no_answer` |

- After five (5) sends of one (1) file without success, the bundle release ends with the problem `no_answer`.
- p2p-m never reads a file back. Reason: the name proves the content, so a second PUT writes the same bytes.

These timeouts hold for all requests to the storage:

| Request | Timeout |
|---|---|
| GET of a root, in p2p-m and on a node (section 9.1). PUT of a root. DELETE | five (5) seconds |
| GET or PUT of another file. Each page of a list | sixty (60) seconds |

### 8.4 PUT of the root

- PUT without a condition, and only with the bytes that the database has in `root`. The retries of the SDK are off (`aws.NopRetryer`).
- **At most one (1) root for each second.** p2p-m sends a root at least 1,000 ms after `done_at`. Reason: R2 allows one (1) write for each second to one object.
- p2p-m sends a root a maximum of three (3) times. Directly before each send, it makes sure that it still has the lock on `bundle_release`.

| Answer | What p2p-m does |
|---|---|
| 200 | The storage has the root |
| 429 | Waits one (1) second, and sends the same bytes again |
| 401, 403 | Ends the bundle release with the problem `key_refused` |
| Every other answer, timeout, broken connection | Sends the same bytes again |
| No success after the third send | Ends the bundle release with the problem `no_answer` |

**A PUT without an answer can still arrive later, also after a newer root.** The next look finds the lower number, after about five (5) seconds, and p2p-m sends the newest root again. Until then, a node that has the newer bundle refuses the older one (section 9.1). A node that starts with an empty disk can use the older bundle for these seconds.

### 8.5 What the storage can have

p2p-m reads the root of the storage before each PUT of a root, and at least every five (5) seconds. "Our last number" is the number of `root` in the database. Without a `root`, it is the series of the installation with the count 0.

| The storage has | It means | What p2p-m does |
|---|---|---|
| The bytes of `root` | All is well | Goes on |
| Our installation, a right signature, and a lower number | A write came late, or never came | Sends `root`, if there is one |
| Nothing. The storage never had a bundle of this series (`released` is 0), and p2p-m has not stopped | A new installation, or a new series | Sends `root`, if there is one |
| Nothing in every other case | A person decided for this database, or someone emptied the storage | Begins a new series (section 8.8). If p2p-m stopped, it waits sixty (60) seconds first |
| Something that is no bundle at all, such as the page of a proxy, and p2p-m has not stopped | Not the storage answered, or someone wrote there by mistake | Ends the bundle release with the problem `no_answer` |
| Anything else, but no key in `check_keys` accepts the signature of `root` in the database | This p2p-m misses the check key of another p2p-m, so it cannot judge | Ends its bundle release, and notes nothing in the database. Its own health check says so (M28 in `records.md`, section 7.3) |
| Anything else: a higher number, the same number with other bytes, another installation, or a wrong signature | This database is older than the storage, or another p2p-m writes there | **Stops** |

"Nothing" is only 404 with the code `NoSuchKey`. A signature is right if one (1) of the keys in `check_keys` accepts it. A file is no bundle if it is longer than a root can be, or if it does not have the form of section 3 and the `payloadType` of a bundle.

**When p2p-m stops**, every p2p-m refuses every request at its public port with `not_ready`, except `GET /health` (M24 in `records.md`, section 7.3). No p2p-m writes to the storage or deletes there. The nodes keep their bundle, and continue to decide.

**A stop ends in only two (2) cases:**

1. The storage has exactly the bytes of `root` again. Example: someone corrected a wrong name of the bucket. A lower number is not enough, because a late PUT of a machine that is gone can bring one back.
2. The storage has no root. At the first look without one, p2p-m notes this (`root_gone`) and the time (`done_at`), and still refuses everything. If the root is still missing sixty (60) seconds after `done_at`, p2p-m begins a new series. If a root appears before that, p2p-m stays stopped. Reason: if the right p2p-m still runs, it sends its own root again at once, and an older copy of it must give way.

- p2p-m compares with its last root, and not with the number of the newest change. Reason: after a backup, changes that nobody released yet can have raised the count above the one in the storage.
- **A database from a backup:** p2p-m stops, because the storage has a higher number. A person makes sure that no other p2p-m runs, and deletes the object `root`. p2p-m then goes on with the state of the backup. Access that someone removed after the backup works again until someone removes it again.
- **After every backup that someone restores,** a person also compares `bundle` in the health checks of p2p-m and of each node, before anyone changes anything. If a node has a higher number, the person deletes the object `root`. Reason: a late PUT of the old machine can bring back the root of the backup. p2p-m then finds nothing wrong.
- **A copy of the database beside the original:** the copy sees a higher number as soon as the original released a change. It stops, and never writes. If both have the same last number, the first one that releases a change goes on, and the other one stops.

### 8.6 Where a bundle release can stop

| It stopped | What the next one finds | What happens |
|---|---|---|
| Before step 4 of "Build" | The old `root` in the database, and perhaps files in the storage that no root names | It builds again, with every change until then. `clean_storage` deletes files that nothing needs |
| After step 4 of "Build", before the storage took the root | `root` in the database, and a lower number in the storage | It sends the same bytes |
| After the storage took the root, before p2p-m noted it | The bytes of `root` in the storage | It notes it |
| While it began a new series | The complete new series or nothing of it | It goes on, or begins the new series again |

No change is ever lost, because the database has each one before p2p-m answers. A node sees a change only after the PUT of the root, and then completely (FR-050).

### 8.7 Removal of files

**Only the command `clean_storage` deletes files from the storage.** The scheduler calls it every minute (FR-065). It works if the last complete cleaning (`cleaned_at`) is older than ten (10) minutes.

1. It lists all objects under `<folder>/parts/` with their age. The clock of the storage gives the age, and not the clock of p2p-m.
2. It takes the lock on `bundle_release`. It goes on only if the storage has exactly the bytes of `root`.
3. It deletes every file that is older than ten (10) minutes and that `root` does not name, directly or through a shard. It sends sixty-four (64) deletions at the same time.
4. At the end, it notes the time in `cleaned_at`.

- It gives the lock back after a maximum of one (1) second, and then goes on with steps 2 and 3. If changes wait, it first pauses for a maximum of two (2) seconds. A bundle release thus never waits long for it.
- **It deletes nothing while it cannot read a shard that `root` names.** The next call tries again. If a new root is on its way into the storage, the cleaning waits for it.
- The ten (10) minutes protect the files of a bundle release whose root is not in the storage yet.
- A node that still downloads an older bundle can get 404 for a deleted file. It then reads the root again (section 9.1).
- A file whose deletion fails stays until the next cleaning. An answer 404 counts as deleted.
- A file is thus gone within one (1) hour after the last root that named it (FR-037). If no cleaning was complete for more than one hour, the health check says so (M10 in `records.md`, section 7.3).
- **It also finds missing files.** If a file that `root` already named before the list is not in the list, `root` still names it, and a GET of this file gives 404 too, p2p-m begins a new series (section 8.8). Every file then goes up again. This also works while bundle releases go on.
- **A deletion without an answer can still arrive later,** also after a new upload of the same file. The next cleaning then finds the missing file.
- p2p-m does not notice a file whose content someone replaced. The nodes refuse it, keep their bundle, and say so in their health check. A person deletes the wrong file, and the next cleaning finds that it is missing.
- It also deletes the marks that section 7.2 names.
- While nothing calls `clean_storage`, nothing is deleted from the storage.

### 8.8 `init` and a new series

`commands.md` owns the words and the questions of `p2p-m init`. The command needs a database without an installation, and a place in the storage without a root. In one (1) transaction, it stores the ID, the series, the count 1, the digest of the master key, and `revision_key`. It sets `done_at` and `cleaned_at` to the time now. It writes nothing into the storage. The first bundle release does that.

**p2p-m begins a new series by itself, and only in the cases of the sections 8.5 and 8.7.** One (1) transaction does all of this:

- The series and the count change as in section 7.1.
- `next_version` of every lock goes up by one hundred (100), but not above 9007199254740991. Reason: after a backup, a node can already have the next number for another policy (FR-035).
- The database has no `root`, and `released` is 0. The next bundle release thus uploads every file.
- The log of changes gets the record `series_started` (`records.md`, section 3.2).

The nodes take the new bundle, because its series is higher. Every revision from before is outdated (section 7.3).

Example: the state is `1766390400-4698`, a node shows `1766390400-4712`, and the time is 1797931200. The new number is `1797931200-4699`. A lock with `highest_version` 2 and `next_version` 3 gets `next_version` 103.

### 8.9 New signing key

If the present signing key did not sign the `root` of the database, and no change waits, "Send" takes the next number without a change. "Build" then makes a new root with this number, and the new key signs it. All shards keep their names.

- p2p-m takes the signing key one (1) time for each root.
- While some p2p-m still have the old key, they can sign in turns, each time with a new number. This ends when every p2p-m has read the new file.

## 9. How a node takes over a bundle

### 9.1 Steps

The command `pull_bundle` does these steps. The scheduler calls it every second (FR-065), and a node with storage calls it once itself before it opens its ports. It looks into the storage when `poll_interval` has passed since the start of the last look. Only one (1) call works at a time. The same command tries refused versions again every minute (FR-052), and a failed save (section 9.3). Each call also looks at the room on the disk if the last look at it is one (1) minute old or older (FR-051, and D20 in `records.md`, section 7.2). On a standalone node it does all of this too, but never looks into the storage.

A call that comes at most 250 ms too early looks too. Reason: a scheduler that calls every second is a moment early now and then, and the look would otherwise come one (1) second later. The node then waits for less than 500 ms, except before the first two looks below. It chooses this time at random when it starts, and keeps it. Reason: the schedulers of all nodes call at the same moment, and the storage would otherwise get all requests at once.

**Three (3) looks do not wait for `poll_interval`.** `commands.md`, section 4, steps 5 and 6, describes the first two:

- If `start_wait` ended the first look, the next call goes on with the files that are still missing. The node keeps what it already built from the others.
- If the node has no usable bundle, although the signature of its saved root is right, the next call looks again and reads the root without a condition. If the root in the storage has the same number and the same bytes as the saved root, the node takes this bundle all the same. It still refuses a lower number. Reason: the node would otherwise find nothing new, and stay without a bundle.
- If the storage gave no answer at all, for the root or for a file, the next call looks again. No answer means a timeout, no connection, or a wrong certificate. After every answer with an HTTP status, such as 403, 429, or 503, `poll_interval` counts. Reason: after an outage, the node then has the newest bundle about one (1) second after the storage is back.

1. GET `<folder>/root` with `If-None-Match` and the `ETag` of the last root that it could open. The timeout is five (5) seconds. At 304, nothing is new, and a node that refused this root stays degraded. In these cases, the node reads without the condition: after a failed download, without a usable bundle, and after a root that it could not open, because of its size, its form, or its signature. Reason: a root can arrive damaged one (1) time.
2. Check in this order: size, form of the envelope, `payloadType`, signature. Then read only `format`. Then read the complete payload.
3. Check the installation and the number. At the start of a node, its own bundle is the one in `bundle/root`, if the signature is right, and if it does not name another installation than the file `installation`:

| Compared with the own bundle | What the node does |
|---|---|
| Other `installation` than in the file `installation`. If this file is missing or damaged, the one in `bundle/root` counts. If that is unusable too, every installation is right | Refuses |
| Lower number | Refuses |
| Same number, same bytes of the payload | Nothing is new, also if the signature is another one. A node without a usable bundle goes on all the same |
| Same number, other bytes of the payload | Refuses |
| Higher number, or the node has no bundle | Goes on |

4. Download every shard whose SHA-256 is new. Compare it with the old shard, and download every file that the node has neither in its memory nor with the right SHA-256 in `bundle/parts/`. The node has a maximum of sixty-four (64) downloads at the same time, each with a timeout of sixty (60) seconds.
5. Hand the bytes to the code that builds a bundle in memory: every file that the new root names, directly or through a shard, and that the present bundle in memory does not have. `pull_bundle` reads each of them from the downloads of step 4, or from `bundle/parts/`. Then switch over in one (1) step.
   - The code that builds reads neither the storage nor the disk. It takes everything that did not change from the present bundle. It checks everything (section 9.2), compiles the policies, and prepares the data.
   - Example: at its start, a node has no bundle in memory yet. `pull_bundle` then hands over all files, and most of them come from the disk.
6. Save the bundle (section 9.3).

If a file gives 429, 5xx, a timeout, or a broken connection, the node sends this GET again, with a maximum of five (5) sends in all. It waits 100, 200, 400, and 800 ms before the second to the fifth send, each changed by a random part of up to 20 percent. If the fifth send fails too, the node keeps its bundle, is degraded, and looks again as above. The node keeps every file that it downloaded with the right SHA-256, in memory, until it takes over a bundle or a newer root no longer names the file. While it has a file, it does not download it again. After a save that failed, section 9.3 says which files stay longer.

If a file gives 404 or 403, the node reads the root again without a condition. If the root is a new one, it begins again at step 2. If it is the same one, or after five (5) new roots in a row, the node keeps its bundle, is degraded, and looks again after `poll_interval`.

"Refuses" means that the node keeps its bundle, and is degraded (FR-055).

### 9.2 Checks of the content

**These mistakes refuse the whole bundle.** p2p-m never makes them, so they mean a wrong program:

- a wrong size or SHA-256 of any file. In a root, a shard, or a part: JSON that is not valid, or an unknown, repeated, or missing field
- not exactly 256 shards, or an app or lock in a wrong shard
- a list that is not sorted, or an ID, a version, or a `pass_digest` that is there two (2) times
- a `current_version` that is not in `versions`, or a version above `highest_version`
- a part with another number of entries than `entries`, or with another first key than `first`
- keys that are not in strictly rising order, inside a part or from one part to the next

**These mistakes refuse only the version** (FR-052):

- the policy does not load
- the contract is wrong. This includes a file of a contract that is not valid JSON, is not canonical, or has an unknown, repeated, or missing field
- `DATA` of the policy and the contract do not name exactly the same data sets. A name that only one (1) of them has is a mistake, in both directions
- `data` of the version has a data set that is not in the contract, or an entry does not fit the contract. The same holds for an empty `first`. The reader of a shard accepts both an empty `first` and a name of a data set that does not fit the contract

An association with an app that is not in the bundle is no mistake. Nobody can prove to be this app.

### 9.3 Saving

1. If the file `installation` is missing or damaged, write it.
2. Sync the folder `bundle/` and the data folder. Then delete the files in `bundle/parts/` that neither the saved `bundle/root` nor the new root names. If `bundle/root` or one of its shards is missing, damaged, or in a form or a format that this release does not read, only the new root counts. If reading fails for another reason, such as a disk error, stop here and delete nothing. Then write the new files into `bundle/parts/`. Reason: a save that failed left such files, and they can keep the disk full.
3. Replace `bundle/root`. The old root and its files stay complete until this moment.
4. Delete the files in `bundle/parts/` that the new root does not name (FR-037).

- The node decides with the new bundle before it is saved. A failure in these steps makes the node degraded, and changes no decision (FR-051). The node tries again with the next bundle, and `pull_bundle` tries again every minute, also on a standalone node. An error in step 4 also counts as a failed save, although the new root is in place. The next try finishes it.
- Until a save succeeds, the node keeps in memory the bytes of every file that its bundle names and that is not on its disk yet. It gives a save every file whose bytes on the disk are not proven. On a node with storage, the save takes a file out of this list as soon as it read it back. A standalone node keeps the complete list until the save succeeds, because no storage can bring a lost file back.
- **On a node with storage, a save makes room for the next look.** It stops when the next look is due, but not before 2 s. The next call of `pull_bundle` looks first, and then goes on with the save where it stopped. Reason: the first save of a large bundle can take a minute, and a change must reach the node in the times of SC-005.
  - If a save stopped and took no file out of the list, the next one gets two (2) times the time, until one succeeds. A look can then come later. Reason: a save whose first or last step needs longer than its time would otherwise never end.
  - An error of the disk after the time of the save is an error and not a stop. The health check shows it.
- **Only one (1) save runs at a time, and each one saves the bundle that the node uses when the save begins.** A load and a try of `pull_bundle` wait for each other. Reason: the late try of an old bundle must not replace a newer one on the disk (FR-051).
- **A save that `pull_bundle` tries again never replaces a newer bundle.** Before it, the node reads the number of the saved root. If this root is of the same installation and its number is higher than that of the bundle in use, the node saves nothing. It stays degraded with the problem that a failed save has, until the storage gives it a bundle with a higher number. Reason: a node that started without the lock can meet a folder that another process used in between.
- A load on a standalone node does not look at the number on the disk. Reason: an admin ordered it.
- **A node saves only while it holds the lock on its data folder.** A node that started without the lock, because it could not write to its folder, tries to take the lock before each later save. Without the lock it saves nothing, so it writes and deletes no file in this folder. If another process holds the lock by then, the node goes on with the bundle in memory, saves nothing, and stays degraded with the problem that a failed save has (D17 in `records.md`, section 7.2). Reason: two (2) nodes must never write to one (1) folder.
- A readable `installation` is never replaced. It must stay readable when `bundle/` is damaged (FR-050).
- If a folder stands in the place of a file of the node, every save fails, and the health check says so. A person removes the folder. p2p deletes nothing that it did not make.

**At its start**, the node reads `bundle/root` and every file, with the same checks as in section 9.2, and checks the signature again (FR-057). If `bundle/root` and the file `installation` name two (2) installations, the node does not use the saved bundle, and only the file decides which bundle of the storage is right. If a file is missing or wrong, it reads this file from the storage. If that fails too, the node has no usable bundle.

To move a node to another installation, the team stops it, deletes `installation` and `bundle/`, and starts it again.

## 10. Standalone node

A standalone node does not keep the document as it came. It converts it into the shards, parts, policy files, and contracts of sections 4 and 5. Reason: the document repeats equal policy files, and a node must store them one (1) time (FR-063). The node then also reads both kinds of bundles with the same code.

`standalone/root` is canonical JSON with three (3) fields:

| Field | Value |
|---|---|
| `payload` | The payload in standard base64 with padding |
| `payloadType` | `application/vnd.p2p.standalone.v1+json` |
| `sha256` | SHA-256 of the bytes of the payload. It finds damage. It is no signature |

The payload has the fields `format`, `series`, `count`, `saved_at`, and `shards` of section 3.2, and no `installation`. A node with storage can never take this file for a root, because it has no `signatures` and another type.

How the document becomes shards:

- `file` becomes the bytes of this text. `contract` and `data` become canonical (sections 5.2 and 5.3). The entries are sorted and cut.
- `highest_version` is the higher one of the value in the document and the highest number in `versions`.
- The node refuses the document with `check_failed` for a repeated ID, version, key, or `pass_digest`, before it sorts anything.

**Number of a loaded bundle:**

- At the first load after its start, the node takes a new series: the higher one of the time now in whole seconds since 1970, and the series of its saved bundle plus one (1).
- If the clock still shows the second of the start of the process, the node waits for the next second before it takes the series.
- The count is the count of the present bundle plus one (1), or 1 without a bundle. Each further load adds one (1), also after a load that the node could not save.
- Reason: a number that got lost with a full disk then never comes back for other content (FR-050).
- The clock of a standalone node must not go back. Otherwise two (2) loads can get the same number.

Example: a node starts at 1797930000 and has the saved bundle `1766390400-4711`. Someone loads a document in the same second, so the node waits for 1797930001. This load gets `1797930001-4712`, and the next one `1797930001-4713`.

Example of a root with the shards of section 3.4 and the number `1797930000-1`, 30,305 bytes, SHA-256 `5c79b4d17b07dfec92a7f05d6b5a1f9bd2ea1eb9559beed91926f972bde5c4c8`. The payload has 22,618 bytes:

```
{"count":1,"format":1,"saved_at":"2026-12-22T09:00:00Z","series":1797930000,"shards":[<shard 0>,<shard 1>,...,<shard 255>]}
{"payload":"eyJjb3VudCI6MSwiZm9ybWF0IjoxLCJzYXZlZF9h...N2YiLCJzaXplIjoyMn1dfQ==","payloadType":"application/vnd.p2p.standalone.v1+json","sha256":"3c0526be47c218d4d7872c93c905267c508918360c878e2928c27fdb17a23658"}
```

Saving follows section 9.3, in `standalone/` and without `installation`. The answer to the load says whether it worked. With `"saved": false`, the `message` is one (1) of these two:

| Error of the save | `message` |
|---|---|
| `ErrDiskFull` | `The node uses the new bundle, but the disk is full. A restart brings back the last bundle that the node saved.` |
| every other one, such as a folder without the right to write (D17 to D19 in `records.md`, section 7.2) | `The node uses the new bundle, but failed to save it. A restart brings back the last bundle that the node saved.` |

## 11. Changes of the format

`format` in the root counts for all files under it. **Every change of a form needs a new number**, also a new optional field, because readers refuse unknown fields.

FR-053 gives four (4) rules for two (2) releases that follow each other. They all hold if a new format takes two (2) releases:

| Release | p2p-m writes | p2p-m and p2p-d read |
|---|---|---|
| 1.0 | 1 | 1 |
| 1.1 | 1 | 1, 2 |
| 1.2 | 2 | 1, 2 |

- **First a release reads the new format. Only the next one writes it.** p2p-m 1.2 then keeps nodes with 1.1 up to date, and p2p-m 1.1 can read a root that 1.2 sent.
- **No release stops reading an old format.** Reason: a node that was cut off for a long time still has a bundle in an old format, also after several releases.
- A new release of p2p-m writes its format with its first new root. It then makes every file again whose form is different. The cut-off, the numbers, and the content stay.
- If a team goes back from 1.2 to 1.1, p2p-m 1.1 reads format 2 and writes format 1 again. A new field therefore needs a default that means "as before".
- `v1` in `payloadType` changes only if the envelope or the shape of a root changes so much that a reader cannot find `format`.

| A reader finds | It does |
|---|---|
| A node: a right signature and a higher `format` than it knows | It keeps its bundle, and is degraded. It says that p2p-d needs a new release |
| p2p-m: the table `schema_migrations` has a number of the next hundred or a higher one (`database.md`, section 6) | It refuses every request. Its health check says to update p2p-m (M7a in `records.md`, section 7.3). `init` and `master-key` refuse too. The new release then goes on without help |

## 12. Sizes

A program built these states with the forms above. It is a calculation of bytes, not a measurement of a running node. MB is 1,000,000 bytes.

**Contents:** 10,000 apps. 10,000 locks with two (2) versions each. Each version has its own policy of 2,000 bytes, and 20 entries with about 1 KB. Each lock has three (3) associations.

| | Bundle |
|---|---|
| Root file | 31,514 bytes |
| Shard, average | 38,419 bytes |
| Shard, largest | 55,481 bytes |
| Files | 40,626 |
| All bytes | 68.9 MB |

The root has the same size with any number of locks, because it always has 256 shards.

**With the lock of SC-011** (three (3) versions with 100,000 entries each):

| | Bundle |
|---|---|
| Largest shard | 89,741 bytes |
| Files | 40,934 |
| All bytes | 84.3 MB |

This is under the 250 MiB of FR-030.

**One (1) changed entry in a data set of 1,000,000 entries.** The entries have 51 bytes on average, such as `[["project_000001","user_0000011"],["viewer"]]`. The other 10,000 locks are there too. The set has 965 parts, 18 of them without a cut key. A node downloads the root, one (1) shard, and the new part:

| Versions with 1,000,000 entries each | Root | Shard | Part, average | Total, average | Total, largest part |
|---|---|---|---|---|---|
| 1 | 31,514 | 186,346 | 96,327 | **314,187** | 427,131 |
| 2 | 31,514 | 331,579 | 96,327 | 459,420 | 572,364 |
| 3 | 31,514 | 479,462 | 96,327 | 607,303 | 720,247 |

- The result is less than 1 MB in each row, for one (1) changed value in one (1) version. "Average" weighs each part with its entries, because a random entry lies more often in a large part.
- A new or removed key in the longest row of parts without a cut key costs 545,996 bytes with one (1) version, and 839,112 bytes with three (3).
- A change with `all_versions` downloads one (1) part for each version whose entries differ. With three (3) different versions, this is 799,957 bytes on average. In the worst case it is about 1.14 MB.

**Where this stops.** The cut counts entries and not bytes, so large values make large parts. One (1) changed value in one (1) version stays under 1 MB up to these sizes of an entry:

| Versions with 1,000,000 entries | In a full part with 4,096 entries | In the average part, weighted as above, with 1,888 entries |
|---|---|---|
| 1 | 190 bytes | 414 bytes |
| 3 | 119 bytes | 259 bytes |

A set of 1,000,000 entries with 190 bytes each has 190 MB, so the limit of 50 MiB for each app (FR-030) comes first.

**A node with an empty disk** needs one (1) GET for each file, 40,934 in the case of SC-011. With 64 at the same time and 20 ms for each, this takes about 13 seconds. The 20 ms are an assumption. Nobody has measured this against S3 or R2. A node with a saved bundle downloads only what changed.

## 13. What the tests of these parts must show

| Test | Expected |
|---|---|
| Write every file of this document from its content | The same bytes, names, and signatures |
| Cut 1,000 random data sets in one go, and by single changes in random order | The same parts |
| Make the bundle from the same tables two (2) times | The same bytes |
| Stop p2p-m before and after each step of section 8.2, and let another p2p-m go on | The row of section 8.6. No acknowledged change is lost, and no change is there by half |
| Several p2p-m, changes, and bundle releases at the same time, with stopped and frozen p2p-m | The bundle with the number N has exactly the changes up to N. Never two (2) different roots with one (1) number |
| Two hundred (200) calls of `POST /v1/bundle/release` at once, on several p2p-m | After each 200, the storage has every change from before the call. A maximum of two (2) new roots |
| Another p2p-m works for longer than thirty (30) seconds | `POST /v1/bundle/release` answers 503 `not_released` |
| Each answer in sections 8.3 and 8.4, also a 500 after the storage did save | The rows of these tables |
| A PUT of a file that gets 503 five (5) times | No sixth send. The changes stay, and the next bundle release brings them |
| A PUT of a root that arrives after a newer root | The newest root is there again after the next look |
| Each row of the table in section 8.5 | What the row says. A p2p-m that stopped writes and deletes nothing |
| A p2p-m that stopped, and then a lower number of its own in the storage | It stays stopped |
| A p2p-m that stopped, then no root in the storage, and then a root again after thirty (30) seconds | It stays stopped, and begins no new series |
| A database from a backup, and the object `root` is deleted | After sixty (60) seconds a new series. All nodes have the state of the backup, and each lock skipped one hundred (100) version numbers |
| A copy of the database beside the original | The original goes on, and the copy stops |
| The bucket is empty, or one (1) named file is missing | A new series, and all files are there again |
| An entry by hand that does not fit its contract, and then a change over the API | The change is saved, no node gets it, and p2p-m is degraded with M26. After the correction, all nodes have both |
| A stored version whose policy does not load | The bundle release goes on, and p2p-m is degraded with M19 |
| A new signing key without a change | The next number, signed with the new key. All shards keep their names |
| More than 100,000 marks in one (1) data set, and then a cleaning | 100,000 marks stay, those with the highest numbers. `forgotten` is the highest deleted number, and an older revision for a deleted key is `outdated` |
| A revision from before a change by hand of an entry | `outdated`, for every data set |
| The first use of a shared policy in a lock | Its file and its contract are in the bundle before the root |
| A cleaning while a bundle release uploads files | No file of this bundle release is deleted |
| Entries A become B, and then A again between the list of a cleaning and its deletions | After the next bundle release, all files of A are there |
| A node with each mistake of section 9.2, also `DATA` with one (1) name less and one (1) name more than the contract | It refuses the bundle or only the version, as the list says |
| A deleted version, one (1) hour later | Its policy and entries are in no table and in no file of the storage, except for an equal file (SC-012) |
| A node with a saved bundle starts, and the storage has a newer one, and then an older one | It downloads only what changed, and reads the rest from its disk. It refuses the older one |
| A standalone node whose save failed, and then a load at the same moment as the next try of `pull_bundle` | The disk has the bundle of the load |
| A standalone node on a full disk, two (2) loads, and a restart | No number is there two (2) times for other content |
