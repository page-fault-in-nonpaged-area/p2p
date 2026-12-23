# Form of everything in the storage and on disks

This document fixes every byte that p2p writes for itself: the bundle, the own part of p2p-m, the copy on its host, and the data folder of a node. The document of `GET /v1/bundle` and `PUT /v1/bundle` is not part of it, because `contracts/p2p-d.openapi.yml` fixes that one.

Other documents own what they are named for: `config.md` the settings, `credentials.md` keys and digests, `commands.md` the words of the commands, `records.md` the log of changes and the health texts, `policy-file.md` policies, contracts, and numbers.

Two repositories hold the code. A node decides what a valid bundle is, so the shared part belongs to `p2p-d`, and p2p-m uses a copy of this code.

| Belongs to | What | Sections |
|---|---|---|
| `p2p-d`, shared with p2p-m | Canonical JSON, the envelope with its signature, the payload and the shards of the bundle, policy files, contracts, parts and their cuts, the checks of the content, the document of a dump and a load (`contracts/p2p-d.openapi.yml`) | 2, 3.1, 3.2, 4, 5, 9.2, 11 |
| `p2p-d` alone | The data folder of a node, the pull, the standalone node | 1.3, 9.1, 9.3, 10 |
| `p2p-m` alone | The copy on its host, the own part, revisions, the save, the comparison, the removal of files | 1.2, 3.3, 6, 7, 8 |

Sections 1.1 and 1.4 hold for both programs. The client for the storage is shared code too.

Words such as `not_ready`, `outcome_unknown`, and `outdated` are the names of causes in the API files (`x-causes`). An answer does not contain them. Its state code says the cause.

Words:

- **Root**: the one file with a fixed name. It names all other files, directly or through a shard.
- **File**: everything else. Its name is the SHA-256 of its bytes, so nobody ever changes it.
- **Shard**: a file with the apps and locks whose ID falls into one (1) of 256 groups.
- **Part**: a file with entries of one (1) data set.
- **Reference**: `{"sha256":"<64 small hex>","size":<bytes>}`. It names a file.
- **Count N**: the count of the save that makes the change.

All hashes, sizes, and signatures here are real. A program made them, and a second program in another language checked them against this text. The keys are for tests only.

## 1. Names

### 1.1 Storage

p2p uses two buckets, one for the bundle and one for the own part (FR-049). `<folder>` is the setting `bundle.folder` or `own_part.folder`.

| Object | In | Written | Changed |
|---|---|---|---|
| `<folder>/root` | both buckets | by each save | replaced with a condition |
| `<folder>/parts/<first two hex>/<sha256>` | both buckets | if a new root needs it | never |
| `<folder>/probe/<16 characters>` | both buckets | only by `p2p-m init` (`commands.md`) | deleted at once |

Example: `dev/parts/01/0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150`.

- Shards, parts of data, policy files, and contracts all lie in `parts/`. The name does not say what a file is. The reference that leads to it says so.
- p2p writes each object with one (1) PUT, never as a multipart upload. `Content-Type` is `application/octet-stream`. p2p sets no other metadata, and reads none except the `ETag` of a root.
- p2p uses the `ETag` that the storage returns. It never computes one, and never writes one to a disk.
- p2p does not compress files. The hash, the size, and the limits then all speak about the same bytes.

The team must set up both buckets like this:

| Rule | Reason |
|---|---|
| No versioning, no object lock, no retention | Deleted entries must be gone within one (1) hour (FR-037) |
| No rule that deletes objects by age | Files of the newest root can be years old |
| No cache and no custom domain with a cache in front | A node must see a new root at once |
| The key of a node reads and lists only the bucket of the bundle | FR-049. Without the right to list, S3 answers 403 in place of 404 |

### 1.2 Host of p2p-m

```
<data_folder>/lock                      empty, held with flock
<data_folder>/root                      the root of the own part, byte for byte as in the storage
<data_folder>/pending                   there only while a save runs (section 8.2)
<data_folder>/parts/<2 hex>/<sha256>    all files that the root of the own part names
<data_folder>/log/                      records.md
<data_folder>/tmp/                      half-written files. Emptied at each start, after the lock is taken
```

The copy holds only the own part. p2p-m can make every file of the bundle from it (section 6.6).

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
- A time is UTC with whole seconds: `2026-12-22T09:00:00Z`. Whoever puts a time into the state cuts it. The only exception is the mark of a removed key, which holds whole seconds since 1970.
- A field that a table here calls optional is left out if it does not apply. It is never `null` and never empty. Every other field is always there, also if it is `[]`, `{}`, `0`, or `false`.

### 2.3 Reading

- A reader first checks the size, then the SHA-256, and only then reads the JSON. It stops a download that is longer than the size in the reference.
- A root has a maximum of 1 MiB (1,048,576 bytes). A reader refuses a longer one.
- A reader refuses unknown fields, repeated fields, and wrong types. A new field therefore needs a new format (section 11).
- A reader does not check the limits for requests: the length of a name and of a description, and the number of metadata pairs. Reason: a later release can then change them without a new format.
- A reader does **not** check whether the JSON is canonical, or where a data set is cut. It checks the order and the counts (section 9.2). Reason: a later release can then cut in another way without a new format.

## 3. Root

### 3.1 Envelope

A root is a DSSE envelope, version 1.0.2, in canonical JSON:

| Field | Type | Value |
|---|---|---|
| `payload` | text | The bytes of the payload in standard base64 with padding |
| `payloadType` | text | `application/vnd.p2p.bundle.v1+json` or `application/vnd.p2p.state.v1+json` |
| `signatures` | list with exactly one (1) object | `keyid`: the SHA-256 of the 32 bytes of the public key, 64 small hex. `sig`: the 64 bytes of the Ed25519 signature in standard base64 with padding |

The signature is over these bytes, where LEN is the number of bytes as a decimal number:

```
"DSSEv1" SP LEN(payloadType) SP payloadType SP LEN(payload) SP payload
```

- A reader checks the signature over the decoded bytes of `payload`, before it parses them.
  - One (1) exception: if the signature is wrong, `take-over` and `put-back` still read `installation` from the payload, and nothing else. They use it only to refuse the root of another installation (`commands.md`, section 3.6). A node never uses it.
- It tries each key in `check_keys`. `keyid` helps only people. It decides nothing.
- It accepts exactly one (1) `payloadType` for each place. The own part can thus never pass as a bundle, although one (1) key signs both.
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

### 3.3 Payload of the own part

It has the six (6) fields above and these:

| Field | Type | Meaning |
|---|---|---|
| `bundle` | reference | SHA-256 and size of the complete root file of the bundle of the same save |
| `master_key_digest` | text, 64 hex | `credentials.md` |
| `revision_key` | text | 32 random bytes in standard base64. `p2p-m init` makes them. They never change (section 7.3) |

- Both roots of a save have the same `installation`, `series`, `count`, `saved_at`, and `format`.
- **Reason for `bundle`:** the two roots have separate signatures. Without this field, nobody would notice an older bundle under a newer own part.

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

Payload of the own part of the same save, 22,929 bytes, SHA-256 `a50975d14bb1ee44abfc207d82c01197aa46cdcb67930824591be4caea9fddaf`:

```
{"bundle":{"sha256":"36a64ffc963870db4f637a173b35171563e8fc0de3ee2adf92cec24da2aca6ef","size":30494},"count":4711,"format":1,"installation":"installation_01maefycpv7q2m9x4t6b8n1c3d","master_key_digest":"367dabe26d536aa8a5cbd15ce4257f93c92d473b9c9745f98f4630dbf52fc361","revision_key":"QEFCQ0RFRkdISUpLTE1OT1BRUlNUVVZXWFlaW1xdXl8=","saved_at":"2026-12-22T09:00:00Z","series":1766390400,"shards":[<shard 0>,<shard 1>,...,<shard 255>]}
```

These shards are not empty. Every other one is `{"sha256":"bd44d4a9b2b14f9b14c394b9c2d87af2d9eae72956f0d7e410b33d0e80184e19","size":43}`:

| Shard | Holds | Reference |
|---|---|---|
| 31 | `app_k3v9q2m7` | `{"sha256":"4e3a976922d899fe9481050e90a18a2235aafadfc3c2420e13c2a8a411444200","size":450}` |
| 108 | `lock_b7x4t1n8` | `{"sha256":"300df33c2172b062fe11672db0b8e64bf3453c4ceb551068914c1d56d7809a4d","size":1769}` |
| 109 | `app_w8d5r1z6` | `{"sha256":"5ff9cfdd06b30686f6e877177a27469f2dc43fc77605da37135146b251e01116","size":434}` |
| 231 | `policy_m4t8z1c6` | `{"sha256":"aa9e73801c1aac8daaa3ce3f501634c5cc955839a45411637ca9c573d1348ffe","size":450}` |

Section 6.1 has the content of the shards 31 and 109.

The root file, 30,825 bytes, SHA-256 `393243c7f175787562bb1730d1dc48dd1c480fd6d3a3f032434c6956ffdc40d7`:

```
{"payload":"eyJidW5kbGUiOnsic2hhMjU2IjoiMzZhNjRmZmM5...NGUxOSIsInNpemUiOjQzfV19","payloadType":"application/vnd.p2p.state.v1+json","signatures":[{"keyid":"56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c","sig":"bApfILtwisfN0M3pWLqcCJckDYzM15ptkBsBwkfqP8EAgmfZPt13vZMRhZYFSZ/syYdsJKcpDRpRHjFzwlfVCA=="}]}
```

## 4. Shard of the bundle

**Number of the shard:** the first byte of the SHA-256 of the complete ID, as a number from 0 to 255. This applies to `app_`, `lock_`, and `policy_` IDs, in both parts.

| ID | SHA-256 begins with | Shard |
|---|---|---|
| `app_k3v9q2m7` | `1fa82519` | 31 |
| `app_w8d5r1z6` | `6d08ba2b` | 109 |
| `lock_b7x4t1n8` | `6cc7b0c4` | 108 |
| `policy_m4t8z1c6` | `e766015e` | 231 |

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

How to change a data set: take all parts from the last cut key at or before the first changed key up to the next cut key after the last changed key. If the first entry of these parts is a cut key that goes away, also take the parts back to the cut key before it. Change the entries, and cut again. A test compares the result with a cut of the complete data set. Both must be the same. In the own part, marks can make a save write one more part (section 6.5).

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

## 6. Own part of p2p-m

The own part has the same form with other shards. Shard `i` of the own part and shard `i` of the bundle hold the same apps and locks.

A shard has three (3) fields: `apps`, `locks`, and `shared_policies`. An empty one is `{"apps":[],"locks":[],"shared_policies":[]}`.

### 6.1 App

| Field | Type | Meaning |
|---|---|---|
| `app` | text | ID |
| `name` | text | |
| `metadata` | object of texts | |
| `secret_digest`, `app_pass_digest`, `data_pass_digest`, `publish_pass_digest` | text, 64 hex | `credentials.md` |

A deleted app leaves nothing here, except its ID in `shared_by` of versions.

`app_w8d5r1z6` in shard 109 has the name `a2`, the metadata `{}`, and the digests of vector 3 in `credentials.md`, section 11.

Example, shard 31, 450 bytes, `parts/4e/4e3a976922d899fe9481050e90a18a2235aafadfc3c2420e13c2a8a411444200`:

```json
{"apps":[{"app":"app_k3v9q2m7","app_pass_digest":"a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f","data_pass_digest":"7c448dd25635a8b67a6ecad45e1647f61d3a23a829b5dad560f723f71015784c","metadata":{"team":"Billing"},"name":"a1","publish_pass_digest":"28795dfedd17bd0757b831310cce94f7acbdec8169b70e239dd8422d4d7e9858","secret_digest":"0deca3c57845012646af4be5b68f8b30410e022f1f69884ef2eb11bae0525805"}],"locks":[],"shared_policies":[]}
```

### 6.2 Lock

| Field | Type | Meaning |
|---|---|---|
| `lock`, `name`, `description` | text | |
| `metadata` | object of texts | |
| `access` | list, sorted by `app` | Section 6.3 |
| `current_version` | number, optional | As in the bundle |
| `highest_version` | number | As in the bundle |
| `next_version` | number, 1 or more | Number of the next version. Always higher than `highest_version` |
| `data_sets` | object | From each name of a data set in any version to the count of its last change in any version (section 7) |
| `versions` | list | Section 6.4 |

- A publication gives the version the number `next_version`. Then `highest_version` is this number, and `next_version` is one (1) more.
- The two (2) numbers are separate because of `take-over` and `put-back`. These can add one hundred (100) to `next_version`, although nobody ever had the numbers in between (FR-056).
- The status of a lock and the facts of a version are not here. p2p-m computes them from `filled` and from the policy file.

### 6.3 Access

| Field | Type | Meaning |
|---|---|---|
| `app` | text | |
| `access` | `none`, `use`, `read`, `read_write`, or `owner` | What the app can do now |
| `request` | object, optional | `asks_for`, `asked_at`, and optionally `reason`. It is there while a request waits |

An app with `none` and without `request` is not in the list. The counters that FR-045 needs are only in memory, because no request outlives a restart.

### 6.4 Version

| Field | Type | Meaning |
|---|---|---|
| `version`, `file`, `contract` | as in the bundle | |
| `description` | text | |
| `published_at` | time | |
| `built_in` | text, optional | Such as `caller_listed/1` |
| `shared_policy` | text, optional | ID, also after someone deleted it |
| `shared_by` | text, optional | App that shared it. Left out if the master key shared it |
| `data` | object | One (1) object for **every** data set in the contract |

If `built_in` and `shared_policy` are both missing, the team sent its own file.

Object of a data set:

| Field | Type | Meaning |
|---|---|---|
| `filled` | true or false | FR-034 |
| `all_changed` | number | Count of the last save that changed every key: the publication, or a `replace_all` |
| `changed` | number | Count of the last save that changed anything in this data set of this version |
| `forgotten` | number | Highest count of a mark that p2p-m dropped, or 0 |
| `parts` | list | Section 6.5 |

### 6.5 Part of the own part

The entries and the cuts are the same as in the bundle. A part also holds what p2p-m needs to refuse old changes (FR-040):

- **An entry** is `[key, value]`, or `[key, value, count]` if a single change touched it after the last `replace_all`. After a publication with `copy_data`, a count or a mark can be lower than `all_changed`. It then has no effect, and a reader accepts it.
- **`removed`** is optional. It holds the marks of removed keys: `[key, count, seconds since 1970]`, sorted by key. No key is in both lists.
- A mark lies in the last part whose `first` is not higher than its key. If every `first` is higher, it lies in part 1. This is true after every change. **A save therefore writes each part again whose list of marks changes**, also a part that section 5.4 does not take. The part of the bundle keeps its name if the entries stay the same.
  - Reason: p2p-m looks for a mark only in this one (1) part. A mark in another part lets an old change in (FR-040).
  - Example: part 1 begins with the cut key `m393`, and has a mark for `b`. The new key `c` makes a new part 1, and the mark for `b` moves into it. The old part 1 is now part 2, and is written without this mark.
  - Example: part 1 has only the key `c`, and part 2 begins with the cut key `m393`. Someone removes `c`. The old part 2 is now part 1. It gets the new mark for `c`, and all marks of the old part 1.

Item of the list of parts:

| Field | Type | Meaning |
|---|---|---|
| `first`, `entries`, `sha256`, `size` | as in the bundle | They describe the part of the own part |
| `bundle` | reference, optional | The part of the bundle with the same entries |

Each part maps to exactly one (1) part of the bundle, with two (2) exceptions:

| Case | Form |
|---|---|
| Nobody has filled the data set, but someone put single entries into it | The parts have no `bundle`. The bundle leaves out the whole data set |
| The data set has no entries, but it has marks | One (1) part with `"entries":0`, without `first` and `bundle`. If the data set is filled, the bundle has `[]` |

Example with one (1) changed entry, one (1) unchanged entry, and one (1) mark, 123 bytes, `parts/56/568876e62e394a401300066729bcc7ca42d7791ef53027f1b37d7bb1ba1d1fc4`:

```json
{"entries":[[["acme","42"],["billing-admin"],4711],[["acme","43"],["viewer"]]],"removed":[[["acme","44"],4702,1797929700]]}
```

Example of a data set that nobody has filled, 52 bytes, `parts/1b/1b3e66fe0653787de08a3ad729e63a98f71b5e788e8923654570c4e85291afe7`:

```json
{"entries":[[["acme","42"],["billing-admin"],4709]]}
```

Example, shard 108 with the lock, 1,769 bytes, `parts/30/300df33c2172b062fe11672db0b8e64bf3453c4ceb551068914c1d56d7809a4d`:

```json
{"apps":[],"locks":[{"access":[{"access":"owner","app":"app_k3v9q2m7"},{"access":"use","app":"app_w8d5r1z6","request":{"asked_at":"2026-12-22T08:50:00Z","asks_for":"read","reason":"Our report shows who can see bills."}}],"current_version":1,"data_sets":{"roles":4711},"description":"Opens the bills of an organization.","highest_version":2,"lock":"lock_b7x4t1n8","metadata":{"repository":"billing-web","team":"Billing"},"name":"Billing page","next_version":3,"versions":[{"contract":{"sha256":"feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be","size":214},"data":{"roles":{"all_changed":4690,"changed":4711,"filled":true,"forgotten":0,"parts":[{"bundle":{"sha256":"4fd361ff837538402376da423b4736141fc644d25e0157cd55fd555815910b43","size":74},"entries":2,"first":["acme","42"],"sha256":"568876e62e394a401300066729bcc7ca42d7791ef53027f1b37d7bb1ba1d1fc4","size":123}]}},"description":"Lets a billing admin of the organization in. The caller is the customer number.","file":{"sha256":"0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150","size":217},"published_at":"2026-12-22T08:30:00Z","version":1},{"contract":{"sha256":"feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be","size":214},"data":{"roles":{"all_changed":4705,"changed":4709,"filled":false,"forgotten":0,"parts":[{"entries":1,"first":["acme","42"],"sha256":"1b3e66fe0653787de08a3ad729e63a98f71b5e788e8923654570c4e85291afe7","size":52}]}},"description":"Lets a billing admin of the organization in. The caller is the customer number.","file":{"sha256":"0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150","size":217},"published_at":"2026-12-22T08:45:00Z","shared_by":"app_w8d5r1z6","shared_policy":"policy_m4t8z1c6","version":2}]}],"shared_policies":[]}
```

### 6.6 From the own part to the bundle

The bundle is a pure function of the own part. A test makes it two (2) times and compares the bytes.

| Bundle | From the own part |
|---|---|
| App: `app`, `pass_digest` | `app`, `app_pass_digest` |
| Lock: `lock`, `current_version`, `highest_version` | the same |
| `associations` | every `app` in `access` whose `access` is not `none` |
| Version: `version`, `file`, `contract` | the same |
| `data` | every data set with `"filled":true`. Each of its parts with one (1) entry or more gives `first`, `entries`, and the content of `bundle` |
| Bytes of a part | `entries` without the counts, and without `removed` |
| Policy file, contract | the same bytes under the same name |

p2p-m checks that the bytes it makes have the SHA-256 in `bundle`.

### 6.7 Shared policy

| Field | Type | Meaning |
|---|---|---|
| `shared_policy`, `name`, `description` | text | |
| `app` | text, optional | Left out if the master key shares it |
| `shared_at` | time | |
| `file`, `contract` | reference | |

Shared policies are only in the own part. A node never sees them.

Example, shard 231, 450 bytes, `parts/aa/aa9e73801c1aac8daaa3ce3f501634c5cc955839a45411637ca9c573d1348ffe`. Its `file` is the same as in both versions of the lock:

```json
{"apps":[],"locks":[],"shared_policies":[{"app":"app_w8d5r1z6","contract":{"sha256":"feec98961a16696f18d1b94a02a5b6818fd233a90940590872fc68129047d2be","size":214},"description":"Lets a billing admin of the organization in. The caller is the customer number.","file":{"sha256":"0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150","size":217},"name":"Billing admins","shared_at":"2026-12-22T08:40:00Z","shared_policy":"policy_m4t8z1c6"}]}
```

## 7. Numbers and revisions

### 7.1 Bundle number

| Event | Series | Count |
|---|---|---|
| `init` | the time now in whole seconds since 1970 | 1 |
| Each save, also one that changes only the own part | stays | plus 1 |
| `take-over`, `put-back` | the higher one of the time now and every known series plus 1 | the kept count plus 1 |

- **The count never starts again**, also not in a new series. Reason: entries note only the count of their change. After a restart at 1, old notes would look newer than new revisions.
- Numbers compare by series first, then by count, as whole numbers.
- Every save writes both roots, also if the bundle has the same shards as before. The health checks can then be compared (FR-055).

### 7.2 What a change writes into the own part

| Change | Entry | Marks | `all_changed` | `changed` | `forgotten` | `filled` |
|---|---|---|---|---|---|---|
| `put`, also with the same value | count N | the mark of this key goes | stays | N | stays | stays |
| `remove`, also of a key that is not there | goes | new mark with N and the time | stays | N | stays | stays |
| `replace_all` | all entries without a count | all marks go | N | N | 0 | `true` |
| Publication without a copy | none | none | N | N | 0 | `false` |
| Publication with `copy_data`, for each copied data set | the same list of parts as in the newest version | come along, and have no effect | N | N | 0 | `true` |

- Each of these changes also sets `data_sets[<name>]` of the lock to N. The deletion of a version does the same for each of its data sets that another version still has. A name that no version has goes away.
- All changes of one (1) save have the same N. The leader of the save (section 8.1) applies them one after the other, and checks each against the result of those before it.
- **Marks stay for thirty (30) days** (2,592,000 seconds), **but a part has a maximum of 4,096 marks, and of 256 KiB (262,144 bytes) of marks in canonical form.** When a save writes a part again for another reason, it first drops the marks that are older. If more are left than this maximum, it drops those with the lowest count, and among equal counts those whose key comes first, until the rest fits. It sets `forgotten` to the highest count among all dropped marks if that is higher. It never writes a part only to drop marks.
  - The 262,144 bytes are the length of the canonical JSON of the complete list `removed`, with its brackets.
  - The maximum holds for every part that a save writes, also for one that two (2) old parts became. A single mark that is larger goes away at once, and `forgotten` becomes its count.
  - In the table above, "stays" in the column `forgotten` does not count for this.
- Reason for the maximum: marks count in no limit, and every change of a part writes all its marks again. `forgotten` keeps the rule of FR-040: p2p-m then refuses an old revision for a key without an entry and without a mark, and the writer reads the revision again. A full part never refuses a removal. But statement 6 of section 7.3 holds for `remove` too, so a removal with an old revision can get `outdated` because of a higher `forgotten`.

### 7.3 Revision

A revision is `rev_` and 52 characters of base 32 (RFC 4648, small letters, no padding) of these 32 bytes:

| Bytes | Content |
|---|---|
| 0 to 7 | series, big-endian |
| 8 to 15 | `data_sets[<name>]` of the lock, big-endian |
| 16 to 31 | the first 16 bytes of HMAC-SHA256 with `revision_key` over the canonical JSON of `["p2p revision v1", lock, data set, series, count]` |

Example with the revision key of section 3.4, which has the bytes 64 to 95:

```
input     ["p2p revision v1","lock_b7x4t1n8","roles",1766390400,4711]
revision  rev_aaaaaadjjd5iaaaaaaaaaaasm46dfecn56ughfj3zvrschh3us6q
```

p2p-m checks a change that names a revision with the count R, in this order. The first statement that is true refuses it with `outdated`:

1. The text fits `^rev_[a-z0-9]+$`, but does not have 52 characters of base 32 after `rev_`, or its check value is wrong for this lock and this data set. A text that does not fit the pattern never comes here, because it is `bad_request` in step 4 of `credentials.md`, section 9. Examples: `abc` gives `000i-400-00`, and `rev_abc` gives `000i-409-06`.
2. Its series is not the series of now.
3. In one (1) of the covered versions, `all_changed` is higher than R.
4. It is a `replace_all`, and in one (1) of the covered versions `changed` is higher than R.
5. It is a `replace_all`, one (1) of the covered versions is not filled, and `data_sets[<name>]` is higher than R.
6. It is no `replace_all`, and for one (1) of its keys the last count is higher than R. The last count is that of the entry or of the mark. An entry without a count has 0. A key without an entry and without a mark has `forgotten`.

Example: a program read the revision with 4711. Someone else then removed `["acme","43"]` with the save 4712. The program sends `put` for this key. Its mark has 4712, so p2p-m refuses the change. A `put` for `["acme","50"]` works.

## 8. How p2p-m saves

### 8.1 Steps of a save

**The first waiting request leads the save.** It takes all waiting changes, saves them together, and gives each request its result. Then the next waiting request leads the next save.

- The first waiting request asks for the turn (below). When it gets the turn, it is the leader, and its own change belongs to the save.
- From then on, it finishes the save, also if its client goes away or its time ends. The same holds for every other change that step 2 took: it goes on to its end.
- A save has a maximum of five (5) minutes. After a signal to stop, it has fifteen (15) seconds more, so that the stop ends within its twenty (20) seconds (`commands.md`, section 3.3). What is not finished then stays in `pending`.
- The leader answers after the save has ended, also after its own time ended. Every other request whose context ends while the save works on its change gets `outcome_unknown` at once. The save goes on.
- A change that a rule refuses waits for the end of the save too. If p2p-m does not know how the save ended, this request also gets `outcome_unknown`. Reason: the refusal can rest on another change of the same save that perhaps does not count.
- A request can end while no save has taken its change yet. The change then leaves the list, nothing is saved, and the answer is `not_ready`. If this request was the first one, the next waiting request takes its place.

**Only one (1) of these runs at a time:** a save, a comparison of `compare_state` with what follows from it (section 8.5), or a batch of `clean_storage` (section 8.7). Each one asks for its turn, and gets it in the order of asking. This document calls this "the turn". Nothing else in `serve` writes a root, or deletes a file in the storage or in `<data_folder>/parts/`. Of each command, only one (1) call works at a time. A further call ends at once. A call whose client goes away works on to its end.

**The turn always goes on to the next one, also after a mistake in p2p (a panic).** If a panic outside of the check of one (1) change stops the leader, every other request of this save gets `not_ready` if step 5 has not begun to write `pending`, and `outcome_unknown` after that. If `pending` is there, `compare_state` finishes the save. A panic inside the check of one (1) change goes up again in the goroutine of its own request, and the port cuts this connection.

A request with `replace_all` writes and uploads its parts before its save, without the turn, as below. A host command uses the same code while `serve` is stopped.

Steps:

1. **Compare** (section 8.5). If the result is not "same", refuse every waiting request with `not_ready`. Section 8.8 has the exceptions for the host commands.
2. Take all waiting changes in their order, and check each one (FR-045). Build the new own part and the new bundle in memory. Load what changed with the code of a node. The leader reads the bytes of these files itself, and hands them to this code.
   - **A version that this save adds and that does not load is left out.** Only the request that published it gets `not_ready`. p2p-m applies the other changes again without it, and saves them in the same save. If nothing is left, the save ends before step 3, and nothing has changed. Reason: otherwise one (1) team could stop the changes of all other teams.
   - An older version that does not load stops nothing. p2p-m does the same as a node: it refuses only this version, keeps it in both parts, and shows it in its health check (M19 in `records.md`, section 7.3). Reason: otherwise one (1) bad version blocks every change after a `take-over` or a new release.
3. Write the new files of the own part into `<data_folder>/parts/`.
4. Upload the new files of both parts, sixty-four (64) at the same time (section 8.3). Step 3 leaves out a file that is there with the right SHA-256. Step 4 leaves out only what section 8.3 allows.
5. Write the `.open` file of the log (`records.md`), and then `pending`.
6. PUT the root of the own part, with the condition of section 8.4.
7. PUT the root of the bundle, in the same way.
8. Replace `<data_folder>/root`. Rename `.open` to `.ready`. Delete `pending`. Then delete the files in `<data_folder>/parts/` that the new root does not name, that no early upload protects, and that no running request still reads. The save does not wait for such a request. A later save or `clean_storage` deletes what stays (section 8.7).
9. Answer all requests of this save.

- **The change counts from step 6 on.** A failure before that has changed nothing, and the answer is `not_ready`.
- **A `replace_all` uploads its parts before its turn.** The request itself cuts the entries, writes the parts of both places, puts those of the own part into `<data_folder>/parts/`, and uploads all of them as in section 8.3, sixty-four (64) at the same time. Only then does the request wait for a save. This is possible because these parts hold no count (section 7.2), so their names do not depend on the number of the save. Reason: the upload of a large data set then does not hold up the changes of other apps (SC-005).
- **Every file of an early upload is protected**, also one that p2p-m does not have to upload because the last root names it. The protection begins before p2p-m looks whether the file is there, and it ends when the save of its change has ended, or the request has failed. If two (2) requests need the same file, it stays protected until both have ended.
  - In this time, the file is on no waiting list of section 8.7. Neither step 8, nor the removal, nor the search deletes it, in both places and on the host.
  - After that, the file goes onto the waiting list of each place where neither the root nor `pending` names it. The next cleaning of the disk deletes it on the host.
  - If the DELETE of the same file is running, the early upload waits until it has ended. It then uploads the file like a new one. The same holds on the host: if a save or `clean_storage` is deleting the file there, the early upload waits, and then writes the file again.
- If an early upload fails, the answer is 503 `not_ready`, and nothing has changed.
- After step 7, the answer is a success, even if step 8 fails. p2p-m then is not ready until it can finish step 8.
- **A save takes the signing key one (1) time, at its beginning, and signs both roots with it** (`config.md`, section 7). Reason: the file with the key can change during the save, and the two (2) roots would then have signatures of different keys.
- **At most one (1) root for each second.** A save sends a root at least 1,000 ms after the storage answered the last PUT of the same object. Changes that arrive in the meantime go together into the next save. Reason: R2 allows one (1) write for each second to one object.

### 8.2 `pending`

`pending` is canonical JSON with three (3) fields:

| Field | Type | Meaning |
|---|---|---|
| `own` | text | The complete new root file of the own part, in standard base64 |
| `bundle` | text | The complete new root file of the bundle, in standard base64 |
| `before` | object with `own` and `bundle` | SHA-256 of the root file that p2p-m saw in the storage, or the text `missing` |

`pending` comes after the uploads. Whoever completes the save later only has to write two (2) roots. It has no signature of its own, because both roots inside have one.

The form of `pending` never changes, and only the roots inside have a `format`. Reason: a release would otherwise take the `pending` of a newer release for a damaged file. A `pending` that is there, but damaged, or longer than 3 MiB (3,145,728 bytes), counts as row 7 of section 8.5: a person decides. It also counts as damaged if the signature of its own part fits no key in `check_keys`, or if this own part does not name the SHA-256 and the size of its bundle. A reader does not check whether `pending` is canonical (section 2.3).

Example: the save after the one in section 3.4 removes `["acme","43"]`. Its number is `1766390400-4712`, its `saved_at` is `2026-12-22T09:05:00Z`, and the new mark has the time `1797930300`. 81,942 bytes, SHA-256 `2686e6db5da9b21e9c6d0014814035f8954adcb865b280b0ba970c665e1e0d8b`:

```
{"before":{"bundle":"36a64ffc963870db4f637a173b35171563e8fc0de3ee2adf92cec24da2aca6ef","own":"393243c7f175787562bb1730d1dc48dd1c480fd6d3a3f032434c6956ffdc40d7"},"bundle":"eyJwYXlsb2FkIjoiZXlKamIzVnVkQ0k2TkRjeE1p...OW54QWhsazZCQ2c9PSJ9XX0=","own":"eyJwYXlsb2FkIjoiZXlKaWRXNWtiR1VpT25zaWMy...QUhIZDJZSWFicUF3PT0ifV19"}
```

This save writes six (6) objects:

| Object | Place | Size | SHA-256 |
|---|---|---|---|
| part | own part | 128 | `a14269eb3571625df247de2a5cf4931f8aee9899f0ebe98d72407550080f0843` |
| shard 108 | own part | 1,769 | `fa0293786c156e14f60fd2337e5074172c009034e6c6e472b4958dd73d27c142` |
| root | own part | 30,825 | `b48bdbedc57f9672c06ece7b13918e9d5f60352d804be515c8bd668f2ecfd465` |
| part | bundle | 47 | `fe541f43c27008e8a1145b4a8a90c5c88bec16b3104d48f46739329c2cd1f42d` |
| shard 108 | bundle | 717 | `2a03ff59105df657098a6b2c703de380b40d61bddf2d840182e5c791a6fdb615` |
| root | bundle | 30,494 | `68ab72e8c29e7e4c6e4647553223681146976fd38c78f4339db4731edc9cba11` |

### 8.3 Upload of a file

This section holds for a save of `serve`, for an early upload, and for the host commands. "Ends the save" means for an early upload that the request ends, with the same answer.

PUT with `If-None-Match: *`, and a maximum of sixty (60) seconds for each request.

| Answer | Meaning | What p2p-m does |
|---|---|---|
| 200 | Written | Goes on |
| 412 | An object with this name is there | Reads it. If the SHA-256 is right, goes on. If not, writes it again with `If-Match` and the `ETag` that it just read |
| 429 | Too many requests | Waits one (1) second, and sends it again |
| 401, 403 | The key does not work | Ends the save with `not_ready` |
| 404 with the code `NoSuchKey`, after a PUT with `If-Match` | The object is gone | Sends the first PUT again |
| Every other answer, such as 400, 301, or 404 with another code | The storage refuses the request | Ends the save with `not_ready` |
| 409, 5xx, 201 to 299, timeout, no connection | Unclear | Waits, and sends it again. The four (4) pauses are 100, 200, 400, and 800 ms. A 412 is then handled as above, so this is safe |

After five (5) sends of one (1) file without success, the save ends with `not_ready`. Every PUT counts, also the one with `If-Match`. A read after 412 does not count. If this read fails or finds nothing, p2p-m sends the first PUT again.

**p2p-m leaves out an upload only if it knows that the file is in this place.** It looks at each of the two (2) places alone. It knows this in two (2) cases:

1. The last root of this place names the file.
2. An early upload brought the file to this place with success, and still protects it. While another request is still uploading the file, p2p-m does not count on that, and sends the file itself.

- A file that waits for deletion (section 8.7) is uploaded like a new one. Reason: the waiting list can hold a file whose upload failed, or that is already gone. If the file is there, the answer is 412, and this costs only requests.
- Example: only the own part names the file of a shared policy, so its first use in a lock uploads the file into the bundle.
- Section 8.8 has the exceptions for the host commands.

### 8.4 PUT of a root

This section holds for a save of `serve`, for `compare_state` when it goes on with a save, and for the host commands. Only the later tries at its end belong to `serve` alone.

- The condition is `If-Match` with the `ETag` from the last GET or PUT of this object. If the object was missing, it is `If-None-Match: *`.
- The timeout is five (5) seconds. The retries of the SDK are off (`aws.NopRetryer`).
- A save sends each root a maximum of three (3) times. Every send counts, also one that got 429. If the storage refuses a new key, and the client sends the request again with the last key that worked (`config.md`, section 7), both together are one (1) send.
- **"Refused" applies only if no send of this root ever had an unclear answer.** After one (1) unclear answer (409, 5xx, 201 to 299, 200 without an `ETag`, timeout, broken connection), every end without success is the case "unclear". Reason: the first PUT can still arrive after a later one got 403.

| Answer | Meaning | What the save does |
|---|---|---|
| 200 with an `ETag` | Saved | Keeps the new `ETag`, and goes on |
| 400, 401, 403, 404 with another code, and every other answer that this table does not name, such as 301 | Refused. Nothing was written | Case "refused" |
| 429 | Refused. R2 got two (2) writes in one second | Waits one (1) second, and sends it again. After the third send: case "refused" |
| 412 | The condition is wrong, or an earlier send of the same bytes arrived after all | Reads the root |
| 404 with the code `NoSuchKey` | S3: the root is gone | Reads the root |
| 409 | Someone else writes at the same time | Reads the root |
| 5xx, 201 to 299, 200 without an `ETag`, timeout, broken connection | Unclear | Reads the root |

After "reads the root":

| It finds | What the save does |
|---|---|
| Its own new bytes | Saved. Goes on |
| The bytes that `before` names | Sends **the same bytes with the same condition** again |
| The bytes that `before` names, after the third send | Case "unclear" |
| Anything else, or no object | Someone else changed the storage. Case "refused", or "unclear" after a send with an unclear answer |
| The read fails | Case "unclear" |

Reason for the second row: a PUT with a timeout can still arrive later. If the old bytes are there, this proves nothing. The same bytes with the same condition are safe, because only one (1) of the two sends can win.

| Case | At the root of the own part | At the root of the bundle |
|---|---|---|
| Refused | Deletes `pending`, syncs the folder, and then deletes the `.open` file. The answer is 503 `not_ready`. Nothing changed | `pending` stays. The answer is 504 `outcome_unknown` |
| Unclear | `pending` stays. The answer is 504 `outcome_unknown` | `pending` stays. The answer is 504 `outcome_unknown` |

**After a save that changed nothing, a comparison is due at once** (section 8.5). Every request that arrives before its end waits for it, as section 8.5 says for a silent scheduler. A change that already waits for its turn gets `not_ready` at once. If both sides are the same, p2p-m works again. If the storage was the reason, the text M21 (`records.md`, section 7.3) stays until a save succeeds. Reason: a comparison only reads, so it cannot see that the storage refuses to write.

**Nobody has to make a change for this.** While M21 is there, `compare_state` saves the state again under the next number, without a change, as in section 8.9. It does this after each comparison that found both sides the same, but not after the one that is due at once behind a failed save. So the health check is right again as soon as p2p-m reaches the storage after an outage. If the storage still refuses to write, the next try comes after the next `compare_interval`.

**If a save that changed nothing cannot take its `pending` back**, because it cannot delete it or put the old one back, this is the case "unclear". The `.open` file then stays, and the error is always `ErrOutcomeUnknown`.

The code of p2p-m has these errors for all other ends (`installation.Host`). The first row that fits counts:

| End | Error |
|---|---|
| Case "refused" at the root of the own part, because the read found another root or no object. Also if a comparison before step 6 finds this | `ErrStorageChanged` |
| The disk of the host is full before step 6 | `ErrDiskFull` |
| Every other "refused" at the root of the own part, and every other end before step 6 | `ErrNotSaved` |
| The read of the root of the bundle found another root or no object | `ErrBundleChanged` |
| Both roots are saved, also if step 8 fails | no error. If `pending` is still there, the next comparison gives row 6 of section 8.5 |
| Everything else after the first send of step 6 | `ErrOutcomeUnknown` |

**If `pending` stays after a save ended, p2p-m refuses every request with `not_ready`.** During a running save it answers other requests from the old state. `compare_state` tries to finish the save again after 1, 2, 4, 8, 16, and 32 seconds, and then after each `compare_interval`. Each of the first six waits begins when the try before it ended. The first one begins when the save ended, or the try at the start of p2p-m. The scheduler calls the command every second, and the command decides whether a try is due. In such a later try, "refused" counts as "unclear", because nobody knows how the sends before it ended. p2p-m thus never drops a `pending` after an unclear send. Only a person can replace it, with `take-over` or `put-back`.

### 8.5 Comparison

p2p-m reads both roots with GET and `If-None-Match`. An answer 304 means the bytes of the last read. After a comparison whose result is none of the rows 1, 4, 5, and 6 below, the next one reads both roots without the condition. Reason: a root can arrive damaged one (1) time, and p2p-m would otherwise refuse every request until someone restarts it. p2p-m compares in the first call of `compare_state` after its start, after each `compare_interval`, before each save, and before each batch of deletions (FR-056).

The command `compare_state` makes the regular comparison. The scheduler calls it every second (FR-065). A comparison is due when `compare_interval` has passed since `compare_state` began its last one, when a try of section 8.4 or a look after row 8 is due, or when a save changed nothing (section 8.4). After the start of p2p-m, the first call is due at once. The comparisons of a save and of `clean_storage` do not count. Reason: `clean_storage` compares every minute, so a regular comparison could otherwise never become due. But only the regular one goes on with a save in `pending`.

| Request | Timeout |
|---|---|
| GET of a root, in p2p-m and on a node (section 9.1). PUT of a root. DELETE | five (5) seconds |
| GET or PUT of another file. Each page of a list | sixty (60) seconds |

The timeout of a list counts for each page alone, not for the complete list. A timeout of a GET counts as "cannot be read". The text below row 10 says when p2p-m looks again, and section 9.1 says it for a node.

**A silent scheduler does not stop the comparisons.** If no call of `compare_state` came for more than two (2) times `compare_interval`, if there was no comparison since the start, or if a save changed nothing and no comparison began since then, the next request to the public port first makes this comparison, in the same way as a call of `compare_state`. Every call counts, also one that ends at once because another call works. Reason: a comparison can wait for the end of a long save, and this does not mean that the scheduler stopped.

- Every request to the public port that arrives before this comparison has ended waits for it too. The request that makes the comparison waits until it ends. Each of the others waits for a maximum of five (5) seconds. This is the timeout of one (1) GET of a root.
- If the scheduler calls again after such a silence, its call makes this comparison, and the requests wait for it in the same way.
- p2p-m then answers by the result. If one of the others has no result after this time, the answer is 503 `not_ready`. The comparison goes on to its end.
- It counts as the last comparison of `compare_state`.
- `GET /health` does not begin this comparison, and does not wait for it.
- Reason: without this rule, a p2p-m without a scheduler would answer reads from an old state for ever (FR-056).

**A comparison never runs during a save.** `compare_state` waits for its turn. A save and a batch of deletions compare in their own turn. Reason: in the middle of a running save, the rows 4 to 6 would begin the same save again. Only `compare_state` and the host command `master-key` go on with a save in these three (3) rows.

- S is the root of the own part in the storage, and B is the root of the bundle there.
- C is `<data_folder>/root`, and P is `pending`.
- "Equal" means that the SHA-256 of the complete files is equal.

| # | `pending` | S | B | Result |
|---|---|---|---|---|
| 1 | no | equal to C, with a right signature | equal to `bundle` in the payload of C | **Same.** p2p-m works |
| 2 | no | equal to C | anything else, or missing | A person decides |
| 3 | no | other, missing, or wrong signature, except row 9 | any | A person decides |
| 4 | yes | equal to `before.own` | equal to `before.bundle` | Go on with step 6 |
| 5 | yes | equal to P.own | equal to `before.bundle` | Go on with step 7 |
| 6 | yes | equal to P.own | equal to P.bundle | Go on with step 8 |
| 7 | yes | anything else | anything else | A person decides |
| 8 | any | S or B cannot be read | | Refuse every request, and look again soon |
| 9 | no | missing, and C too | missing | There is no installation yet. A person runs `init` |
| 10 | any | S, C, or a root in P has a right signature and a higher `format` than this release knows | any | **Newer format.** Refuse every request until someone updates p2p-m |

**Row 10 wins over the rows 1 to 7.** Example: S and C are equal, and both have format 3. p2p-m cannot read them, so this is not "same", and p2p-m also deletes nothing. No command helps here (section 11).

**Row 10 does not look at the format of B.** If only the bundle in the storage has a right signature and a higher `format`, `serve` follows the other rows, but every host command refuses (section 11).

**Row 3 wins over row 1.** S and C can be equal, and have a signature that fits no key in `check_keys` any more. Someone then changed `check_keys`.

**If p2p-m cannot read C or `pending` from its disk**, it compares nothing, refuses every request, and has the text M8 (`records.md`, section 7.3). It looks again as in row 8.

**After row 8, p2p-m looks again soon.** `compare_state` compares again after 1, 2, 4, 8, 16, and 32 seconds, and then after each `compare_interval`, in the same way as for a save in `pending` (section 8.4). This also counts if a save or `clean_storage` made the comparison. Reason: one (1) request to a storage can fail while the storage works. p2p-m would otherwise refuse every request for up to one `compare_interval`.

"Missing" counts as equal to a `before` of `missing`. Only 404 with the code `NoSuchKey` is "missing". "A person decides" means that p2p-m refuses every request until someone runs `take-over` or `put-back`.

If the copy on the host lacks a file that C names, or if its SHA-256 is wrong, p2p-m reads it from the own part in the storage. No person has to decide this, because the name proves the content.

### 8.6 Where a save can stop

| It stopped | Found at the next start | What happens | The change |
|---|---|---|---|
| In steps 1 to 4, or during an early upload | No `pending`. New files that no root names | Row 1. The search of section 8.7 finds the files in the storage, and `clean_storage` deletes them. p2p-m deletes those on the host after its first comparison | Never happened. Nobody got an answer |
| In step 5, before `pending` | The same, and an `.open` file | Row 1. p2p-m deletes the `.open` file in its first comparison | Never happened |
| After `pending`, before step 6 reached the storage | S and B as in `before` | Row 4. Steps 6 to 8 | Completed |
| After step 6 | S new, B old | Row 5. Steps 7 and 8 | Completed |
| After step 7 | S and B new | Row 6. Step 8 | Completed |
| In step 8, after the new `root` | C and P.own are equal | Row 6. Step 8 again, which changes nothing two (2) times | Completed |
| In step 8, after `pending` was deleted | Files on the host that no root names | Row 1. p2p-m deletes them | Completed |
| At any step, and then someone else wrote a root | S or B fits no row | Row 7 | A person decides |
| At any step, and the disk of the host is lost | Nothing on the host | `take-over` | Completed if step 6 was done |

A node sees the change only after step 7, and then completely (FR-050).

### 8.7 Removal of files

**In `serve`, only the command `clean_storage` deletes files from the storage, in its turn, and in batches.** The scheduler calls it every minute (FR-065). It compares (section 8.5) before each batch. If the result is not "same", it deletes nothing, neither in the storage nor on the host, and the call ends.

- **Only this result counts.** "Same" means row 1 of section 8.5. p2p-m can be not ready although this row is true, because it cannot write to its data folder (M8 in `records.md`, section 7.3). `clean_storage` then deletes all the same, and after it tries to write again. Reason: a full disk makes p2p-m not ready, and only the cleaning of the disk makes room again.
- **A batch has a maximum of 256 files**, in both places together, sixty-four (64) at the same time. With 20 ms for each request, a batch takes about 0.1 seconds.
- A call goes on until no file is due. It gives its turn back after each batch, and asks for it again. A change thus never waits for more than one (1) batch, and deletions go on also under constant changes.
- Each call gets the turn at least one (1) time, also if no file is due, because it also cleans the disk of the host (below).
- When p2p-m stops, a call begins no further batch and no further page of a list.

**Waiting list**

- **Each of the two (2) places has its own list.** A file waits in a place if the root of this place no longer names it, and `clean_storage` deletes it only there. Example: after a `replace_all`, a part has the same name in both places. A `put` with the same value then gives the own part a new file, but the bundle still names the old one.
- A file that the old root names and the new root does not name waits from the moment of step 7. So does a file of a save that changed nothing, because it ended before step 6 or in the case "refused" at the first root (section 8.4). The lists are only in memory.
- `clean_storage` deletes a file ten (10) minutes after this moment or later. The file is thus gone after about eleven (11) minutes, and always within one (1) hour (FR-037).
- Reason for ten minutes: a node that just read the old root can finish its downloads.
- If a save or an early upload needs a waiting file again, the file leaves the list before its upload begins. The upload then follows section 8.3 like that of a new file. Reason: a file on the list can be missing in the storage, because its upload failed, or because an old list of the search put it back after its DELETE.
- Directly before each DELETE, `clean_storage` looks whether the root of this place names the file, or an early upload protects it. If so, the file leaves the list, and stays. Reason: the protection of a file can end while a running save already counts on this file.
- A file leaves the list directly before its DELETE is sent. If a later root names it, the save uploads it like a new file (section 8.3). Reason: after a DELETE, nobody knows whether the file is still there.
- A DELETE with a clear refusal (401, 403, 429) puts the file back onto the list, one (1) minute later.
- After a DELETE with an unclear answer (5xx, timeout, broken connection), `clean_storage` looks at this file in its turn, every minute for ten (10) minutes. If the root of this place names the file and it is missing, it uploads the file again. If after these ten minutes neither this root names the file nor an early upload protects it, the file goes back onto the list, and `clean_storage` sends the DELETE again.
- **A file keeps the time when it began to wait**, also if a DELETE failed, or if the search finds it again. It loses this time only if a DELETE had a success, or if it is needed again. If it is more than one (1) hour old, p2p-m shows M10 of `records.md`, section 7.3. The health check finds this itself, from the state in memory. It does not depend on a call of `clean_storage`.

**Search**

- In its first call after the start of p2p-m, and then every thirty (30) minutes, `clean_storage` lists all objects under `<folder>/parts/` and `<folder>/probe/` in both places. The names in a list can come in any order. The list needs no turn, so saves go on. A call first deletes the files that are due, and then makes the search. If a page of the list fails, or if the list of one place takes more than five (5) minutes, the search changes nothing, and the next call makes it again.
- In its turn, `clean_storage` then compares the names in each place with the root of the same place at that moment, with the new root for this place in `pending`, and with the files of early uploads (section 8.1). It never compares a place with the root of the other place. Reason: files of the own part must never get into the bundle (FR-049).
  - An object that none of these names goes onto the waiting list of this place now. This finds files of a save that a crash stopped.
  - A file that one of these two roots names, and that is not in the list of the search or has another size there, is uploaded again into this place as in section 8.3. The first case of section 8.3 does not count here. An early upload sends its own files itself. p2p-m has or can make its bytes. If a save uploaded the file after the list began, the answer is 412 and the content is right, so this costs only requests.
  - If the upload of one file fails, the other files and the other place are repaired all the same. The next call then makes the search again. One (1) exception exists: if the storage refuses an upload, or five (5) sends of a file fail, this place gets no further file in this call.

**Disk of the host, and pauses**

- The disk of the host is cleaned in step 8, after the first comparison since the start, after every save that ended without a `pending`, and in each call of `clean_storage`. p2p-m then deletes the files in `<data_folder>/parts/` that `<data_folder>/root` does not name and that no early upload protects. It does so only without a `pending`, and only if it can read `<data_folder>/root`. Reason: the files of a failed save or of a refused `replace_all` can keep the disk full. Only the files of requests that began on the old state stay longer, because p2p-m reads entries from the disk part by part. New requests see only the new state.
- While p2p-m is stopped, or while nothing calls `clean_storage`, nothing is deleted from the storage. After the start of p2p-m, the lists are empty, and the hour begins with the first search.

### 8.8 `init`, `take-over`, and `put-back`

`commands.md` owns the words and the questions. All of them use the steps 3 to 8 of section 8.1. Only these points differ:

| | `init` | `take-over` | `put-back` |
|---|---|---|---|
| Kept state | empty: 256 empty shards | own part in the storage | copy on the host |
| Before it begins | Both roots are missing | Checks the signature and every file of the own part. Copies them to the host | Checks the signature and every file of the copy |
| `before` | `missing`, `missing` | what it read in both places | what it read in both places |
| Number | section 7.1 | section 7.1 | section 7.1 |
| `next_version` of every lock | - | plus 100 if any known number is higher than the kept one, or if both own parts have the same number, but not the same content | the same |
| Upload | all files | all files of the bundle, and every file of the own part that is not one of the files it just checked. Example: the new shards after plus 100 | all files of both parts |

- The sections 8.3 and 8.4 hold here too. In this table, "all files" goes through section 8.3 for every file, not only for new ones. A wrong file under a right name is thus replaced.
- **Comparison before step 3:** `init` compares as in section 8.5, and goes on only after row 9. If a root is there now, it ends with `ErrStorageChanged`. `take-over` and `put-back` do not compare again. The conditions of the steps 6 and 7 have the ETags that the person saw.
- A host command makes no later try. If it ends with `pending` in place, `serve` completes the save in its first comparison.
- The bundle in the storage is never a source. Both commands make it again from the own part.
- `take-over` and `put-back` cannot replace a root in the storage that is longer than 1 MiB, because p2p-m does not read all of it and so has no SHA-256 for `before`. A person deletes this object by hand, and runs the command again.
- The known numbers are: each own part and the bundle in the storage if its signature is right, `pending`, and the number that the person gives.

Example: the kept state is `1766390400-4698`, a node shows `1766390400-4712`, and the time is 1797931200. The new number is `1797931200-4699`. A lock with `"highest_version":2,"next_version":3` gets `"highest_version":2,"next_version":103`.

### 8.9 New signing key

If the signature of at least one (1) of the two roots does not belong to the present signing key, p2p-m makes a save without a change. It looks at the signatures of both roots at each call of `compare_state`, also if no comparison is due.

`compare_state` makes this save only while p2p-m is ready. As every save, it first compares (step 1 of section 8.1), and goes on only after the result "same". Only the two (2) roots are new: the count is one (1) higher, and the new key signs them. All shards keep their names.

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

- **First a release reads the new format. Only the next one writes it.** p2p-m 1.2 then keeps nodes with 1.1 up to date, and p2p-m 1.1 can take over what 1.2 saved.
- **No release stops reading an old format.** Reason: a node that was cut off for a long time still has a bundle in an old format, also after several releases.
- A new release of p2p-m writes its format with its first save. It then makes every file again whose form is different. The cut-off, the numbers, and the content stay.
- If a team goes back from 1.2 to 1.1, p2p-m 1.1 reads format 2 and writes format 1 again. A new field therefore needs a default that means "as before".
- `v1` in `payloadType` changes only if the envelope or the shape of a root changes so much that a reader cannot find `format`.

| A reader finds | It does |
|---|---|
| A node: a right signature and a higher `format` than it knows | It keeps its bundle, and is degraded. It says that p2p-d needs a new release |
| p2p-m: the same in its own part, on its host, or in `pending` | It refuses every request (row 10 of section 8.5). Its health check says to update p2p-m (M7a in `records.md`, section 7.3), and names no command. `init`, `take-over`, `put-back`, and `master-key` refuse too, also if only one (1) of the two sides, or only the bundle in the storage, has the newer format. The new release then goes on without help |

## 12. Sizes

A program built these states with the forms above. It is a calculation of bytes, not a measurement of a running node. MB is 1,000,000 bytes.

**Contents:** 10,000 apps. 10,000 locks with two (2) versions each. Each version has its own policy of 2,000 bytes, and 20 entries with about 1 KB. Each lock has three (3) associations.

| | Bundle | Own part |
|---|---|---|
| Root file | 31,514 bytes | 31,909 bytes |
| Shard, average | 38,419 bytes | 89,127 bytes |
| Shard, largest | 55,481 bytes | 124,242 bytes |
| Files | 40,626 | 40,626 |
| All bytes | 68.9 MB | 81.9 MB |

The root has the same size with any number of locks, because it always has 256 shards.

**With the lock of SC-011** (three (3) versions with 100,000 entries each):

| | Bundle | Own part |
|---|---|---|
| Largest shard | 89,741 bytes | 177,898 bytes |
| Files | 40,934 | 40,934 |
| All bytes | 84.3 MB | 97.4 MB |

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
| Make the bundle from the own part two (2) times | The same bytes |
| Stop p2p-m before and after each write of section 8.1, and start again | The row of section 8.6. No acknowledged change is lost, and no change is there by half |
| Several changes wait, and the client of the leading request goes away during the save | The save ends as usual, and every other request gets its result. The next waiting request leads the next save |
| The first waiting request ends while `clean_storage` has the turn, and others wait | Its change never happened. The next waiting request leads |
| A panic of the leader, before `pending` and after it | The other requests get `not_ready` before it, and `outcome_unknown` after it. The next save or the next comparison gets the turn |
| Changes arrive all the time, and more than 256 files are due | No change waits for more than one (1) batch, and the files go |
| A comparison of `compare_state` becomes due during a save | It does not begin before the save has ended |
| No call at the local port for longer than two (2) times `compare_interval`. Another p2p-m changed the storage. Then `GET /v1/apps` | 503 `not_ready` |
| `clean_storage` compares shortly before each regular comparison, or saves follow each other all the time | `compare_state` still compares after each `compare_interval` |
| Each answer in sections 8.3 and 8.4, also a 500 after the storage did save | The rows of these tables. Never two (2) different roots with one (1) number |
| A PUT that times out, and arrives after the read showed the old root | The save ends with the same root |
| A PUT of the first root that times out, and then 403 for each later send | `pending` stays, and the answer is `outcome_unknown` |
| A PUT of a part that gets 503 five (5) times, for a save of `serve`, an early upload, and a host command | No sixth send. `not_ready`, and nothing changed |
| A part with 5,000 marks, a part with 300 KiB of marks, and one (1) mark with a key of 300 KiB | At most 4,096 marks and 262,144 bytes stay, those with the highest counts. `forgotten` is the highest dropped count, and an older revision for a dropped key is `outdated` |
| An early upload that takes eleven (11) minutes while other apps save, and the search runs. The test calls `registry.Stage` directly, because a request ends after five (5) minutes (`config.md`, section 10) | No file of it is deleted. The other saves do not wait for it |
| An early upload of a file whose DELETE is running, in the storage and on the host | The file is there after both |
| A save whose file X fails five (5) times, and then the same change again | X is in each place whose root names it |
| Entries A become B, and nine (9) minutes later A again, with an upload that goes past the tenth minute | All files of A are there |
| The first use of a shared policy in a lock | Its file and its contract are in the bundle before the root |
| A `replace_all`, and then a `put` with the same value. Eleven (11) minutes later | The old part is gone from the own part, and is still in the bundle |
| A search while both places have all their files | No file of the own part gets into the bundle |
| Both examples for marks in section 6.5, and then a `put` for `b` and for `c` with a revision from before their removals | `outdated` |
| Both roots are saved, and then the disk of the host fails | The answer is a success. p2p-m is not ready until it completes step 8 |
| An early upload that fills the disk of the host and fails | The disk has room again after the next cleaning, and p2p-m is ready without a restart |
| An early upload that fails, or whose change is refused | The files are gone within one (1) hour, in both places and on the host |
| A save that fails because the disk of the host is full | The disk has only the files of the old root afterwards |
| Two (2) copies of p2p-m that save at the same time | One (1) wins. The other one refuses every request |
| An older root of the bundle under the present own part | p2p-m is not ready |
| S and C are equal, and both have a right signature and a higher `format`. Then only S, only C, and only `pending` have it | Row 10 each time. p2p-m deletes nothing, and each host command ends with 4 |
| A stored version that does not load, and then a change to another lock. Then a publication of a version that does not load | The change is saved, and p2p-m is degraded with M19. The publication is not saved |
| A node with each mistake of section 9.2, also `DATA` with one (1) name less and one (1) name more than the contract | It refuses the bundle or only the version, as the list says |
| A deleted version, one (1) hour later | Its policy and entries are nowhere, except for an equal file (SC-012) |
| A node with a saved bundle starts, and the storage has a newer one, and then an older one | It downloads only what changed, and reads the rest from its disk. It refuses the older one |
| A standalone node whose save failed, and then a load at the same moment as the next try of `pull_bundle` | The disk has the bundle of the load |
| A standalone node on a full disk, two (2) loads, and a restart | No number is there two (2) times for other content |
