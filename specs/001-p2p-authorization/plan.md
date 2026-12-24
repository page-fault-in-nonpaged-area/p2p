# Implementation Plan: p2p authorization

**Branch**: `main` | **Date**: 2026-12-22 | **Spec**: [spec.md](./spec.md)

**Input**: [spec.md](./spec.md), with the reasons in [decisions.md](./decisions.md)

**Status**: Both services, the command `p2p`, and the guard are built, and all six user stories work together. The code of p2p-m keeps its state in files. This plan describes p2p-m with Postgres, and the tasks of phase 10 build it. [tasks.md](./tasks.md) has a tick for each finished part. Five (5) more tasks are open, and no code is missing for them: the ten rounds of the speed comparison with OPA (T049), the ten rounds of the faults (T051), a real storage (T052), 100 nodes at the same time (T054), and a review from outside (T055). [proof/RESULTS.md](../../proof/RESULTS.md) has the result for each success criterion.

## Summary

p2p decides, close to each app, whether a caller can pass a lock. It has three parts:

- **p2p-d**, the node. It holds one complete bundle in memory, runs the Starlark policy of the version that the app asks for, and answers. It has four operations.
- **p2p-m**, the management service. Teams create apps, locks, versions, data, and associations there. It has 27 operations. It keeps everything in a Postgres database, and several p2p-m can use the same database. A bundle release writes signed files into a storage that speaks the S3 protocol.
- **guard**, a small Go package. It runs a block of code only if the answer was exactly `true`.

The two services never talk to each other. The storage is the only place where they meet. A bundle is a signed root file that names every other file by its SHA-256. A node downloads what changed, prepares it beside the running decisions, and swaps one pointer. p2p-m can make the whole bundle again from its database.

Three choices carry the speed: every policy is compiled before a question arrives, a data set is one compact block of memory without pointers, and nothing on the path of a question waits for the network or the disk.

One choice carries the simplicity: no program does anything by itself. Everything happens because a request arrives, because the program starts, or because it stops. A scheduler in the container calls the periodic operations over a local port (FR-065).

## Technical Context

**Language/Version**: Go 1.26 for both services and the command `p2p`. The guard supports Go 1.25 and later.

**Primary Dependencies**: `go.starlark.net` (pinned commit `43101ead1d42`), `fasthttp` with `fasthttp/router`, `aws-sdk-go-v2`, `go.yaml.in/yaml/v4`, and `github.com/go-json-experiment/json` for strict JSON. p2p-m also needs `github.com/jackc/pgx/v5` for Postgres. The guard has no dependency. [research.md](./research.md) has the versions and the reasons.

**Storage**: The state of p2p-m is in Postgres 15 or newer, in normal tables without an extension. [database.sql](./contracts/database.sql) has them. The bundle is files named after their SHA-256, and one signed root, in a storage that speaks the S3 protocol (R2, S3). It only has to read, write, delete, and list objects. [storage-format.md](./contracts/storage-format.md) has the exact form.

**Testing**: `go test` with the examples of the contracts, fuzz tests for everything that reads foreign bytes, the race detector, and programs over both services: end to end, comparison with OPA, faults, delivery, and size. Tests of the tables run on a real Postgres. The tests run on one test machine.

**Target Platform**: Linux servers, amd64 and arm64, as images or as plain programs. The guard and the command `p2p` also run on macOS.

**Project Type**: Two network services, one command, and one library, in two code repositories. This repository holds the specification and the proof over both.

**Performance Goals**: SC-001: match or beat OPA v1.23.3 on every published check. SC-005: 100 nodes apply a change within ten seconds after p2p-m acknowledged it. FR-026: a check in the guard ends within 200 ms.

**Constraints**: SC-011: under 1 GB of memory for 10,000 locks with 20,000 versions. A node decides without the storage and without p2p-m for as long as needed (FR-053). R2 accepts one write each second for the same object, so p2p-m writes one root each second at most.

**Scale/Scope**: 100 nodes, 10,000 locks, 20,000 versions, data sets of up to 1,000,000 entries. 6 user stories, 31 operations of the two APIs, 5 operations for the scheduler, and 7 commands on the host.

## Constitution Check

*Source: [constitution.md](../../.specify/memory/constitution.md), version 1.0.0. Checked before the research, after the design, again after the project owner asked for two repositories and for no background work, and again for Postgres.*

| Principle | How the plan keeps it | Result |
|---|---|---|
| I. Closed Unless the Answer Is Yes | The guard has one place that runs the block, after one comparison with `true`. Each way to fail has a named test ([guard.md](./contracts/guard.md)). | Pass |
| II. A Published Version Never Changes | A version points to files named after their SHA-256. No operation replaces one. Version numbers only go up ([storage-format.md](./contracts/storage-format.md)). A person with rights in the database can still change a version with SQL (FR-066). The log of changes shows it. | Pass for p2p. Open for changes by hand, see below |
| III. A Decision Only Reads | One read-only snapshot for each question. Policies get no function that reads anything else ([policy-file.md](./contracts/policy-file.md)). | Pass |
| IV. Decisions Continue Without the Management | A node saves its bundle on its own disk and starts from it. There is no address of p2p-m in its settings ([config.md](./contracts/config.md)). A dead scheduler makes a node degraded, and it goes on answering. | Pass |
| V. Two Levels of Authority, and Secrets Shown Once | Only digests are stored. One function hides credentials in every text ([credentials.md](./contracts/credentials.md)). The local port has no credential, because only the host or the container can reach it, and it gives no data. The rights of a person in the database come from Postgres, and stand outside of the two levels (FR-066). | Pass for p2p. Open for changes by hand, see below |
| VI. Small Surface | 4 and 27 operations. Of the periodic operations, only `release_bundle` is a part of an API, because a person must be able to ask for the release. p2p-m has one new dependency and one more service beside it, Postgres, because several p2p-m need one common state ([decisions.md](./decisions.md#postgres-in-place-of-the-own-part)). No broker. | Pass |
| VII. Measured Against OPA | The comparison is a program of its own, with its settings, policies, and questions. [proof/RESULTS.md](../../proof/RESULTS.md) has a first measurement. | Open until the ten rounds of SC-001 have run on a quiet machine |

**Three sentences of the constitution are still open.** Only the project owner can approve an amendment.

- The technical constraints say that the storage "has conditional writes". p2p-m needs none ([decisions.md](./decisions.md#no-write-with-a-condition)). A storage that has them still works.
- Principle II says that the policy and the contract of a published version never change. The API and the commands keep this. A change by hand with SQL can break it (FR-066).
- Principle V says that authority in p2p-m comes only from the secret of an app or from the master key. A person with rights in the database needs neither of them (FR-066).

## Project Structure

### Documentation (this repository)

```text
specs/001-p2p-authorization/
├── spec.md               what p2p does (FR, SC, user stories)
├── decisions.md          why, what the project owner decided, attacks on the text
├── plan.md               this file
├── research.md           technical decisions with alternatives
├── data-model.md         entities, fields, limits, and state transitions
├── quickstart.md         runnable scenarios that prove the finished system
├── tasks.md              the work, in lanes that can run at the same time
├── workflow.md           how to go on with the work with ultracode
├── contracts/
│   ├── p2p-d.openapi.yml, p2p-m.openapi.yml     the two APIs (approved, they win over all other documents)
│   ├── policy-file.md                           a policy file, its limits, and sample cases
│   ├── storage-format.md                        every file in the storage and on the disk of a node
│   ├── database.sql, database.md                all tables of p2p-m, and what a person can repair in them
│   ├── credentials.md                           secrets, passes, keys, who may do what, test vectors
│   ├── records.md                               decision records, log of changes, health texts
│   ├── config.md, p2p-d.example.yml, p2p-m.example.yml
│   ├── guard.md                                 the Go package for apps
│   ├── commands.md                              the three programs, and the local operations
│   ├── code-map.md                              every package of both code repositories
│   └── serve_swagger.py                         shows the two APIs in a browser
├── tools/                tasks.py reads and checks tasks.md
└── checklists/requirements.md
proof/                    programs that test both services together, from outside
```

### Source code (two repositories beside this one)

| Folder | Module | Holds |
|---|---|---|
| `p2p-d` | `github.com/page-fault-in-nonpaged-area/p2p-d` | The node `p2p-d`, the command `p2p` for teams, and the code that both services share |
| `p2p-d/pkg/guard` | `github.com/page-fault-in-nonpaged-area/p2p-d/pkg/guard` | The Go package for apps, with `guardtest` for their tests. A module of its own, so that an app gets none of the dependencies of the node |
| `p2p-m` | `github.com/page-fault-in-nonpaged-area/p2p-m` | The management service |

Both have the same layout:

```text
cmd/<program>/main.go                          signals, and one call into service/
config/, deploy/, docs/, make/, Makefile       example settings, image with scheduler, build
internal/common/                               helpers without rules of p2p
internal/<program>/
├── domain/v1/<package>/                       the rules, and the interfaces that they need. No input or output
├── app/command/v1/<group>/                    one file and one type for each operation, with all its answers
├── ports/v1/http/<endpoint>/, ports/v1/cli/   one folder for each address or command
├── adapters/repos/v1/<name>/                  database, storage, disk, engine, records, log
├── internalconfig/                            reads the settings
└── service/application.go                     puts everything together, starts and stops it
pkg/                                           only in p2p-d: opens shared code for p2p-m
third_party/p2p-d/                             only in p2p-m: a copy of that shared code
```

**Structure Decision**: Two repositories, because the code checker of the project owner allows one service, and one name in the state codes, for each repository. The shared code belongs to p2p-d, because a node decides what a valid bundle is. p2p-m holds a copy of it, `make shared` renews the copy, and `make shared-check` compares every byte. So p2p-m tests each new bundle with the code of a node before it publishes it. [code-map.md](./contracts/code-map.md) lists every package.

### Rules for the layers

| Layer | Can import | Does |
|---|---|---|
| `domain` | the standard library without input and output, `internal/common` | Types, rules, and interfaces. No goroutines |
| `app/command` | `domain`, `internal/common` | One operation in each file. It makes every check, and decides which answer the caller gets |
| `ports` | `app/command`, `internal/common`, the HTTP library | Gives the raw values of a request to exactly one command, and writes its answer |
| `adapters` | `domain`, `internal/common`, external packages | Never a command, a port, the settings, or another adapter. It reports a failure, and never writes a line of the log |
| `service` | everything | Joins the parts, opens the ports, and stops them |

The code checker tests these rules in both repositories.

### Periodic work

| Program | Operation on the local port | What it does | Called |
|---|---|---|---|
| p2p-d | `POST /v1/bundle/pull` | Looks for a newer bundle, tries a refused policy or a failed save again | every second |
| p2p-d | `POST /v1/records/send` | Sends the decision records that wait | every second |
| p2p-m | `POST /v1/bundle/release` | Looks at the bundle in the storage, and brings every change there that waits | every second |
| p2p-m | `POST /v1/log/send` | Sends the log of changes | every second |
| p2p-m | `POST /v1/storage/clean` | Deletes files that nothing uses any more | every minute |

The program decides what is due. A second call at the same time answers at once. If several p2p-m use one database, each piece of work runs in one of them at a time. Without a call for sixty seconds, the health check is degraded. The image has the scheduler and its table, so a team starts one container and nothing else ([commands.md](./contracts/commands.md), section 1.8).

## Rules for everyone who changes the code

1. **The task is the scope.** Read the task, the documents that it names, and its requirements. Do not build more.
2. **One owner for each file.** Work in a copy of your own. If you need a change elsewhere, report it. One person puts the copies together.
3. **The documents decide.** If two documents disagree, or one has a gap, the order is: API files, `spec.md`, the other contracts, `data-model.md`, this plan. Report the place. Never fill a gap in silence.
4. **Every text, limit, and order comes from a contract**, word for word, and stands one time in the code.
5. **A test must fail when the behaviour is wrong.** Use the examples of the contracts. A test that is skipped, or a pattern that matches no test, proves nothing.
6. **No comments in Go files**, except directives. Names, `Example` tests, and Markdown explain the code.
7. **No secrets**: only the test vectors of `credentials.md`. No real key, also not for a moment.
8. **No fixed ports, no sleeping tests, no leftovers.** Use port 0, `testing/synctest`, and `t.TempDir()`. End every process that you start.
9. **Errors keep blocks closed.** If you are not sure what an error should do, the block stays closed and the question gets an error.
10. **No goroutine outlives the call that started it**, and no program starts work of its own.
11. **Somebody else checks each part.** The second person reads the contract first, attacks the code, and repairs what is wrong with a test that fails without the repair.
12. **Tests run on the test machine**, never more than its share. Measurements run alone.

## How the work is divided

[tasks.md](./tasks.md) is the only source of the work. A **lane** is a list of tasks for one agent, with files that no other lane touches at the same time. [workflow.md](./workflow.md) says how to start the lanes.

| Step | What is built |
|---|---|
| Declarations | The types, the interfaces, and every answer of a service, with empty bodies. The code checker passes. From here on, lanes do not wait for each other |
| Shared code | Strict JSON, credentials, contracts, policies, bundles, the engine, the client for the storage |
| p2p-d | Settings, records, decisions, health, ports, bundles, disk, the command `p2p`, the guard, the image. **This is the first result to show** (User Story 1) |
| p2p-m | Rules, state, saving, log of changes, operations, commands on the host, the image (User Stories 2 to 6) |
| p2p-m on Postgres | The tables, the changes, the bundle release, settings, commands on the host, the image, and the proof with several p2p-m |
| Proof | End to end, comparison with OPA, faults, delivery, size |

## Complexity Tracking

No principle is violated. These parts are more complex than the simplest thing that could work, so their reason is here:

| Part | Why needed | Simpler alternative, and why not |
|---|---|---|
| Own table for data sets | With 1,000,000 entries, the process of the test server needed 97 MB instead of 498 MB, and a changed value was in place after 2.6 ms instead of 482 ms (measured, [decisions.md](./decisions.md#the-form-in-memory)) | Starlark dictionaries. Slower to change, and five times the memory |
| Guards around Starlark operations | A single operation can otherwise use memory or time without a limit, and a step counter alone does not see it | Only the step limit of the library. One line of a policy could then stop a node |
| Bundle in many files | One changed entry must not make 100 nodes download everything (SC-005) | One file for the whole bundle. 84 MB for each change and node, calculated for SC-011 |
| Postgres beside p2p-m | Several p2p-m must share one state, and a person must be able to repair it with SQL (FR-066) | Files in the storage and on the host. Only one p2p-m could then run |
| One row for each entry | A person can repair an entry, and a small change is fast (measured, [research.md](./research.md#8-postgres)) | Blocks of entries. A large copy would be faster, but nobody could repair an entry with SQL |
| One lock on one row for all changes | A bundle must have exactly the changes up to its number, and a limit must hold when many requests come at once | A lock for each lock of p2p. The number would then not say which changes a bundle has |
| A copy of the shared code in p2p-m | The code checker refuses a module outside of the repository, and a private module server would be one more thing to run | One repository. The checker allows one service for each repository |
| A scheduler in the image | An ordinary cron has steps of one minute, which is too slow for SC-005 | A loop inside the program. The project owner asked for no background work |
| A library for JSON that can still change | The standard library of Go 1.26 accepts repeated names and other capital letters in names. A question could then mean two things | A reader of our own. More code, and more mistakes |
