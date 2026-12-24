# p2p Constitution

## Core Principles

### I. Closed Unless the Answer Is Yes

A protected block MUST run only after the policy returned exactly `true`. Every error, timeout, unknown version, and unreachable node MUST keep it closed. No setting MAY turn this around. Every way to fail MUST have a test that shows the block stayed closed.

Rationale: p2p guards the code of others. A lock that opens when it breaks is worse than no lock.

### II. A Published Version Never Changes

The policy and the contract of a published version MUST NOT change, not even with the master key. The only exception is a person who changes the database of p2p-m by hand. p2p MUST NOT move an app to another version unless the app asks for the current version. A policy MUST only ever meet the data of its own version. A number of a version MUST NOT be used again.

Rationale: a team must be able to rely on the version that it tested. The exception exists because a person must be able to repair with SQL what the API cannot repair.

### III. A Decision Only Reads

A decision MUST depend only on the question and on one complete bundle. A policy MUST be one self-contained Starlark file, and MUST NOT change anything, reach the network, or read a clock. p2p MUST NOT give a meaning to callers, facts, or entries, and MUST NOT assume that there are users.

Rationale: the same question then has the same answer on every node, and p2p works for any subject.

### IV. Decisions Continue Without the Management

A node MUST answer from its last bundle without a time limit, also after a restart, while p2p-m or the storage is away. p2p-m and the nodes MUST meet only through the storage. A change MUST NOT make a decision wait.

Rationale: an outage of the management must not close every protected block of a company.

### V. Two Levels of Authority, and Secrets Shown Once

Authority in p2p-m MUST come only from the secret of an app or from the one master key. The only exception is a person who changes the database of p2p-m by hand. p2p MUST show a secret only one time, MUST store only what cannot be turned back into it, and MUST accept credentials only in the header. No secret, pass, or key MAY appear in a log, a record, a bundle, or an error message.

Rationale: teams serve themselves, and the team that runs p2p can step in. Everything between these two levels would need rules of its own. The exception is the same as in principle II. The database decides who has this right.

### VI. Small Surface

p2p-d MUST only decide, report its health, and dump or load its bundle. A new operation, setting, or dependency MUST come with the reason why an existing field, rule, or command does not do. The Go package MUST depend only on the standard library.

Rationale: the project owner rejected the first design as "way too complicated".

### VII. Measured Against OPA

p2p-d MUST match or beat OPA in speed and reliability on the published checks. A claim about speed or reliability MUST name the measurement, and the settings, policies, and questions MUST be published with it. A result that was not measured MUST be called a target.

Rationale: this is the reason to build p2p instead of using OPA.

## Technical Constraints

- p2p is written in Go. Policies are Starlark. Both services speak HTTP over TLS. The storage is anything that speaks the S3 protocol, such as Cloudflare R2 or Amazon S3. It only needs to read, write, delete, and list objects.
- Everything that p2p-m puts into the storage MUST be signed, and nodes and p2p-m MUST check the signature before they use it.
- Equal policy files MUST be stored one time.
- Whoever controls the machines or the clocks of p2p is outside of what p2p defends against.
- The two API files in `contracts/` are the contract. Code follows them, and not the other way round.

## Working in Parallel

- Several agents build p2p at the same time. Every file MUST have exactly one owner, and only the owner changes it.
- Shared formats MUST exist as documents, Go types, and samples before the work that uses them begins.
- Every task MUST name its files, its requirements, what it waits for, and the command that proves it.
- Tests come before the code that they test, and a skipped test does not count as passed.
- Somebody other than the author MUST check a package against its requirements before others build on it.

## Governance

This constitution stands above other habits of the project. The specification says what p2p does, and MUST agree with it.

- **Amendment**: a change needs the approval of the project owner, a reason, and an update of the documents that it touches, in the same change.
- **Versioning**: MAJOR for a principle that goes or changes its meaning, MINOR for a new principle or section, PATCH for wording.
- **Compliance**: every plan checks the principles by number. A plan that breaks one MUST name the reason in its section "Complexity Tracking", or change. Every review of a package checks the principles that its requirements touch.

**Version**: 2.0.0 | **Ratified**: 2026-12-22 | **Last Amended**: 2026-12-24
