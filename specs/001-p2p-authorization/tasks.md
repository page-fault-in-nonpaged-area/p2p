# Tasks: p2p authorization

**Input**: The documents in `specs/001-p2p-authorization/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [data-model.md](./data-model.md), [research.md](./research.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md)

**Tests**: Wanted. The specification asks for them, so every task includes its tests.

**Start with ultracode**: [workflow.md](./workflow.md)

## How to read this list

- **This file is the only source of the work.** `tools/tasks.py` reads it, checks it, and says what can start.
- **A lane is the work of one agent.** Its tasks run one after the other. Lanes that do not wait for each other can run at the same time, and never change the same Go package.
- **`[P]`** means that other lanes can work at the same time as this task. `After` always counts, also with `[P]`.
- **`[US1]` to `[US6]`** name the user story.
- **Paths and commands start at the folder that holds the three repositories** `p2p`, `p2p-d`, and `p2p-m`.

| Field | Meaning |
|---|---|
| `Lane` | Who does it. One agent for each lane |
| `After` | Tasks that must be finished before |
| `Files` | The only files that this task can create or change. A name that ends with `/` means everything below it |
| `Covers` | Requirements and success criteria |
| `Read` | The documents that the task needs. Fields such as `Entity.field` are defined in `data-model.md`. A finished task can name a field that is not there any more |
| `Proof` | Commands that must pass |
| `Kind` | Missing for ordinary work. `exclusive`: alone on the test machine, by the main session. `long`: runs for hours. `person`: needs the project owner |

Only the main session ticks boxes, with `tools/tasks.py tick`, after somebody else checked the work.

---

## Phase 1: Setup

**Purpose**: The complete declarations of both services, by one agent for each. After that, nobody waits for a shared form.

### Lane `declarations-d`

Waits for: nothing

- [X] T001 Create the repository with `p2p-d/go.mod`, `p2p-d/.code-standards/config.yaml`, and the folders of plan.md, so that the code checker accepts an empty service.
  - Lane: declarations-d
  - Files: `p2p-d/go.mod`, `p2p-d/go.sum`, `p2p-d/.code-standards/config.yaml`, `p2p-d/.gitignore`, `p2p-d/.dockerignore`
  - Covers: FR-059
  - Read: `plan.md` Project Structure and Rules for the layers; `research.md` 1, 2, 13 and 18
  - Proof: `make -C p2p-d standards`
- [X] T002 Declare the whole node in `p2p-d/internal/p2p-d/`: every type and interface of the domain, every operation with all its answers in `state.go`, the ports, and `service/application.go` with start and stop. Bodies are empty. The list of state codes in `p2p-d/internal/p2p-d/app/command/registry.md` agrees with the API file.
  - Lane: declarations-d
  - After: T001
  - Files: `p2p-d/internal/p2p-d/`, `p2p-d/internal/common/`, `p2p-d/cmd/`, `p2p-d/pkg/`
  - Covers: FR-014, FR-059, FR-065
  - Read: `contracts/p2p-d.openapi.yml`; `contracts/commands.md` 1.8 and 4; `plan.md` Rules for the layers
  - Proof: `go -C p2p-d vet ./...`; `make -C p2p-d standards`

### Lane `declarations-m`

Waits for: `declarations-d`

- [X] T003 [P] Declare the whole management service in `p2p-m/internal/p2p-m/`: domain, operations with all their answers, ports for HTTP and for the host, adapters, and `service/application.go`. The shared code comes as a copy in `p2p-m/third_party/p2p-d/`.
  - Lane: declarations-m
  - After: T002
  - Files: `p2p-m/`
  - Covers: FR-028, FR-059, FR-065
  - Read: `contracts/p2p-m.openapi.yml`; `contracts/commands.md` 1.8 and 3; `plan.md` Structure Decision
  - Proof: `go -C p2p-m vet ./...`; `make -C p2p-m standards`; `make -C p2p-m shared-check`

**Checkpoint**: Both services build, the code checker accepts them, and every operation has all its answers.

---

## Phase 2: Foundational (blocks all user stories)

**Purpose**: The code that both services share. It lives in p2p-d, because a node decides what a valid bundle is.

### Lane `common`

Waits for: `declarations-d`

- [X] T004 [P] Write the helpers on values in `p2p-d/internal/common/strictjson/`, `p2p-d/internal/common/ident/`, `p2p-d/internal/common/timing/`, and `p2p-d/internal/common/yamlfile/`: strict and canonical JSON, IDs that sort by time, durations, and YAML settings with a text for each mistake.
  - Lane: common
  - After: T002
  - Files: `p2p-d/internal/common/strictjson/`, `p2p-d/internal/common/ident/`, `p2p-d/internal/common/timing/`, `p2p-d/internal/common/yamlfile/`
  - Covers: FR-008, FR-038, FR-058
  - Read: `contracts/records.md` 1; `contracts/storage-format.md` 1; `contracts/config.md` 2 and 9
  - Proof: `go -C p2p-d test -count=1 ./internal/common/...`
- [X] T005 [P] Write secrets, passes, keys, and proofs in `p2p-d/internal/p2p-d/domain/v1/credential/`, with every test vector of the contract, and with `Hide`, which replaces each credential in a text.
  - Lane: common
  - After: T004
  - Files: `p2p-d/internal/p2p-d/domain/v1/credential/`
  - Covers: FR-016, FR-017, FR-018, FR-019, FR-062
  - Read: `contracts/credentials.md` 1 to 7. Fields: `Secret.text`, `Secret.app_pass`, `Secret.data_pass`, `Secret.publish_pass`, `MasterKey.text`, `AdminSecret.text`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/credential`

### Lane `contract`

Waits for: `declarations-d`

- [X] T006 [P] Write contracts and entries in `p2p-d/internal/p2p-d/domain/v1/contract/`: read a contract, name all its mistakes, compare entries with it, and bring keys and values into their canonical form.
  - Lane: contract
  - After: T002
  - Files: `p2p-d/internal/p2p-d/domain/v1/contract/`
  - Covers: FR-038
  - Read: `data-model.md` 9 and 11. Fields: `Contract.name`, `Contract.description`, `Contract.key`, `Contract.value`, `Contract.size`, `Shape.type`, `Shape.items`, `Shape.fields`, `Shape.optional`, `Shape.levels`, `Entry.key`, `Entry.value`, `Entry.count`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/contract`
- [X] T007 [P] Write the built-in policy `caller_listed` and the comparison of facts with their declaration in `p2p-d/internal/p2p-d/domain/v1/policy/`.
  - Lane: contract
  - After: T006
  - Files: `p2p-d/internal/p2p-d/domain/v1/policy/`
  - Covers: FR-007, FR-061
  - Read: `contracts/policy-file.md` 1 to 4 and 11; `data-model.md` 8 and 15. Fields: `BuiltInPolicy.name`, `BuiltInPolicy.file`, `BuiltInPolicy.contract`, `Fact.name`, `Fact.type`, `Fact.required`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/policy`

### Lane `bundle`

Waits for: `common`, `contract`

- [X] T008 [P] Write every file of the storage in `p2p-d/internal/p2p-d/domain/v1/bundle/`: roots with signature, shards, parts, and the document of a standalone node, byte for byte like the examples.
  - Lane: bundle
  - After: T005, T007
  - Files: `p2p-d/internal/p2p-d/domain/v1/bundle/`
  - Covers: FR-019, FR-050, FR-057, FR-063
  - Read: `contracts/storage-format.md` 1 to 7 and 10. Fields: `Root.payload_type`, `Root.signature`, `Root.format`, `Root.installation`, `Root.series`, `Root.count`, `Root.saved_at`, `Root.shards`, `Root.bundle`, `Root.master_key_digest`, `Root.revision_key`, `Root.size`, `Shard.number`, `Shard.apps`, `Shard.locks`, `Shard.shared_policies`, `Part.first`, `Part.entries`, `Part.sha256`, `Part.size`, `Part.bundle`, `Part.removed`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/bundle`

### Lane `engine`

Waits for: `contract`

- [X] T009 [P] Write the sample policies, contracts, and questions in `p2p-d/internal/p2p-d/adapters/repos/v1/engine/testdata/` and the example policies in `p2p-d/examples/policies/`, with their expected results.
  - Lane: engine
  - After: T007
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/engine/testdata/`, `p2p-d/internal/p2p-d/adapters/repos/v1/engine/cases_test.go`, `p2p-d/examples/policies/`
  - Covers: FR-009, FR-025
  - Read: `contracts/policy-file.md` 12. Fields: `PolicyFile.bytes`, `PolicyFile.sha256`, `PolicyFile.nodes`, `PolicyFile.imports`, `PolicyFile.facts`, `PolicyFile.data`, `PolicyFile.evaluate`, `PolicyFile.load_steps`, `PolicyFile.load_memory`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/engine`
- [X] T010 [P] Write the engine in `p2p-d/internal/p2p-d/adapters/repos/v1/engine/`: compile a policy one time, prepare a data set as one block of memory, count steps, memory, and time, and stop every policy at its limit.
  - Lane: engine
  - After: T009
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/engine/`
  - Covers: FR-003, FR-004, FR-009, FR-011, SC-011
  - Read: `contracts/policy-file.md` 4 to 10; `research.md` 3 and 4
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/engine/...`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/adapters/repos/v1/engine/...`

### Lane `memory`

Waits for: `declarations-d`

- [X] T011 [P] Write the bundle in use and the places for decisions in `p2p-d/internal/p2p-d/adapters/repos/v1/memory/`: one pointer that changes in one step, and a fair queue for each lock and each version.
  - Lane: memory
  - After: T002
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/memory/`
  - Covers: FR-010, FR-012, SC-003
  - Read: `contracts/config.md` 5
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/memory`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/adapters/repos/v1/memory`

### Lane `objectstore`

Waits for: `common`

- [X] T012 [P] Write the client for the storage in `p2p-d/internal/p2p-d/adapters/repos/v1/objectstore/`: each request one time, conditions on every write of a root, a key file that can change, and one verdict for each kind of answer.
  - Lane: objectstore
  - After: T005
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/objectstore/`
  - Covers: FR-049, FR-058
  - Read: `contracts/storage-format.md` 8.3, 8.4 and 8.7; `contracts/config.md` 7; `research.md` 5 to 7. Fields: `Place.endpoint`, `Place.region`, `Place.bucket`, `Place.folder`, `Place.credentials_file`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/objectstore`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/adapters/repos/v1/objectstore`

### Lane `snapshot`

Waits for: `bundle`, `engine`

- [X] T013 [P] Write the bundle in memory in `p2p-d/internal/p2p-d/domain/v1/snapshot/`: build it from files, take over everything that did not change, refuse a wrong bundle, and refuse only the version for a policy that does not load.
  - Lane: snapshot
  - After: T008, T010
  - Files: `p2p-d/internal/p2p-d/domain/v1/snapshot/`
  - Covers: FR-012, FR-036, FR-052, FR-063
  - Read: `contracts/storage-format.md` 9.1 step 5 and 9.2. Fields: `Snapshot.bundle`, `Snapshot.saved_at`, `Snapshot.apps`, `Snapshot.locks`, `Snapshot.programs`, `Snapshot.tables`, `Snapshot.refused`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/snapshot`

**Checkpoint**: The engine runs all sample policies, and a bundle can be written, signed, read, and loaded.

---

## Phase 3: User Story 1 - Protect a block of code with a lock (Priority: P1) 🎯 MVP

**Goal**: A node answers questions about a lock, and the Go package opens a block only for `true`. This works without p2p-m.

**Independent test**: Load a bundle into a standalone node, and ask it through the guard. The scenario is in `quickstart.md`.

### Lane `settings-d`

Waits for: `common`

- [X] T014 [P] [US1] Read `p2p-d.yml` in `p2p-d/internal/p2p-d/internalconfig/`, and name each wrong setting without its value. `p2p-d/config/p2p-d.example.yml` is the example.
  - Lane: settings-d
  - After: T005
  - Files: `p2p-d/internal/p2p-d/internalconfig/`, `p2p-d/config/p2p-d.example.yml`
  - Covers: FR-015, FR-058
  - Read: `contracts/config.md` 2 to 6 and 9. Fields: `NodeSettings.poll_interval`, `NodeSettings.bundle`, `NodeSettings.check_keys`, `NodeSettings.environment`, `NodeSettings.certificate_file`, `NodeSettings.certificate_key_file`, `NodeSettings.standalone`, `NodeSettings.start_wait`, `NodeSettings.admin_secret_file`, `NodeSettings.listen`, `NodeSettings.local_listen`, `NodeSettings.data_folder`, `NodeSettings.records`, `NodeSettings.records_token_file`, `NodeSettings.log_level`, `NodeSettings.limits_decision_time`, `NodeSettings.limits_decision_steps`, `NodeSettings.limits_decision_memory`, `NodeSettings.limits_question_size`, `NodeSettings.limits_wait_when_busy`, `NodeSettings.limits_decisions_at_once`, `NodeSettings.limits_decisions_at_once_per_lock`, `NodeSettings.limits_decisions_at_once_per_version`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/internalconfig`
- [X] T015 [P] [US1] Read the files with secrets and the certificate again when they change in `p2p-d/internal/p2p-d/adapters/repos/v1/hostfiles/`, and write the log for people in `p2p-d/internal/p2p-d/adapters/repos/v1/eventlog/`.
  - Lane: settings-d
  - After: T014
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/hostfiles/`, `p2p-d/internal/p2p-d/adapters/repos/v1/eventlog/`, `p2p-d/internal/p2p-d/domain/v1/event/`
  - Covers: FR-020, FR-058
  - Read: `contracts/config.md` 7; `contracts/records.md` 6
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/hostfiles ./internal/p2p-d/adapters/repos/v1/eventlog`

### Lane `records`

Waits for: `common`

- [X] T016 [P] [US1] Write the decision records in `p2p-d/internal/p2p-d/domain/v1/records/`, the buffer in `p2p-d/internal/p2p-d/adapters/repos/v1/recordbuffer/`, the places in `p2p-d/internal/p2p-d/adapters/repos/v1/recordlog/`, and the operation `send_records` in `p2p-d/internal/p2p-d/app/command/v1/records/`.
  - Lane: records
  - After: T005
  - Files: `p2p-d/internal/p2p-d/domain/v1/records/`, `p2p-d/internal/p2p-d/adapters/repos/v1/recordbuffer/`, `p2p-d/internal/p2p-d/adapters/repos/v1/recordlog/`, `p2p-d/internal/p2p-d/app/command/v1/records/`
  - Covers: FR-013, FR-065
  - Read: `contracts/records.md` 1, 2, 4 and 5. Fields: `DecisionRecord.kind`, `DecisionRecord.id`, `DecisionRecord.time`, `DecisionRecord.node`, `DecisionRecord.app`, `DecisionRecord.lock`, `DecisionRecord.asked_current`, `DecisionRecord.version`, `DecisionRecord.caller`, `DecisionRecord.result`, `DecisionRecord.line`, `DecisionRecord.hidden_facts`, `DecisionRecord.bundle`, `DecisionRecord.duration_us`, `DecisionRecord.cut`, `DecisionRecord.operation`
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/records ./internal/p2p-d/adapters/repos/v1/recordbuffer ./internal/p2p-d/adapters/repos/v1/recordlog ./internal/p2p-d/app/command/v1/records`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/domain/v1/records ./internal/p2p-d/adapters/repos/v1/recordbuffer ./internal/p2p-d/adapters/repos/v1/recordlog ./internal/p2p-d/app/command/v1/records`

### Lane `decision`

Waits for: `contract`, `common`

- [X] T017 [P] [US1] Write the operation `ask` in `p2p-d/internal/p2p-d/app/command/v1/decision/`: who asks, which version, which facts, one snapshot from the first check to the answer, and one answer for each way to fail.
  - Lane: decision
  - After: T005, T007
  - Files: `p2p-d/internal/p2p-d/app/command/v1/decision/`
  - Covers: FR-001, FR-002, FR-003, FR-005, FR-006, FR-007, FR-008, FR-010, FR-011, FR-064
  - Read: `contracts/p2p-d.openapi.yml` ask; `contracts/credentials.md` 9; `contracts/policy-file.md` 9
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/app/command/v1/decision`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/app/command/v1/decision`

### Lane `health-d`

Waits for: `declarations-d`

- [X] T018 [P] [US1] Write the health check in `p2p-d/internal/p2p-d/domain/v1/health/`, `p2p-d/internal/p2p-d/adapters/repos/v1/healthboard/`, and `p2p-d/internal/p2p-d/app/command/v1/health/`, with every text, its order, its begin, and its end.
  - Lane: health-d
  - After: T002
  - Files: `p2p-d/internal/p2p-d/domain/v1/health/`, `p2p-d/internal/p2p-d/adapters/repos/v1/healthboard/`, `p2p-d/internal/p2p-d/app/command/v1/health/`, `p2p-d/internal/p2p-d/adapters/infra/goruntime/`
  - Covers: FR-051, FR-055, FR-065
  - Read: `contracts/records.md` 6.3 and 7
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/domain/v1/health ./internal/p2p-d/adapters/repos/v1/healthboard ./internal/p2p-d/app/command/v1/health`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/domain/v1/health ./internal/p2p-d/adapters/repos/v1/healthboard ./internal/p2p-d/app/command/v1/health`

### Lane `ports-d`

Waits for: `declarations-d`

- [X] T019 [P] [US1] Write the public port and the local port in `p2p-d/internal/p2p-d/ports/v1/http/`: strict requests, limits of time and size, answers in pieces, and a certificate that can change.
  - Lane: ports-d
  - After: T002
  - Files: `p2p-d/internal/p2p-d/ports/v1/http/`
  - Covers: FR-008, FR-014, FR-020, FR-059
  - Read: `contracts/p2p-d.openapi.yml`; `contracts/credentials.md` 8; `contracts/config.md` 10
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/ports/v1/http/...`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/ports/v1/http/...`

### Lane `node-disk`

Waits for: `bundle`

- [X] T020 [P] [US1] Save the bundle on the disk of the node in `p2p-d/internal/p2p-d/adapters/repos/v1/nodedisk/`, so that a crash at any moment leaves the old bundle or the new one, and never a mixture.
  - Lane: node-disk
  - After: T008
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/nodedisk/`
  - Covers: FR-050, FR-051, FR-057
  - Read: `contracts/storage-format.md` 9.3 and 10
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/nodedisk`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/adapters/repos/v1/nodedisk`

### Lane `bundles`

Waits for: `snapshot`, `node-disk`, `objectstore`, `memory`, `health-d`, `settings-d`, `records`

- [X] T021 [P] [US1] Write the operations `pull_bundle`, `load_bundle`, and `dump_bundle` in `p2p-d/internal/p2p-d/app/command/v1/bundle/`: what is due, what is newer, what is refused, and what is saved.
  - Lane: bundles
  - After: T011, T012, T013, T015, T016, T018, T020
  - Files: `p2p-d/internal/p2p-d/app/command/v1/bundle/`
  - Covers: FR-014, FR-015, FR-050, FR-051, FR-052, FR-053, FR-054, FR-055, FR-065, SC-005, SC-006
  - Read: `contracts/storage-format.md` 9 and 10; `contracts/commands.md` 1.8 and 4; `contracts/records.md` 2.4 and 7.2; `data-model.md` 16
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/app/command/v1/bundle`; `go -C p2p-d test -race -count=1 ./internal/p2p-d/app/command/v1/bundle`

### Lane `tool`

Waits for: `common`, `contract`

- [X] T022 [P] [US1] Write the command `p2p` in `p2p-d/cmd/p2p/`, `p2p-d/internal/p2p-d/ports/v1/cli/`, `p2p-d/internal/p2p-d/app/command/v1/credential/`, and `p2p-d/internal/p2p-d/app/command/v1/policy/`: make passes and keys, and check a policy before it is published.
  - Lane: tool
  - After: T005, T007
  - Files: `p2p-d/cmd/p2p/`, `p2p-d/internal/p2p-d/ports/v1/cli/`, `p2p-d/internal/p2p-d/app/command/v1/credential/`, `p2p-d/internal/p2p-d/app/command/v1/policy/`, `p2p-d/internal/p2p-d/adapters/repos/v1/console/`, `p2p-d/internal/p2p-d/adapters/repos/v1/toolfiles/`, `p2p-d/internal/p2p-d/domain/v1/console/`, `p2p-d/internal/p2p-d/domain/v1/hostfile/`, `p2p-d/internal/common/commandline/`, `p2p-d/internal/common/exitcode/`
  - Covers: FR-018, FR-036
  - Read: `contracts/commands.md` 1 and 2; `contracts/policy-file.md` 10
  - Proof: `go -C p2p-d test -count=1 ./cmd/p2p ./internal/p2p-d/ports/v1/cli/... ./internal/p2p-d/app/command/v1/credential ./internal/p2p-d/app/command/v1/policy`

### Lane `guard`

Waits for: `declarations-d`

- [X] T023 [P] [US1] Write the Go package for apps in `p2p-d/pkg/guard/`, with a stand-in for tests in `p2p-d/pkg/guard/guardtest/`: the block runs only after the answer `true`, and each way to fail has a test that shows it stayed closed.
  - Lane: guard
  - After: T002
  - Files: `p2p-d/pkg/guard/`
  - Covers: FR-021, FR-022, FR-023, FR-024, FR-025, FR-026, FR-027, SC-004, SC-009
  - Read: `contracts/guard.md`
  - Proof: `GOWORK=off go -C p2p-d/pkg/guard test -count=1 ./...`; `make -C p2p-d guard-test`

### Lane `image-d`

Waits for: `declarations-d`

- [X] T024 [P] [US1] Write the image with its scheduler in `p2p-d/deploy/`, and the make targets in `p2p-d/make/`: one container, a user without rights, and the stop signal goes to the service itself.
  - Lane: image-d
  - After: T002
  - Files: `p2p-d/deploy/`, `p2p-d/make/`, `p2p-d/Makefile`, `p2p-d/README.md`, `p2p-d/AGENTS.md`
  - Covers: FR-058, FR-065
  - Read: `contracts/commands.md` 1.8; `research.md` 19
  - Proof: `make -C p2p-d image`

### Lane `service-d`

Waits for: `bundles`, `decision`, `ports-d`, `engine`, `tool`, `guard`, `image-d`

- [X] T025 [P] [US1] Prove the whole node in `p2p-d/internal/p2p-d/service/`: the program as a process with TLS, a load, questions through the guard, records, health, a restart, and every way to stop.
  - Lane: service-d
  - After: T010, T017, T019, T021, T022, T023, T024
  - Files: `p2p-d/internal/p2p-d/service/`, `p2p-d/cmd/p2p-d/`
  - Covers: FR-001, FR-014, FR-020, FR-053, FR-054, SC-004, SC-006
  - Read: `contracts/commands.md` 4; `quickstart.md` User Story 1
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/service/... ./cmd/p2p-d`; `make -C p2p-d standards`

**Checkpoint**: A block of Go code is protected by a real node. This is the first result to show to the project owner.

---

## Phase 4: User Story 2 - Teams set up their own apps and locks (Priority: P2)

**Goal**: Teams create apps and locks, and approve other apps, over HTTP. Nodes take the change over from the storage.

**Independent test**: Two apps, one lock, one request, and one approval, only with the API.

### Lane `rights`

Waits for: `declarations-m`, `common`

- [X] T026 [P] [US2] Write who may do what in `p2p-m/internal/p2p-m/domain/v1/access/`, every text for a wrong request in `p2p-m/internal/p2p-m/domain/v1/form/`, metadata in `p2p-m/internal/p2p-m/domain/v1/metadata/`, and refusals in `p2p-m/internal/p2p-m/domain/v1/refusal/`.
  - Lane: rights
  - After: T003, T005
  - Files: `p2p-m/internal/p2p-m/domain/v1/access/`, `p2p-m/internal/p2p-m/domain/v1/form/`, `p2p-m/internal/p2p-m/domain/v1/metadata/`, `p2p-m/internal/p2p-m/domain/v1/refusal/`, `p2p-m/internal/p2p-m/domain/v1/app/`, `p2p-m/internal/p2p-m/domain/v1/sharedpolicy/`, `p2p-m/internal/p2p-m/domain/v1/console/`, `p2p-m/internal/p2p-m/domain/v1/hostfile/`, `p2p-m/internal/common/mistake/`
  - Covers: FR-006, FR-029, FR-033, FR-045
  - Read: `contracts/credentials.md` 4, 5, 9 and 10; `data-model.md` 3, 13 and 14. Fields: `App.app`, `App.name`, `App.metadata`, `App.secret_digest`, `App.app_pass_digest`, `App.data_pass_digest`, `App.publish_pass_digest`, `App.lock_count`, `App.lock_space`, `App.shared_policy_count`, `App.shared_policy_space`, `Association.app`, `Association.access`, `Association.asks_for`, `Association.asked_at`, `Association.reason`, `Association.counter`, `SharedPolicy.shared_policy`, `SharedPolicy.name`, `SharedPolicy.description`, `SharedPolicy.app`, `SharedPolicy.shared_at`, `SharedPolicy.file`, `SharedPolicy.contract`, `SharedPolicy.space`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/access ./internal/p2p-m/domain/v1/form ./internal/p2p-m/domain/v1/metadata ./internal/p2p-m/domain/v1/refusal`
- [X] T027 [P] [US2] Write the health check of p2p-m in `p2p-m/internal/p2p-m/domain/v1/health/` and the lines of its log in `p2p-m/internal/p2p-m/domain/v1/event/`.
  - Lane: rights
  - After: T026
  - Files: `p2p-m/internal/p2p-m/domain/v1/health/`, `p2p-m/internal/p2p-m/domain/v1/event/`
  - Covers: FR-055
  - Read: `contracts/records.md` 6 and 7.3
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/health ./internal/p2p-m/domain/v1/event`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/domain/v1/health ./internal/p2p-m/domain/v1/event`

### Lane `lock`

Waits for: `declarations-m`, `bundle`

- [X] T028 [P] [US2] Write the lock in `p2p-m/internal/p2p-m/domain/v1/lock/`: access, versions, data sets in parts, revisions that notice every change of somebody else, and the space that it needs.
  - Lane: lock
  - After: T003, T008
  - Files: `p2p-m/internal/p2p-m/domain/v1/lock/`
  - Covers: FR-031, FR-034, FR-039, FR-040, FR-043
  - Read: `contracts/storage-format.md` 5.3 to 5.5, 6.2 to 6.5, 7.2 and 7.3; `data-model.md` 5 to 7 and 10 to 13. Fields: `Lock.lock`, `Lock.name`, `Lock.description`, `Lock.metadata`, `Lock.access`, `Lock.versions`, `Lock.current_version`, `Lock.highest_version`, `Lock.next_version`, `Lock.data_sets`, `Lock.status`, `Lock.space`, `DataSet.filled`, `DataSet.all_changed`, `DataSet.changed`, `DataSet.forgotten`, `DataSet.parts`, `Revision.text`, `Revision.series`, `Revision.count`, `Revision.check`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/lock`

### Lane `state`

Waits for: `lock`

- [X] T029 [P] [US2] Write the state of p2p-m in `p2p-m/internal/p2p-m/domain/v1/registry/state.go` and `p2p-m/internal/p2p-m/domain/v1/registry/draft.go`: a change works on a draft, and nobody sees the draft before it is saved. The files of both parts come from the same state.
  - Lane: state
  - After: T028
  - Files: `p2p-m/internal/p2p-m/domain/v1/registry/state.go`, `p2p-m/internal/p2p-m/domain/v1/registry/draft.go`, `p2p-m/internal/p2p-m/domain/v1/registry/shard.go`, `p2p-m/internal/p2p-m/domain/v1/registry/files.go`, `p2p-m/internal/p2p-m/domain/v1/registry/draftfiles.go`, `p2p-m/internal/p2p-m/domain/v1/registry/page.go`, `p2p-m/internal/p2p-m/domain/v1/registry/store.go`
  - Covers: FR-049, FR-063
  - Read: `contracts/storage-format.md` 3, 4 and 6; `data-model.md` 16 and 18. Fields: `Bundle.number`, `Bundle.apps`, `Bundle.locks`, `Bundle.associations`, `Bundle.size`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/registry`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/domain/v1/registry`

### Lane `rules`

Waits for: `state`, `rights`

- [X] T030 [P] [US2] Write the rules for apps, locks, and access in `p2p-m/internal/p2p-m/domain/v1/registry/apps.go`, `p2p-m/internal/p2p-m/domain/v1/registry/locks.go`, and `p2p-m/internal/p2p-m/domain/v1/registry/associations.go`, and all limits in `p2p-m/internal/p2p-m/domain/v1/registry/limits.go`.
  - Lane: rules
  - After: T027, T029
  - Files: `p2p-m/internal/p2p-m/domain/v1/registry/change.go`, `p2p-m/internal/p2p-m/domain/v1/registry/limits.go`, `p2p-m/internal/p2p-m/domain/v1/registry/apps.go`, `p2p-m/internal/p2p-m/domain/v1/registry/locks.go`, `p2p-m/internal/p2p-m/domain/v1/registry/associations.go`
  - Covers: FR-029, FR-030, FR-031, FR-033, FR-045
  - Read: `contracts/credentials.md` 9 and 10; `data-model.md` 16
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/registry`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/domain/v1/registry`

### Lane `journal`

Waits for: `declarations-m`

- [X] T031 [P] [US2] Write the records of all changes in `p2p-m/internal/p2p-m/domain/v1/journal/`, without any value of an entry and without any secret.
  - Lane: journal
  - After: T003
  - Files: `p2p-m/internal/p2p-m/domain/v1/journal/`
  - Covers: FR-048
  - Read: `contracts/records.md` 3. Fields: `ChangeRecord.kind`, `ChangeRecord.id`, `ChangeRecord.part`, `ChangeRecord.parts`, `ChangeRecord.time`, `ChangeRecord.credential`, `ChangeRecord.by_app`, `ChangeRecord.bundle`, `ChangeRecord.app`, `ChangeRecord.lock`, `ChangeRecord.version`, `ChangeRecord.data_set`, `ChangeRecord.shared_policy`, `ChangeRecord.access`, `ChangeRecord.metadata_key`, `ChangeRecord.action`, `ChangeRecord.locks`, `ChangeRecord.shared_policies`, `ChangeRecord.replace_all`, `ChangeRecord.added`, `ChangeRecord.changed`, `ChangeRecord.removed`, `ChangeRecord.unsure`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/journal`
- [X] T032 [P] [US2] Write the comparison with the storage in `p2p-m/internal/p2p-m/domain/v1/installation/comparison.go`: every combination of storage, host, and `pending` has one result.
  - Lane: journal
  - After: T031
  - Files: `p2p-m/internal/p2p-m/domain/v1/installation/comparison.go`, `p2p-m/internal/p2p-m/domain/v1/installation/pending.go`, `p2p-m/internal/p2p-m/domain/v1/installation/schedule.go`, `p2p-m/internal/p2p-m/domain/v1/installation/upkeep.go`
  - Covers: FR-056
  - Read: `contracts/storage-format.md` 7.1, 8.2 and 8.5
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/installation`

### Lane `host-files`

Waits for: `declarations-m`

- [X] T033 [P] [US2] Write the certificate in `p2p-m/internal/p2p-m/adapters/repos/v1/hostfiles/`, the file for a new key in `p2p-m/internal/p2p-m/adapters/repos/v1/toolfiles/`, the log in `p2p-m/internal/p2p-m/adapters/repos/v1/eventlog/`, and the questions to a person in `p2p-m/internal/p2p-m/adapters/repos/v1/console/`.
  - Lane: host-files
  - After: T003
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/hostfiles/`, `p2p-m/internal/p2p-m/adapters/repos/v1/toolfiles/`, `p2p-m/internal/p2p-m/adapters/repos/v1/eventlog/`, `p2p-m/internal/p2p-m/adapters/repos/v1/console/`
  - Covers: FR-020, FR-047
  - Read: `contracts/config.md` 7; `contracts/records.md` 6; `contracts/commands.md` 1.3 to 1.6
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/hostfiles ./internal/p2p-m/adapters/repos/v1/toolfiles ./internal/p2p-m/adapters/repos/v1/eventlog ./internal/p2p-m/adapters/repos/v1/console`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/adapters/repos/v1/hostfiles ./internal/p2p-m/adapters/repos/v1/toolfiles ./internal/p2p-m/adapters/repos/v1/eventlog ./internal/p2p-m/adapters/repos/v1/console`

### Lane `disk`

Waits for: `declarations-m`, `objectstore`

- [X] T034 [P] [US2] Write the files on the host in `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/disk/` and the storage in `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/storage/`, with one verdict for each answer of a write, and the deletion of unused files in `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/removal/`.
  - Lane: disk
  - After: T003, T012
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/disk/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/storage/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/removal/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/secret/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/together/`
  - Covers: FR-037, FR-049
  - Read: `contracts/storage-format.md` 1, 2.3, 8.3, 8.4, 8.6 and 8.7
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/state/lib/...`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/adapters/repos/v1/state/lib/...`

### Lane `commit`

Waits for: `disk`, `journal`

- [X] T035 [P] [US2] Write the steps of a save in `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/save/commit.go`, and the log of changes in `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/changelog/`: a stop at any step is finished later or changed nothing.
  - Lane: commit
  - After: T032, T034
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/save/commit.go`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/changelog/`
  - Covers: FR-048, FR-049, FR-056
  - Read: `contracts/storage-format.md` 8.1 and 8.2; `contracts/records.md` 3.5 and 3.6
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/state/lib/save ./internal/p2p-m/adapters/repos/v1/state/lib/changelog`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/adapters/repos/v1/state/lib/save ./internal/p2p-m/adapters/repos/v1/state/lib/changelog`

### Lane `saving`

Waits for: `commit`, `state`, `snapshot`

- [X] T036 [P] [US2] Write the saving of p2p-m in `p2p-m/internal/p2p-m/adapters/repos/v1/state/repository.go`: the first waiting request leads the save for all, each new bundle is loaded like in a node, and at most one root goes out each second.
  - Lane: saving
  - After: T013, T029, T035
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/state/repository.go`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/start.go`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/host.go`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/save/queue.go`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/memory/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/stage/`, `p2p-m/internal/p2p-m/adapters/repos/v1/state/lib/board/`
  - Covers: FR-036, FR-045, FR-049, FR-056, SC-005
  - Read: `contracts/storage-format.md` 8
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/state/...`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/adapters/repos/v1/state/...`

### Lane `access-operations`

Waits for: `rules`

- [X] T037 [P] [US2] Write the thirteen operations for apps, locks, and associations in `p2p-m/internal/p2p-m/app/command/v1/apps/`, `p2p-m/internal/p2p-m/app/command/v1/locks/`, and `p2p-m/internal/p2p-m/app/command/v1/associations/`.
  - Lane: access-operations
  - After: T030
  - Files: `p2p-m/internal/p2p-m/app/command/v1/apps/`, `p2p-m/internal/p2p-m/app/command/v1/locks/`, `p2p-m/internal/p2p-m/app/command/v1/associations/`
  - Covers: FR-028, FR-029, FR-031, FR-032, FR-033, FR-044
  - Read: `contracts/p2p-m.openapi.yml` Apps, Locks, Associations; `contracts/credentials.md` 9 and 10
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/app/command/v1/apps ./internal/p2p-m/app/command/v1/locks ./internal/p2p-m/app/command/v1/associations`

### Lane `ports-m`

Waits for: `declarations-m`, `ports-d`, `tool`

- [X] T038 [P] [US2] Write the public and the local port of p2p-m in `p2p-m/internal/p2p-m/ports/v1/http/`, and its command line in `p2p-m/internal/p2p-m/ports/v1/cli/`. A test compares both with the API file.
  - Lane: ports-m
  - After: T003, T019, T022
  - Files: `p2p-m/internal/p2p-m/ports/v1/http/`, `p2p-m/internal/p2p-m/ports/v1/cli/`, `p2p-m/internal/common/requestbody/`, `p2p-m/internal/common/exitcode/`
  - Covers: FR-020, FR-028, FR-059, FR-065
  - Read: `contracts/p2p-m.openapi.yml`; `contracts/credentials.md` 8 and 9; `contracts/commands.md` 1 and 3
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/ports/v1/... ./internal/common/requestbody`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/ports/v1/... ./internal/common/requestbody`

### Lane `settings-m`

Waits for: `declarations-m`, `settings-d`

- [X] T039 [P] [US2] Read `p2p-m.yml` in `p2p-m/internal/p2p-m/internalconfig/`, and name each wrong setting without its value. `p2p-m/config/p2p-m.example.yml` is the example.
  - Lane: settings-m
  - After: T003, T015
  - Files: `p2p-m/internal/p2p-m/internalconfig/`, `p2p-m/config/p2p-m.example.yml`
  - Covers: FR-030, FR-047, FR-049
  - Read: `contracts/config.md`. Fields: `ManageSettings.bundle`, `ManageSettings.own_part`, `ManageSettings.signing_key_file`, `ManageSettings.check_keys`, `ManageSettings.environment`, `ManageSettings.certificate_file`, `ManageSettings.certificate_key_file`, `ManageSettings.listen`, `ManageSettings.local_listen`, `ManageSettings.data_folder`, `ManageSettings.change_log`, `ManageSettings.change_log_token_file`, `ManageSettings.log_level`, `ManageSettings.compare_interval`, `ManageSettings.limits_apps`, `ManageSettings.limits_locks_per_app`, `ManageSettings.limits_lock_space_per_app`, `ManageSettings.limits_shared_policies_per_app`, `ManageSettings.limits_shared_policy_space_per_app`, `ManageSettings.limits_bundle_size`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/internalconfig`

**Checkpoint**: A team can set up a lock without the team that runs p2p.

---

## Phase 5: User Story 3 - Change a policy without surprising the apps that use it (Priority: P3)

**Goal**: A lock has several versions with their own data, and an owner switches the current version and deletes old ones.

**Independent test**: Publish version 2 beside version 1. Every answer of version 1 stays the same.

### Lane `version-rules`

Waits for: `state`, `rights`, `rules`

- [X] T040 [P] [US3] Write the rules for versions, data, and shared policies in `p2p-m/internal/p2p-m/domain/v1/registry/versions.go`, `p2p-m/internal/p2p-m/domain/v1/registry/entries.go`, and `p2p-m/internal/p2p-m/domain/v1/registry/sharedpolicies.go`.
  - Lane: version-rules
  - After: T027, T029, T030
  - Files: `p2p-m/internal/p2p-m/domain/v1/registry/versions.go`, `p2p-m/internal/p2p-m/domain/v1/registry/check.go`, `p2p-m/internal/p2p-m/domain/v1/registry/entries.go`, `p2p-m/internal/p2p-m/domain/v1/registry/sharedpolicies.go`
  - Covers: FR-034, FR-035, FR-036, FR-037, FR-039, FR-060, FR-064
  - Read: `contracts/credentials.md` 9 and 10; `data-model.md` 6, 7, 9 to 12 and 14 to 16. Fields: `Version.version`, `Version.description`, `Version.published_at`, `Version.file`, `Version.contract`, `Version.built_in`, `Version.shared_policy`, `Version.shared_by`, `Version.data`, `Version.facts`, `Version.space`, `CurrentVersion.version`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/registry`; `go -C p2p-m test -race -count=1 ./internal/p2p-m/domain/v1/registry`

### Lane `publishing`

Waits for: `version-rules`

- [X] T041 [P] [US3] Write the ten operations for versions and shared policies in `p2p-m/internal/p2p-m/app/command/v1/versions/` and `p2p-m/internal/p2p-m/app/command/v1/sharedpolicies/`, with the multipart form in `p2p-m/internal/common/policyform/`.
  - Lane: publishing
  - After: T040
  - Files: `p2p-m/internal/p2p-m/app/command/v1/versions/`, `p2p-m/internal/p2p-m/app/command/v1/sharedpolicies/`, `p2p-m/internal/common/policyform/`
  - Covers: FR-035, FR-036, FR-037, FR-060, FR-061, FR-062, FR-064, SC-012
  - Read: `contracts/p2p-m.openapi.yml` Policy, Shared policies; `contracts/policy-file.md` 10 and 11
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/app/command/v1/versions ./internal/p2p-m/app/command/v1/sharedpolicies ./internal/common/policyform`

**Checkpoint**: Thirty apps can move to a new version one after the other, and nothing changes for those that do not move.

---

## Phase 6: User Story 4 - Decisions continue when p2p-m or the storage is away (Priority: P4)

**Goal**: Nodes answer from their last bundle without a time limit, and p2p-m recovers from every interrupted write.

**Independent test**: Stop the storage and p2p-m, restart a node, and ask again.

### Lane `renewal`

Waits for: `state`, `journal`, `rights`

- [X] T042 [P] [US4] Write what the host commands decide and say in `p2p-m/internal/p2p-m/domain/v1/installation/found.go` and `p2p-m/internal/p2p-m/domain/v1/installation/renewal.go`: after a restore, no old state replaces a newer one in silence.
  - Lane: renewal
  - After: T027, T029, T032
  - Files: `p2p-m/internal/p2p-m/domain/v1/installation/found.go`, `p2p-m/internal/p2p-m/domain/v1/installation/renewal.go`, `p2p-m/internal/p2p-m/domain/v1/installation/host.go`
  - Covers: FR-047, FR-050, FR-056
  - Read: `contracts/commands.md` 3; `contracts/storage-format.md` 8.8. Fields: `Installation.installation`, `Installation.root`, `Installation.pending`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/v1/installation`

### Lane `host-operations`

Waits for: `renewal`, `saving`

- [X] T043 [P] [US4] Write the host commands in `p2p-m/internal/p2p-m/app/command/v1/host/`, the operations for the scheduler in `p2p-m/internal/p2p-m/app/command/v1/upkeep/`, and the health check in `p2p-m/internal/p2p-m/app/command/v1/health/`.
  - Lane: host-operations
  - After: T036, T042
  - Files: `p2p-m/internal/p2p-m/app/command/v1/host/`, `p2p-m/internal/p2p-m/app/command/v1/upkeep/`, `p2p-m/internal/p2p-m/app/command/v1/health/`
  - Covers: FR-047, FR-055, FR-056, FR-065
  - Read: `contracts/commands.md` 1.3 to 1.8 and 3; `contracts/records.md` 7
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/app/command/v1/host ./internal/p2p-m/app/command/v1/upkeep ./internal/p2p-m/app/command/v1/health`

**Checkpoint**: No outage closes a protected block, and old state never replaces new state in silence.

---

## Phase 7: User Story 5 - Let other apps read or change the data of a lock (Priority: P5)

**Goal**: Owners give `use`, `read`, `read_write`, or `owner`, and programs change data with a data pass.

**Independent test**: An app with `read_write` removes one entry, and the next question of that caller gets `false`.

### Lane `data-operations`

Waits for: `version-rules`, `saving`

- [X] T044 [P] [US5] Write the operations `read_data` and `change_data` in `p2p-m/internal/p2p-m/app/command/v1/entries/`, for owners and for programs with a data pass.
  - Lane: data-operations
  - After: T036, T040
  - Files: `p2p-m/internal/p2p-m/app/command/v1/entries/`
  - Covers: FR-039, FR-040, FR-041, FR-043, SC-007
  - Read: `contracts/p2p-m.openapi.yml` Data; `data-model.md` 10 to 12
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/app/command/v1/entries`

**Checkpoint**: A program can keep the data of a lock up to date without the secret of an owner.

---

## Phase 8: User Story 6 - Step in with the master key when another team made a mistake (Priority: P6)

**Goal**: The team that runs p2p corrects or removes what another team did, with one key and without new secrets.

**Independent test**: With the master key, change the data of a lock of another team in one request.

### Lane `service-m`

Waits for: `access-operations`, `publishing`, `data-operations`, `host-operations`, `ports-m`, `settings-m`, `saving`, `host-files`

- [X] T045 [P] [US6] Prove the whole service in `p2p-m/internal/p2p-m/service/`: the program as a process with TLS and a storage that speaks S3, all user stories over the API, the master key, a restart, a kill at any moment, and a take-over.
  - Lane: service-m
  - After: T033, T036, T037, T038, T039, T041, T043, T044
  - Files: `p2p-m/internal/p2p-m/service/`, `p2p-m/cmd/p2p-m/`, `p2p-m/internal/p2p-m/app/command/v1/commands.go`
  - Covers: FR-028, FR-046, FR-047, FR-048, FR-056, SC-008, SC-010
  - Read: `quickstart.md` User Stories 2, 3, 5 and 6; `contracts/commands.md` 3
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/service/...`; `make -C p2p-m standards`
- [X] T046 [P] [US6] Write the image with its scheduler in `p2p-m/deploy/`, and the make targets in `p2p-m/make/`.
  - Lane: service-m
  - After: T045
  - Files: `p2p-m/deploy/`, `p2p-m/make/`, `p2p-m/Makefile`, `p2p-m/README.md`, `p2p-m/AGENTS.md`
  - Covers: FR-065
  - Read: `contracts/commands.md` 1.8; `research.md` 19
  - Proof: `make -C p2p-m image`; `make -C p2p-m shared-check`

**Checkpoint**: Every operation of both APIs exists and is tested in the running program.

---

## Phase 9: Polish and proof of the whole system

**Purpose**: Proof for the success criteria, with both programs and from outside.

### Lane `together`

Waits for: `service-d`, `service-m`

- [X] T047 [P] Prove both programs together in `p2p/proof/e2e/`, only from outside: a change over the API of p2p-m reaches the guard of an app, and every answer of both programs agrees with the API files.
  - Lane: together
  - After: T025, T046
  - Files: `p2p/proof/e2e/`
  - Covers: FR-059, SC-004, SC-005, SC-006, SC-007, SC-008, SC-010, SC-012
  - Read: `quickstart.md`
  - Proof: `go -C p2p/proof test -count=1 ./e2e`

### Lane `speed`

Waits for: `service-d`

- [X] T048 [P] Write the comparison with OPA in `p2p/proof/cmd/`, with the setups and the policies of both systems beside it: the same questions, the same data, TLS and records on both sides, pairs of runs in changing order, and the range of the result.
  - Lane: speed
  - After: T025
  - Files: `p2p/proof/cmd/`, `p2p/proof/opa/`, `p2p/proof/policies/`, `p2p/proof/question/`, `p2p/proof/tally/`, `p2p/proof/run.sh`
  - Covers: SC-001, SC-011
  - Read: `research.md` 14; `spec.md` Checks for SC-001
  - Proof: `go -C p2p/proof vet ./...`; `go -C p2p/proof test -count=1 ./cmd/...`
- [ ] T049 Run the complete comparison alone on the test machine, and write the result into `p2p/proof/RESULTS.md`.
  - Lane: speed
  - After: T048
  - Files: `p2p/proof/RESULTS.md`
  - Covers: SC-001
  - Read: `spec.md` Checks for SC-001
  - Proof: `grep -q '^| SC-001.*Passed' p2p/proof/RESULTS.md`
  - Kind: exclusive

### Lane `faults`

Waits for: `together`

- [X] T050 Run the faults of SC-002 with real programs in `p2p/proof/faults/`: a slow, wrong, and missing storage, a full disk, killed programs, and a wrong clock.
  - Lane: faults
  - After: T047
  - Files: `p2p/proof/faults/`
  - Covers: SC-002, SC-003, SC-006
  - Read: `spec.md` Faults for SC-002
  - Proof: `go -C p2p/proof test -count=1 ./faults`
  - Kind: exclusive
- [ ] T051 Run every fault of SC-002 ten times on each of the two systems with `p2p/proof/faults/`, fault 3 for one hour each time. This takes about 24 hours.
  - Lane: faults
  - After: T050
  - Files: `p2p/proof/faults/`
  - Covers: SC-002
  - Read: `spec.md` Faults for SC-002
  - Proof: `go -C p2p/proof test -count=1 -timeout 30h -run TestCompare ./faults -opa <program> -long -alone`
  - Kind: long

### Lane `real-storage`

Waits for: `together`

- [ ] T052 Run `p2p/proof/e2e/storage_test.go` against real R2 and S3 buckets, with keys from the project owner, and correct the tables in `storage-format.md` where a real answer differs.
  - Lane: real-storage
  - After: T047
  - Files: `p2p/specs/001-p2p-authorization/contracts/storage-format.md`
  - Covers: FR-049, SC-005
  - Read: `contracts/storage-format.md` 8
  - Proof: `go -C p2p/proof test -count=1 -run TestStorage ./e2e -storage <file>`
  - Kind: person

### Lane `guides`

Waits for: `service-m`, `image-d`

- [X] T053 [P] Write the guides that the specification asks for: `p2p-m/docs/teams.md` for teams, `p2p-m/docs/operate.md` and `p2p-d/docs/operate.md` for the person who runs p2p, and `p2p-d/docs/policies.md` for authors of policies. A second person follows them with real programs, and uses nothing else.
  - Lane: guides
  - After: T024, T046
  - Files: `p2p-m/docs/`, `p2p-d/docs/`, `p2p-m/README.md`, `p2p-d/README.md`
  - Covers: FR-009, FR-025, FR-032, FR-033, FR-035, FR-039, FR-040, FR-041, FR-044, FR-056, FR-057, FR-060, FR-062, FR-064
  - Read: every line of `spec.md` with `The documentation MUST`; `contracts/commands.md` 3.6; `contracts/config.md` 7; `contracts/policy-file.md` 13
  - Proof: `test -s p2p-m/docs/teams.md`; `test -s p2p-m/docs/operate.md`; `test -s p2p-d/docs/policies.md`

### Lane `hundred-nodes`

Waits for: `together`

- [ ] T054 Run the delivery to 100 nodes at the same time with `p2p/proof/e2e/delivery_test.go`, on a machine with 17 GB of free memory and about 45 processors.
  - Lane: hundred-nodes
  - After: T047
  - Files: `p2p/proof/e2e/delivery_test.go`
  - Covers: SC-005
  - Read: `p2p/proof/README.md`
  - Proof: `go -C p2p/proof test -count=1 -timeout 60m -run TestDeliveryToAHundredNodes ./e2e -long -alone`
  - Kind: person

### Lane `outside-review`

Waits for: `together`

- [ ] T055 Let a person from outside of the project review the passes, the signatures, the secrets, and the check value of revisions, and write the result into `p2p/specs/001-p2p-authorization/review.md`.
  - Lane: outside-review
  - After: T047
  - Files: `p2p/specs/001-p2p-authorization/review.md`
  - Covers: FR-017, FR-040, FR-041, FR-057, FR-062, SC-008
  - Read: `contracts/credentials.md`; `contracts/storage-format.md`; `research.md` 9
  - Proof: `test -s p2p/specs/001-p2p-authorization/review.md`
  - Kind: person

**Checkpoint**: Every success criterion has a report or a test, or an open point for the project owner.

---

## Phase 10: p2p-m on Postgres

**Purpose**: Several p2p-m can run on one database, a person can repair the tables with SQL, and a bundle goes into the storage with a bundle release (FR-049, FR-056, FR-066). The nodes, the guard, and the form of the bundle stay as they are.

The finished tasks before this phase describe p2p-m as it was before. Where they say something else, this phase counts. Run the open tasks T051, T052, T054, and T055 after this phase, because they also test p2p-m.

Everything that `decisions.md` does not name under "p2p-m on Postgres" stays as it is: state codes, texts, limits, and the order of the checks. An existing test keeps what it expects, except where a contract changed.

### Lane `postgres-base`

Waits for: `together`, `speed`, `faults`, `guides`

- [X] T056 Change the client for the storage in `p2p-d/internal/p2p-d/adapters/repos/v1/objectstore/`: it can write without a condition, and a list gives the age of each file by the clock of the storage. Renew the copy in p2p-m.
  - Lane: postgres-base
  - After: T047, T048, T050, T053
  - Files: `p2p-d/internal/p2p-d/adapters/repos/v1/objectstore/`, `p2p-d/internal/p2p-d/domain/v1/bundle/`, `p2p-d/pkg/bundle/`, `p2p-m/third_party/p2p-d/`
  - Covers: FR-037, FR-049
  - Read: `contracts/storage-format.md` 8.3, 8.4 and 8.7; `research.md` 6
  - Proof: `go -C p2p-d test -count=1 ./internal/p2p-d/adapters/repos/v1/objectstore ./internal/p2p-d/domain/v1/bundle`; `make -C p2p-m shared-check`
- [X] T057 Change the rules in `p2p-m/internal/p2p-m/domain/v1/`: a request names what it needs, a rule changes a draft, and the draft gives the differences to write. Add three rules for requests: no character U+0000 in names, descriptions, reasons, metadata, and keys, a maximum of 2,600 bytes for a key, and at most 100,000 entries and keys without `replace_all`. Add the package `release`, which judges the storage and makes the shards, and a store with the same rules in `p2p-m/internal/p2p-m/testutil/memory/`. Compare the old rules with the new ones by the same random changes.
  - Lane: postgres-base
  - After: T056
  - Files: `p2p-m/internal/p2p-m/domain/v1/`, `p2p-m/internal/p2p-m/testutil/memory/`
  - Covers: FR-030, FR-038, FR-040, FR-045, FR-055, FR-056, FR-066
  - Read: `contracts/storage-format.md` 6 to 8; `contracts/credentials.md` 9; `contracts/config.md` 10; `contracts/records.md` 3 and 7.3; `data-model.md` 5 to 13 and 16 to 24. Fields: `Association.since`, `DataSet.revision`, `DataSet.entry_count`, `DataSet.entry_bytes`, `Entry.changed`, `RemovedEntry.key`, `RemovedEntry.changed`, `RemovedEntry.removed_at`, `ChangeRecord.database_user`, `ChangeRecord.table`, `ChangeRecord.operation`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/domain/... ./internal/p2p-m/testutil/...`
- [X] T058 Write the connection, the tables, and one transaction for each change in `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`, first for `create_app`, `set_access`, and `change_data`. Measure how long a change holds up the others. After this task, the interfaces stay.
  - Lane: postgres-base
  - After: T057
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`, `p2p-m/go.mod`, `p2p-m/go.sum`
  - Covers: FR-020, FR-048, FR-049, FR-066
  - Read: `contracts/database.sql`; `contracts/database.md`; `contracts/config.md` 5 and 10; `research.md` 8. Fields: `App.created_at`, `Lock.created_at`, `Installation.series`, `Installation.count`, `Installation.changed_by_hand`, `Installation.counted_in`, `Installation.recounted`, `Installation.bundle_bytes`, `Installation.master_key_digest`, `Installation.revision_key`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/postgres/...` with `P2P_TEST_DATABASE` on Postgres 15 and on 18, and no skipped test

### Lane `postgres-state`

Waits for: `postgres-base`

- [X] T059 [P] Write all other reads and changes in `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`: lists, large reads, a large `replace_all`, a publication with `copy_data`, and changes by hand. The same random changes must give the same result here and in the store in memory.
  - Lane: postgres-state
  - After: T058
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`
  - Covers: FR-030, FR-035, FR-039, FR-040, FR-043, FR-045, FR-066
  - Read: `contracts/database.sql`; `contracts/database.md` 1 to 5; `contracts/storage-format.md` 7; `contracts/config.md` 10
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/postgres/...`
- [X] T060 [P] Write the bundle release, the new series, the cleaning, and the sending of the log in `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`. Tests stop each of them at every step, with several p2p-m on one database, and with late, wrong, and missing answers of the storage.
  - Lane: postgres-state
  - After: T059
  - Files: `p2p-m/internal/p2p-m/adapters/repos/v1/postgres/state/`
  - Covers: FR-037, FR-048, FR-049, FR-050, FR-052, FR-056, FR-057, FR-066
  - Read: `contracts/storage-format.md` 8; `contracts/records.md` 3.5 and 3.6. Fields: `BundleRelease.root`, `BundleRelease.built`, `BundleRelease.released`, `BundleRelease.done_at`, `BundleRelease.cleaned_at`, `BundleRelease.problem`, `BundleRelease.problem_detail`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/adapters/repos/v1/postgres/...`

### Lane `postgres-operations`

Waits for: `postgres-base`

- [X] T061 [P] Move every operation of the API in `p2p-m/internal/p2p-m/app/command/v1/` to the new interfaces, with the messages about the next bundle release and the answers for the rules of T057. Write `release_bundle` with its two addresses in `p2p-m/internal/p2p-m/ports/v1/http/`, and remove `compare_state`.
  - Lane: postgres-operations
  - After: T058
  - Files: `p2p-m/internal/p2p-m/app/command/v1/apps/`, `p2p-m/internal/p2p-m/app/command/v1/associations/`, `p2p-m/internal/p2p-m/app/command/v1/entries/`, `p2p-m/internal/p2p-m/app/command/v1/health/`, `p2p-m/internal/p2p-m/app/command/v1/locks/`, `p2p-m/internal/p2p-m/app/command/v1/sharedpolicies/`, `p2p-m/internal/p2p-m/app/command/v1/upkeep/`, `p2p-m/internal/p2p-m/app/command/v1/versions/`, `p2p-m/internal/p2p-m/app/command/registry.md`, `p2p-m/internal/p2p-m/ports/v1/http/`
  - Covers: FR-028, FR-038, FR-040, FR-049, FR-055, FR-056, FR-059, FR-065
  - Read: `contracts/p2p-m.openapi.yml`; `contracts/commands.md` 1.8; `contracts/credentials.md` 9 and 10; `contracts/records.md` 7.3
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/app/command/v1/... ./internal/p2p-m/ports/v1/http/...`

### Lane `postgres-host`

Waits for: `postgres-base`

- [X] T062 [P] Read the settings of the database in `p2p-m/internal/p2p-m/internalconfig/`, and let `init` and `master-key` in `p2p-m/internal/p2p-m/app/command/v1/host/` run beside `serve`. Remove `take-over`, `put-back`, and their settings.
  - Lane: postgres-host
  - After: T058
  - Files: `p2p-m/internal/p2p-m/internalconfig/`, `p2p-m/config/`, `p2p-m/internal/p2p-m/app/command/v1/host/`, `p2p-m/internal/p2p-m/ports/v1/cli/`
  - Covers: FR-020, FR-047, FR-058, FR-065, FR-066
  - Read: `contracts/config.md`; `contracts/commands.md` 3. Fields: `ManageSettings.database`, `ManageSettings.database_password_file`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/internalconfig/... ./internal/p2p-m/app/command/v1/host/... ./internal/p2p-m/ports/v1/cli/...`

### Lane `postgres-service`

Waits for: `postgres-state`, `postgres-operations`, `postgres-host`

- [X] T063 Put the service together in `p2p-m/internal/p2p-m/service/`, remove the old state in files, and prove the running program: all user stories over the API, two programs on one database, a restart, a kill at any moment, and a restored database.
  - Lane: postgres-service
  - After: T060, T061, T062
  - Files: `p2p-m/internal/p2p-m/service/`, `p2p-m/internal/p2p-m/adapters/repos/v1/`, `p2p-m/internal/p2p-m/app/command/v1/commands.go`, `p2p-m/cmd/p2p-m/`
  - Covers: FR-047, FR-048, FR-056, FR-065, FR-066, SC-008
  - Read: `contracts/commands.md` 3; `contracts/code-map.md`
  - Proof: `go -C p2p-m test -count=1 ./internal/p2p-m/service/...`; `make -C p2p-m standards`; `make -C p2p-m shared-check`

### Lane `postgres-image`

Waits for: `postgres-service`

- [X] T064 [P] Add Postgres to the examples in `p2p-m/deploy/`, for Docker Compose and for Kubernetes with several p2p-m, and write in `p2p-m/docs/` how to set up the database, make a backup, restore it, and give a person the rights for a repair.
  - Lane: postgres-image
  - After: T063
  - Files: `p2p-m/deploy/`, `p2p-m/docs/`, `p2p-m/README.md`, `p2p-m/AGENTS.md`, `p2p-m/make/`, `p2p-m/Makefile`
  - Covers: FR-056, FR-057, FR-065, FR-066
  - Read: every line of `spec.md` with `The documentation MUST`; `contracts/commands.md` 1.8 and 3.6; `contracts/config.md` 5 to 7; `contracts/database.md`
  - Proof: `make -C p2p-m image`; `test -s p2p-m/docs/operate.md`

### Lane `postgres-together`

Waits for: `postgres-service`

- [X] T065 [P] Give the programs in `p2p/proof/lab/` a Postgres and one bucket, and prove both programs together again from outside. Every command of `quickstart.md` runs without a wrong line.
  - Lane: postgres-together
  - After: T063
  - Files: `p2p/proof/lab/`, `p2p/proof/README.md`, `p2p/proof/go.mod`, `p2p/proof/go.sum`, `p2p/proof/e2e/main_test.go`, `p2p/proof/e2e/node_operations_test.go`, `p2p/proof/e2e/operations_test.go`, `p2p/proof/e2e/records_test.go`, `p2p/proof/e2e/rights_test.go`, `p2p/proof/e2e/secrets_test.go`, `p2p/proof/e2e/storage_test.go`, `p2p/proof/e2e/versions_test.go`, `p2p/proof/e2e/api/`
  - Covers: FR-049, FR-056, FR-059, FR-066, SC-005, SC-007, SC-008, SC-010
  - Read: `quickstart.md`; `contracts/commands.md` 1.8 and 3
  - Proof: `go -C p2p/proof test -count=1 ./e2e`; `python3 p2p/specs/001-p2p-authorization/tools/quickstart.py`
- [X] T066 [P] Send the same random requests to the p2p-m before this phase and to the new one, over HTTP, and write the numbers and every difference into `p2p/proof/RESULTS.md`. Only the differences that `decisions.md` names under "p2p-m on Postgres" can appear. The program for it is needed one time, so it stays outside of the repositories.
  - Lane: postgres-together
  - After: T065
  - Files: `p2p/proof/RESULTS.md`
  - Covers: FR-028, FR-040, FR-059, SC-007
  - Read: `decisions.md` p2p-m on Postgres; `contracts/p2p-m.openapi.yml`
  - Proof: `grep -q 'before Postgres' p2p/proof/RESULTS.md`

### Lane `postgres-attack`

Waits for: `postgres-image`, `postgres-together`

- [X] T067 Attack the finished p2p-m with `p2p/proof/faults/`: a kill at each step, several p2p-m, one of them that hangs, a storage that is away or restored, a change by hand up to a node, an entry that does not fit its contract, and 100 requests each second. Each mistake gets a test that failed before its repair.
  - Lane: postgres-attack
  - After: T064, T066
  - Files: `p2p/proof/faults/`, `p2p-m/internal/p2p-m/`
  - Covers: FR-048, FR-049, FR-050, FR-056, FR-066, SC-002, SC-006
  - Read: `spec.md` Faults for SC-002; `contracts/storage-format.md` 8.5 and 8.6
  - Proof: `go -C p2p/proof test -count=1 ./faults`
  - Kind: exclusive
- [X] T068 Measure changes each second, the time that a large change holds up the others, the memory, and the delivery to the nodes, and run p2p-m one time against Garage. Write the results into `p2p/proof/RESULTS.md`.
  - Lane: postgres-attack
  - After: T067
  - Files: `p2p/proof/RESULTS.md`
  - Covers: FR-049, SC-005, SC-011
  - Read: `research.md` 8 and 17; `p2p/proof/README.md`
  - Proof: `grep -q 'Postgres' p2p/proof/RESULTS.md`; `grep -q 'Garage' p2p/proof/RESULTS.md`
  - Kind: exclusive

**Checkpoint**: Two p2p-m share one database. No accepted change is lost, no older state reaches a node in silence, and a repair with SQL reaches every node.

---

## Dependencies and order

- `python3 p2p/specs/001-p2p-authorization/tools/tasks.py waves` prints the exact order.
- User Story 1 needs no p2p-m. It can be finished and shown first.
- User Stories 2 to 6 need p2p-m. Their rules, saving, and operations are lanes of their own, and most of them run at the same time.
- p2p-m on Postgres needs the finished p2p-m, because the old and the new program are compared. After T058, its other lanes run at the same time.
- Measurements and faults run alone on the test machine.

## Examples of parallel work

| Phase | Lanes that run at the same time |
|---|---|
| Foundational | `common`, `contract`, and `memory`, then `bundle`, `engine`, and `objectstore` |
| User Story 1 | `settings-d`, `records`, `decision`, `health-d`, `ports-d`, `node-disk`, `tool`, `guard`, and `image-d` |
| User Story 2 | `rights`, `lock`, `journal`, `host-files`, `disk`, `ports-m`, and `settings-m`, then `state` and `commit`, then `rules` and `saving` |
| User Stories 3 to 5 | `publishing`, `data-operations`, and `host-operations` |
| Polish | `together` and `speed` |
| p2p-m on Postgres | `postgres-state`, `postgres-operations`, and `postgres-host`, then `postgres-image` and `postgres-together` |

## How to go on

1. **A gap in a document stops the lane, not the project.** The main session corrects the document, tells the project owner if the behaviour changes, and starts the lane again.
2. **A lane is finished when somebody else checked it**, and its proof passes after the merge.
3. **No agent changes a target.** A target that is missed goes to the project owner with the numbers.
