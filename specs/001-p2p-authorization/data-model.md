# Data model

This document lists every entity of p2p with its fields, types, limits, relationships, and state transitions. It decides very little itself. It says where the one source of each rule is.

## 1. How to read this document

**Source wins.** The column "Rule" is a short form. If it differs from the place in the column "Source", the source is right. The API files win over every other source.

| Short form in "Source" | Document |
|---|---|
| M and a name, such as M `NewApp` | The schema or operation in `contracts/p2p-m.openapi.yml` |
| D and a name, such as D `Bundle` | The schema or operation in `contracts/p2p-d.openapi.yml` |
| storage | `storage-format.md` |
| policy | `policy-file.md` |
| credentials, records, config, commands | `credentials.md`, `records.md`, `config.md`, `commands.md` |
| **here** | This document is the only source. Section 27 lists all of these rules |

**Names.**

- A constrained field has the name `Entity.field`, such as `App.name`. Tasks and tests cite it in exactly this form.
- The field has the name that it has in `storage-format.md`, also if the API uses another one. The column "Rule" then names the other one.
- `Place.endpoint` and the other fields of `Place` belong to each setting that names a place in the storage.
- A setting inside the group `limits` has the prefix `limits_`. Example: `limits.decision_time` in `p2p-d.yml` is `NodeSettings.limits_decision_time`.
- "Computed" means that p2p never stores the field. "Memory" means that a restart loses it.
- A word such as `check_failed` or `over_limit` is the short name of a cause. For each operation, `x-causes` in the API files gives each state (HTTP status and case) its name. Several states can have the same name. A refusal does not have this word. It has `message` and `state`, and a program decides from `state`. In the health check, `not_ready` is a value of `status`.
- `pull_bundle` (function `0004` in the state code) and `send_records` (`0005`) are the commands behind the local port of p2p-d. `compare_state` (`000q`), `clean_storage` (`000r`), and `send_log` (`000s`) are those behind the local port of p2p-m. A scheduler calls them (FR-065). The API files do not have them (commands 1.8).

**Words for types.**

| Type | Meaning | Example |
|---|---|---|
| text | Valid UTF-8. A length counts Unicode characters (code points), not bytes, except if the rule says bytes | `Billing page` has 12 |
| number | A whole number from 0 to 9,007,199,254,740,991, except if the rule says something else | `4711` |
| time | UTC with whole seconds in the storage, and with three (3) digits after the second in records | `2026-12-22T09:00:00Z`, `2026-12-22T09:05:00.123Z` |
| digest | SHA-256 as 64 small hex characters | `0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150` |
| reference | An object with the digest of a file and its size in bytes | `{"sha256":"0186...a150","size":217}` |
| ID | A prefix and small letters or digits. See `App.app` | `lock_b7x4t1n8` |

An optional field without a value is left out. It is never null and never empty (storage 2.2).

## 2. Relationships

| From | To | How many | What holds the link |
|---|---|---|---|
| App | Secret | exactly 1, for the life of the app | four (4) digests in the app |
| App | Lock | 0 to many on both sides | Association |
| App | Shared policy | 0 to many. A shared policy has 0 or 1 app | `SharedPolicy.app` |
| Lock | Version | 0 to many. A version has exactly 1 lock | `Lock.versions` |
| Lock | Current version | 0 or 1 | `Lock.current_version` |
| Version | Policy file | exactly 1. A file can have many versions | `Version.file` |
| Version | Contract | exactly 1. A contract can have many versions | `Version.contract` |
| Version | Data set | exactly one (1) for each name in its contract | `Version.data` |
| Data set | Entry | 0 to many | `DataSet.parts` |
| Data set name in a lock | Revision | exactly 1 at a time, for all versions of the lock | `Lock.data_sets` |
| Version | Shared policy or built-in policy | 0 or 1. It is only a note about the origin, never a pointer to the content | `Version.shared_policy`, `Version.built_in` |
| Shared policy | Policy file and contract | exactly 1 of each | `SharedPolicy.file`, `SharedPolicy.contract` |
| Installation | Root | exactly 2, one for the own part and one for the bundle | `Root.installation` |
| Root | Shard | exactly 256 | `Root.shards` |
| Shard | App, lock, shared policy | 0 to many | the SHA-256 of the ID |
| Node | Snapshot | 0 or 1 at a time | memory |

**A version points to the content, never to the shared policy.** It holds the SHA-256 of the policy file. The API speaks of a copy, because the lock behaves as if it had one. Many locks that use one (1) shared policy thus name one (1) file, and the deletion of the shared policy changes none of them (FR-060, FR-063).

**What a deletion takes along**

| Deleted | Goes too | Stays |
|---|---|---|
| App | its digests, its associations with their requests, its shared policies (FR-044) | locks that it owned, their versions and data, and its ID in `Version.shared_by` |
| Lock | its versions, its data, all its associations and requests (FR-031) | shared policies |
| Version | its data (FR-037) | `Lock.highest_version`, `Lock.next_version`, the counts of data sets that another version still has |
| Shared policy | nothing | every version that came from it (FR-060) |
| Association | its request | what the app changed before (FR-033) |

Each deletion is one (1) save. A file goes from the storage within one (1) hour after the last root that named it (FR-037). It stays while any root names the same bytes.

In all tables, "gone for ever" has one (1) exception. After someone takes over a backup, everything from the time of the backup is back, also deleted apps with their secrets. The person then deletes them again (credentials 6).

## 3. App (`App`)

A registered program. It exists in the own part and, with fewer fields, in the bundle.

| Field | Type | Rule | Source |
|---|---|---|---|
| `App.app` | ID | `^app_[a-z0-9]+$`. p2p makes `app_` and 26 characters in the form of `records.md`, section 1.1, such as `app_01maefycpv7q2m9x4t6b8n1c3d`. Every reader accepts the pattern, not only this length. An ID never comes back | M `AppId`. Length: **here** (FR-028) |
| `App.name` | text | 1 to 200 characters. Never changes. Two apps can have the same name | M `NewApp` (FR-028) |
| `App.metadata` | object of texts | A maximum of 50 pairs, and of 16 KiB (16,384 bytes) for all keys and texts together, in UTF-8. Reason: p2p-m keeps them in memory, and `create_app` needs no credential. Key and text have 1 to 500 characters each. One request changes one (1) pair, and an empty text removes it | M `Metadata`, M `PairValue` (FR-028) |
| `App.secret_digest` | digest | Own part only. SHA-256 of the complete secret | credentials 3 (FR-028) |
| `App.app_pass_digest` | digest | Own part, and in the bundle as `pass_digest`. Two (2) apps never have the same one | credentials 3, storage 4 (FR-014, FR-019) |
| `App.data_pass_digest` | digest | Own part only | credentials 3 (FR-041) |
| `App.publish_pass_digest` | digest | Own part only | credentials 3 (FR-062) |
| `App.lock_count` | number | Computed. Locks where the app has `owner`. The limit is `ManageSettings.limits_locks_per_app` | FR-030 |
| `App.lock_space` | number of bytes | Computed. The sum of `Lock.space` over these locks. The limit is `ManageSettings.limits_lock_space_per_app` | FR-030. How to count: **here** |
| `App.shared_policy_count` | number | Computed. The limit is `ManageSettings.limits_shared_policies_per_app` | FR-030 |
| `App.shared_policy_space` | number of bytes | Computed. The sum of `SharedPolicy.space` over its shared policies. The limit is `ManageSettings.limits_shared_policy_space_per_app` | FR-030. How to count: **here** |

The number of apps has the limit `ManageSettings.limits_apps`.

**Transitions**

| State | Event | New state | Guard |
|---|---|---|---|
| does not exist | `create_app` | works | below the limit on apps |
| works | `update_app` | works, with another pair | the app itself or the master key. A new key needs fewer than 50 pairs |
| works | `delete_app` | gone for ever | the app itself or the master key |

No app is ever blocked, renamed, or brought back.

## 4. Secret and passes (`Secret`)

One (1) secret for each app, for its whole life (FR-044). The three (3) passes are derived from it, so they are not entities with a life of their own.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Secret.text` | text | `p2p_as_` and 43 characters base64url of 32 random bytes. Shown one (1) time, never stored | credentials 1 and 2 (FR-028) |
| `Secret.app_pass` | text | `p2p_ap_` and 43 characters. HKDF with the info `p2p app pass v1`. Only a node accepts it, only for questions | credentials 2 and 5 (FR-017) |
| `Secret.data_pass` | text | `p2p_dp_` and 43 characters. Info `p2p data pass v1`. Only p2p-m accepts it, for six (6) operations | credentials 2 and 5 (FR-041) |
| `Secret.publish_pass` | text | `p2p_pp_` and 43 characters. Info `p2p publish pass v1`. Only p2p-m accepts it, only for `publish_policy` | credentials 2 and 5 (FR-062) |

Vectors for tests: `credentials.md`, section 11.

**Transitions**

| State | Event | New state |
|---|---|---|
| does not exist | `create_app` | works. All three (3) passes work too, before anyone makes them |
| works | `delete_app` | p2p-m refuses the secret and its passes from this save on. A node refuses the app pass when it uses the bundle of this save or a later one |

Nothing else ends or replaces a secret, also not the master key (FR-046).

## 5. Lock (`Lock`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `Lock.lock` | ID | `^lock_[a-z0-9]+$`. Made as `App.app`, with the prefix `lock_`. Never comes back | M `LockId`. Length: **here** (FR-028) |
| `Lock.name` | text | 1 to 200 characters. Never changes. Own part only | M `NewLock` (FR-032) |
| `Lock.description` | text | 1 to 4,000 characters. Never changes. Own part only | M `NewLock` (FR-032) |
| `Lock.metadata` | object of texts | As `App.metadata`. Own part only | M `Metadata` (FR-028) |
| `Lock.access` | list of associations | Own part only. Sorted by app. Each app is there one (1) time. An app with `none` and without a request is not in the list | storage 6.3 (FR-033) |
| `Lock.versions` | list of versions | Sorted by number. Each number is there one (1) time | storage 2.2 |
| `Lock.current_version` | number, optional | See section 6 | storage 6.2 (FR-064) |
| `Lock.highest_version` | number | The highest number that the lock ever had, or 0. It never gets smaller. In a loaded document it can be missing or too low. The node then takes the highest number in `versions` | storage 6.2 and 10, D `Bundle` (FR-002, FR-035) |
| `Lock.next_version` | number, 1 or more | Own part only. Always higher than `Lock.highest_version`. `take-over` and `put-back` can add 100 | storage 6.2, commands 3.6 (FR-035, FR-056) |
| `Lock.data_sets` | object: name to count | Own part only. One (1) name for each data set in any version. The value is the count of the last save that changed it in any version | storage 6.2 and 7.2 (FR-040) |
| `Lock.status` | text | Computed. `policy_required`, `data_required`, or `ready`, see below | M `LockSummary` (FR-031) |
| `Lock.space` | number of bytes | Computed. For each of its versions: `Version.space`, plus the length of `Version.description` in bytes of UTF-8. If the lock has no owner, its own limit is `ManageSettings.limits_lock_space_per_app` | FR-030. How to count: **here** |

"Owner" means an app whose access to the lock is `owner`. A lock has 0 to many.

**Newest version** means the highest number that is still in `Lock.versions`. It can be lower than `Lock.highest_version`. Example: after the deletion of version 3, version 2 is the newest one, and the next publication gets 4.

**Status.** p2p-m computes it for every answer. The first row that fits counts.

| # | Statement | Status |
|---|---|---|
| 1 | `Lock.versions` is empty | `policy_required` |
| 2 | In at least one (1) version, every data set of the contract is filled. A version with the contract `{}` always fits | `ready` |
| 3 | everything else | `data_required` |

**Transitions of the status**

| Status | Event | New status |
|---|---|---|
| none | `create_lock` | `policy_required` |
| `policy_required` | the first publication, contract `{}` | `ready` |
| `policy_required` | the first publication, any other contract | `data_required` |
| `data_required` | `replace_all` fills the last unfilled data set of a version | `ready` |
| `data_required` | a publication with the contract `{}`, or with all its data sets copied | `ready` |
| `ready` | any publication | `ready` |
| `ready` | the deletion of the only version that fits row 2, and others are left | `data_required` |
| any | the deletion of the only version | `policy_required` |
| any | `delete_lock` | gone for ever, whatever version is current |

**Transitions of the owners**

| Owners | Event | Owners after it |
|---|---|---|
| lock does not exist | `create_lock` by an app | this app |
| lock does not exist | `create_lock` with the master key | none |
| any | an owner or the master key gives `owner` (section 13) | one (1) more |
| one or more | the access of an owner is lowered or ended, or its app is deleted | one (1) less. With none left, only the master key can manage the lock, and it continues to decide |

## 6. Current version (`CurrentVersion`)

A pointer of the lock to one (1) of its versions, for apps that ask for `current` (FR-064). It is stored as `Lock.current_version`. `PUT /v1/locks/{lock}/version` (M `set_current_version`) is the only way to change it.

| Field | Type | Rule | Source |
|---|---|---|---|
| `CurrentVersion.version` | number, or none | In p2p-m, it names a version in `Lock.versions` whose data sets are all filled. In a loaded document, it only has to be in `versions` | M `VersionSwitch`, D `Bundle`, storage 9.2 (FR-064) |

`null` in the API means "none". In the storage, the field is then missing.

**Transitions**

| Current | Event | Current after it | Case |
|---|---|---|---|
| none or A | switch to B, all data sets of B are filled | B | `000p-200-01` |
| A | switch to A | A. Nothing changes | `000p-200-02` |
| none | switch to `null` | none. Nothing changes | `000p-200-02` |
| A | switch to `null` | none | `000p-200-03` |
| any | switch to a version with an unfilled data set | no change | `000p-409-08` |
| A | deletion of version A | no change | `000g-409-08` |
| any | any publication, or the deletion of another version | no change | |

The rule "all filled" stays true after a switch, because a filled data set never becomes unfilled again.

## 7. Version (`Version`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `Version.version` | number, 1 or more | p2p-m gives it: the value of `Lock.next_version`. Never given again, also not after a deletion. A loaded document can name any number | M `VersionNumber`, storage 6.2 (FR-014, FR-035) |
| `Version.description` | text | 1 to 4,000 characters. Never changes. Own part only | M `PolicyForm` (FR-032) |
| `Version.published_at` | time | When the save applied the publication. Own part only | storage 6.4 (FR-032) |
| `Version.file` | reference | The policy file. Never changes | storage 4 (FR-035, FR-063) |
| `Version.contract` | reference | The contract. Never changes | storage 4 (FR-038) |
| `Version.built_in` | text, optional | The name of a built-in policy. Own part only | M `Policy`, storage 6.4 (FR-061) |
| `Version.shared_policy` | ID, optional | Stays after someone deleted the shared policy. Own part only. Never together with `Version.built_in` | M `Policy`, storage 6.4 (FR-060) |
| `Version.shared_by` | ID, optional | The app that shared it. Only together with `Version.shared_policy`. Missing if the master key shared it. Own part only | M `Policy`, storage 6.4 (FR-060) |
| `Version.data` | object: name to data set | Own part: one (1) for every name in the contract. Bundle: only the filled ones | storage 4 and 6.4 (FR-034) |
| `Version.facts` | object of facts | Computed from the policy file. Never stored | storage 6.2, policy 2 (FR-032) |
| `Version.space` | number of bytes | Computed. See below | FR-030. How to count: **here** |

**Source of a version.** Exactly one (1) of three (3), in one request (FR-035).

| Request has | `Version.built_in` | `Version.shared_policy` |
|---|---|---|
| `file` and `contract` | missing | missing |
| `built_in` | its name | missing |
| `shared_policy` | missing | its ID |

**The same as the newest version.** A publication changes nothing if the newest version has the same description, and one (1) of these is true (FR-035):

- Both have an own file, and the digests of file and contract are equal.
- Both name the same built-in policy.
- Both name the same shared policy.

p2p-m checks this before it looks up the shared policy, and also if `copy_data` is `true`.

**Bytes of a version.** `Version.space` is the sum of these three (3) numbers:

1. the size of the policy file
2. the size of the contract in canonical form
3. for each data set, the sizes of its parts in the form of the bundle, so without counts and without marks. An unfilled data set with single entries counts in the same way

Every version counts in full, also if its files have the same bytes as others. Names, metadata, and the description of the lock do not count.

**Bytes of a lock and of an app.** `Lock.space` adds the description of each version to the sum of `Version.space`. `App.lock_space` is only the sum of `Lock.space`, so each description counts one (1) time. Reason: without this, many tiny versions with long descriptions fill the own part.

Example: version 1 in `storage-format.md`, section 6.5, has 217 + 214 + 74 = 505 bytes. Its description has 79 bytes. A lock with only this version has 584 bytes.

**Transitions in p2p-m**

| State | Event | New state | Guard |
|---|---|---|---|
| does not exist | `publish_policy` | there, never current by itself | owner, its publish pass, or the master key. The checks of FR-036. The limits of section 16 |
| there | `change_data` | there, with other entries | section 10 |
| there | `delete_policy` | gone for ever | owner or the master key. The version is not current |

**Transitions on a node**

| State | Event | New state |
|---|---|---|
| not on the node | the node takes over a bundle with this version, and the check succeeds | loaded |
| not on the node | the same, and the check fails | refused. Questions get `0001-422-08` of p2p-d, and the node is degraded (FR-052) |
| refused | `pull_bundle` tries again every minute, and a try succeeds | loaded |
| loaded or refused | the node takes over a bundle without this version | not on the node |

A load into a standalone node has no state "refused". It refuses the complete document with `0003-422-05` (FR-014).

## 8. Policy file (`PolicyFile`) and its facts (`Fact`)

One (1) Starlark file. Its name is the SHA-256 of its bytes. Equal files exist one (1) time (FR-063).

| Field | Type | Rule | Source |
|---|---|---|---|
| `PolicyFile.bytes` | bytes | 1 to 262,144 bytes. UTF-8 without a zero byte, a byte order mark, characters that hide code, and a mix of tabs and spaces at the beginning of the lines (`contracts/policy-file.md`, section 1). p2p keeps every byte | policy 1 (FR-035) |
| `PolicyFile.sha256` | digest | Of exactly these bytes. It is the name of the file | storage 1.1 (FR-063) |
| `PolicyFile.nodes` | number | Computed. The number of parts, a maximum of 100,000. A part is a node of the syntax tree, and some names count more | policy 1 |
| `PolicyFile.imports` | number | Always 0. No `load` anywhere | policy 1 and 8 (FR-009) |
| `PolicyFile.facts` | literal | `FACTS`, exactly one (1) time, a maximum of 64 facts. It can be `{}` | policy 2 (FR-007) |
| `PolicyFile.data` | literal | `DATA`. A list of names. Together with the contract, it names exactly the same data sets | policy 3 (FR-007) |
| `PolicyFile.evaluate` | function | Exactly one (1) `def evaluate(input, data):` at the top level | policy 1 |
| `PolicyFile.load_steps` | number | A maximum of 10,000, plus 10 for each byte of the file, while it loads | policy 8 (FR-036) |
| `PolicyFile.load_memory` | number of bytes | A maximum of 4,096, plus 64 for each byte of the file, while it loads | policy 8 (FR-036) |
| `Fact.name` | text | 1 to 64 characters, no control characters, one (1) time in the file | policy 2 |
| `Fact.type` | text | `text`, `number`, `boolean`, `list`, or `object` | M `Fact`, policy 2 (FR-007) |
| `Fact.required` | true or false | Must be there. A required fact in a question cannot be missing or empty | M `Fact`, policy 2 (FR-007) |

**Transitions.** The bytes never change.

| State | Event | New state |
|---|---|---|
| not stored | a publication or a shared policy uses it | stored one (1) time in each part that names it |
| stored | one more version or shared policy uses the same bytes | stored. Nothing is written in a part that already names the file. Example: the first use of a shared policy in a lock writes the file into the bundle |
| stored | nothing names it any more | waits. The command `clean_storage` deletes it after 10 minutes, and within one (1) hour (FR-037) |
| waits | something names it again | stored. p2p-m uploads it like a new file (storage 8.3) |

The own part names a file for versions and for shared policies. The bundle names it only for versions. A file of a shared policy that no lock uses is thus never in the bundle.

## 9. Contract (`Contract`) and shape (`Shape`)

What the data of a version must look like. It has no other life than its version or its shared policy.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Contract.name` | text | The name of each data set: `^[a-z][a-z0-9_]*$`, a maximum of 64 characters, one (1) time. A contract without data sets is `{}` | M `Contract`, M `DataSetName` (FR-038) |
| `Contract.description` | text | Must be there. It can be empty. It counts when p2p-m compares contracts. The API sets no length | M `DataSetContract` (FR-038, FR-039). "Can be empty": **here** |
| `Contract.key` | list of texts | One (1) or more names, each with 1 character or more. The order counts. p2p does not refuse a repeated name | M `DataSetContract` (FR-038). Repeated names: **here** |
| `Contract.value` | shape | Must be there | M `DataSetContract` (FR-038) |
| `Contract.size` | number of bytes | A maximum of 262,144 bytes in canonical form | **here** |
| `Shape.type` | text | `text`, `number`, `boolean`, `list`, or `object`. No type accepts anything | M `Shape` (FR-038) |
| `Shape.items` | shape | Must be there if the type is `list`, and must be missing for every other type | M `Shape`. "Must be missing": **here** |
| `Shape.fields` | object of shapes | Must be there if the type is `object`, and must be missing for every other type. It can be `{}`. A maximum of 256 fields | M `Shape`. "Must be missing", and the maximum: **here** |
| `Shape.optional` | true or false | `true` is allowed only directly in `fields` of an object. `false` is the default everywhere, and p2p leaves it out before it stores the contract | M `Shape`, storage 5.2. Place: **here** |
| `Shape.levels` | number | Computed. A maximum of 32. A text, number, or boolean has 0. A list has 1 more than its items. An object has 1 more than its deepest field, and `{}` has 1 | **here** |

- `bad_request`: the contract is not valid JSON, has an unknown or repeated field, a value of the wrong JSON type, or null anywhere. Examples: `"key":"user"`, `"items":null`. `strictjson.Decode` accepts null for a pointer, so `contract.Read` looks for null in `items` itself.
- `check_failed`: everything else, such as a missing field, a wrong name, an unknown word in `type`, or a `list` without `items`. The texts are below.
- Two (2) contracts are equal if their canonical bytes are equal. Two (2) contracts of one data set are equal if the canonical bytes of these parts are equal, also the words (storage 5.2).

Example of a contract: `{"limits":{"description":"How much a user can spend.","key":["user"],"value":{"fields":{"max":{"type":"number"},"note":{"optional":true,"type":"text"}},"type":"object"}}}`. Its shape has one (1) level.

**Texts for a wrong contract.** These are the exact items of `details` in `check_failed`. `p2p check` writes the same texts. Each one begins with its place, except the two (2) that say something else in the third column.

| Text after `Data set <X>: ` | When | Place |
|---|---|---|
| `The name of a data set is empty.` | the name is `""` | none |
| `The name must begin with a small letter, and have only small letters, digits, and underscores.` | | |
| `The name has more than 64 characters.` | only if the row above does not fit | |
| `The field description is missing.` | | |
| `The field key is missing.` | | |
| `The field value is missing.` | | |
| `The key needs at least one name.` | `"key":[]` | |
| `Name <n> of the key is empty.` | `<n>` counts from 1 | |
| `The field type is missing at <path>.` | | |
| `The type at <path> must be "text", "number", "boolean", "list", or "object".` | another word, also with capital letters or empty | |
| `The list at <path> needs items.` | | |
| `The object at <path> needs fields.` | | |
| `The object at <path> has more than 256 fields.` | | |
| `The shape at <path> has items, but it is not a list.` | | |
| `The shape at <path> has fields, but it is not an object.` | also with `{}` | |
| `The shape at <path> cannot be optional. Only a field of an object can.` | `"optional":true` in another place | |
| `The shape has more than 32 levels.` | at the first list or object that already has 32 lists or objects around it, after the other texts of this shape. One (1) time for each data set. p2p does not look below it. Shapes beside it still get their own texts | |
| `The contract has more than 262,144 bytes.` | in canonical form, and only if the contract has no other mistake | none |

- If the name of a data set is empty, its other mistakes begin with `Data set : `.
- `<path>` is a JSON Pointer from the data set. The shape itself is `/value`. Its field `max` is `/value/fields/max`, and the items of a list there are `/value/fields/max/items`.
- If the type is missing or unknown, the shape gets no text about `items` or `fields`, and p2p does not look below it. It also does not look below `items` of a shape that is no list, or below `fields` of a shape that is no object. Null, unknown fields, and wrong JSON types there are still `bad_request`.
- **Order:** the data sets by the bytes of their names. In each one: the name, the missing fields as in the table, the names in the key, and then the shapes.
  - A shape comes first, then its items or its fields. The fields come by the bytes of their names. Each field comes with everything inside it before the next field.
  - The texts of one (1) shape have the order of the table.
  - Example: the texts for `/value/fields/a/fields/x` come before those for `/value/fields/b`.
- Example: `{"roles":{"description":"","key":["user",""],"value":{"type":"list"}}}` gives `Data set roles: Name 2 of the key is empty.` and `Data set roles: The list at /value needs items.`

**Transitions:** none. A contract never changes, also not with the master key (FR-035).

## 10. Data set (`DataSet`)

A data set belongs to one (1) version. The name is that of the contract. The bundle holds only `DataSet.parts`.

| Field | Type | Rule | Source |
|---|---|---|---|
| `DataSet.filled` | true or false | `true` also with zero (0) entries. In the bundle, a data set that is not filled is missing. In the API, `missing_data` of a version names the data sets that are not filled | storage 4 and 6.4 (FR-034) |
| `DataSet.all_changed` | number | Count of the last save that changed every key | storage 6.4 and 7.2 (FR-040) |
| `DataSet.changed` | number | Count of the last save that changed anything here. Never lower than `DataSet.all_changed` | storage 6.4 and 7.2 (FR-040) |
| `DataSet.forgotten` | number | Highest count of a mark that p2p-m dropped, or 0 | storage 6.4 and 7.2 (FR-040) |
| `DataSet.parts` | list of parts | In the order of the keys. The cut depends only on the keys | storage 5.4 and 6.5 (FR-004) |

**Transitions of "filled"**

| State | Event | New state |
|---|---|---|
| does not exist | publication without `copy_data` | not filled |
| does not exist | publication with `copy_data`. The newest version has a filled data set with the same name and an equal contract | filled, with the same parts |
| does not exist | publication with `copy_data`, and the newest version has no such data set, or it is not filled | not filled, without entries |
| not filled | `put` or `remove` | not filled. The entries stay for later |
| not filled | `replace_all`, also with zero (0) entries | filled |
| filled | any change of entries | filled |
| any | deletion of the version | gone |
| does not exist | a load into a standalone node, and the document has this data set | filled |

No event leads from "filled" back to "not filled".

**Rules for one change of entries**

| Rule | Exact form | Source |
|---|---|---|
| Versions that it covers | The version in the address. With `all_versions`, also every other version of the lock that has a data set with this name and an equal contract | M `DataChange` (FR-039) |
| `other_versions` in the answer | Every version that the change does not cover, and whose contract has a data set | FR-039 |
| A key two (2) times in one request | `check_failed`, also if it is in `put` and in `remove` | FR-036 |
| `remove` with `replace_all` | `bad_request` | M `DataChange` |
| Needs `confirm` | `replace_all`, and in one (1) covered version: the new number of entries is 0, or two (2) times the new number is less than the old number | FR-043 |
| All or nothing | One (1) save for all covered versions | FR-039 |
| Code of a success | The first row that fits: 1. `remove` names at least one (1) key that no covered version had: `000i-200-0b`. 2. At least one (1) covered version is still not filled: `000i-200-0c`. 3. Everything else: `000i-200-01`. If 1 and 2 both fit, `message` has both sentences, first the one about the key. Reason: a wrong order of the texts in a key leaves a person in | The codes: M `change_data` (FR-039). The order: **here** |
| A missing `put` or `remove` | Counts as an empty list | **here** |
| Neither an entry, nor a key, nor `replace_all` | All checks run, also the one of the revision. Then nothing changes, and there is no save and no record. The code follows the row "Code of a success" | **here** |

## 11. Entry (`Entry`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `Entry.key` | list of texts | Exactly as many texts as `Contract.key` has names. No text is empty. One (1) time in the data set. Order: text by text, by UTF-8 bytes | M `Key`, storage 5.3 (FR-004, FR-036, FR-038) |
| `Entry.value` | JSON value | Fits the shape. No part is null. No unknown field, no missing field except an optional one. A whole number has a maximum of 308 digits, and any other number fits into 64 bits. `1` and `1.0` stay different | M `Entry`, policy 6, storage 2.1 (FR-036) |
| `Entry.count` | number, optional | Own part only. Count of the last single change. It is there only if that came after the last `replace_all`. It is lower than `DataSet.all_changed` only in entries that came with `copy_data`, and then has no effect. A reader accepts both | storage 6.5 (FR-040) |

**Mistakes in an entry**, for `change_data` and for a load:

- `bad_request`: a field beside `key` and `value`, a repeated field anywhere, or a key that is not a list of texts. Examples: `"key":["acme",42]`, `"key":null`.
- `check_failed`: everything else, such as a missing `key`, a wrong number of texts, an empty text in the key, a missing `value`, or a value that does not fit the shape. This includes a field inside of `value` that the contract does not name, and null in `value` (FR-036).

**Texts for a wrong entry or key.** They are the exact items of `details` in `check_failed`.

| Text | When |
|---|---|
| `The field key is missing.` | an entry without `key` |
| `The field value is missing.` | an entry without `value` |
| `The number of texts in the key is <n>, but the contract asks for <m>.` | also for `"key":[]` |
| `Text <n> of the key is empty.` | `<n>` counts from 1. Only if the number of texts is right |
| `The value is <A>, but the contract asks for <B>.` | wrong type. `<A>` and `<B>` are `a text`, `a number`, `true or false`, `a list`, or `an object` |
| `The value is null.` | |
| `The value has no field <X>.` | the field is missing and not optional |
| `The value has the field <X>, but the contract does not name it.` | |
| `The value is a whole number with more than 308 digits.` | |
| `The value is a number that does not fit into 64 bits.` | a number with a dot or an exponent |
| `The key is there two (2) times.` | also for more than two (2) times, and for one (1) time in `put` and one (1) time in `remove` |

- For a part inside the value, `The value at <path>` stands in place of `The value`. `<path>` is a JSON Pointer from the value. Items of a list count from 0. Examples: `The value at /max is a text, but the contract asks for a number.` and `The value at /1 is null.`
- A value with a wrong type or null gets only this text. p2p does not look below it.

| The place in front | When |
|---|---|
| `put, key <key>: `, `remove, key <key>: ` | `change_data` |
| `put, entry <n>: `, `remove, entry <n>: ` | `change_data`, if the key is missing, has no texts, or has an empty text. `<n>` is its place in this list, from 1 |
| `Key <key>: ` | `change_data`, for a key that is there two (2) times |
| `Lock <ID>, version <number>, data set <X>, key <key>: ` | a load |
| `Lock <ID>, version <number>, data set <X>, entry <n>: ` | a load, in the same cases as in `change_data` |

- `<key>` is the texts of the key with one (1) space between them, such as `acme 43`.
- **Order for `change_data`:** `put` in the order of the request, then `remove` in the order of the request, then the keys that are there two (2) times, by their bytes. In a load, each data set does the same with its one (1) list.
- **Order in one (1) entry:** first `key`, then `value`. In a value: the missing fields, then the fields that the contract does not name, both by the bytes of their names, and then its items or its fields. Each item and each field comes with everything inside it before the next one, as in section 9. Fields come by the bytes of their names. Example: the texts for `/a/x` come before those for `/b`.
- Examples: `put, key acme 43: The value is a text, but the contract asks for a list.` `remove, key acme: The number of texts in the key is 1, but the contract asks for 2.` `Key acme 43: The key is there two (2) times.`

**Rules for every list `details`**

- One (1) answer has a maximum of 100 texts. p2p leaves out the ones after them, without a note. Whoever makes the list cuts it: the check of a policy for `publish_policy`, `share_policy`, and `p2p check`, the command `change_data`, and the load of a document. `contract.Read` and `CheckEntry` stop after 100 texts. This changes no answer, because every caller cuts its list in the same order. Reason: a request of 1 KB could otherwise fill the memory.
- `publish_policy`, `share_policy`, and `p2p check` give first the texts about the policy (`policy-file.md`, section 8), and then those about the contract. If the contract has a mistake of its own, p2p does not compare it with `DATA`.
- If a node or p2p-m refuses a version of a bundle (FR-052), the texts about it have this order: the policy, the contract, and then the data. Reason: the line in the log of p2p comes from the first text (`records.md`, chapter 6.3).
- p2p cuts a name or a key from a request after 64 characters. This also counts for each single name inside `<path>`. p2p cuts first, and then escapes the name for the JSON Pointer. It never cuts an ID. Whoever puts a text into an answer calls `credential.Hide` on the complete text. The Go package `contract` cannot do this, because it does not import `credential`.
- The number `<n>` stands in digits.

**Texts for `needs_confirm`**, one (1) for each covered version, in rising order:

| Text | When |
|---|---|
| `Version <number> has no entries after this change.` | the new number is 0 |
| `Version <number> has less than half of its entries after this change.` | everything else that needs `confirm` (section 10) |

The number of entries in a data set and the size of one entry have no limit of their own. The space of the owners limits them (FR-030). Only one (1) request of `change_data` has a maximum of 1,000,000 entries and keys together, and of 10,000,000 names and values at every depth (section 16). With `all_versions` and without `replace_all`, each entry and key counts one (1) time for each version that the request covers. Reason: p2p-m repeats the work for each version, and all other changes wait for it. With `replace_all`, each entry counts only one (1) time. Reason: a daily update of all entries must not stop working because the lock got one more version. For this case, p2p-m checks the space (FR-030) before it compares the entries, and versions with the same data share one (1) comparison.

Example of an entry in the own part: `[["acme","42"],["billing-admin"],4711]`. In the bundle: `[["acme","42"],["billing-admin"]]`.

**Transitions of one key**

| State | Event in save N | New state |
|---|---|---|
| no entry | `put` | entry with count N. A mark of this key goes |
| entry | `put`, also with the same value | entry with count N |
| entry or no entry | `remove` | no entry, and a mark with count N |
| any | `replace_all` | an entry without a count if the key is in `put`, else no entry. All marks go |
| mark, 30 days old or more | a save writes its part again for another reason | no mark. `DataSet.forgotten` rises to its count |
| mark of any age | its part would hold more than 4,096 marks or 256 KiB of marks, and this mark is among the ones with the lowest counts (storage 7.2) | no mark. `DataSet.forgotten` rises to its count |

## 12. Revision (`Revision`)

It stands for the state of one (1) data set name in all versions of a lock. p2p-m computes it for each answer of `read_data`, and never stores it.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Revision.text` | text | `rev_` and 52 characters of base 32, small letters. The API pattern is `^rev_[a-z0-9]+$`. It has no meaning for a reader | M `Revision`, storage 7.3 (FR-040) |
| `Revision.series` | 8 bytes | The series of now | storage 7.3 (FR-056) |
| `Revision.count` | 8 bytes | The value in `Lock.data_sets` for this name | storage 7.3 (FR-040) |
| `Revision.check` | 16 bytes | HMAC-SHA256 with `Root.revision_key` over lock, data set, series, and count, the first 16 bytes | storage 7.3 (FR-040) |

Example: `rev_aaaaaadjjd5iaaaaaaaaaaasm46dfecn56ughfj3zvrschh3us6q`

**Transitions**

| State | Event | New state |
|---|---|---|
| does not exist | `read_data` | given |
| given | nobody changed a key that the change touches, in any covered version | the change is accepted |
| given | one (1) of the six (6) statements in storage 7.3 is true | outdated. The change gets `000i-409-06` |
| given | `take-over` or `put-back` | outdated for ever, because the series is another one |

A revision that is outdated for one change can still work for a change of other keys. The answer to a change never shows a new revision.

## 13. Association with request (`Association`)

What one (1) app can do with one (1) lock. It is stored in the lock. The bundle holds only the IDs of the apps with `use` or more.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Association.app` | ID | An app that exists. One (1) association for each pair of app and lock | storage 6.3 (FR-033) |
| `Association.access` | text | `none`, `use`, `read`, `read_write`, or `owner`, in this order. Each includes the ones before it. A request cannot name `none` | M `Access`, M `Association` (FR-033) |
| `Association.asks_for` | text, optional | `use`, `read`, `read_write`, or `owner`. Always higher than `Association.access`. It is there only while a request waits | M `Association`, credentials 10 (FR-033) |
| `Association.asked_at` | time, optional | Exactly when `Association.asks_for` is there. It stays if the app repeats the same request | M `Association`, records 3.2 (FR-033) |
| `Association.reason` | text, optional | 1 to 1,000 characters. Only while a request waits. An empty text in a request counts as missing. p2p-m ignores the field if an owner or the master key sends it for another app, or if the request asks for no more than the app has | M `AccessChange`. Empty and ignored: **here** |
| `Association.counter` | number | Memory. Starts at 0. Goes up by 1 each time that someone lowers or ends the access. It stays when the association ends. A change needs the value from before p2p-m read the body | credentials 9 (FR-045) |

**Transitions.** P is the access before, L is the access in the request, and W is the access that a waiting request asks for. `credentials.md`, section 10, has the answers and the order of the checks.

| Before | Who does what | Access after it | Request after it | Counter |
|---|---|---|---|---|
| none | an app creates the lock | `owner` | none | stays |
| any P | the app asks for L, L is higher than P | P | L waits, and replaces W | stays |
| any P, W waits | the app asks for W with the same reason | P | W waits. Nothing changes | stays |
| any P | the app asks for L, L is P or lower | P | stays as it is | stays |
| any P | an owner sets L for another app, L is lower than P | L | ends | plus 1 |
| any P | an owner sets L for another app, L equals P | P | ends. This refuses a request | stays |
| any P, W is L or higher | an owner sets L for another app, L is higher than P | L | ends | stays |
| any P, no such W | the same | no change. `000c-403-05` | stays | stays |
| any P | the master key sets L | L | ends | plus 1 if L is lower than P |
| `use`, `read`, `read_write`, or only W | the app ends its own access | none | ends | plus 1 if P was not `none` |
| `owner` | the app ends or lowers its own access | no change | stays | stays |
| any P or W | another owner or the master key ends the access | none | ends | plus 1 if P was not `none` |
| any | someone deletes the app or the lock | gone | gone | |

- An app that asks for access to a lock that does not exist gets 404, case `000c-404-06` (FR-032). It learns that the lock is missing.
- Access never changes by time.

## 14. Shared policy (`SharedPolicy`)

It is only in the own part. A node never sees it. It has no versions: a better policy is a new shared policy with its own ID (FR-060).

| Field | Type | Rule | Source |
|---|---|---|---|
| `SharedPolicy.shared_policy` | ID | `^policy_[a-z0-9]+$`. Made as `App.app`, with the prefix `policy_`. Never comes back | M `SharedPolicyId`. Length: **here** (FR-028) |
| `SharedPolicy.name` | text | 1 to 200 characters. Never changes | M `SharedPolicyForm` (FR-060) |
| `SharedPolicy.description` | text | 1 to 4,000 characters. Never changes | M `SharedPolicyForm` (FR-060) |
| `SharedPolicy.app` | ID, optional | The app that shares it. Missing if the master key shares it | M `SharedPolicySummary`, storage 6.7 (FR-060) |
| `SharedPolicy.shared_at` | time | When the save applied it | M `SharedPolicySummary`, storage 6.7 |
| `SharedPolicy.file` | reference | As `Version.file` | storage 6.7 (FR-063) |
| `SharedPolicy.contract` | reference | As `Version.contract` | storage 6.7 (FR-038) |
| `SharedPolicy.space` | number of bytes | Computed. Size of the file plus size of the contract. It counts for the app that shares, never for a lock | FR-030. How to count: **here** |

**Transitions**

| State | Event | New state |
|---|---|---|
| does not exist | `share_policy` | there |
| there | the same app, or the master key again, shares the same name, description, file, and contract | there. The answer has the ID that exists |
| there | a publication names it | there. The version gets its digests, its ID, and its app |
| there | its app or the master key deletes it, or its app is deleted | gone for ever. No lock changes |

## 15. Built-in policy (`BuiltInPolicy`)

It comes with the program of p2p-m. It is stored only through the versions that use it.

| Field | Type | Rule | Source |
|---|---|---|---|
| `BuiltInPolicy.name` | text | A name, a slash, and a number. Today only `caller_listed/1` | M `PolicyForm` (FR-061) |
| `BuiltInPolicy.file` | bytes | Never changes. `caller_listed/1` has the SHA-256 `20d059dd0b93316a2a6a8eb16e6a30fdfb348a36d9be06e442b5e325107bc36c` | policy 12 (FR-061) |
| `BuiltInPolicy.contract` | contract | One (1) data set `callers`, one (1) text as key, a boolean as value | policy 12 (FR-061) |

**Transitions:** none. A correction gets a new name, such as `caller_listed/2`.

## 16. Bundle (`Bundle`), and the limits

Everything that a node needs to decide. It exists in two (2) forms: files in the storage (sections 17 to 19), and one (1) JSON document for a dump or a load (D `Bundle`).

| Field | Type | Rule | Source |
|---|---|---|---|
| `Bundle.number` | text | `^[0-9]+-[0-9]+$`, series and count without leading zeros. Compare the series first, then the count, as numbers. Without a bundle: `0-0` | D `BundleNumber`, D `Health`, storage 7.1 (FR-050) |
| `Bundle.apps` | list | `app` and `pass_digest`. In a document, a repeated ID or digest is `check_failed` | D `Bundle` (FR-014) |
| `Bundle.locks` | list | The fields of section 5 without the ones for the own part. In a document, a repeated ID, version, or key is `check_failed` | D `Bundle` (FR-014) |
| `Bundle.associations` | list of IDs | For each lock: every app with `use` or more, also owners. An ID that is not in `apps` is no mistake. A repeated ID is one | D `Bundle`, storage 4, 9.2, and 10 |
| `Bundle.size` | number of bytes | Computed. The root of the bundle and every file that it names, each file one (1) time. The limit is `ManageSettings.limits_bundle_size` | records 7.3 (FR-030) |

A bundle holds nothing that works as a credential (FR-019).

A dump writes `null` for a contract that is not valid JSON, and U+FFFD for bytes of a policy that are not valid UTF-8. Only a bundle from a wrong program has this. Such a dump does not give the same bundle back, and a node refuses to load one with `null`.

**Texts for a wrong document**, the items of `details` in `0003-422-05`. The table has only the mistakes that no other table has:

| Text | When |
|---|---|
| `App <ID>: The app is there two (2) times.` | |
| `App <ID>: Another app has the same pass_digest.` | at the later one |
| `Lock <ID>: The lock is there two (2) times.` | |
| `Lock <ID>: The app <ID> is there two (2) times in associations.` | |
| `Lock <ID>: The current version <number> is not in versions.` | |
| `Lock <ID>, version <number>: The version is there two (2) times.` | |
| `Lock <ID>, version <number>, data set <X>: The contract does not have this data set.` | |

- Texts about a policy and a contract get `Lock <ID>, version <number>, ` in front, and begin with a small letter. Example: `Lock lock_b7x4t1n8, version 1, data set roles: The field value is missing.`
- "Two (2) times" also stands for more than two (2) times, and gives one (1) text.
- **Order:** the apps as in the document, then the locks as in the document. In a lock: the lock itself in the order of the table, then its versions as in the document. In a version: the version, the contract, and the data sets by the bytes of their names. If the contract is wrong, the entries of this version are not checked.
  - The texts about policies come after all other texts, in the order of the locks and versions of the document. Reason: the node checks policies only after everything else.
- The node first looks at the form of the complete document, with all contracts and entries. A mistake there is `bad_request` (400), also if the document has other mistakes.
  - The form includes a missing field of the schema, an ID with a wrong form, and a number outside of its limits. Examples: a version without `file`, and `"version":0`. A missing `key` or `value` of an entry is `check_failed` (section 11), and so is a missing field in a contract (section 9).
  - An empty text in `file` is no mistake in the form. It gives `Lock <ID>, version <number>, line 1 of the policy: The file is empty.`

**Messages of p2p-d for a wrong question or document.** Each is the complete `message`, and only the first mistake counts: first what `strictjson.Decode` finds, then the missing fields, and then the values, each in the order of the schema. `version` can be a number or a text, so a wrong type or null in it counts as a wrong value. `<name>` is a field of the schema `Question` or `Bundle`. The node never repeats a name or a value that it does not know.

| `message` | When | Code |
|---|---|---|
| `The question is not valid JSON.`, `The document is not valid JSON.` | also an empty body, text after the JSON, and more than 10,000 levels | `0001-400-00`, `0003-400-00` |
| `The question has a field that p2p-d does not know.`, `The document has a field that p2p-d does not know.` | at any depth, except inside of a fact and of `value` in an entry | the same |
| `The question has a field two (2) times.`, `The document has a field two (2) times.` | at any depth, also inside of a fact or an entry | the same |
| `The <name> is missing.` | Example: `The caller is missing.` An empty `caller` gets this text too | the same |
| `The <name> has a wrong form.` | a wrong type, null, a wrong ID, or a number outside of its limits. Example: `The version has a wrong form.` | the same |
| `The facts have a wrong form.` | `facts` is not an object, the name of a fact is empty, or `policy.ValuesFit` gives `false` for another reason | `0001-400-00` |
| `The question has a wrong form.`, `The document has a wrong form.` | the JSON is not an object | `0001-400-00`, `0003-400-00` |
| `The question is larger than 64 KiB.`, `The document is larger than 4 GiB.` | the number for a question comes from `limits.question_size` | the same |
| `The body did not arrive in time.` | only a question of which at least one (1) byte of the body arrived (`credentials.md`, section 9). A load has no time limit (`config.md`, section 10) | `0001-400-00` |
| `If-Match must be one (1) number of a bundle in quotation marks.` | `credentials.md`, section 5 | `0003-400-00` |
| `The document has one (1) mistake.`, `The document has two (2) mistakes.`, `The document has <n> mistakes.` | `check_failed`. `<n>` is the number of texts in `details`, in digits from 3 on, so a maximum of 100 | `0003-422-05` |

- In a document, `<name>` is the last field in the path that the schema names outside of a contract and the data, such as `pass_digest` or `associations`. For a mistake inside of a contract it is `contract`, and inside of the entries it is `data`.

**When a limit refuses a change (FR-030).** p2p-m checks each limit against the state after the change. The check when the save applies the change decides. `change_data` with `replace_all` also checks the limit on the space before it uploads anything, so that p2p-m does not store entries that it refuses.

| Operation | Limits that count | Case |
|---|---|---|
| `create_app` | number of apps | `0001-422-03` |
| `update_app`, `update_lock` with a new key | 50 pairs | `0002-422-09`, `0007-422-09` |
| `create_lock` | `App.lock_count` of the app, `Bundle.size` | `0006-422-06` |
| `set_access` that gives `owner` | `App.lock_count` and `App.lock_space` of the new owner, `Bundle.size` | `000c-422-08` |
| `set_access` that gives another access to an app with `none` | `Bundle.size` | `000c-422-08` |
| `publish_policy` | `App.lock_space` of every owner, and `Bundle.size`. For the master key only `Bundle.size` | `000f-422-08` |
| `change_data` that makes `Lock.space` larger | `App.lock_space` of every owner, or `Lock.space` without an owner, and `Bundle.size`. For the master key only `Bundle.size` | `000i-422-08` |
| `share_policy` | `App.shared_policy_count`, `App.shared_policy_space` | `000j-422-06` |

- **No other operation can get `over_limit`.** This includes `change_data` that leaves `Lock.space` the same or smaller, also if `Bundle.size` grows. Reason: two (2) versions can share a part. A removal in only one (1) of them then adds a file, and a limit must never stop a removal.
- `Bundle.size` counts only if the change makes it larger. No limit stops a change that makes it smaller.
- A value that is exactly the limit is allowed.
- **The `message` of `over_limit` gives the limit from the setting, never the default.** The number stands in digits, with a comma for thousands: `p2p-m already has 10,000 apps.` With `limits.apps: 250`, it is `p2p-m already has 250 apps.` The words are those of the examples in `p2p-m.openapi.yml`, and of the table below.
- A size stands with the largest unit that gives a whole number, and one (1) space: `The locks of an owner already hold 50 MiB.` The units are KiB, MiB, and GiB.
- **Master key:** of the limits in FR-030, only `Bundle.size` stops it, with one (1) exception. It also gets `over_limit` when it makes an app an owner that then goes over its own limits.
- The maximum of 50 pairs holds for everyone. `create_app` looks at no credential, so the limit on apps also holds for everyone.
- If a limit in the settings gets lower, nothing is deleted.

**Messages of p2p-m that the API file does not have.** Each is the complete `message`. All others are those of the examples in `p2p-m.openapi.yml`.

| Case | `message` |
|---|---|
| `over_limit`: the bundle is full | `The bundle already holds 250 MiB.` |
| `over_limit`: the space of a new owner in `set_access` | `The locks of this app already hold 50 MiB.` |
| `over_limit`: the space of a lock without an owner | `This lock already holds 50 MiB.` |
| `over_limit`: the space of shared policies | `The policies that App a1 shares already hold 5 MiB.` |
| `publish_policy`, a version without a data set | `Version 1 published.` |
| `publish_policy`, a version with a part of its data copied | `Version 2 published. Fill the rest of its data next.` |
| `set_current_version` with `null`, and no version was current | `No version was current. Nothing changed.` |
| `change_data` with more than one (1) key that no version has | the text for one (1) key, with the first of these keys |

**Messages of p2p-m for a wrong request** (`400-00`, and `400-02` where the table says so). Each is the complete `message`, and only the first mistake counts, in the order of this table. In a body, the mistakes that `strictjson.Decode` finds come first, and then the fields, each one missing or wrong, in the order of the API file. The two (2) forms have an order of their own after the row "The body as a form": the sources and `built_in`, then the contract, and then all other parts, also `shared_policy` and `copy_data`. p2p-m never repeats a name or a value that it does not know. The domain package `form` holds all of these texts, and `metadata` the last group.

| What is wrong | `message` |
|---|---|
| An ID in the address, or the part `shared_policy` | `The ID of the app has a wrong form.` The same with `lock` and `shared policy` |
| The version in the address | `The version is not a whole number.` A whole number outside of 1 to 9007199254740991, or with a zero in front: `The version has a wrong form.` |
| The name of the data set in the address | `The name of the data set has a wrong form.` |
| A deletion with a query or a body | `This operation deletes the whole app, so it accepts no key.` The end is `no key` if the query has `key`, otherwise `no query`, and `no body` if only a body is there |
| An unknown parameter | `The query has a parameter that p2p-m does not know.` |
| A parameter that is there two (2) times | `The query has the parameter after two (2) times.` |
| `after`, `lock`, `app`, or `copied_from` | `The value of after is not valid.` |
| `pending`, `confirm`, or the part `copy_data` | `The value of pending must be true or false.` |
| `key` of a change in `metadata` | `The parameter key is missing.`, `The parameter key has a wrong form.` |
| The body is too long | `The body is larger than 1 MiB.`, with the limit of the operation |
| The body ends too early, or did not arrive in time | `The body is not complete.` |
| More than 1,000,000 entries and keys together in the body of `change_data`. p2p-m counts them before it decodes the body | `The body has more than 1,000,000 entries and keys.` |
| `all_versions` without `replace_all`, and the entries and keys of the body times the number of versions that the request covers are more than 1,000,000. p2p-m sees this after the rights, because it needs the lock for it | `The change has more than 1,000,000 entries and keys for all versions together. Send fewer of them, or change one (1) version at a time.` |
| More than 10,000,000 names and values in the body of `change_data`. A value is every object, list, text, number, true, false, and null, also inside of others. p2p-m counts them together with the entries, and names the entries first if both are too many | `The body has more than 10,000,000 names and values.` |
| More than 10,000 names and values in the body of `create_app` or `create_lock`. p2p-m counts them before it decodes the body | `The body has more than 10,000 names and values.` |
| The body as JSON | `The body is not valid JSON.`, `The body has a field that p2p-m does not know.`, `The body has a field two (2) times.`, `The body has a wrong form.` |
| The body as a form. A body that arrived completely, but does not end with the last boundary of the form, gets the first text | `The body is not a form of the type multipart/form-data.`, `The form has a part that p2p-m does not know.`, `The form has the part description two (2) times.` |
| The sources of `publish_policy` | `The policy is missing. Send file with contract, or built_in, or shared_policy.`, `The form has more than one (1) policy. Send file with contract, or built_in, or shared_policy.`, `The file is missing.`, `The contract is missing.` |
| `built_in` | `p2p-m does not know this built-in policy.` |
| The form of a contract (section 9) | `The contract is not valid JSON.`, `The contract has a field that p2p-m does not know.`, `The contract has a field two (2) times.`, `The contract has a wrong form.` |
| A field of the body | `The <name> is missing.`, `The <name> has a wrong form.` An empty `name`, `description`, or `revision` counts as missing |
| A text that is too long | `The name has more than 200 characters.` The same with `description` and 4,000, and `reason` and 1,000 |
| `remove` together with `replace_all` | `The body has remove, but replace_all does not accept it.` |
| An empty key in `metadata` | `A key in metadata is empty.` |
| `metadata`, case `400-02` | `The metadata has more than 50 pairs.`, `The metadata has more than 16 KiB of text.`, `A key in metadata has more than 500 characters.`, `metadata.owner is an object. Every value in metadata must be a text.`, `metadata.owner is empty. Every text in metadata needs one (1) character or more.`, `metadata.owner has more than 500 characters.` The first wrong key by its bytes counts |
| `key` and `value` of a change in `metadata`, case `400-02` | `The key has more than 500 characters.`, `The value is an object. It must be a text.`, `The value has more than 500 characters.` |

- A value that is no text is `an object`, `a list`, `a number`, `true or false`, or `null`.
- Names in these texts are cut after 64 characters, and every credential in them is hidden.

**The `message` of `check_failed` in `publish_policy` and `share_policy`:**

- The first text about the policy is the one about `load`: `The policy has an import.`
- Any other text about the policy: `The policy does not load.`
- Only the contract has mistakes: the fixed text of the state code, `The policy or its contract has a mistake.`

**Transitions of the number**

| Event | Series | Count |
|---|---|---|
| `init` | the time now in seconds since 1970 | 1 |
| each save | stays | plus 1 |
| `take-over`, `put-back` | the higher one of the time now and every known series plus 1 | the kept count plus 1 |
| the first load after the start of a standalone node | the higher one of the time now and the saved series plus 1 | plus 1, or 1 without a saved bundle |
| each further load | stays | plus 1 |

The count never starts again (storage 7.1 and 10).

## 17. Root (`Root`)

The only file with a fixed name. Each part of the storage has one. All fields except the envelope are in the signed payload.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Root.payload_type` | text | `application/vnd.p2p.bundle.v1+json` for the bundle, `application/vnd.p2p.state.v1+json` for the own part. Each place accepts exactly one. In the file: `payloadType` | storage 3.1 |
| `Root.signature` | 64 bytes | Exactly one (1). Ed25519 over the DSSE form of the payload. One (1) of the check keys must accept it before anyone uses the payload. One (1) exception: `take-over` and `put-back` also read the installation of a root with a wrong signature, only to refuse it | storage 3.1, commands 3.6 (FR-057) |
| `Root.format` | number | `1` now. Another form needs a new number | storage 11 (FR-053) |
| `Root.installation` | ID | See `Installation.installation` | storage 3.2 (FR-047, FR-050) |
| `Root.series` | number, 1 or more | See section 16 | storage 7.1 (FR-050) |
| `Root.count` | number, 1 or more | See section 16 | storage 7.1 (FR-050) |
| `Root.saved_at` | time | The same in both roots of a save | storage 3.3 |
| `Root.shards` | list of references | Exactly 256. Shard 0 first | storage 3.2 |
| `Root.bundle` | reference | Own part only. The complete root file of the bundle of the same save | storage 3.3 (FR-049) |
| `Root.master_key_digest` | digest | Own part only | credentials 3 (FR-047) |
| `Root.revision_key` | 32 bytes in base64 | Own part only. Random, made by `init`. Never changes | storage 3.3 and 7.3 |
| `Root.size` | number of bytes | A maximum of 1,048,576 bytes for the complete file | storage 2.3 |

A standalone node has a third kind of root, without a signature and without `Root.installation` (storage 10).

**Transitions of a root in the storage**

| State | Event | New state |
|---|---|---|
| missing | PUT with `If-None-Match: *` | the root of `init` |
| root N | PUT with `If-Match` and the ETag of root N | root N + 1 |
| root N | PUT with another ETag | root N. The writer reads the root and follows storage 8.4 |

**What a node does with a root that it reads** (storage 9.1)

| Root | Node |
|---|---|
| wrong size, type, signature, or format, or another installation | keeps its bundle, degraded |
| lower number, or the same number with another payload | keeps its bundle, degraded |
| same number, same payload | nothing is new. A node without a usable bundle takes it all the same |
| higher number | downloads, checks, and switches over in one (1) step |

## 18. Shard (`Shard`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `Shard.number` | number, 0 to 255 | Computed. The first byte of the SHA-256 of the complete ID. Not stored in the shard. Example: `lock_b7x4t1n8` is in shard 108 | storage 4 |
| `Shard.apps` | list of apps | Sorted by ID. Both parts | storage 4 and 6.1 |
| `Shard.locks` | list of locks | Sorted by ID. Both parts | storage 4 and 6.2 |
| `Shard.shared_policies` | list of shared policies | Sorted by ID. Own part only. The field is missing in the bundle | storage 6 and 6.7 |

**Transitions:** none. A change makes a new file with a new name.

## 19. Part (`Part`)

A file with entries of one (1) data set, and the item in a shard that names it.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Part.first` | list of texts | Key of the first entry. Missing if the part has no entry | storage 4 and 6.5 |
| `Part.entries` | number in the shard, list in the file | 1 or more. p2p-m writes a maximum of 4,096, and a reader accepts more. The number in the shard is the length of the list. 0 only for a part with marks and without entries | storage 4, 5.3, and 6.5 |
| `Part.sha256` | digest | Name of the file | storage 4 |
| `Part.size` | number of bytes | Size of the file | storage 4 |
| `Part.bundle` | reference, optional | Own part only. The part of the bundle with the same entries. Missing if the data set is not filled, or if the part has no entry | storage 6.5 |
| `Part.removed` | list of marks, optional | Own part only, in the file. A mark is `[key, count, seconds since 1970]`. Sorted by key. No key is in both lists. A change of other keys can move a mark into another part. A maximum of 4,096 marks and 256 KiB. A mark stays at least 30 days, unless the part goes over this maximum | storage 6.5 and 7.2 (FR-040) |

**Where a part begins:** at the first entry, at a key whose SHA-256 begins with ten (10) zero bits, or after 4,096 entries (storage 5.4). A reader checks the order and the counts, never the cut.

**Transitions:** as for a policy file in section 8. The bytes never change.

## 20. Installation (`Installation`)

One (1) p2p-m with its storage and all nodes that pull from it.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Installation.installation` | ID | `^installation_[a-z0-9]+$`. `init` makes `installation_` and 26 characters. Never changes. A dump leaves it out | storage 3.2 (FR-047) |
| `Installation.root` | file | On the host of p2p-m: the root of the own part, byte for byte as in the storage | storage 1.2 (FR-056) |
| `Installation.pending` | file, optional | Fields `own`, `bundle`, and `before`. It is there only from step 5 of a save to the end of step 8, or after an unclear end | storage 8.2 (FR-056) |

A node keeps the ID next to its saved bundle, and refuses the bundle of another installation (FR-050).

**Transitions of p2p-m.** `storage-format.md`, section 8.5, has the exact comparison.

| State | Event | New state |
|---|---|---|
| no installation | `p2p-m init` | works |
| works | `pending` is written | saving. Other requests get answers from the old state |
| saving | both roots are saved, and `pending` is deleted | works |
| saving | the save changed nothing, for example because the storage refused a file or the first root | the same, after the comparison that is due at once (storage 8.4). New requests wait for it. The requests of this save get `not_ready` |
| saving | any other failure before both roots are saved | unfinished. The requests get `outcome_unknown` |
| saving | both roots are saved, but p2p-m cannot finish on its own disk | unfinished. The requests get a success |
| works | p2p-m cannot write to its data folder | not ready. `compare_state` tries again after 1, 2, 4, 8, 16, and 32 seconds, and then after each `compare_interval` (records 7.3). `clean_storage` also tries after it cleaned the disk (storage 8.7) |
| unfinished | nobody else changed the storage, and `compare_state` or the next start finishes the save | works |
| works | the storage cannot be read | not ready. `compare_state` looks again after 1, 2, 4, 8, 16, and 32 seconds, and then after each `compare_interval` (storage 8.5) |
| not ready | the storage can be read, both sides are the same, and the data folder can be written | works |
| any | the two sides differ, and no unfinished save explains it | a person decides |
| a person decides | `take-over` or `put-back` | works, in a new series |
| a person decides | `compare_state` finds that both sides are the same again | works (row 1 of storage 8.5, records 7.3) |
| any | the own part in the storage, the copy, or `pending` has a higher `format` than p2p-m knows | newer format. No command helps (storage 11) |
| newer format | someone updates p2p-m | what the comparison of the new release finds |

In every state except "works" and "saving", p2p-m refuses every request at its public port with `not_ready`, except `GET /health` (FR-056). The commands behind the local port still run. If nobody calls `compare_state`, a request to the public port makes its comparison after two (2) times `compare_interval` (storage 8.5). `compare_state` leads out of "unfinished" and "not ready", and out of "a person decides" only if both sides are the same again. The nodes continue to decide in all of these states.

## 21. Master key (`MasterKey`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `MasterKey.text` | text | `p2p_mk_` and 43 characters of 32 random bytes. Shown one (1) time, after the save. Never stored. Only its digest is, in `Root.master_key_digest` | credentials 1 to 3 (FR-047) |

It has no ID. A node never holds anything about it.

| State | Event | New state |
|---|---|---|
| does not exist | `p2p-m init` | works |
| works | `p2p-m master-key` | the old one ends with the save, and a new one works |
| ended | someone takes over a backup from before the replacement | works again. The person runs `p2p-m master-key` at once |

## 22. Admin secret (`AdminSecret`)

| Field | Type | Rule | Source |
|---|---|---|---|
| `AdminSecret.text` | text | `p2p_ad_` and 43 characters of 32 random bytes. One (1) for each node. It is only in the file on its host | credentials 1 and 7 (FR-014, FR-018) |

| State of the node | Event | New state |
|---|---|---|
| no file in the settings | - | refuses every dump and load. Not degraded |
| a right file | the content changes to another right secret | the new one works at the next dump or load, and the old one does not |
| a right file | the file is missing, empty, or wrong | refuses every dump and load, degraded |
| a wrong file | the file is right again | works |

## 23. Decision record (`DecisionRecord`)

One (1) JSON line for each question, dump, load, and wrong admin secret (FR-013, FR-014). `records.md`, section 2.2, says which fields each case has.

| Field | Type | Rule | Source |
|---|---|---|---|
| `DecisionRecord.kind` | text | `decision`, `refusal`, `dump`, `load`, or `admin_secret_refused` | records 2 |
| `DecisionRecord.id` | ID | `dec_` for a question, else `rec_`, and 26 characters. For a question, it is `decision_id` in the answer | records 1.1 |
| `DecisionRecord.time` | time | When the node finished reading the question. For a dump or a load, when it checked the admin secret | records 2.1 and 2.4 |
| `DecisionRecord.node` | text | Host name at the start of the node | records 2.1 |
| `DecisionRecord.app` | ID, optional | Only if the app pass is right | records 2.2 |
| `DecisionRecord.lock` | text, optional | A maximum of 128 bytes, else cut | records 2.3 |
| `DecisionRecord.asked_current` | true or false, optional | The question asked for `current` | records 2.1 (FR-064) |
| `DecisionRecord.version` | number, optional | The version that decided, or that the node looked for | records 2.2 |
| `DecisionRecord.caller` | text, optional | A maximum of 1,024 bytes, else cut between two characters. Masked | records 1.3 and 2.3 |
| `DecisionRecord.result` | text, optional | `true`, `false`, `other_output`, the short name of the cause of a refusal, or the result of a dump or load. Missing only with `admin_secret_refused` | records 2.1 and 2.4 |
| `DecisionRecord.line` | number, optional | Only if `DecisionRecord.result` is `policy_failed`, and there always | records 2.1 |
| `DecisionRecord.hidden_facts` | list of texts, optional | Sorted. A maximum of 32 names with 128 bytes each. Masked | records 2.3 (FR-007) |
| `DecisionRecord.bundle` | text | As `Bundle.number` | records 2.1 |
| `DecisionRecord.duration_us` | number, optional | Microseconds. Only for a question | records 2.1 |
| `DecisionRecord.cut` | list of texts, optional | Names of the fields that are not complete, in the order `lock`, `caller`, `hidden_facts` | records 2.3 |
| `DecisionRecord.operation` | text, optional | `dump` or `load`. Only with `admin_secret_refused` | records 2.4 |

**Transitions:** offered, then waiting in the buffer in memory, then accepted by the receiver or lost. The command `send_records` sends what waits. The node calls it once more when it stops. A full buffer loses the new record. `send_records` gives up a line or a batch that the receiver refuses for good (records 4.4), and this is lost too. A lost record counts in `records_lost`. At every moment: offered = accepted + waiting + lost (records 2.6).

## 24. Change record (`ChangeRecord`)

One (1) record for each accepted change of p2p-m (FR-048). `records.md`, section 3.2, says which fields each kind has.

| Field | Type | Rule | Source |
|---|---|---|---|
| `ChangeRecord.kind` | text | One (1) of the twenty (20) kinds | records 3.2 |
| `ChangeRecord.id` | ID | `chg_` and 26 characters. All parts of one change have the same | records 1.1 |
| `ChangeRecord.part` | number, optional | From 1. Only if the change needs more than one line | records 3.4 |
| `ChangeRecord.parts` | number, optional | Exactly when `ChangeRecord.part` is there | records 3.4 |
| `ChangeRecord.time` | time | When the save applied the change. It stays the same after a crash | records 3.1 and 3.5 |
| `ChangeRecord.credential` | text | `app_secret`, `data_pass`, `publish_pass`, `master_key`, `none`, or `host` | records 3.1 |
| `ChangeRecord.by_app` | ID, optional | Exactly with the first three (3) of these | records 3.1 |
| `ChangeRecord.bundle` | text | The number of the save with this change | records 3.1 |
| `ChangeRecord.app` | ID, optional | The app that the change is about | records 3.2 |
| `ChangeRecord.lock` | ID, optional | | records 3.2 |
| `ChangeRecord.version` | number, optional | | records 3.2 |
| `ChangeRecord.data_set` | text, optional | | records 3.3 |
| `ChangeRecord.shared_policy` | ID, optional | | records 3.2 |
| `ChangeRecord.access` | text, optional | What someone asked for or gave | records 3.2 |
| `ChangeRecord.metadata_key` | text, optional | Masked. Never the text of the pair | records 1.2 and 3.2 |
| `ChangeRecord.action` | text, optional | `set` or `removed`. Exactly with `ChangeRecord.metadata_key` | records 3.1 |
| `ChangeRecord.locks` | list of IDs, optional | Sorted. Only with `app_deleted` | records 3.2 |
| `ChangeRecord.shared_policies` | list of IDs, optional | Sorted. Only with `app_deleted` | records 3.2 |
| `ChangeRecord.replace_all` | true or false, optional | Always with `data_changed` | records 3.3 |
| `ChangeRecord.added` | list of keys, optional | Keys that were not there before. Masked. Never a value | records 3.3 |
| `ChangeRecord.changed` | list of keys, optional | Keys whose value is another one now | records 3.3 |
| `ChangeRecord.removed` | list of keys, optional | Keys that were there and are gone | records 3.3 |
| `ChangeRecord.unsure` | true, optional | p2p-m cannot say whether the change ever counted | records 3.5 |

A line has a maximum of 256 KiB, except for one (1) key that is longer alone.

**Transitions**

| State | Event | New state |
|---|---|---|
| does not exist | a save builds a root with the change | `.open` file on the disk of p2p-m |
| `.open` | the storage took both roots | `.ready` file |
| `.open` | the storage refused the root of the own part | deleted. The change never happened. If p2p-m cannot take `pending` back, the file stays (storage 8.4) |
| `.open` | `take-over` or `put-back` | copied into the file of the command, with `unsure` if the kept state is another one. Not copied if `pending` is damaged |
| `.ready` | `send_log` sent it, and the receiver accepted the complete file | deleted |

p2p-m never loses a record while its disk is there. One (1) exception: `take-over` and `put-back` do not keep the lines of a damaged `pending` (records 3.5).

## 25. Settings (`NodeSettings`, `ManageSettings`, `Place`)

Each service reads one (1) YAML file at its start. A restart is the only transition. `config.md` owns the kinds of values, the texts, and the reasons.

**Place in the storage.** `bundle` of both services and `own_part` of p2p-m have these fields.

| Field | Type | Rule | Source |
|---|---|---|---|
| `Place.endpoint` | text | Needed. `https://`, a host, and an optional port. A maximum of 255 characters | config 3 (FR-020, FR-058) |
| `Place.region` | text | Needed. `^[a-z0-9-]{1,64}$` | config 3 |
| `Place.bucket` | text | Needed. `^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$` | config 3 |
| `Place.folder` | text | Needed. A maximum of 512 characters. Example: `p2p/dev` | config 3 |
| `Place.credentials_file` | path, optional | Without it, the service uses the access of its host | config 3 and 6 (FR-058) |

**`p2p-d.yml`**

| Field | Type | Rule | Source |
|---|---|---|---|
| `NodeSettings.poll_interval` | duration | `5s`. 1 s to 1 h | config 3 (FR-050, FR-058) |
| `NodeSettings.bundle` | place | Needed with storage | config 3 (FR-058) |
| `NodeSettings.check_keys` | list of keys | Needed with storage. One (1) or two (2) different keys, 44 characters each | config 3 (FR-057) |
| `NodeSettings.environment` | text | Needed. `^[a-z0-9]{1,32}$` | config 3 (FR-059) |
| `NodeSettings.certificate_file` | path | Needed | config 3 (FR-020) |
| `NodeSettings.certificate_key_file` | path | Needed | config 3 (FR-020) |
| `NodeSettings.standalone` | `true`, optional | Never together with `poll_interval`, `bundle`, `check_keys`, or `start_wait` | config 4 (FR-015, FR-058) |
| `NodeSettings.start_wait` | duration | `10s`. 1 s to 5 min | config 3 (FR-053) |
| `NodeSettings.admin_secret_file` | path, optional | Without it, the node refuses every dump and load | config 3 (FR-014) |
| `NodeSettings.listen` | address | `0.0.0.0:8443` | config 3 |
| `NodeSettings.local_listen` | address | `127.0.0.1:8081`. Only an address of the loopback interface | config 3 |
| `NodeSettings.data_folder` | path | `/var/lib/p2p-d` | config 3 (FR-051) |
| `NodeSettings.records` | place for records | `stdout`. Also an absolute path or an `https://` address | records 4.1 (FR-013) |
| `NodeSettings.records_token_file` | path, optional | Only with an `https://` address in `records` | records 4.1 |
| `NodeSettings.log_level` | text | `info`. Also `error`, `warn`, or `debug` | records 6.1 |
| `NodeSettings.limits_decision_time` | duration | `100ms`. 1 ms to 10 s | config 3 (FR-011) |
| `NodeSettings.limits_decision_steps` | number | `100000`. 1,000 to 100,000,000 | config 3 (FR-011) |
| `NodeSettings.limits_decision_memory` | size | `4MiB`. 1 MiB to 1 GiB | config 3 (FR-011) |
| `NodeSettings.limits_question_size` | size | `64KiB`. 1 KiB to 16 MiB | config 3 (FR-008) |
| `NodeSettings.limits_wait_when_busy` | duration | `50ms`. 1 ms to 1 s | config 3 (FR-012) |
| `NodeSettings.limits_decisions_at_once` | number | Four (4) times the processors. 1 to 100,000 | config 3 (FR-012) |
| `NodeSettings.limits_decisions_at_once_per_lock` | number | The number of processors. 1 to 100,000. The node lowers it to the total | config 3 (FR-012) |
| `NodeSettings.limits_decisions_at_once_per_version` | number | Half of the processors, at least 1. 1 to 100,000. The node lowers it to the limit for a lock | config 3 (FR-012) |

**`p2p-m.yml`**

| Field | Type | Rule | Source |
|---|---|---|---|
| `ManageSettings.bundle` | place | Needed | config 5 (FR-049) |
| `ManageSettings.own_part` | place | Needed. Not the same endpoint and bucket as `bundle` | config 5 (FR-049) |
| `ManageSettings.signing_key_file` | path | Needed. Its public key is one of `check_keys` | config 5 and 7 (FR-057) |
| `ManageSettings.check_keys` | list of keys | Needed. As on a node | config 5 (FR-057) |
| `ManageSettings.environment` | text | Needed. As on a node | config 5 (FR-059) |
| `ManageSettings.certificate_file` | path | Needed | config 5 (FR-020) |
| `ManageSettings.certificate_key_file` | path | Needed | config 5 (FR-020) |
| `ManageSettings.listen` | address | `0.0.0.0:8444` | config 5 |
| `ManageSettings.local_listen` | address | `127.0.0.1:8082`. Only an address of the loopback interface | config 5 |
| `ManageSettings.data_folder` | path | `/var/lib/p2p-m` | config 5 (FR-056) |
| `ManageSettings.change_log` | place for records | `stdout`. As `records` on a node | records 4.1 (FR-048) |
| `ManageSettings.change_log_token_file` | path, optional | Only with an `https://` address in `change_log` | records 4.1 |
| `ManageSettings.log_level` | text | As on a node | records 6.1 |
| `ManageSettings.compare_interval` | duration | `1m`. 5 s to 10 min | config 5 (FR-056) |
| `ManageSettings.limits_apps` | number | `10000`. 1 to 1,000,000 | config 5 (FR-030) |
| `ManageSettings.limits_locks_per_app` | number | `100`. 1 to 1,000,000 | config 5 (FR-030) |
| `ManageSettings.limits_lock_space_per_app` | size | `50MiB`. 1 MiB to 2 GiB | config 5 (FR-030) |
| `ManageSettings.limits_shared_policies_per_app` | number | `100`. 1 to 1,000,000 | config 5 (FR-030) |
| `ManageSettings.limits_shared_policy_space_per_app` | size | `5MiB`. 1 MiB to 2 GiB | config 5 (FR-030) |
| `ManageSettings.limits_bundle_size` | size | `250MiB`. 1 MiB to 2 GiB | config 5 (FR-030) |

In the column "Rule", the first value is the default. "Needed" means that there is no default. An unknown, repeated, empty, or wrong setting stops the start (FR-058).

## 26. Snapshot (`Snapshot`)

What a node holds in memory for one (1) bundle. It is read-only. A question loads the pointer one (1) time and uses this snapshot to its end (FR-010).

| Field | Type | Rule | Source |
|---|---|---|---|
| `Snapshot.bundle` | text | As `Bundle.number`. Every answer and every record names it | **here** (FR-005) |
| `Snapshot.saved_at` | time | `Root.saved_at`. On a standalone node, the time of the load | records 7.2 (FR-055) |
| `Snapshot.apps` | map from digest to app | Key: the 32 bytes of the digest of the app pass | credentials 4 (FR-016) |
| `Snapshot.locks` | map from ID to lock | With associations, current version, highest version, and versions | **here** (FR-002) |
| `Snapshot.programs` | map from digest to program | One (1) compiled program for each different policy file. All values are frozen | policy 8 (FR-012, FR-063) |
| `Snapshot.tables` | table for each filled data set of each version | Ready before the first question. Gives entries in the order of the keys | **here** (FR-004, FR-012) |
| `Snapshot.refused` | list of versions | Versions whose check failed. On a node, questions about them get `0001-422-08` | policy 11 (FR-052) |

A version whose data does not fit its contract keeps all its entries in memory, also in p2p-m, because a dump must be complete.

**Transitions**

| State | Event | New state |
|---|---|---|
| none, the node is not ready | the first usable bundle is complete in memory | in use |
| in use | a newer bundle is complete in memory | the new snapshot is in use. Running questions end on the old one |
| in use | a bundle or a load is refused | the same snapshot |
| in use | a refused version loads at last | a new snapshot with the same number and one (1) version less in `Snapshot.refused` |
| p2p-m only: before a save | a version that this save adds does not load | p2p-m leaves out this publication, and saves the other changes (storage 8.1) |
| p2p-m only: before a save | an older version does not load | the version is in `Snapshot.refused`, and the save goes on |
| in use | the storage is away, or the disk is full | the same snapshot, without a time limit (FR-051, FR-053) |

Nobody ever changes a snapshot. Memory goes when the last question on it has ended.

## 27. Rules that have their only source here

No other document has these. All of them are choices of this document and need the same confirmation as the rest of the plan.

| Rule | Reason | Section |
|---|---|---|
| A new ID has 26 characters after its prefix: ten (10) for the time and sixteen (16) for 80 random bits, as in `records.md`, section 1.1. The IDs of apps, locks, and shared policies all come from `internal/common/ident` | p2p keeps no list of deleted IDs. Only randomness then prevents that an ID comes back (FR-028). The eight (8) characters in the examples are too few | 3, 5, 14 |
| How the bytes of a version, a lock, and a shared policy are counted. The description of each version counts in its lock | Two (2) agents would count differently. Without the descriptions, many long ones would fill the own part | 7, 14 |
| The texts in `details` for contracts, entries, keys, `needs_confirm`, and a loaded document, with their order and the maximum of 100 | p2p-m, a node, and `p2p check` must write the same words | 9, 11, 16 |
| Null anywhere in a contract is `bad_request`, and a description of a data set can be empty | The strict JSON reader refuses null in all requests. The API sets no length | 9 |
| Which success code `change_data` gives if two (2) fit, what a missing `put` or `remove` means, and what a change without content does | The API does not say it | 10 |
| Which limits count for which operation, and that no limit stops a change that leaves `Lock.space` the same or smaller | `Bundle.size` can grow with a removal | 16 |
| A contract has a maximum of 262,144 bytes and 32 levels, and an object in a shape has a maximum of 256 fields | A reader must be able to stop. The levels are those of a fact and of an output | 9 |
| `items` only with `list`, `fields` only with `object`, `optional: true` only in `fields` | Everything else has no effect, so it is a mistake of the author | 9 |
| Which mistakes in a contract and in an entry are `bad_request`, and which are `check_failed` | The first group is what the strict JSON reader finds, for all requests in the same way | 9, 11 |
| "Newest version" means the highest number that is still there | After a deletion, the number of the lock no longer shows it | 5 |
| The master key also meets the limits of an app that it makes an owner | FR-030 says both "only the limit on the whole bundle" and "MUST refuse to make an app an owner" | 16 |
| The number in the message of `over_limit` comes from the setting, and how it is written | A team can change each limit, and two (2) agents would write it differently | 16 |
| The messages of p2p-d for a wrong question, a wrong document, and the number of mistakes | The API has only two (2) of them as examples, and two (2) agents would write the others differently | 16 |
| The messages of p2p-m for cases without an example in the API file | The same | 16 |
| The fields of a snapshot | They are only in memory, so no format document names them | 26 |
| A repeated name in `key` is allowed | p2p gives the names no meaning | 9 |
| An empty `reason` counts as missing, and a `reason` that does not belong to a request is ignored | The storage has no empty optional field | 13 |

## 28. Rules that hold for every stored state

A test checks them after every change of its random sequences. A wrong one is a mistake in p2p. When p2p-m loads a state, it also checks the rules 2, 3, and 5 to 9, as far as the shards show them. A state that breaks one is a damaged file.

1. Every reference names a file that is there, with this digest and this size.
2. `Lock.highest_version` is at least every number in `Lock.versions`, and lower than `Lock.next_version`.
3. `Lock.current_version` is missing, or names a version in `Lock.versions` whose data sets are all filled.
4. The names in `Version.data` of the own part, in the contract, and in `PolicyFile.data` are the same.
5. The names in `Lock.data_sets` are those of all its versions together. Each count is at least every `DataSet.changed` of this name in this lock.
6. No count in an entry, a mark, or a data set is higher than `Root.count`.
7. `Association.asks_for` is missing or higher than `Association.access`. An owner thus never has a waiting request.
8. Every `Association.app` and every `SharedPolicy.app` is an app that is there. `Version.shared_by` can name a deleted app.
9. No digest of a secret or a pass is there two (2) times.
10. The bundle is exactly what `storage-format.md`, section 6.6, makes from the own part.
