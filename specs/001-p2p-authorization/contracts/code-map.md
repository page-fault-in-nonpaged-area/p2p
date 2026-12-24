# Map of the code

This page says where each part of p2p is, and which contract it follows. `lib/` below a package belongs to this package, and nobody else can use it. The layers and their rules are in [plan.md](../plan.md#rules-for-the-layers).

## `p2p-d`

| Package | What it does | Contract |
|---|---|---|
| `cmd/p2p` | The same for the command `p2p` | commands.md 2 |
| `cmd/p2p-d` | Signals, and one call into `service` | commands.md 4 |
| `internal/common/commandline` | Options of a command, and the text for wrong ones | commands.md 1 |
| `internal/common/exitcode` | The exit code for each kind of end | commands.md 1.2 |
| `internal/common/ident` | IDs that sort by their time | records.md 1 |
| `internal/common/state` | The form of a state code and of a result. The code checker gives this file | spec.md FR-059 |
| `internal/common/strictjson` | JSON without unknown, repeated, or wrongly written names, and the canonical form | storage-format.md 1 |
| `internal/common/timing` | Durations in answers and records, waiting times with a random part | storage-format.md 9.1 |
| `internal/common/watched` | A file on the host that a program looks at again: what it holds, and whether it changed | config.md 7 |
| `internal/common/yamlfile` | Settings from YAML, with a text and a line for each mistake | config.md 2 and 9 |
| `internal/p2p-d/adapters/infra/goruntime` | The memory limit of the Go runtime | config.md 10 |
| `internal/p2p-d/adapters/repos/v1/console` | What the command `p2p` prints and reads | commands.md 1.3 |
| `internal/p2p-d/adapters/repos/v1/engine` | Runs policies: compiles, prepares data, and stops a policy at its limits | policy-file.md |
| `internal/p2p-d/adapters/repos/v1/eventlog` | The log for people, one JSON line for each event | records.md 6 |
| `internal/p2p-d/adapters/repos/v1/healthboard` | What each part last reported about its health | records.md 7 |
| `internal/p2p-d/adapters/repos/v1/hostfiles` | The certificate and the admin secret. It reads both again when they change | config.md 7 |
| `internal/p2p-d/adapters/repos/v1/memory` | The bundle in use, and the places for decisions | config.md 5 |
| `internal/p2p-d/adapters/repos/v1/nodedisk` | The saved bundle on the disk of the node | storage-format.md 9.3 and 10 |
| `internal/p2p-d/adapters/repos/v1/objectstore` | The client for a storage that speaks S3 | storage-format.md 8.3, 8.4, 8.7 |
| `internal/p2p-d/adapters/repos/v1/recordbuffer` | Records that wait for the next call of the scheduler | records.md 2.5 |
| `internal/p2p-d/adapters/repos/v1/recordlog` | Sends records to stdout, a file, or an address | records.md 4 and 5 |
| `internal/p2p-d/adapters/repos/v1/toolfiles` | The files that the command `p2p` reads and writes | commands.md 1.3 and 2 |
| `internal/p2p-d/app/command/v1` | All operations of both programs in one place | plan.md |
| `internal/p2p-d/app/command/v1/bundle` | `pull_bundle`, `load_bundle`, `dump_bundle` | storage-format.md 9 and 10 |
| `internal/p2p-d/app/command/v1/credential` | `make_pass`, `make_credentials`, `make_admin_secret`, `make_signing_key` | commands.md 2 |
| `internal/p2p-d/app/command/v1/decision` | `ask`: the decision | p2p-d.openapi.yml |
| `internal/p2p-d/app/command/v1/health` | `check_health` | records.md 7.2 |
| `internal/p2p-d/app/command/v1/policy` | `check_policy`: what `p2p check` finds in a policy | commands.md 2, policy-file.md 10 |
| `internal/p2p-d/app/command/v1/records` | `send_records` | records.md 2.5 |
| `internal/p2p-d/domain/v1/bundle` | Every file of a bundle, its signature, and the document of a standalone node | storage-format.md 1 to 7 |
| `internal/p2p-d/domain/v1/console` | What an operation needs from a terminal | commands.md 1.3 |
| `internal/p2p-d/domain/v1/contract` | The contract of a data set, and whether an entry fits it | data-model.md 9 and 11 |
| `internal/p2p-d/domain/v1/credential` | Secrets, passes, keys, and proofs. `Hide` removes them from any text | credentials.md |
| `internal/p2p-d/domain/v1/event` | Every line of the log of the node | records.md 6.3 |
| `internal/p2p-d/domain/v1/health` | Every text of the health check, their order, and what counts as `not_ready` | records.md 7.2 |
| `internal/p2p-d/domain/v1/hostfile` | What an operation needs from files of the host | commands.md 1.3 |
| `internal/p2p-d/domain/v1/policy` | What a policy declares, gets, and gives back, and the built-in policies | policy-file.md |
| `internal/p2p-d/domain/v1/records` | Decision records, and what happens with a batch after each answer | records.md 2, 4, 5 |
| `internal/p2p-d/domain/v1/refusal` | The reason why an operation refuses something | p2p-d.openapi.yml |
| `internal/p2p-d/domain/v1/snapshot` | The loaded bundle that answers questions, and how it comes from files | storage-format.md 9.1 and 9.2 |
| `internal/p2p-d/internalconfig` | `p2p-d.yml` with every default and limit | config.md |
| `internal/p2p-d/internalconfig/forms` | The form of durations, sizes, counts, paths, and names in both settings files | config.md 9 |
| `internal/p2p-d/internalconfig/regularfile` | Reads a file of the host up to its limit, and never waits for a file that is not a regular one | config.md 7 |
| `internal/p2p-d/ports/v1/cli` | The commands of `p2p`, and the option of `p2p-d` | commands.md 1, 2, 4 |
| `internal/p2p-d/ports/v1/cli/*` | One folder for each command | commands.md 2 |
| `internal/p2p-d/ports/v1/http` | The public and the local server, their limits, and how an answer is written | credentials.md 8 and 9, config.md 10 |
| `internal/p2p-d/ports/v1/http/*` | One folder for each address | p2p-d.openapi.yml, commands.md 1.8 |
| `internal/p2p-d/service` | Puts everything together, starts it, and stops it | commands.md 4 |
| `internal/p2p-d/testutil/regularfiles` | The same reader of files, for tests of other packages | config.md 7 |
| `pkg/*` | Opens one package of the node for p2p-m | plan.md |

`pkg/guard` is a module of its own, the Go package for apps ([guard.md](./guard.md)), with `pkg/guard/guardtest`, the stand-in for their tests.

## `p2p-m`

| Package | What it does | Contract |
|---|---|---|
| `cmd/p2p-m` | Signals, and one call into `service` | commands.md 3 |
| `internal/common/exitcode` | The exit code for each kind of end | commands.md 1.2 |
| `internal/common/mistake` | A panic of one change, carried to its own request | storage-format.md 8.1 |
| `internal/common/policyform` | Reads the multipart form with a policy file | p2p-m.openapi.yml, policy-file.md 10 |
| `internal/common/requestbody` | Reads the body of a request up to its limit | p2p-m.openapi.yml |
| `internal/common/state` | The form of a state code and of a result. The code checker gives this file | spec.md FR-059 |
| `internal/p2p-m/adapters/repos/v1/console` | What a host command prints and asks | commands.md 1.3 to 1.6 |
| `internal/p2p-m/adapters/repos/v1/eventlog` | The log for people, one JSON line for each event | records.md 6 |
| `internal/p2p-m/adapters/repos/v1/hostfiles` | The certificate. It reads both files again when they change | config.md 7 |
| `internal/p2p-m/adapters/repos/v1/postgres/state` | Everything that p2p-m keeps in Postgres, and everything that it reads and writes in the storage. It has `lib/database` (the address, the connections, the password file, and every transaction), `lib/schema` (the tables), `lib/storage` (the root, the upload, and the list), `lib/changelog` (the lines that wait), `lib/together` (requests that share one read), and `lib/board` (what the health check shows) | database.sql, data-model.md, storage-format.md 7 and 8, config.md 5 and 7 |
| `internal/p2p-m/adapters/repos/v1/toolfiles` | The file that a host command creates for a new key | commands.md 1.3 |
| `internal/p2p-m/app/command/v1` | All operations in one place | plan.md |
| `internal/p2p-m/app/command/v1/apps` | The five operations for apps | p2p-m.openapi.yml, credentials.md 9 and 10 |
| `internal/p2p-m/app/command/v1/associations` | List, give, and end access to a lock | p2p-m.openapi.yml, credentials.md 10 |
| `internal/p2p-m/app/command/v1/entries` | Read and change the data of a version | p2p-m.openapi.yml, data-model.md 10 to 12 |
| `internal/p2p-m/app/command/v1/health` | `check_health` | records.md 7.3 |
| `internal/p2p-m/app/command/v1/host` | `init`, `master_key` | commands.md 3 |
| `internal/p2p-m/app/command/v1/locks` | The five operations for locks | p2p-m.openapi.yml, credentials.md 9 and 10 |
| `internal/p2p-m/app/command/v1/sharedpolicies` | The five operations for shared policies | p2p-m.openapi.yml, data-model.md 14 |
| `internal/p2p-m/app/command/v1/upkeep` | `release_bundle`, `clean_storage`, `send_log` | commands.md 1.8, p2p-m.openapi.yml |
| `internal/p2p-m/app/command/v1/versions` | Publish, show, switch, and delete versions of a policy | p2p-m.openapi.yml, data-model.md 6 and 7 |
| `internal/p2p-m/domain/v1/access` | Who may do what, and what `set_access` and `end_access` do | credentials.md 5 and 10 |
| `internal/p2p-m/domain/v1/app` | An app | data-model.md 3 |
| `internal/p2p-m/domain/v1/console` | What an operation needs from a terminal | commands.md 1.3 to 1.6 |
| `internal/p2p-m/domain/v1/event` | Every line of the log of p2p-m | records.md 6.3 |
| `internal/p2p-m/domain/v1/form` | Every text for a wrong request | credentials.md 9, p2p-m.openapi.yml |
| `internal/p2p-m/domain/v1/health` | Every text of the health check, their order, and what counts as `not_ready` | records.md 7.3 |
| `internal/p2p-m/domain/v1/hostfile` | What an operation needs from files of the host | commands.md 1.3 |
| `internal/p2p-m/domain/v1/installation` | The installation, and what the host commands do | commands.md 3 |
| `internal/p2p-m/domain/v1/journal` | The records of all changes | records.md 3 |
| `internal/p2p-m/domain/v1/lock` | A lock with its access, versions, data, and revisions | data-model.md 5 to 7 and 10 to 13 |
| `internal/p2p-m/domain/v1/metadata` | Metadata of apps and locks | data-model.md 3 |
| `internal/p2p-m/domain/v1/refusal` | The reason why an operation refuses something, and how numbers look in a text | p2p-m.openapi.yml |
| `internal/p2p-m/domain/v1/registry` | What a request loads (`Needs`), the draft of a change (`Draft`), what the store then writes (`Changes`), all rules for a change, and all limits | credentials.md 9 and 10, data-model.md 16 |
| `internal/p2p-m/domain/v1/release` | Judges the root in the storage, decides what is due, and makes the shards with their sizes. It reads and writes nothing itself | storage-format.md 4, 5, and 8 |
| `internal/p2p-m/domain/v1/sharedpolicy` | A shared policy | data-model.md 14 |
| `internal/p2p-m/internalconfig` | `p2p-m.yml` with every default and limit | config.md |
| `internal/p2p-m/ports/v1/cli` | The commands of `p2p-m` | commands.md 1 and 3 |
| `internal/p2p-m/ports/v1/cli/*` | One folder for each command | commands.md 3 |
| `internal/p2p-m/ports/v1/http` | The public and the local server, their limits, and how an answer is written | credentials.md 8 and 9, config.md 10 |
| `internal/p2p-m/ports/v1/http/*` | One folder for each address | p2p-m.openapi.yml, commands.md 1.8 |
| `internal/p2p-m/service` | Puts everything together, starts it, and stops it | commands.md 3.3 |
| `internal/p2p-m/testutil/api` | Compares answers with the API file, in tests | p2p-m.openapi.yml |
| `internal/p2p-m/testutil/memory` | A store in memory with the same rules, for the tests of commands and ports | data-model.md |
| `internal/p2p-m/testutil/postgres` | A database of its own for each test, on the server that `P2P_TEST_DATABASE` names | database.md |

`third_party/p2p-d` is a copy of the packages behind `pkg/` of p2p-d. `make shared` writes it again.
