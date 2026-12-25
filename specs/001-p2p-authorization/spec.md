# Feature Specification: p2p, Point-to-Point Permission Enforcement

**Created**: 2026-12-21

**Status**: Built. [proof/RESULTS.md](../../proof/RESULTS.md) has the result for each success criterion

**Input**: User description, shortened: a fast system like OPA that runs Starlark, in two parts. The first part answers questions from policies and input, matches or beats OPA in throughput and reliability, and has an API for questions and for updates of its policies. The second part is a management interface that sends bundles to the first part, built from locks and associations: teams create apps and locks, and an app associates with a lock. Before a guarded block of code runs, the code asks the first part with the identity of the caller and the lock. A small Go package does this.

Rule: The later answers of the project owner change parts of this description.
- [decisions.md](decisions.md) quotes these answers.
- This specification follows these answers.

## Overview

Goal: p2p answers one (1) question at the point where code needs protection. May this caller do this?
- Example: May this tenant user open the billing page of this organization?
- Example: May this service send mail?

p2p has three (3) parts:
- **p2p-d** makes the decisions.
  - p2p-d runs as many copies. Each copy is a node.
  - The nodes run close to the apps that ask.
- **p2p-m** is the management service.
  - Teams use p2p-m to set up what p2p-d needs.
  - p2p-m keeps its complete state in a Postgres database.
  - Several p2p-m can run beside each other on the same database, and all of them are equal (FR-066).
  - p2p-m puts the result into storage, such as Cloudflare R2 or Amazon S3. The result is the bundle.
  - Every node fetches the bundle from the storage.
- **The Go package** goes inside an app.
  - The package asks p2p-d before it runs a protected block of code.

### Building blocks

| Building block | What it is | Own secret | On nodes |
|---|---|---|---|
| **App** | A registered program. An app uses locks. An app can create locks, and then owns them. | Yes | Yes |
| **Lock** | A permission check with its own ID. A lock has one (1) policy with numbered versions. A new lock has no policy yet. | No | Yes |
| **Version** | A numbered part of a lock. A version holds a policy, a contract, and data. The policy and the contract never change. The data can change. | No | Yes |
| **Policy** | The Starlark file in a version. The policy gives the answer. | No | Yes |
| **Shared policy** | A policy with its contract that an app or the master key offers to all teams. It never changes and has no versions (FR-060). | No | Only in the versions that use it |
| **Built-in policy** | A policy with its contract that comes with p2p, such as `caller_listed/1`. It never changes (FR-061). | No | Only in the versions that use it |
| **Contract** | What the data of a version must look like: the data sets, the parts of their keys, and the shape of their values. | No | Yes |
| **Data set** | A named collection of entries in a version. Each entry has a key and a value that match the contract. | No | Yes |
| **Association** | What an app can do with a lock: use it, also read its policy and data, also change its data, or own it (FR-033). | No | Only that the app can use the lock |
| **Master key** | The one (1) key that allows everything in p2p-m on every app, lock, and shared policy (FR-046). | The key itself is secret | Never |

Rule: A lock works like a fingerprint lock.
- The lock stores the fingerprints.
- The lock opens when one (1) fingerprint fits.
- The policy says what "fits" means.
- The contract says what a stored fingerprint must look like.
- The app that creates a lock is its owner. The team of this app acts with the secret of the app.
- A lock can have several owners, and all of them are equal (FR-031).
- The owner decides which apps can use the lock.
- The owner decides who can read the policy and the data of the lock, and who can change the data.

Rule: A published policy never changes, because many apps can rely on one (1) lock.
- An owner who needs another rule publishes a new version.
- The old version continues to answer until the owner deletes it.
- An app does one (1) of these two (2) things in its code:
  - The app names the version that its team wrote it for. No switch changes this version.
  - The app asks for the current version. The owner of the lock chooses this version, and can switch it (FR-064).
- p2p never picks a version itself.
- Each version has its own data.
- A policy never meets the data of another version or of another lock.
- Several locks can use the same shared or built-in policy.
  - Each lock behaves as if it had its own copy, and has its own data.
  - p2p stores equal policy files only one (1) time (FR-063).

Rule: p2p gives the contents no meaning.
- p2p does not know what a user, a role, or an organization is.
- Callers, facts, keys, and values are only texts and JSON to p2p.
- A policy decides what they mean.
- The contract describes the shape of the entries.
- p2p checks only this shape, and never the meaning.
- These three (3) data sets are the same kind of thing to p2p:

| Example | Key in the contract | Value in the contract | One (1) entry |
|---|---|---|---|
| Who has which role in an organization | organization, user | a list of texts | `acme`, `42` has `["billing-admin"]` |
| Which plan an organization bought | organization | an object with `plan`, a text, and `seats`, a number | `acme` has `{"plan": "pro", "seats": 50}` |
| Which services can send mail | service | true or false | `mailer` has `true` |

### How it works

Sequence: From the installation to a decision, and then to a stricter rule.
1. The team that runs p2p prepares the installation.
   - The team sets up the storage and a Postgres database.
   - The team installs p2p-m and receives the master key.
   - The team starts the nodes with two (2) keys.
     - One (1) key can only read the bundle in the storage.
     - One (1) key checks the signature of p2p-m.
   - The config file of each node says where the bundle is, and how often the node looks for a newer bundle (FR-058).
2. The team of app a1 registers a1 with p2p-m.
   - The team receives the secret of a1. p2p-m shows this secret one (1) time.
   - a1 never gets another secret. This secret works until someone deletes a1 (FR-044).
   - The team makes an app pass from the secret.
   - An app pass can only ask for decisions.
   - The running app uses the app pass, so the secret stays with the team.
3. The team creates lock L1 with the secret of a1.
   - L1 has no secret. a1 owns L1, and its team manages L1 with the secret of a1.
   - L1 has no policy yet, so it cannot decide (FR-031).
   - The team publishes a policy and a contract, and then fills the data.
     - The team can also take a built-in or a shared policy (FR-035).
     - p2p-m gives the version its number, here version 1.
   - a1 can use L1 without an approval, because a1 owns L1.
4. Other teams take part.
   - The other teams get the ID of L1 from the team of a1 (FR-032).
   - The team of app a2 asks for access to use L1. The owner of L1 approves.
   - App a3 of another team knows who has which role in which organization.
     - The team of a3 asks for access to change the data of L1. The owner of L1 approves.
     - The program of a3 then keeps this data up to date.
     - The program uses a data pass, so the secret of a3 stays with its team.
     - A data pass can only find locks, read policies, and read and change data (FR-041).
     - It can do this only as far as the access of a3 allows.
5. p2p-m delivers every change.
   - p2p-m saves every change in its database.
   - A bundle release then puts all changes into the storage, as one (1) signed bundle (FR-056).
   - Every node looks there every few seconds and takes over what is new.
   - The bundle holds the apps, and the locks with all their versions.
     - The storage holds equal policy files only one (1) time (FR-063).
   - A node can also run standalone, without p2p-m and without storage.
     - Someone then loads the bundle directly, and needs the admin secret of that node for it.
6. A request for `/protected/billing` reaches a1.
   - a1 already checked the login, so a1 knows that the caller is user 42.
   - a1 looks up the organization of the billing page.
7. a1 sends a question to a node.
   - a1 shows its app pass.
   - a1 asks about lock L1, version 1, for caller 42 and the organization Acme.
   - The code of a1 fixes the lock and the version.
   - Values such as the organization are facts.
8. The node decides.
   - The node checks the app pass, and checks that a1 can use L1.
   - The node finds the policy of version 1.
   - The node runs the policy on the question and the data of version 1.
   - The node returns the output of the policy.
   - The block runs only if the output is `true`.
9. Later, the team needs a stricter rule.
   - The team publishes the new policy, and p2p-m gives it the number two (2).
     - A pipeline can do this with a publish pass, so the secret of a1 stays with its team (FR-062).
   - Version 2 can start with a copy of each filled data set whose contract stays the same (FR-035).
   - Apps that name version 1 notice nothing.
   - The teams of these apps move to version 2.
   - The owner of L1 then deletes version 1, and its data goes with it.

### Goals

Goal: p2p must do these nine (9) things.
1. Decide close to the app.
   - At least match OPA in speed and reliability.
2. Stay a simple matcher.
   - A lock and a version lead to one (1) policy.
   - The policy decides only from the question and the bundle.
3. Be something that an app can rely on.
   - The policy of a version never changes.
   - p2p never moves an app to another version.
     - An app that asks for the current version accepts the switches of the owner.
4. Work for any subject.
   - Nothing in p2p assumes that there are users.
5. Let teams serve themselves.
   - The owner of a lock decides who can use it, who can read its policy and data, and who can change its data.
6. Let the team that runs p2p step in anywhere with one (1) master key.
   - Only this key and the owner of a lock can give access to the lock.
7. Never open by accident.
   - Anything other than an explicit yes keeps the block closed.
8. Make it easy to protect a block of Go code.
   - The developer needs only a few lines for this.
9. Keep both APIs small.
   - A node only decides, reports its health and its counts, and dumps or loads its bundle.
   - p2p-m offers only what teams need for their work. The rest is a setting or a command on its host.

### Not in the first release

Rule: The first release of p2p does not contain these items.
- Rego, or compatibility with the API of OPA.
- A web interface for p2p-m.
- Policies that change anything, or that look up something outside the bundle.
- Policies that import code from another file (FR-009).
- Proof of who the caller is.
  - The app does that before it asks.
- One (1) question that checks several things.
- A list of everything that a caller can do.
- A shared policy with versions, or a change of a shared policy that reaches the locks that use it.
  - A better policy is a new shared policy with its own ID (FR-060).
  - The owner of each lock decides whether the lock takes it.
- A lock that reads the data of another lock.
  - Each lock holds its own data.
- Access to only one (1) data set of a lock.
  - An app that can read or change the data of a lock can do this in all its data sets.
- Checks of a value beyond its shape, such as a range or a pattern.
- A way to pause something and start it again.
  - To stop a version, the owner of the lock deletes it.
  - To stop an app, someone ends its access or deletes the app (FR-044).
  - One (1) exception exists. The owner can say that no version is current, and later switch back (FR-064).
    - This stops only the apps that ask for the current version.
- Changes to the name or the description of an app, a lock, or a version.
  - The metadata of an app and of a lock can change (FR-028).
- Changes to a single item on a standalone node.
  - Someone dumps the bundle, changes it, and loads it again.
- Trials of a policy on sample questions in p2p-m.
  - Use a standalone node for that.
- Questions that ask for the newest version of a lock.
  - An app names a number, or asks for the current version (FR-064). A new version is never current by itself.
- Notifications, staged rollout, and nodes that receive only part of the bundle.
- Other things that OPA users look for:
  - Built-in functions beyond the functions of Starlark.
  - Traces that explain a decision.
  - A decision engine that runs inside an app.
- Ready-made HTTP middleware in the Go package.
- Protection against a policy author who deliberately attacks p2p-d.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Protect a block of code with a lock (Priority: P1)

Problem: A developer has a page that shows the bills of an organization.
- The page must open only for people who can see the bills of that organization.
- The developer wants to keep that rule outside the app.
- The developer wraps the code in the guard of the Go package.
- The developer names the lock and its version.

**Why this priority**: This is the reason that p2p exists.
- This story alone gives three (3) working things:
  - a decision service
  - a policy that decides
  - a protected block of code

**Independent Test**:
1. Start one (1) standalone node, without p2p-m.
2. Create the credentials of an app with the command of the project.
3. Load a bundle with these items into the node:
   - the app
   - a lock with one (1) version and its data
   - the association of the app with that lock
4. Run a small Go program that uses the guard.
5. Check when the block runs.

**Acceptance Scenarios**:

1. **Given** a lock whose data says that caller 42 is a billing admin of Acme
   - **When** the app asks for caller 42 and Acme
   - **Then** the policy returns `true`, and the block runs one (1) time
2. **Given** the same data
   - **When** the app asks for caller 42 and another organization, Beta
   - **Then** the policy returns `false`, the block does not run, and the app sees "denied"
3. **Given** a policy that requires an organization
   - **When** the app asks without an organization
   - **Then** the block does not run
   - **Then** the app sees "no decision" with the name of the missing fact
4. **Given** a stopped node
   - **When** the app asks
   - **Then** the app sees "no decision" within two hundred (200) ms, and the block does not run
5. **Given** a program that has a copy of the saved bundle of the node, but not the app pass of a1
   - **When** the program asks as a1
   - **Then** the node refuses the question, and no policy runs
6. **Given** a policy that returns an object, such as a spending limit
   - **When** the app uses the guard
   - **Then** the block does not run
   - **When** the app asks for the output instead
   - **Then** the app receives the object unchanged
7. **Given** a running standalone node
   - **When** the holder of its admin secret loads a bundle that also has version 2 of the lock
   - **Then** the policy of version 2 decides the next question about version 2
   - **Then** the node answers questions about version 1 as before
8. **Given** a lock about another subject, such as which services can send mail
   - **When** someone loads its policy and data
   - **Then** the lock decides in the same way, without a change in p2p-d

---

### User Story 2 - Teams set up their own apps and locks (Priority: P2)

Goal: Teams set up apps and locks without the team that runs p2p.
- The team of a1 registers its app, creates a lock, publishes its first version, and fills it with data.
- The team of a2 gets the ID of the lock from the team of a1, and asks to use the lock.
- The owner of the lock approves.
- Teams can also share a policy, so that other teams use it for their own locks.

**Why this priority**: Without this story, every change goes through the team that runs p2p.
- Self-service lets many teams use one (1) installation.

**Independent Test**: Use plain HTTP requests.
1. Start p2p-m, the storage, and one (1) node.
2. Show that the node refuses a2 before the approval.
3. Show that a2 gets answers after the approval.
4. Show that the node refuses a2 again when the association ends.

**Acceptance Scenarios**:

1. **Given** a running p2p-m
   - **When** a team creates app a1
   - **Then** the team receives a permanent ID and a secret
   - **Then** no later request shows that secret again
2. **Given** app a1
   - **When** a1 creates lock L1
   - **Then** a1 receives the ID of L1, and owns L1 at once
   - **Then** the status of L1 says that its policy is missing
   - **When** the team publishes the first policy of L1 with the secret of a1
   - **Then** p2p-m gives this version the number one (1), and the status of L1 says that data is missing
   - **When** the team fills the data sets of version 1
   - **Then** a1 can use version 1 as soon as nodes have it
3. **Given** that a2 asked for access to L1
   - **When** a2 asks a node about L1 before the owner approves
   - **Then** the node refuses the question
   - **When** the approval reaches the node
   - **Then** the node answers
4. **Given** that a2 can use L1
   - **When** either side ends the association
   - **Then** nodes refuse the questions of a2 about L1 after the change reaches them
5. **Given** version 1 of L1
   - **When** its owner publishes a next version with a mistake, such as a syntax error
   - **Then** p2p-m refuses the new version and names the line
   - **Then** version 1 continues to decide
6. **Given** two (2) people who both publish a next version of L1, but with different policies
   - **When** the second person publishes
   - **Then** p2p-m gives each version its own number, and names it in the answer
   - **Then** the version of the first person stays unchanged
7. **Given** a person who has the app pass or the data pass of a1, or the secret of an app that does not own L1
   - **Given** that this person does not have the secret of a1
   - **When** this person tries to publish or delete a version of L1
   - **Then** p2p-m refuses
8. **Given** an app that reached one (1) of its limits
   - **When** the app creates another lock, or someone adds more data to the locks that it owns
   - **Then** p2p-m refuses and names the limit
9. **Given** the master key
   - **When** the team that runs p2p creates a lock with it
   - **Then** the team receives the ID of the lock, and the lock has no owner
   - **Then** no app can use that lock until the master key gives the app access
   - **When** the team makes an app the owner with the master key
   - **Then** this app can publish the policy, and give other apps access
10. **Given** a contract which says that roles are a list of texts
    - **When** a program sends one thousand (1000) entries, and one (1) entry holds a single text instead
    - **Then** p2p-m refuses all of them and names that entry
    - **Then** nodes keep the data that they have
11. **Given** a request of a2 for `read_write` access to L1, which waits for an answer
    - **Given** that a2 has no access to L1 yet
    - **When** the owner of L1 lists the pending requests of all its locks
    - **Then** p2p-m shows the lock, the ID of a2, the access that a2 asks for, and the reason
    - **When** a2 looks at L1 in p2p-m
    - **Then** a2 sees its name, description, and metadata, but none of its versions
    - **When** a2 sends the same request again
    - **Then** nothing changes
    - **When** the owner gives a2 less access than a2 asked for
    - **Then** a2 has this access, and its request no longer waits
12. **Given** a request of a2 that waits for an answer
    - **When** a2 asks for another access to the same lock, which is also more than it has
    - **Then** the new request replaces the waiting request
    - **When** the owner refuses it
    - **Then** the request ends, and the access of a2 stays as it was
13. **Given** a policy that one (1) team shares, and two (2) locks of two (2) other teams
    - **When** both teams publish this shared policy at their locks
    - **Then** each lock gets its own version with its own number, and needs its own data
    - **Then** p2p stores the file of the policy only one (1) time (FR-063)
    - **When** one (1) of the teams changes the data of its lock
    - **Then** the answers of the other lock stay the same
    - **When** the team that shares the policy tries to read the data of these locks
    - **Then** p2p-m refuses, because sharing gives no access to a lock (FR-060)
14. **Given** a shared policy that two (2) locks use
    - **When** the app that shares it deletes it, or someone deletes this app
    - **Then** both locks continue to decide with the same policy and their own data
    - **When** the owner of a third lock tries to publish this shared policy for the first time
    - **Then** p2p-m refuses, because it no longer knows this shared policy

---

### User Story 3 - Change a policy without surprising the apps that use it (Priority: P3)

Problem: Thirty (30) apps use lock L1, and its owner needs a stricter rule that also needs a new fact.
1. The owner publishes the rule as version 2.
   - Version 2 starts with a copy of the data of version 1.
   - Nothing changes for the thirty (30) apps.
2. Each team moves to version 2 when its code is ready.
3. The owner deletes version 1 at the end.

**Why this priority**: Without versions, a new policy has two (2) effects.
- The policy changes the decisions of every app at once, although nobody touched the code of the app.
- The policy closes the blocks of every app that does not send the new fact yet.

**Independent Test**:
1. Publish two (2) versions of a lock with different policies, and ask both of them.
2. Change an entry in one (1) version.
3. Change an entry in both versions with one (1) request.
4. Delete the first version.
5. Check the answers, p2p-m, the storage, and the node.

**Acceptance Scenarios**:

1. **Given** an app whose code names version 1
   - **When** the owner of the lock publishes version 2
   - **Then** the app continues to get its answers from the policy and the data of version 1
2. **Given** old and new copies of an app that name different versions
   - **When** both copies ask at the same time
   - **Then** each copy gets its answer from the version that it names
3. **Given** a person with an entry in both versions
   - **When** a change removes the entry from version 1 only
   - **Then** version 2 still lets that person in
   - **Then** the answer of p2p-m names version 2, because this change did not reach it
4. **Given** the same person, and exactly the same contract for this data set in both versions (FR-039)
   - **When** a change asks for the removal in all such versions
   - **Then** neither version lets that person in
5. **Given** a published version
   - **When** an owner of the lock, or someone with the master key, publishes another policy or contract for the lock
   - **Then** p2p-m makes a new version with the next number
   - **Then** the policy and the contract of the published version stay the same
6. **Given** a deleted version
   - **When** an app asks for it
   - **Then** the app gets an error with the HTTP status 404, and the block does not run
   - **Then** no query finds the policy of that version or the values of its entries in the database of p2p-m
   - **Then** the policy and these values disappear from these places within one (1) hour:
     - the storage
     - the nodes that can reach the storage and save bundles
   - **Then** the file of the policy stays only if another version or a shared policy has exactly the same file (FR-063)
7. **Given** a version with a mistake that is not the current version, in a lock that apps use
   - **When** its owner deletes the version
   - **Then** p2p-m deletes it, and asks for no confirmation
   - **Then** questions about the version get "no decision", and the other versions continue to decide
8. **Given** a node that lost contact before the publication of version 2
   - **When** an app asks the node for version 2
   - **Then** the node answers with 404, and says that 1 is the highest version that it knows
   - **Then** the Go package tries one (1) more time over a new connection
9. **Given** that version 1 is current, that app a1 asks for the current version, and that app a2 names version 1
   - **When** the owner switches the lock to version 2
   - **Then** version 2 decides for a1, without a change in its code
   - **Then** version 1 still decides for a2
   - **When** the owner switches back
   - **Then** version 1 decides for a1 again, with its own data
10. **Given** a version with a data set that nobody has filled
    - **When** the owner tries to make this version current
    - **Then** p2p-m refuses, and the current version stays the same
11. **Given** a pipeline that has the publish pass of an app, and this app owns the lock
    - **When** the pipeline publishes a new policy
    - **Then** p2p-m gives the new version the next number
    - **Then** no app gets another answer until its code names this number, or an owner makes the version current
    - **When** the pipeline runs again with the same policy and the same description
    - **Then** p2p-m changes nothing, and names the version that is already there
12. **Given** a thief who has this publish pass
    - **When** the thief tries to delete a version, switch the current version, read or change data, or share a policy
    - **Then** p2p-m refuses
    - **When** the thief tries to publish at a lock that the app does not own
    - **Then** p2p-m refuses

---

### User Story 4 - Decisions continue when p2p-m or the storage is away (Priority: P4)

Problem: p2p-m goes down for a day, or one (1) node can no longer reach the storage.
- Apps continue to get answers.
- When contact returns, the nodes catch up without help.
- If p2p-m cannot reach the storage, it still accepts changes. The nodes get them when contact returns.
- The team that runs p2p can see which nodes are behind.

**Why this priority**: If decisions depended on p2p-m or the storage, one (1) outage would close every protected block in the company.

**Independent Test**: Compare the answers of the cut-off node at each step.
1. Start two (2) nodes.
2. Cut off one (1) node from the storage, and restart it.
3. Save a change in p2p-m, and then reconnect the node.
4. Stop p2p-m, and start a third node.
5. Start p2p-m again, and cut it off from the storage. Save a change, and then reconnect p2p-m.

**Acceptance Scenarios**:

1. **Given** a node that can no longer reach the storage
   - **When** apps ask it
   - **Then** the node continues to answer from its last bundle, without a time limit
2. **Given** a restart of the node while it is still cut off
   - **When** the node runs again
   - **Then** the node gives the same answers as before the restart
3. **Given** an entry that a team removed from a data set while a node was cut off
   - **When** contact returns
   - **Then** the node applies the removal within thirty (30) seconds
   - **Then** the node uses the old entry only until that moment
4. **Given** that p2p-m is down
   - **When** a new node starts
   - **Then** the node fetches the bundle from the storage and answers
   - **When** the storage is down too
   - **Then** the new node refuses every question and reports that it is not ready
5. **Given** a node that cannot reach the storage, or cannot save to its disk
   - **When** the team that runs p2p looks at its health check
   - **Then** the health check says that the node is degraded, and why
   - **Then** the health check shows the number and the age of the bundle
   - **Then** the node continues to answer
6. **Given** a bundle that contains a policy that the node cannot load, and the removal of an entry
   - **When** the node receives the bundle
   - **Then** questions about that version get "no decision"
   - **Then** the other versions of the lock continue to decide
   - **Then** the removal still takes effect
7. **Given** a person who can write to the storage, but does not have the signing key of p2p-m
   - **When** this person changes the bundle
   - **Then** the nodes refuse what this person changed, and report the problem
   - **Then** every node keeps the bundle that it has
   - **When** p2p-m finds a bundle with a wrong signature in the storage
   - **Then** p2p-m refuses every request, and its health check says why (FR-056)
8. **Given** that p2p-m cannot reach the storage
   - **When** the owner of a lock ends the access of an app
   - **Then** p2p-m accepts the change
   - **Then** the health check of p2p-m says that p2p-m is degraded, and why
   - **Then** the nodes still answer the questions of the app about the lock
   - **When** p2p-m can reach the storage again
   - **Then** the nodes refuse these questions after the next bundle release, without help from a person
9. **Given** two (2) p2p-m on the same database
   - **When** one (1) of them stops in the middle of a bundle release
   - **Then** the other p2p-m continues to accept requests, and brings every accepted change into the storage
   - **Then** no node uses an incomplete bundle
10. **Given** a database that someone restored from a backup, and a newer bundle in the storage
    - **When** p2p-m finds this bundle
    - **Then** p2p-m refuses every request, writes nothing into the storage, and its health check says what a person can do
    - **Then** the nodes continue to answer from the bundle that they have
    - **When** a person stops every p2p-m that uses another database, and then deletes the object `root` in the storage
    - **Then** p2p-m goes on after one (1) minute with the state of its database, and the nodes take over this state

---

### User Story 5 - Let other apps read or change the data of a lock (Priority: P5)

Problem: Another team knows who has which role in which organization, and lock L1 needs this data.
- The program of that team belongs to an app.
- The owner of L1 does not want to give its secret to another team.
- The app asks for one (1) of these kinds of access, and the owner of L1 gives this or less:
  - `use`, to ask nodes about L1
  - `read`, to also read the policy and the data
  - `read_write`, to also change the data, but never the policy
- The policy and the versions of L1 stay with the owner.

**Why this priority**: The owner can change the data of a lock from User Story 2 on.
- Without this story, every program that keeps the data up to date needs the secret of an owner.
- The holder of this secret can also change the rule, approve apps, and delete versions.

**Independent Test**:
1. Create a lock with one (1) version, and three (3) apps.
2. Give each app a different access.
3. Try every action on the lock with the secret and with the data pass of each app.
4. Lower the access of the third app to `use`, and try again.

**Acceptance Scenarios**:

1. **Given** an app that has only `use` for L1
   - **When** the app asks a node about L1
   - **Then** the node answers
   - **When** the app tries to read the policy or the entries of L1 in p2p-m
   - **Then** p2p-m refuses
2. **Given** an app that has `read` for L1
   - **When** the app reads the policy or the entries of a version of L1
   - **Then** p2p-m shows them
   - **When** the app tries to change an entry
   - **Then** p2p-m refuses
3. **Given** an app that has `read_write` for L1
   - **When** its program changes entries with a data pass
   - **Then** p2p-m accepts the change
   - **When** the app tries to publish or delete a version, or to give access to another app
   - **Then** p2p-m refuses
   - **When** an app asks for more access for itself
   - **Then** its access stays the same until the owner answers
4. **Given** an app that wrote wrong entries
   - **When** the owner of L1 lowers its access to `use`
   - **Then** p2p-m saves no further entries of the app in L1, even if a request started earlier
   - **Then** the app still gets decisions about L1
   - **Then** the log of changes names the keys of all entries that the app changed (FR-048)
   - **When** the app asks for more access again, and one (1) owner refuses
   - **Then** the request ends, so a second owner who answers later cannot give more access
5. **Given** a thief who has the data pass of an app
   - **When** the thief uses it at a lock that gives the app no access, or tries to create a lock or to publish a policy
   - **Then** p2p-m refuses
6. **Given** a program that read the revision of the data set and then prepared a full upload
   - **When** someone removes an entry before the upload arrives
   - **Then** p2p-m refuses the upload, and the entry stays removed
7. **Given** two (2) programs that change different entries at the same time
   - **When** both changes arrive
   - **Then** p2p-m accepts both of them
8. **Given** a faulty export that is empty
   - **When** someone replaces the whole data set with it
   - **Then** p2p-m refuses it, because the request does not say that this is intended

---

### User Story 6 - Step in with the master key when another team made a mistake (Priority: P6)

Problem: A team publishes a policy that lets everyone in, or someone steals the secret of the app that owns a lock.
- The team that runs p2p uses the master key, and does not need the secret of an owner. The master key can:
  - delete the faulty version
  - publish a correct version
  - correct data
  - make another app an owner of the lock
  - delete the app whose secret someone stole
- Three (3) things are out of its reach.
  - The master key cannot change the policy of a published version.
    - Apps that name the faulty version get "no decision" until their teams move to the correct version.
  - The master key never makes a new secret for an existing app.
    - A team that lost the secret of its app creates a new app.
  - The master key cannot bring back earlier entries, because p2p-m does not keep them.
    - After wrong data, someone must publish the right data.

**Why this priority**: Teams can do what they like with what they own, so someone must be able to step in.
- This story comes last, because it matters only after other teams use p2p.

**Independent Test**: Check what a node answers after each step.
1. As one (1) team, publish a version whose policy always returns `true`.
2. With only the master key, publish a correct version, and delete the faulty version.
3. With only the master key, remove an entry from the correct version.
4. With only the master key, make another app an owner of the lock, and delete the first owner.

**Acceptance Scenarios**:

1. **Given** a version whose policy lets everyone in, and that is not the current version
   - **When** the team that runs p2p deletes it
   - **Then** nodes refuse questions about it, and the other versions of the lock continue to decide
   - **Then** the team did not need the secret of an owner
2. **Given** a version that someone deleted with the master key
   - **When** the owner of the lock publishes the same policy again
   - **Then** p2p-m gives it a new number, and never the deleted number
   - **Then** apps that name the deleted number still get "no decision"
3. **Given** a team that lost the secret of the only app that owns its lock
   - **When** the team that runs p2p uses the master key
   - **Then** the team that runs p2p can still publish and delete versions, and correct data
   - **Then** p2p-m gives nobody a new secret for the app
   - **When** the team creates a new app, and the team that runs p2p makes it an owner of the lock (FR-044)
   - **Then** the new app manages the same lock, with its versions and its data
4. **Given** a leaked secret of an app that owns a lock
   - **When** another app of its team asks for `owner` access, and the team gives it with the leaked secret (FR-033)
   - **When** the team then deletes the app with the leaked secret
   - **Then** p2p-m refuses the leaked secret at once
   - **Then** p2p-m refuses the data pass and the publish pass from it at once
   - **Then** each node refuses the app pass from it as soon as the change reaches the node
   - **Then** the lock keeps its versions and its data, and continues to answer the other apps
   - **Then** the log of changes shows what someone changed with the secret, and with the passes from it
5. **Given** a thief who used a stolen secret to make an app of the thief an owner of the lock
   - **Given** that the thief then deleted the app of the team with this secret
   - **When** someone with the master key deletes the app of the thief
   - **Then** p2p-m refuses its secret, and the log of changes shows what the thief changed with both secrets
   - **Then** the lock continues to answer the other apps
   - **When** someone with the master key makes a new app of the team an owner
   - **Then** the team manages its lock again
6. **Given** a version that a thief deleted with a stolen secret
   - **When** its owner publishes exactly the same policy and contract again, and fills the data sets
   - **Then** the new version has a new number
   - **Then** apps that named the deleted version get decisions again as soon as their code names the new number
7. **Given** a change that someone made with the master key
   - **When** the team that runs p2p looks at the log of changes
   - **Then** the log shows the time, what changed, and the use of the master key
8. **Given** a current version whose policy lets everyone in
   - **When** the team that runs p2p tries to delete it
   - **Then** p2p-m refuses, because the version is current (FR-064)
   - **When** the team switches the lock to a correct version or to none, and then deletes the faulty version
   - **Then** apps that ask for the current version get their answers from the correct version, or "no decision"
   - **Then** apps that name the faulty version get "no decision"
9. **Given** a shared policy that lets a stranger in, and several locks that use it
   - **When** the team that runs p2p deletes the shared policy
   - **Then** these locks continue to decide with this policy
   - **When** the team lists the locks that have a version from this shared policy
   - **Then** p2p-m shows all of them, so the team can delete each of these versions
     - If such a version is current, the team first switches the lock (FR-064).
10. **Given** a person who can repair the tables of p2p-m with SQL
    - **When** this person deletes an entry in the database
    - **Then** the nodes decide without this entry after the next bundle release
    - **Then** the log of changes shows the time, the database user, the table, and the operation, but no value
    - **When** a program then changes entries, and names a revision from before this repair
    - **Then** p2p-m refuses the change, because the revision is outdated
11. **Given** a change by hand that leaves an entry which does not fit its contract
    - **When** the next bundle release is due
    - **Then** p2p-m makes no bundle release, and the nodes keep the bundle that they have
    - **Then** the health check of p2p-m says that data does not fit its contract
    - **Then** the database names the lock, the version, the data set, and the key
    - **When** a person corrects the entry
    - **Then** the next bundle release has this correction, and every change that waited

---

### Edge Cases

Rule: These cases have a defined result.
- **The app names the wrong caller.**
  - p2p cannot detect this.
  - The Go package and its documentation push developers to take the ID of the caller from a login that the app checked (FR-025).
- **One (1) caller has different rights in different places.**
  - Example: A person belongs to several organizations.
  - The app names the place as a fact.
  - The policy looks up the caller in that place.
- **A policy has a mistake.**
  - Nobody can correct the policy in place.
  - The owner publishes the correct policy as a new version.
  - The owner deletes the faulty version when it must stop.
    - If it is the current version, the owner first switches to another version or to none (FR-064).
  - Apps that still name the faulty version then get "no decision" until their code names the new version.
  - If only the data is wrong, the owner corrects the data, and the apps need no change.
- **Many locks need the same data.**
  - No lock reads the data of another lock, so teams have three (3) ways:
    - The apps share one (1) lock.
    - An app asks a node about the lock with the data first. It then sends the answer as a required fact with its question about the second lock.
      - An app that forgets the first question then gets "no decision" about the second lock.
    - The program that keeps the data gets `read_write` access to each lock, and writes to each of them.
      - This fits only small data sets, because every copy counts in the bundle.
  - With the third way, a removal needs one (1) change for each lock.
    - A person still gets in at every lock that the program misses.
- **The entries of a data set need a new shape.**
  - The entries go into a new version, whose contract describes the new shape.
  - The old version keeps its entries in the old shape.
  - The owner keeps both versions up to date while both are in use.
- **Nobody keeps the data of an old version up to date any more.**
  - Cause: Everyone seems to have moved to a new version.
  - A person who lost access since then still gets in at an app that names the old version.
  - p2p-m can change several versions at once, and names the versions that a change did not reach (FR-039).
  - Advice to owners: Delete a version that you no longer look after.
- **An app goes back to earlier code that names a deleted version.**
  - The blocks of the app stay closed.
  - The deleted number never comes back (FR-037).
  - The owner of the lock can publish the same policy again, as a new version.
    - Someone must then fill its data sets again.
    - The code of the app must then name the new number.
  - Advice to owners: Look into the decision records before you delete a version.
    - They show which apps still ask for it (FR-013).
- **The same number means different policies in staging and production.**
  - Each installation has its own locks and versions.
  - Each p2p-m gives its own numbers (FR-035), so the same policy can have two (2) different numbers.
  - Advice to teams: Keep the ID of the lock and the number of the version in the settings of the app.
    - Each installation then has its own settings.
  - p2p-m cannot compare two (2) installations.
  - To compare them, read the file and the contract of the version in both installations.
- **A cut-off node does not have a new version yet.**
  - The node answers that it does not know the version.
  - The health check of p2p-m shows the number of the newest change (FR-055).
  - Advice to teams: Read this number after someone published the version and filled its data sets. Wait until every node in traffic shows this number or a higher number.
    - Only then let your app name this version.
- **A data set lists who must not enter, and loses its entries.**
  - Everyone on the list would get in.
  - p2p-m refuses the replacement of a data set that leaves less than half of its entries (FR-043).
    - Exception: The request says that this is intended.
  - Smaller losses, and the removal of single entries, still get through.
  - A list of who can enter is safer, because a loss of entries then keeps people out.
- **Many teams need the same rule with different settings.**
  - The teams have two (2) ways:
    - Each team creates its own lock with the same shared policy or built-in policy (FR-060, FR-061).
      - Each team then changes its settings in the data of its own lock.
    - The teams share one (1) lock.
      - The policy uses the ID of the app that asks to find the right settings in its data.
      - A team that wants to change its settings without the owner of the lock creates its own lock with the same policy.
- **The response with a new secret never arrives.**
  - Only a new app has a secret. The team creates another app.
  - Nobody can use the first app. Someone with the master key can delete it.
  - A new lock has no secret. If its response never arrives, the app finds the lock in its list of locks.
- **A team loses the secret of the only app that owns a lock, and many apps use this lock.**
  - The lock continues to answer.
  - Apps with `read_write` access can still change its data.
  - Someone with the master key can still correct its data and publish versions.
  - The team cannot get a new secret for the old app.
  - To control the lock itself again, the team creates a new app. Someone with the master key makes it an owner (FR-044).
  - The lock keeps its ID, so the other apps need no change and no new approval.
  - A second app that also owns the lock prevents this (FR-044).
- **The saved bundle of a node is damaged.**
  - The node fetches a complete bundle from the storage.
  - Someone must load a standalone node again.
- **The disk of a node is full.**
  - The node continues to answer, and still takes over new bundles.
  - The health check says that the node is degraded.
  - The node cannot save the new bundles.
  - If the node restarts while it cannot reach the storage, it uses the last bundle that it saved.
  - That bundle can allow access that someone removed since then (FR-051).
- **Someone removes access while p2p-m cannot reach the storage.**
  - p2p-m accepts the change, and its database has it.
  - The removed access works on the nodes until the storage is back (FR-049).
  - To end it earlier, someone must stop the nodes. All protected blocks then stay closed.
- **Someone restores the database of p2p-m from a backup.**
  - The storage normally has a newer bundle than the database then. p2p-m stops, and a person decides (FR-056).
- **A change by hand leaves an entry that does not fit its contract.**
  - p2p-m makes no bundle release until someone corrects the entry (FR-066).
  - The changes of all teams wait during this time, also the removal of access.
- **A team replaces an app to get a new secret, while old copies of the app still run.**
  - Cause: An app has one (1) secret for life, so a new secret needs a new app (FR-044).
  - The new app needs its own access to each lock.
  - Passes from the old and the new app both work until someone deletes the old app.
  - After the deletion, the blocks of the old copies stay closed.
  - A new pass works on a node only after that node has the change.

## Requirements *(mandatory)*

Rule: The team that runs p2p can change every number that this section calls a default.

### Functional Requirements

#### Asking for a decision

- **FR-001**: Question
  - p2p-d MUST offer an HTTP API for questions.
  - In a question, an app names a lock, a version, a caller, and the facts.
    - The version is a number, or the word `current` (FR-064).
  - The app receives the output of the policy of that version.
  - The caller is a text that names who or what is asking.
  - p2p-d MUST refuse a question that names no version.
  - p2p-d MUST refuse a question whose caller is empty or not a text.
- **FR-002**: Selection of the policy
  - p2p-d MUST find the policy by the ID of the lock and the number of the version.
    - For the word `current`, p2p-d MUST use the number that its bundle gives for this lock.
  - p2p-d MUST run only that policy.
  - p2p-d MUST NOT pick a version itself.
    - p2p-d MUST NOT pick the latest version.
    - p2p-d MUST NOT pick a replacement for a missing version.
  - p2p-d MUST answer with the HTTP status 404 if the node does not have the version.
    - Cause 1: Someone deleted the version.
    - Cause 2: The version has not arrived yet.
    - Cause 3: The app asks for the current version, and no version is current. The answer MUST say so.
  - This answer MUST contain two (2) numbers. They let the team of the app find the cause:
    - the number of the bundle on the node
    - the highest version number that the lock has ever had, as far as the node knows
  - Other locks and other versions MUST NOT affect an answer.
- **FR-003**: Input of a policy
  - Each version MUST have exactly one (1) policy.
  - The policy MUST receive only these items:
    - the caller
    - the facts
    - the proven ID of the app that asks
    - the data of its own version
  - The policy MUST NOT receive the data of another version or of another lock.
- **FR-004**: Read-only policies
  - A policy MUST only read.
  - A policy MUST NOT change anything outside itself.
  - A policy MUST NOT use the network or files.
  - A policy MUST NOT read a clock or a random source.
  - The same question against the same bundle MUST always give the same output.
  - A policy that goes through a data set MUST get the entries in the order of their keys.
    - Reason: Two (2) nodes can otherwise give different outputs.
- **FR-005**: Answer
  - p2p-d MUST return the output of the policy unchanged and in its own field.
  - p2p-d MUST return these items with the output:
    - the ID of the lock
    - the number of the version
    - the number of the bundle
    - an ID for the decision
    - a message in words, which also names hidden facts (FR-007)
    - a state code (FR-059)
- **FR-006**: Errors
  - p2p-d MUST return an error, and never a success, when it cannot give the output of a policy.
  - The error MUST say which of these causes applies:
    - app not proven
    - app not associated
    - lock unknown
    - version not found
    - policy not loaded
    - bad request
    - fact missing or wrong
    - data set unavailable
    - policy failed
    - limit reached
    - node overloaded
    - node not ready
  - These causes apply only to a dump or a load (FR-014):
    - admin secret not proven
    - node pulls from the storage
    - bundle outdated
    - check failed
  - The error MUST also have a message in words and a state code (FR-059).
  - The error to a question MUST also have the ID of this refusal in the decision records (FR-013).
    - Reason: The app does not learn why a policy failed, but the owner of the lock can find the record with this ID.
  - If the app cannot use the lock, the error MUST be "app not associated", and MUST NOT say anything about the versions of the lock.
    - This also applies if the node does not have the version that the app names.
  - If a data set is unavailable, the error MUST NOT name this data set.
    - Reason: An app with the access `use` (FR-033) must not see the names of data sets.
- **FR-007**: Declared facts and data sets
  - A policy MUST declare the data sets that it reads and the facts that it uses.
  - For each fact, the policy says whether the fact is required.
  - For each fact, the policy gives one (1) of these types:
    - text
    - number
    - true or false
    - list
    - object
  - These declarations are part of the policy.
    - The publication of a policy also publishes its declarations.
    - Every check of a policy also checks its declarations.
  - p2p-d MUST refuse a question in each of these cases:
    - a required fact is missing or empty
      - An empty text, an empty list, and an empty object count as empty.
      - The number zero (0) and `false` do not count as empty.
    - a declared fact is null or has the wrong type
  - p2p-d MUST name the fact, and MUST NOT repeat its value.
  - p2p-d MUST hide facts that the policy does not declare from the policy.
  - p2p-d MUST write the names of hidden facts into the decision record.
    - If the policy gave an output, the message of the answer MUST also name them.
    - The message names a maximum of ten (10) facts, and then says how many more there are.
    - Reason: A developer otherwise believes that a fact counts, although the policy never sees it.
  - If a question has a hidden fact and also lacks a declared fact, p2p-d MUST refuse the question and name both facts.
    - Reason: Someone probably misspelled a name.
- **FR-008**: Limits of a question
  - p2p-d MUST refuse a question in each of these cases:
    - the question is larger than sixty-four (64) KiB by default
    - the question repeats a field
    - the question has a top-level field that p2p-d does not know
- **FR-059**: State codes
  - Every answer of p2p-d and p2p-m MUST have a message for people and a state code for programs.
  - A state code has one (1) of these two (2) forms:
    - `<environment>/p-p2pd-<operation>-<HTTP status>-<case>` for p2p-d
    - `<environment>/p-p2pm-<operation>-<HTTP status>-<case>` for p2p-m
  - Example: `dev/p-p2pm-0001-201-01` means that p2p-m created an app.
  - A setting of each service gives the environment. For a node, this setting is in its config file (FR-058).
    - The name of the environment MUST have only small letters and digits, such as `dev`.
  - The operation and the case are numbers in base thirty-six (36).
    - After the digit nine (9), they go on with the letters from a to z.
    - The operation has at least four (4) characters.
    - The case has at least two (2) characters. It is unique within its operation.
  - A state code MUST NOT get another meaning later.
  - A state code of an error MUST stand for exactly one (1) cause.
    - The answer has no other field for the cause, because the code already says it.
  - These answers are different:
    - The answer of a health check has no message and no state code (FR-055).
    - A policy file and a dump come without a message. Their state code is in the header `P2p-State`.
      - Reason: The file stays exactly as someone sent it, and a person can load the dump again unchanged.
    - Some requests never reach an operation. They get only an HTTP status, without a message, a state code, or a decision record.
      - Examples: an unknown address or method, broken HTTP, a header that is too large, and a body that never begins.
- **FR-009**: Ordinary Starlark
  - p2p-d MUST run a policy as ordinary Starlark.
  - A policy MUST be self-contained.
    - It is one (1) file. It MUST NOT import code from anywhere, so the Starlark statement `load` is not allowed.
    - It uses only its own code, its input, and the built-in functions of the Starlark language.
    - p2p-m and p2p-d MUST refuse a policy that breaks this rule, and name the line (FR-014, FR-036).
    - This also applies to built-in policies and to shared policies.
    - Reason: Its text and its contract then say everything that it does. No change in another file can change its answers.
  - A mistake in a policy belongs to its author.
  - A mistake in a policy reaches only the version of that policy.
  - p2p-d MUST still make a policy fail in each of these cases:
    - the policy reads a fact or a data set that it does not declare
    - the policy looks up a key that does not fit the contract, such as a number where a text belongs
  - The documentation MUST list the common mistakes in Starlark that can open a block.
    - Example: the text "false" as a condition
    - For each mistake, the documentation MUST also show a safe way to write the same thing.
- **FR-061**: Built-in policies
  - p2p MUST come with a small set of built-in policies. Each has a file and a contract.
  - The name of a built-in policy includes a number, such as `caller_listed/1`.
  - A built-in policy MUST NOT change.
    - A correction gets a new name, such as `caller_listed/2`.
  - A publication can name a built-in policy in place of its own file and contract (FR-035).
    - The new version has its own number and its own data, as every other version does.
  - The first built-in policy is `caller_listed/1`. It lets in each caller that its data lists with the value `true`:
    - It has one (1) data set with the name `callers`.
    - The key of an entry is the caller. The value is true or false.
    - The output is the value of the entry for this caller.
      - An entry with the value `false` thus keeps the caller out.
    - The output is `false` if the caller has no entry.
- **FR-010**: One (1) state for each decision
  - Each decision MUST use one (1) complete state of the bundle from start to finish.
- **FR-011**: Limits of a decision
  - p2p-d MUST limit each decision in three (3) ways:
    - running time, one hundred (100) ms by default
    - work, one hundred thousand (100,000) Starlark steps by default
    - memory that it builds up, four (4) MiB by default
  - Work and memory inside a single operation MUST count.
  - A reached limit MUST fail that question only.
  - A policy MUST NOT be able to raise its own limits.
- **FR-012**: Simultaneous decisions and changes
  - A change MUST NOT make decisions wait.
  - A node MUST compile every policy and prepare all data before it uses a bundle.
    - Reason: No question then waits for this work, not even the first question about a lock.
  - A slow decision MUST NOT make a change or another decision wait.
  - p2p-d MUST limit how many decisions run at the same time:
    - in total
    - for any one (1) lock
    - for any one (1) version
  - p2p-d MUST refuse the rest within fifty (50) ms by default.
- **FR-013**: Decision records and counts
  - p2p-d MUST record every decision and every refusal.
  - p2p-d MUST send the records to a place that the team that runs p2p chooses.
  - A record holds these items:
    - time, node, and decision ID
    - app, lock, version, and caller
    - whether the app asked for the current version
    - result and duration
    - names of hidden facts
  - The result is `true`, `false`, "other output", or the kind of error.
  - If the policy failed, the record also names the line. The app does not learn the line.
  - Records MUST NOT contain secrets, passes, or the values of facts and entries.
  - The recording MUST NOT delay a decision.
  - p2p-d MUST count the records that it loses.
  - p2p-d MUST show a few counts in its health check (FR-055).
    - The health check shows no timings, because each record has the duration of its decision.

#### Updating a node directly

- **FR-014**: API of a node
  - The HTTP API of a node MUST do only these three (3) things:
    1. make decisions for apps (FR-001)
    2. report its health and its counts (FR-055)
    3. dump or load its complete bundle
  - The local port for the scheduler is not a part of this API (FR-065).
  - The third thing MUST require the admin secret of the node.
    - The team that runs p2p sets this secret on the host of the node. Each node has its own.
    - It is not the master key, because a node must never see the master key (FR-047).
    - A node without an admin secret MUST refuse to dump or to load.
    - A new admin secret on the host MUST replace the old admin secret at once.
  - The node MUST record every dump, every load, and every wrong admin secret together with its decisions (FR-013).
  - A load MUST replace everything that the node holds, or change nothing.
  - A dump MUST have the same form as a load.
  - A load can name the number of the bundle that its author dumped.
    - The node MUST then refuse the load if its bundle has changed since then.
      - Reason: The load could bring back removed access.
  - The checks of policies, contracts, and entries MUST be the same as in p2p-m (FR-036).
    - One (1) exception exists. A node does not check the length of a key, and accepts the character U+0000 in it (FR-038).
    - The node MUST also refuse a load that names the same app, lock, or version two (2) times.
    - The node MUST also refuse a load in which two (2) apps have the same app pass.
    - The node MUST also refuse a load that names a current version which the lock does not have (FR-064).
  - A load can leave out the highest version number of a lock, or give a number that is too low.
    - The node MUST then use the highest number of the versions in the load.
  - The rules for the numbers of versions (FR-035) do not apply to a load.
    - Reason: A developer can then try a policy several times under the same number.
- **FR-015**: Storage or standalone
  - A node MUST get its bundle in one (1) of two (2) ways. The config file of the node fixes the way (FR-058).
  - Normally, the node pulls the bundle from the storage.
    - The node MUST refuse a load, and say why.
      - Reason: The next pull would replace it.
  - A standalone node uses no storage. It takes a bundle only from a load.
  - A node MUST NOT use a bundle that it saved in the other way.

#### Proving who is asking

- **FR-016**: Proof
  - An app MUST prove which app it is on every question to p2p-d.
  - An app MUST prove which app it is on every request to p2p-m that acts for that app.
  - A wrong proof MUST get the same answer whether or not the named app exists.
  - p2p-d and p2p-m MUST accept a credential only in the header `Authorization: Bearer` of a request.
    - A credential MUST NOT be in the address or in the body of a request.
    - Reason: Logs can show both.
- **FR-017**: App pass
  - An app MUST prove itself to p2p-d with an app pass.
  - Someone makes the app pass from the secret of the app.
  - An app pass MUST only allow questions.
  - p2p-m MUST refuse an app pass.
  - p2p-d MUST refuse the secret of an app.
  - The Go package MUST NOT send the secret of an app.
  - To ask for decisions, the running copies of an app MUST need only the app pass.
  - The creation and the use of an app pass MUST NOT need contact with p2p-m.
  - A pass MUST NOT expire.
    - An app pass ends only when someone deletes the app (FR-044).
- **FR-018**: Command for passes and credentials
  - The project MUST include a command that makes these passes from the secret of an app:
    - the app pass (FR-017)
    - the data pass (FR-041)
    - the publish pass (FR-062)
  - The command MUST create the credentials of an app for a standalone node.
  - The command MUST create the admin secret of a node (FR-014).
- **FR-062**: Publish pass
  - A pipeline that publishes policies MUST NOT need the secret of an app. It uses the publish pass of an app.
  - Someone makes the publish pass from the secret of the app.
    - The creation of a publish pass MUST NOT need contact with p2p-m.
  - A publish pass MUST only allow the publication of versions (FR-035), at locks that its app owns.
    - This includes the first version of a lock.
  - p2p-m MUST refuse a publish pass for every other request that needs a credential.
    - Examples: to show or list locks, to read or change data, to delete a version, and to give access
    - A publish pass also cannot switch the current version (FR-064) or share a policy (FR-060).
  - p2p-d MUST refuse a publish pass.
  - A publish pass ends only when someone deletes the app (FR-044).
  - A thief who has a publish pass can do these things:
    - add versions to the locks of the app
    - use up the space of the app (FR-030)
    - read the data of the newest version, if the thief also has an app with the access `use`
      - The thief publishes a policy with the same contract, and copies the data (FR-035). The new policy then returns this data.
  - The thief cannot change a version that exists, and cannot make a version current.
  - The documentation MUST tell teams to create a separate app for a pipeline, as a second owner of the lock.
    - Reason: The deletion of this app then ends the stolen pass, and closes no protected block.
- **FR-019**: No credentials in bundles
  - A bundle MUST NOT contain anything that works as a credential.
- **FR-020**: Encryption and certificates
  - p2p MUST encrypt all traffic to and from nodes, p2p-m, and the storage.
    - Two (2) exceptions exist:
      - The local port has no encryption, because its traffic never leaves the host or the container (FR-065).
      - The address of the database in the settings of p2p-m can switch off the encryption or the check of the database.
        - Without such an instruction, p2p-m MUST encrypt this connection, and check that it reached the right database.
  - The side that opens a connection MUST check that it reached the right service.
  - p2p-d and p2p-m MUST accept a renewed certificate without a restart.
  - p2p-d and p2p-m MUST report when the current certificate expires.

#### The Go package

- **FR-021**: Guard
  - The project MUST include a small Go package that depends only on the standard library of Go.
  - A guard belongs to one (1) lock, and to one (1) version or to the current version of this lock.
    - The developer MUST write one (1) of the two (2). The package MUST NOT choose for the developer.
  - The code or the settings of the app fix the lock and the version.
  - Each check takes a caller, the facts, and a block of code.
  - A check runs the block only when p2p-d allows it.
  - The package MUST NOT accept a lock or a version as part of a check.
    - Reason: Whoever can choose them chooses a lock or a version that says yes.
- **FR-022**: Only `true` opens
  - The guard MUST run the block only when the output of the policy is exactly `true`.
  - Each of these cases MUST keep the block closed:
    - any other output
    - an error
    - a timeout
    - an unreachable node
    - an answer about another lock or version
      - A guard for the current version accepts the version that the answer names, because it cannot know the number.
- **FR-023**: Call for the output
  - The package MUST also offer a call for policies that say more than yes or no.
  - This call returns the output of the policy or an error.
  - This call never runs a block.
- **FR-024**: "Denied" and "no decision"
  - The app MUST be able to tell "denied" from "no decision".
  - "Denied" means that the output of the policy was exactly `false`.
  - "No decision" means that anything else kept the block closed.
  - "No decision" MUST come with its reason.
- **FR-025**: Caller and documentation
  - The caller MUST be a required argument.
  - The package MUST refuse an empty caller.
    - The package MUST NOT ask p2p-d in this case.
  - The package MUST NOT offer a way to take the caller from an HTTP request.
  - The documentation MUST tell developers these rules:
    - The lock and the version never come from a request.
    - An app must not ask another version after "no decision", because a stranger could cause that on purpose.
    - An app that does not use the package must compare the lock and the version in the answer with its question (FR-022).
    - The app must first check who the caller is.
    - The app itself must look up the facts about the thing that it is about to open.
  - The documentation MUST include two (2) tested example policies:
    - one (1) policy that keeps two (2) organizations apart
    - one (1) policy whose callers are services
- **FR-026**: Time limit, retry, and failure of a check
  - A check MUST finish within two hundred (200) ms by default. This includes a maximum of one (1) retry.
    - One (1) exception: The package cannot interrupt the reading of one (1) very large value. The check then returns later, and the block stays closed.
  - If the node does not have the version, the retry MUST use a new connection.
    - Reason: A new connection can lead to another node.
  - The package MUST NOT have a setting that opens the block after a failure.
- **FR-027**: Test stand-in
  - Developers MUST be able to test protected code without a node.
  - The test stand-in MUST refuse anything that the test did not explicitly allow.

#### Managing apps and locks

- **FR-028**: API of p2p-m
  - p2p-m MUST offer a small HTTP API that does only these things:
    - create, list, show, change, and delete apps
    - create, list, show, change, and delete locks
    - ask for access to a lock, list the requests that wait, give access, and end it
    - publish, show, and delete versions, and read their policy files
    - switch the current version of a lock (FR-064)
    - read and change entries
    - share, list, show, and delete shared policies, and read their files (FR-060)
    - make a bundle release (FR-056)
    - report health and a few counts
  - No call lists changes (FR-048), and no separate call for metrics exists (FR-055).
  - The local port for the scheduler is not a part of this API (FR-065).
  - Everything else is a setting or a command on the host of p2p-m.
    - Examples: the limits (FR-030) and the master key (FR-047)
  - The creation of an app MUST return a permanent ID and a secret.
  - The secret MUST appear in that one (1) response only.
  - p2p-m MUST NOT keep the secret, or anything from which someone could recover it.
  - The creation of a lock MUST return a permanent ID. A lock has no secret.
  - p2p MUST NOT give the same ID to another app, lock, or shared policy, also not after a deletion.
  - The master key sees all apps. The secret of an app MUST show only this app.
    - For every other ID, an app MUST get the same answer (HTTP status 403), whether or not that app exists.
  - Nobody can change a name or a description later.
  - p2p-m MUST refuse the character U+0000 in a name, a description, a reason, and metadata. The request then has a wrong form.
  - An app and a lock can have metadata, which consists of pairs of a key and a text.
    - Metadata has only one (1) level, and p2p gives it no meaning.
    - A key and a text each have a minimum of one (1) and a maximum of five hundred (500) characters.
    - An app or a lock has a maximum of fifty (50) pairs.
    - All pairs of an app or a lock together have a maximum of sixteen (16) KiB of text.
    - p2p-m MUST refuse metadata in any other form, and then change nothing.
    - After the creation, one (1) request changes one (1) pair. An empty text removes the pair.
    - The app itself and the master key can change the metadata of an app. For a lock, FR-031 applies.
  - A deletion needs no confirmation, and nobody can undo it.
    - p2p-m MUST refuse a deletion if its request has a query or a body.
      - This also applies to a request that ends an association (FR-033).
      - Reason: Someone who wants to remove only one (1) pair of the metadata can otherwise delete the whole app.
- **FR-029**: New apps
  - Any team that can reach p2p-m MUST be able to create an app.
  - Nobody has to approve a new app. Only the limit on the number of apps can stop it (FR-030).
  - A new app gets one (1) secret, and p2p-m shows it one (1) time (FR-028).
  - A new app can use only the locks that it creates itself. It needs no approval for them (FR-031).
  - For every other lock, the app needs the approval of an owner of that lock, or of the master key (FR-033).
- **FR-030**: Limits
  - p2p-m MUST NOT limit how often someone publishes, or how much in any period of time.
    - Reason: The teams and the team that runs p2p decide what is sensible.
  - p2p-m MUST limit what p2p holds at one (1) time. These are the defaults:
    - one hundred (100) locks for each app that owns them
    - fifty (50) MiB of policies, contracts, descriptions of versions, and entries in the locks of each app
    - one hundred (100) shared policies for each app
    - five (5) MiB of shared policies for each app
    - ten thousand (10,000) apps
    - two hundred and fifty (250) MiB for the whole bundle, because every node holds all of it
  - The team that runs p2p can change each of these limits in the settings of p2p-m.
  - A lock counts in full for every app that owns it. This includes entries that another app writes.
  - Every version counts in full, even if it holds the same entries as another version.
    - This also applies if p2p stores its policy file only one (1) time (FR-063).
      - Reason: The count of an app then does not depend on other teams.
  - The limit on the whole bundle MUST count what the bundle holds. Equal policy files count one (1) time there.
  - A lock without an owner has limits of its own, as if an app owned only that lock.
  - Shared policies do not count for the locks of the app that shares them.
    - The shared policies of the master key have no limit.
  - p2p-m MUST refuse to make an app an owner if the app then goes over one (1) of its limits.
  - p2p-m MUST refuse a change that goes over a limit, and say which limit.
    - This also applies if only one (1) of several owners of the lock goes over a limit.
      - The answer MUST NOT name another app.
    - Only the limit on the whole bundle stops the master key.
  - A limit MUST NOT stop a change that does one (1) of these things:
    - makes the bundle smaller
    - lowers or ends the access of an app
    - deletes an app, a lock, a version, or a shared policy
- **FR-031**: New locks and their owners
  - An app or the master key can create a lock.
  - A new lock has no policy yet. The first version follows in a request of its own (FR-035).
  - An app that creates a lock owns it at once. p2p-m MUST let the app use the lock without an approval.
  - A lock that the master key creates starts without an owner.
    - It has no owner until the master key makes an app the owner.
  - An owner of a lock is an app with the access `owner` (FR-033). Its team acts with the secret of this app.
  - A lock can have several owners, and all of them are equal.
    - Each owner can lower or end the access of the other owners.
    - An owner MUST NOT be able to lower or end its own access. Another owner or the master key can do this.
      - Reason: A script can otherwise give a lock away by mistake.
  - If a lock has no owner, only the master key can manage it. The lock continues to decide.
  - These actions MUST require the secret of an owner or the master key:
    - publish or delete a version
      - To publish, an owner can also use a publish pass (FR-062).
    - switch the current version (FR-064)
    - give access to an app
    - change the metadata of the lock
    - delete the lock
  - An app can read a policy, and read and change entries, only as far as its access allows (FR-033).
  - A lock MUST show one (1) of these statuses:
    - `policy_required` means that the lock has no version.
    - `data_required` means that every version has a data set that nobody has filled.
    - `ready` means that at least one (1) version has all its data.
  - The deletion of a lock MUST also delete its versions, its data, and the access of every app to it (FR-037).
    - Nodes then answer that they do not know the lock.
- **FR-032**: What locks and versions show
  - Each lock MUST carry a name and a description. It can also have metadata (FR-028).
  - Each version MUST carry these items:
    - its number and the time of its publication
    - the facts that its policy declares
    - its contract
    - a description
  - The description of a version says three (3) things:
    - what the version decides
    - what its output means
    - which IDs it expects for callers
  - Nobody can change these items later, except the metadata.
  - The master key MUST be able to list all locks and see everything in them.
  - An app MUST see only these locks:
    - the locks that it can use
    - the locks where its request waits for an answer
  - For every other ID, an app MUST get the same answer (HTTP status 403), whether or not that lock exists.
    - One (1) exception exists. An app that asks for access to a lock (FR-033) gets the HTTP status 404 if that lock does not exist.
      - Reason: The team then notices a wrong ID.
    - An app that ends its own access also gets the HTTP status 404 if it has no access and no request waits. This answer is the same whether or not that lock exists.
    - A team gets the ID of a lock from the team that owns it.
  - An app sees more with more access:
    - An app that only waits for access sees these items of the lock:
      - the permanent ID, the name, the description, and the metadata
      - the status (FR-031)
    - With `use`, the app also sees the current version (FR-064) and these items of each version:
      - its number, the time of its publication, and its description
      - the facts that its policy declares
    - With `read`, the app also sees these items of each version:
      - its contract, its policy file, and its entries
      - the data sets that nobody has filled
      - the built-in policy or the shared policy that it comes from (FR-060, FR-061)
    - Reason: An app with only `use` must not learn how the lock decides.
  - An app MUST also see its own access to each of these locks, and what it asked for.
  - The list MUST NOT show any policy or entries.
  - Names, descriptions, metadata, and reasons can imitate another team. They prove nothing, and only the permanent ID counts.
  - The documentation MUST tell teams these rules:
    - Confirm the permanent ID with the other team before you use its lock.
    - Confirm the permanent ID and the access with the other team before you give access.
      - Reason: A thief can ask in the name of a real app.
    - Do not reach that team through the metadata in p2p-m.
- **FR-033**: Associations and access
  - An association says what one (1) app can do with one (1) lock.
  - It has one (1) of these five (5) levels of access. Each level includes the levels before it:
    1. "None" lets the app do nothing with the lock.
    2. `use` lets the app ask nodes for decisions about the lock, and see which facts it needs.
    3. `read` also lets the app read the policy and the entries in p2p-m.
    4. `read_write` also lets the app change the entries in p2p-m, but never the policy.
       - Reason: Programs change entries every day, but an owner answers for the policy.
    5. `owner` also lets the app manage the lock (FR-031).
  - The access covers every version and every data set of the lock, and also later ones.
  - The access `use` never lets a caller in, because the policy always decides.
  - More access MUST need both sides:
    1. The app asks for it, and can give a reason. This alone changes nothing.
    2. An owner gives the access that the app asked for, or less.
  - p2p-m MUST refuse an owner who gives more access than the app has, if no waiting request asks for this much.
  - An app can only ask for more access than it has.
    - If the app already has this access or more, p2p-m MUST change nothing. A waiting request then stays.
    - A new request for more access replaces the waiting request.
  - A request of an app waits until one (1) of these things happens:
    - an owner or the master key answers
      - Every answer ends the request, also an answer with less access than the app asked for.
      - To refuse, an owner or the master key gives the present access again, or ends the association.
    - the app replaces it with a new request
    - someone lowers the access or ends the association
    - someone deletes the app or the lock
  - Less access MUST need only one (1) side.
    - An owner can lower the access of any other app at any time, or end the association.
    - An app can end its own association. An owner cannot do this (FR-031).
  - The master key needs no request. It can give each app any access, and lower or end it.
  - An app MUST NOT be able to give itself access. Only an owner or the master key can give access to another app.
    - One (1) exception exists. An app owns a lock that it creates (FR-031).
  - Access stays after someone deletes the app that gave it.
  - An owner MUST see every app that has access to its locks or asks for it.
    - p2p-m shows the permanent ID and the name of the app, and the reason and the time of a request.
    - An app also sees its own associations. The master key sees all associations.
  - One (1) list MUST show all requests that the reader can answer, over all locks.
    - Reason: Only the master key can answer a request at a lock without an owner.
  - The documentation MUST tell owners what they give:
    - An app with `use` can find out who gets in, because it can ask many questions.
      - A policy can also return its data to every app with `use`.
      - Give `use` only to an app that can know every answer of the lock.
    - An app that can read can keep a copy of the policy and the entries. p2p-m does not record who reads.
    - An app that can write can let callers in at every app that uses the lock.
    - An app that can write can also undo the changes of others, and remove every entry.
    - An owner can also remove every other owner, and delete the lock.
  - The project owner accepts what `use` can reveal.
  - The documentation MUST tell owners to look at the lock again immediately before they give more access.
  - What an app changed stays after the end of its access. The log of changes shows it (FR-048).
- **FR-034**: Filled data sets
  - Each of these three (3) actions fills a data set, and nothing else does:
    - someone replaces the whole data set
    - p2p-m copies a filled data set from the newest version at a publication (FR-035)
      - p2p-m never copies a data set that nobody has filled.
    - someone loads a bundle with this data set into a standalone node
      - A dump leaves out a data set that nobody has filled.
  - Single entries do not fill a data set.
  - A policy MUST fail when it reads a data set that nobody has filled since the publication of its version.
  - A fallback value for missing entries does not change this.
- **FR-035**: Publication of versions
  - An owner of a lock and the master key MUST be able to publish versions.
  - A version is a policy and a contract with a description. One (1) request publishes them together.
  - Each publication MUST name exactly one (1) of these three (3) sources:
    - a policy file of the team, together with its contract
    - a built-in policy (FR-061)
    - a shared policy (FR-060)
  - In a request to p2p-m, a policy travels as a real file in an HTTP form (`multipart/form-data`). This also applies to a shared policy (FR-060).
    - p2p-m MUST keep every byte of this file, and give back exactly the same bytes.
  - The entries follow after the publication (FR-039).
    - The publication MUST also be able to copy the entries of the newest version of the lock.
    - The copy covers each filled data set that has exactly the same contract in both versions, also the same words.
    - p2p-m MUST NOT copy anything from an older version.
      - Reason: An older version can still let in people whom someone removed since then.
    - If the newest version has nothing to copy, p2p-m MUST still publish the new version.
    - The documentation MUST tell owners to delete the newest version first if no app uses it.
      - Reason: It can lack data, or still have people whom someone removed.
    - The copy happens only one (1) time. Later changes reach the new version only if they cover it (FR-039).
  - The answer MUST name the number of the version, and the data sets that nobody has filled yet.
  - A publication MUST take effect completely or not at all.
  - A published policy and contract MUST NOT change, not even with the master key.
    - p2p-m cannot enforce this rule against a person who can change its database (FR-066).
  - p2p-m gives each version its number.
    - The number is a whole number from one (1) up.
    - The number MUST be higher than every number that the lock has had.
    - p2p-m MUST NOT give a number again, also not after a deletion.
      - Reason: Old code that still names a deleted version must never get another policy.
    - The documentation MUST tell teams to take the number from the answer.
      - Reason: Someone else can publish a version first.
  - If the newest version already has the same policy, p2p-m MUST change nothing, copy no entries, and say so.
    - The policy is the same only if its source and the description of the version are the same.
    - For a file of the team, every byte of the file counts.
      - In the contract, the words count, but the order of its fields and the spaces do not.
    - A file of the team is never the same as a built-in policy or a shared policy, even with the same code.
    - p2p-m MUST check this before it looks up the source.
      - Reason: A repeated request then works even after someone deleted the shared policy.
- **FR-036**: Checks of a publication
  - p2p-m MUST check every policy, every contract, and every entry before it accepts them.
    - This also applies to shared policies (FR-060).
    - p2p-m checks a change by hand later, before the next bundle release (FR-066).
  - p2p-m MUST accept the contract with any content type in the form.
    - Reason: Many tools do not say that a file holds JSON.
  - p2p-m MUST load a policy under the same limits as a node.
  - p2p-m MUST compare every entry with the contract of its version.
  - An entry does not match if one (1) of these statements is true:
    - its key has the wrong number of texts
    - a required field is missing
    - it has a field that the contract does not name
    - anything in it is null or has another shape
  - p2p-m MUST refuse a change that names the same key two (2) times.
    - Reason: The result otherwise depends on the order.
  - If a check fails, p2p-m MUST refuse the whole change, and name the reason and the place:
    - the line of the policy
    - or the entry and the field
- **FR-037**: Deletion of versions
  - An owner of a lock and the master key MUST be able to delete a version, or the whole lock.
    - Nobody can delete the current version before a switch to another version or to none (FR-064).
    - The deletion of the whole lock does not need this switch.
  - The policy file, the contract, and the entries of the version MUST disappear from these places:
    - the database of p2p-m, in the same step, so that no query finds them
    - the bundle, with the next bundle release (FR-056)
    - the rest of the storage, within one (1) hour after this bundle release
    - the memory of a node, when it takes over that bundle
    - the disk of a node, as soon as it has saved that bundle
  - One (1) exception exists. The policy file stays if another version or a shared policy has exactly the same file (FR-063).
  - A cut-off node and backups keep them for longer.
    - The files and the log of Postgres can also keep them for longer.
  - The log of changes keeps the keys of changed entries, but never their values (FR-048).
  - The number of a deleted version never comes back (FR-035).
    - After a deletion by mistake, an owner publishes the policy again, and someone must publish the entries again.
    - Every app that named the deleted version must then name the new number.
    - A pipeline that still sends the deleted policy can publish it again, as a new version.
- **FR-063**: Equal policy files
  - Goal: Many locks can use the same policy, and p2p does not store its file many times.
  - p2p MUST store equal policy files only one (1) time, whatever locks and shared policies use them.
    - Two (2) files are equal if every byte is the same.
  - This rule applies in each of these places:
    - p2p-m
    - the storage (FR-049)
    - the disk of a node
    - the memory of a node, which holds one (1) compiled program for each file
  - Each version and each shared policy MUST point to the content of its file by the SHA-256 of the file.
    - A version MUST NOT point to the shared policy.
      - Reason: The deletion of a shared policy then changes no lock.
  - Locks MUST NOT share data, also not if they use the same policy.
  - A file MUST disappear when no version and no shared policy uses it any more (FR-037).
    - In the bundle and on a node, only versions count. A file that only a shared policy uses stays only in p2p-m.
  - The dump of a node repeats the file for each version (FR-014).
    - Reason: People read and edit this document.
    - A node that loads such a document MUST also keep equal files only one (1) time.
  - Check: Many locks use one (1) shared policy.
    - The bundle then holds one (1) file, and each node holds one (1) compiled program.
- **FR-038**: Contracts
  - Each version MUST have a contract, which says what data it can hold.
    - A shared policy MUST also have a contract (FR-060).
  - The contract names the data sets of the version, if it has any. They can be about any subject.
  - For each data set, the contract gives these items:
    - the names of the texts that make up a key
    - the shape of a value
    - in words, what the keys and values hold, such as "the customer number from the billing system"
  - A key consists of one (1) or more texts, such as `acme` and `42`. None of them is empty.
    - A key has a maximum size of two thousand six hundred (2600) bytes.
      - The size is the length of its texts in UTF-8, plus eight (8) bytes for each text.
    - p2p-m MUST refuse a longer key, and a key with the character U+0000. A value can have this character.
  - A value is one (1) of these:
    - a text
    - a number
    - true or false
    - a list of values of one (1) shape
    - an object with named fields, each of them required or not
  - There MUST NOT be a shape that accepts anything.
  - A contract never changes. A new field or another shape needs a new version.
  - Beyond this, p2p MUST NOT give a key or a value a meaning.
- **FR-060**: Shared policies
  - Goal: A team offers a policy, and other teams use it for their own locks.
  - An app and the master key MUST be able to share a policy.
    - A shared policy has a permanent ID, a name, a description, a policy file, and a contract.
    - A publish pass and a data pass MUST NOT share or delete a shared policy.
  - A shared policy never changes, and it has no versions.
    - A better policy is a new shared policy with its own ID.
  - If the same app or the master key shares exactly the same policy again, p2p-m MUST answer with the ID that exists.
    - The name, the description, the file, and the contract must then be the same.
  - Every app MUST be able to list and read all shared policies, with its secret.
    - p2p-m MUST show the permanent ID and the name of the app that shares each policy.
    - A shared policy without an app comes from the team that runs p2p.
  - An owner of a lock can publish a shared policy as the next version of the lock (FR-035).
    - The lock then behaves as if it had its own copy.
    - The version has its own number and its own data.
  - The app that shares a policy gets no access to the locks that use it.
    - p2p-m MUST NOT tell this app which locks use its policy.
  - The app that shares a policy and the master key MUST be able to delete it.
    - The deletion of this app also deletes its shared policies (FR-044).
    - The deletion MUST NOT change any lock. A copy with a mistake also continues to decide.
    - A new version can then no longer use this shared policy.
  - The version MUST remember the shared policy and the app that shared it, also after someone deleted them.
  - The master key MUST be able to find all locks with a version that comes from a shared policy or from an app.
    - It can also find all locks with a version that comes from a built-in policy (FR-061).
    - An app finds only the locks where it has `read` or more.
  - The documentation MUST tell teams these rules:
    - Read the file before you use a shared policy, because every app can share a policy.
      - The policy decides who gets in, and it can return the data of its version to every app with `use`.
    - Compare the permanent ID of the app with the other team, because a name can imitate a team.
    - Never put a secret into a shared policy, because every app can read it.
    - After a mistake in your shared policy, tell the team that runs p2p.
      - Reason: Only the master key finds every lock that uses it.
    - Use a separate app to share policies.
      - Reason: If a secret leaks, the deletion of its app also deletes the shared policies.
  - The documentation MUST give this order for a hostile shared policy:
    1. List all shared policies of the same app, and delete them.
    2. Find every lock with a version that comes from this app.
    3. Publish a clean version in each of these locks, or tell its owner.
    4. Switch the current version if it is the hostile version (FR-064), and delete the hostile version.
- **FR-039**: Changes of entries
  - The entries of a version MUST be changeable at any time.
  - A reader MUST be able to read a whole data set, or only the entries whose key starts with certain texts.
    - Example: All entries whose key starts with `acme`
  - A change names the lock, the version, and the data set.
  - One (1) change MUST be able to do each of these things:
    - add, replace, or remove many single entries
      - The maximum is one hundred thousand (100,000) entries and removed keys together.
      - Each of them counts one (1) time for each version that the change covers.
      - Reason: Every other change waits while p2p-m saves them.
    - replace the whole data set
      - The maximum is one million (1,000,000) entries. Each of them counts only one (1) time.
  - A change MUST be able to cover every version of the lock that has the same contract for this data set.
    - p2p-m MUST then change all of these versions or none of them.
  - Two (2) contracts for a data set are the same if these items are the same:
    - the names and the order of the texts in a key
    - the shape of the values
    - the words that say what the keys and the values hold
      - Reason: Only the words say what a key means.
  - The answer MUST name every version that the change covers.
  - The answer MUST also name every other version of the lock that has data sets.
    - Reason: A person whom the change removes can still get in there.
    - The data set can have another name in that version.
  - The answer MUST also say if one (1) of these cases applies:
    - no version had a key that the change removes
    - a data set is still unfilled after the change (FR-034)
  - The documentation MUST tell writers how to remove everything about one (1) thing, such as an organization:
    1. Read its entries, and remove them.
    2. Repeat this until none is left.
       - Reason: Another writer can add an entry in between.
- **FR-040**: Revisions of data sets
  - A data set has one (1) revision for all versions of its lock.
  - The revision is a text without a meaning for its reader.
    - Reason: A program must not calculate the next revision itself, because it could then send old data with it.
  - The revision changes in each of these cases:
    - someone changes entries
    - someone publishes or deletes a version with this data set
  - Every change of entries MUST name the revision that its writer saw before it read the source of the data.
    - p2p-m MUST refuse a revision that it did not give for this data set.
  - p2p-m MUST refuse the change if someone changed one (1) of the same keys after that revision.
    - This counts in every version that the change covers.
    - A replacement of the whole data set counts as a change of every key.
    - The publication of a version counts as a change of every key in that version.
    - The removal of a key counts even if there was no entry.
    - A change by hand of a version, a data set, or an entry counts as a change of every key in every lock (FR-066).
  - A second rule applies to a change that fills a data set which nobody has filled since the publication of its version.
    - p2p-m MUST refuse it if someone changed this data set in any version after that revision.
    - Reason: The writer can have prepared the entries from an older version.
  - The answer to a change MUST NOT show the new revision.
    - Reason: The writer can otherwise send old data with it.
  - p2p-m cannot check when a writer read its source.
    - The documentation MUST tell writers to read the revision first, and the source after it.
    - The example program in the documentation MUST use this order, and also when it tries again after a refusal.
  - The documentation MUST give this order for a new version whose entries have another shape, or whose data set has a new name:
    1. Publish the new version.
    2. Change the programs that keep the old version up to date, so that they also update the new version.
    3. Read the revision of the data set in the new version.
       - Then read and convert the old entries, and fill the new version.
       - If p2p-m refuses this again and again, pause these programs for a moment.
    4. Let each of these programs compare both versions with its source one (1) time, and correct them.
       - Reason: The conversion can replace something that a program already wrote into the new version.
       - With a new name, p2p-m cannot refuse an outdated export, so only this step corrects it.
       - If only one (1) program writes to the data set, it also removes what its source no longer has.
       - If several programs write to it, the owner removes the entries that no source has.
    5. Only then name the new version in the calling code.
  - p2p-m keeps no earlier entries.
- **FR-041**: Data pass
  - A program that reads or changes entries in p2p-m MUST NOT need a secret.
  - Such a program belongs to an app, and uses the data pass of this app.
    - Someone makes the data pass from the secret of the app.
    - The creation of a data pass MUST NOT need contact with p2p-m.
  - A data pass MUST only allow these things:
    - to list and show the locks that its app can see (FR-032)
    - to show a version and its policy file, if its app has `read` or more
    - to read and change entries, as far as the access of its app allows (FR-033)
  - A data pass MUST NOT allow anything else, also if its app owns the lock.
  - Only p2p-m accepts a data pass.
  - A data pass ends only when someone deletes its app (FR-044).
  - The documentation MUST tell teams to create a separate app for a program that keeps data up to date.
    - Reason: A leaked pass costs the whole app. The deletion of a separate app closes no protected block.
  - The documentation MUST tell owners to use a new name when the meaning of a data set changes.
    - Reason: An old program can still write to the old name.
- **FR-043**: Confirmation of likely mistakes
  - p2p-m MUST refuse this change at first, and say why:
    - the replacement of a whole data set, if it leaves no entry or less than half of the entries in one (1) of the versions
  - p2p-m MUST accept the change if the request says that it is intended.
  - No other change needs a confirmation.
- **FR-044**: Secrets
  - An app has one (1) secret for its whole life. It works until someone deletes the app.
    - p2p-m MUST NOT make a second secret for an app, or replace its secret.
  - The app itself and the master key MUST be able to delete an app.
  - The deletion of an app MUST also end or delete all of these things:
    - its secret, and every pass that someone made from it
    - every connection that someone opened with the secret or with one (1) of these passes
    - its access to every lock, and its requests that wait
    - its shared policies (FR-060)
  - A node refuses the app pass as soon as it takes over the bundle with this change.
  - The locks that the app owns MUST stay, with their versions and their data.
    - They continue to decide for every other app with access.
    - Without another owner, only the master key can manage or delete them (FR-031).
  - What the app changed stays. The log of changes shows it (FR-048).
  - The team of an app answers for its secret. A lost or leaked secret is the problem of this team.
  - The documentation MUST give this order for a lost or leaked secret:
    1. Note every access of the old app.
       - Reason: The deletion of the app also deletes this list.
    2. Create a new app, and make it an owner of every lock that the old app owns.
    3. Give the running program the pass of the new app.
    4. Delete the old app.
    5. Ask for access again at every other lock that the old app used.
    6. After a leak, look for the changes of the thief, and undo them.
       - Access, versions, and entries that the thief added stay after the deletion.
  - If the team cannot do this itself, the team with the master key does it.
    - This team MUST first check the request over a contact that does not come from p2p-m.
      - Reason: IDs are not secret, and names and metadata can imitate a team.
  - The documentation MUST tell teams what a second app that only owns their locks does for them.
    - A thief with the secret of the running app then cannot change a policy or give access.
    - The deletion of the second app then closes no protected block.

- **FR-064**: Current version
  - A lock can have one (1) current version. It decides for every app that asks for the current version.
  - An owner of the lock and the master key MUST be able to switch it with one (1) request.
    - They can also say that no version is current. Apps that ask for the current version then get "no decision".
    - No pass can switch it.
  - Only a switch changes the current version. A publication MUST NOT change it, also not the first publication.
  - A switch MUST NOT change anything for an app that names a number.
  - A question without a version stays an error. No app can thus follow the switches by accident.
  - Every answer to a question MUST name the number of the version that decided.
  - A switch changes no data. Each version keeps its own data, and its policy meets no other data.
  - p2p-m MUST refuse each of these requests, and say why:
    - the switch to a version that has a data set which nobody has filled
    - the deletion of the current version
      - To stop a faulty version, the owner first switches to another version or to none, and then deletes it.
  - Everyone who can see the versions of a lock MUST also see which version is current.
  - A switch reaches the nodes with the next bundle.
    - For a moment, two (2) nodes can use different versions.
    - A cut-off node keeps the version that it has (FR-053).
  - The documentation MUST tell owners these things before a switch:
    - An app that does not send a fact that the new version requires gets "no decision".
    - After a switch back, a person whom someone removed only from the newer version gets in again.
    - A mistake in the new version reaches every app that asks for the current version at once.

#### Two levels of authority

- **FR-045**: Levels of authority
  - In p2p-m, people MUST have exactly two (2) levels of authority:
    - the secret of an app, which manages only that app, the locks that it owns, and the policies that it shares
    - one (1) master key
  - An association and a pass are not a third level.
    - An association says what the secret of an app can do with one (1) lock.
    - A pass carries only a small part of what the secret allows.
  - p2p-m MUST check the credential of a request, and its rights, again at the moment when it saves a change.
    - p2p-m MUST NOT save the change if one (1) of these things happened after the request began:
      - someone deleted the app
      - someone lowered or ended the access
    - This also applies if someone has given the right back since then.
    - Reason: A slow upload can otherwise arrive after a team has repaired the damage.
- **FR-046**: Master key
  - The master key MUST allow everything in p2p-m, on every app, every lock, and every shared policy.
  - The master key can also create locks, and make an app an owner without a request (FR-033).
  - The master key can delete any app, and this ends its secret (FR-044).
  - One (1) exception exists. The master key MUST NOT make a secret for an app that already exists.
- **FR-047**: Place of the master key
  - The creation and the replacement of the master key MUST be possible only on the host of p2p-m.
  - The host MUST show the master key only one (1) time.
  - A new master key MUST end the old master key at once, with every connection that someone opened with it.
  - The replacement of the master key MUST go into the log of changes (FR-048).
  - If the database has no installation and the storage has no bundle, the creation of the master key starts a new installation.
    - The installation gets a permanent ID and its first series of bundles.
    - Every bundle in the storage MUST carry this ID (FR-050). A dump leaves it out.
  - Nodes MUST NOT accept the master key or hold anything about it.
- **FR-048**: Log of changes
  - p2p-m MUST record every accepted change in its log.
    - This includes the deletion of an app, a change of its metadata, and the replacement of the master key.
    - This also includes the start of a new series (FR-056), and every change by hand (FR-066).
    - A crash of p2p-m MUST NOT lose the record of a change that the database has.
    - A request that changes nothing gets no record.
  - p2p-m MUST send the log to a place that the team that runs p2p chooses.
    - The log is not in the storage.
  - Each record MUST hold these items:
    - the time
    - the kind of credential, and the permanent ID of its app
      - The creation of an app needs no credential.
      - The master key has no app. The log never names an ID of a secret.
    - what the change was about, such as an app, a lock, a version, a data set, or a shared policy
    - the key of every entry that the change added, changed, or removed, but never a value
      - It leaves out entries that stayed the same.
      - The publication or the deletion of a version names only the version, and no keys.
      - The deletion of a lock names only the lock, and no keys.
    - the access, if someone asked for it or gave it
      - The deletion of an app names every lock where its access ended.
  - The record of a change by hand MUST hold these items instead:
    - the time
    - the credential `database`, and the name of the database user
    - the table and the operation, but no key and no value
  - No API call can read or delete these records.
  - p2p-m MUST count refused requests for monitoring (FR-055). They do not go into the log.

#### The database of p2p-m

- **FR-066**: Database and changes by hand
  - p2p-m MUST keep its complete state in one (1) Postgres database.
    - With this database and the signing key, p2p-m MUST be able to make the bundle again.
    - p2p-m MUST NOT need anything that it saved on its host.
      - Reason: A loss of the host of p2p-m then loses no change.
    - The database needs Postgres 15 or newer, and the encoding UTF8. It needs no extension.
    - Nodes MUST NOT be able to read this database.
  - Several p2p-m MUST be able to run at the same time on the same database.
    - All of them are equal. Each of them accepts every request.
    - A change at one (1) p2p-m MUST count at once at every other p2p-m.
    - Changes at the same time MUST have the same result as changes one after the other.
    - If one (1) p2p-m stops, the others MUST go on without help.
  - A person MUST be able to repair the content with SQL. Such a change is a change by hand.
    - The content is in normal tables for these things: apps, locks, associations, requests for access, versions, shared policies, data sets, and entries.
    - The person has an own database user, and not the database user of p2p-m.
    - The documentation MUST give the rights for such a user. With these rights, the person MUST NOT be able to do these things:
      - change or delete a record in the log of changes
      - change the number of the newest change
      - change the content of a stored policy file
  - For a change by hand that a person makes with these rights, each of these rules applies:
    - The change MUST go out with the next bundle release (FR-056).
    - The change MUST leave a record in the log of changes, without values (FR-048).
    - A change of a version, a data set, or an entry MUST make every earlier revision outdated, in every lock (FR-040).
    - No limit stops the change. p2p-m MUST count it when it checks the limits of the next request (FR-030).
  - p2p-m MUST check the data against its contract before a bundle release.
    - If an entry does not fit its contract, or a contract has a mistake, p2p-m MUST NOT make the bundle release.
      - p2p-m still accepts changes, but the changes of all teams wait. This includes the removal of access.
      - The health check MUST say so. It names no lock and no key (FR-055).
      - The table `bundle_release` of the database MUST name the lock and the version. For a mistake in an entry, it MUST also name the data set and the key.
      - After someone corrects the mistake, p2p-m MUST go on without help.
    - If p2p-m cannot load a policy, it MUST make the bundle release all the same.
      - Reason: A node refuses only this version (FR-052).
      - The health check MUST say so.
  - Trust boundary: A person who can change the database can change every decision.
    - This is outside of the two (2) levels of authority (FR-045).
    - The rules about things that never change apply to the API and the commands of p2p-m. They do not stop such a person.
    - The rows have no signature, and no chain connects them.
      - Reason: A chain cannot tell a repair from an attack.
    - An administrator of the database can also change the content without a record in the log of changes.
    - The documentation MUST say this.

#### Delivering changes to nodes

- **FR-049**: Storage
  - p2p-m and the nodes MUST exchange data only through the storage.
  - The storage holds only the bundle.
    - The state of p2p-m is in its database (FR-066).
  - p2p-m MUST acknowledge a change as soon as its database has it.
    - p2p-m MUST NOT wait for the storage.
    - The nodes follow with the next bundle release (FR-056).
  - After each of these changes, the answer MUST say that the nodes follow with the next bundle release:
    - the deletion of an app, a lock, or a version
    - an access that an owner or the master key gives, and the end of an association
    - a switch of the current version
    - a change of entries
    - Reason: Each of these changes can take access away.
  - If p2p-m cannot reach the storage, it MUST still accept changes.
    - Access that someone removed then works on the nodes until the storage is back. There is no time limit.
    - p2p-m MUST bring these changes into the storage without help when the storage is back.
  - If p2p-m cannot use its database, it MUST refuse every request.
  - If p2p-m cannot tell whether its database saved a change, it MUST say so.
  - The bundle MUST carry its number (FR-050).
  - The storage holds equal policy files only one (1) time (FR-063).
  - The storage can be any service that uses the S3 protocol and does these four (4) things:
    - read an object
    - write an object
    - delete an object
    - list the objects
  - A write of p2p-m MUST NOT have a condition.
- **FR-050**: Newest bundle and its number
  - A node that uses the storage MUST look for a newer bundle every five (5) seconds by default (FR-058).
  - The node MUST then hold exactly what the newest bundle says, whatever it held before.
  - The number of a bundle has two (2) parts:
    - a series
    - a count that goes up by one (1) with every change that the database saves
      - All changes by hand in one (1) transaction have one (1) count together.
  - The number of a bundle is the number of the newest change in it. One (1) bundle can bring several changes.
  - A node that uses the storage MUST refuse these bundles:
    - a bundle from an earlier series than its own
    - a bundle from the same series with a lower count
    - a bundle with its own number, but with other content
    - a bundle of another installation (FR-047)
      - Reason: A new and empty installation can otherwise replace everything by mistake.
      - The node MUST keep the ID of its installation next to its saved bundle.
        - Reason: The refusal must also work when the check of the saved bundle fails.
      - To move a node to another installation, the team stops it, deletes both, and starts it again.
  - Nodes MUST see a change completely or not at all.
  - A standalone node MUST give a new number to each bundle that someone loads.
    - The node MUST NOT use the same number again for other content.
    - This also applies after a restart that lost a bundle (FR-051).
  - An empty node has the number zero (0) in both parts, which is `0-0`.
- **FR-051**: Saved bundle
  - A node MUST save every bundle that it takes over.
  - A restart MUST NOT undo a saved bundle.
  - If the node cannot save a bundle, it MUST use the bundle all the same and continue to answer, as OPA does.
    - Example: The disk is full.
  - The health check MUST say that the node is degraded as soon as one (1) of these cases occurs (FR-055):
    - the node cannot save a bundle
    - the disk has less room than two (2) times the size of the bundle
    - the node cannot read back what it wrote
    - what the node reads back differs from what it wrote
  - If such a node restarts while it cannot reach the storage, it uses the last bundle that it saved.
  - When someone loads a bundle into a standalone node, the answer MUST say whether the node saved it.
- **FR-052**: Policy that a node cannot load
  - A node that cannot load a policy MUST refuse it for that version only.
  - The node MUST try again every minute.
  - Until the policy loads, questions about that version MUST get "no decision".
  - Every other change MUST still take effect.
- **FR-053**: Cut-off nodes and releases
  - A node that cannot reach the storage MUST continue to answer from its last bundle.
    - There is no time limit.
    - This also applies after a restart.
    - This also applies if the storage refuses the key of the node, or has no bundle at this place.
    - The node MUST stay ready for traffic.
  - A node MUST start in this order:
    1. Look for a newer bundle, for a maximum of ten (10) seconds by default.
    2. Answer from the saved bundle.
  - A new release of p2p-d MUST be able to use a bundle that the release before it saved.
  - p2p-m MUST be able to keep nodes that are one (1) release older than itself up to date.
  - A new release of p2p-m MUST be able to take over what the release before it saved in the database.
  - A new release of p2p-m MUST save in the database only what the release before it can still take over.
    - Reason: A team can then undo a failed upgrade.
- **FR-054**: Node without a bundle
  - A node with no usable bundle MUST refuse every question, and report that it is not ready.
- **FR-055**: Health check and monitoring
  - p2p-m does not know the nodes, so each node MUST report its own state.
  - The health check of each node MUST give one (1) of these values as its status, and why:
    - healthy
    - degraded
    - not ready
  - Degraded means that the node answers, but something needs attention. The node has at least one (1) of these problems:
    - it cannot save bundles
    - its disk has less room than two (2) times the size of the bundle
    - it cannot read a bundle at its place in the storage
      - Examples: The storage does not answer, it refuses the key of the node, or it has no bundle there.
    - its look for a new bundle has lasted more than thirty (30) seconds
    - it refused a bundle or a policy
    - its certificate has less than ten (10) percent of its lifetime left
      - Reason: Someone or something did not renew it, and apps soon refuse the connection (FR-020).
    - it cannot use a file with a secret (FR-058)
    - no scheduler has called it for sixty (60) seconds (FR-065)
  - A degraded node MUST still count as ready for traffic.
  - Each node MUST also show these items:
    - whether it pulls its bundle from the storage, or a person loads the bundle (FR-015)
    - when it started, because its counts of questions and records begin at this time
    - the number and the age of its bundle
    - when it last found a bundle in the storage
    - how many locks it knows
    - how many questions it decided, and how many it refused
    - how many decision records it lost
  - p2p-m MUST have a health check with the same values for its status.
    - Degraded means that p2p-m accepts changes, but something needs attention.
      - Example: Its certificate has less than ten (10) percent of its lifetime left.
      - Example: It cannot use a file with a secret.
      - Example: Its log of changes cannot send its records.
      - Example: It cannot reach the storage, or the storage refuses its key.
      - Example: The bundle release is late. For more than thirty-one (31) seconds, the storage neither had every change nor took a newer bundle.
      - Example: It cannot make a bundle release, because data does not fit its contract (FR-066).
      - Example: No scheduler has called it for sixty (60) seconds (FR-065).
      - The health check of p2p-m MUST also show when this certificate expires (FR-020).
    - Not ready means that p2p-m refuses every request. The nodes continue to answer. The cause is one (1) of these:
      - p2p-m cannot use its database (FR-049).
      - The database has no installation yet (FR-047).
      - The state in the database comes from a newer release of p2p-m, in a form that this p2p-m does not know.
      - The storage has a bundle that this p2p-m did not make (FR-056).
  - The health check of p2p-m MUST also show these items, but it can leave them out while p2p-m is not ready:
    - when p2p-m started, because its counts of changes and refused requests begin at this time
      - If several p2p-m run, each of them shows its own start and its own counts.
    - the number of the newest change
      - A node with this number or a higher number has every change until then.
      - The storage can still lack this change (FR-056).
    - when p2p-m last wrote to the storage
    - how many apps and how many locks it has
    - the size of the newest bundle
    - how many changes it accepted, and how many requests it refused
  - The health check of a node and of p2p-m MUST NOT need a credential.
  - Its HTTP status MUST be 200 for healthy and for degraded, and 503 for not ready.
    - Reason: A load balancer otherwise takes a degraded node out of traffic.
  - The health check is the only place for all of this. No separate call for metrics exists.
    - Its answer is JSON. It names no app, no lock, no caller, and no place in the storage.
  - The answer of p2p-m to a change MUST NOT name a bundle number. Only the answer to a request for a bundle release names one (FR-056).
    - To see whether a node has a change, a team compares the numbers in both health checks.
- **FR-056**: Bundle release
  - A bundle release puts one (1) signed bundle with every change until then into the storage.
  - p2p-m MUST make a bundle release in each of these cases:
    - a change waits, and the scheduler calls p2p-m
      - The scheduler calls every second (FR-065).
    - a change waits, and someone asks for the bundle release with a request
      - This request needs no credential.
  - One (1) exception exists. Data that does not fit its contract stops the bundle release (FR-066).
  - The answer to such a request MUST be a success only if both of these statements are true:
    - the storage has every change from before the request
    - p2p-m signed the bundle there with its present signing key (FR-057)
  - A success names the number of this bundle.
    - Otherwise, p2p-m MUST answer with an error. The changes stay saved, and p2p-m tries again at the next call.
  - Several p2p-m or several calls can want a bundle release at the same time.
    - p2p-m MUST let only one (1) of them do the work.
    - p2p-m MUST NOT put two (2) different bundles with the same number into the storage.
  - A p2p-m can stop in the middle of a bundle release.
    - The nodes MUST then see the bundle completely or not at all (FR-050).
    - The next bundle release of any p2p-m MUST complete the work without help.
  - p2p-m MUST look at the bundle in the storage at these times:
    - at its start, before it answers any request, for a maximum of five (5) seconds
      - If the storage does not answer in this time, p2p-m starts all the same (FR-049).
    - before each bundle release
    - every five (5) seconds while no change waits
  - p2p-m MUST then do one (1) of these things:
    - The storage has the last bundle of p2p-m. p2p-m goes on.
    - The storage has an older bundle of p2p-m. p2p-m puts its last bundle there again.
    - The storage has no bundle. p2p-m puts its bundle there.
      - If the storage had a bundle before, p2p-m first starts a new series.
    - The storage has any other bundle. p2p-m stops, and a person decides.
      - Examples: a bundle with a higher number, with the same number but other content, of another installation, or with a wrong signature
      - Cause 1: Someone restored the database from a backup.
      - Cause 2: Another p2p-m with another database writes to the same place.
  - If p2p-m stops for this reason, each of these rules applies to every p2p-m on this database:
    - p2p-m MUST refuse every request.
      - Reason: p2p-m can otherwise accept the secret of an app that someone has deleted.
    - p2p-m MUST NOT write anything into the storage.
    - The health check MUST say why, and what a person can do. The nodes continue to answer.
  - p2p-m MUST go on in only two (2) cases:
    - The storage has exactly the last bundle of p2p-m again.
      - Example: Someone corrected a wrong name of the bucket.
    - A person decides that the state of the database counts.
      - The person first stops every p2p-m that uses another database, and then deletes the object `root` in the storage.
      - If this object is still missing after one (1) minute, p2p-m starts a new series.
        - Reason: Another p2p-m that still runs puts its own bundle back in this time.
  - p2p-m MUST also start a new series if it finds that a file of its last bundle is missing in the storage.
    - It looks for missing files when it deletes the files that nothing uses any more (FR-065).
  - At the start of a new series, p2p-m MUST do all of these things:
    - use a higher series than before
      - Reason: A node refuses a lower number.
    - put the complete bundle into the storage again
    - skip one hundred (100) version numbers for every lock
      - Reason: p2p-m gives the numbers of versions (FR-035). A node can already have the next number for another policy.
      - The numbers of the versions that exist stay the same.
    - recognize every revision from before, and refuse a change that names it
    - record the new series in the log of changes (FR-048)
  - After a restored backup, the changes since this backup are lost. Access that someone removed since then works again.
    - This also applies to an old master key, and to the secret of an app that someone deleted.
  - The documentation MUST give this order for a restored backup of the database:
    1. Stop every p2p-m before the restore.
    2. Compare the number in the restored database with the number on every node before anyone changes anything.
       - Reason: A late write from before the restore can hide the newer bundle from p2p-m.
       - If a node shows a higher number, dump this node. The dump shows which changes are lost.
    3. Replace the master key, because the one from the backup works again.
    4. Start p2p-m.
    5. If p2p-m stops, or if a node showed a higher number, stop every p2p-m that uses another database. Then delete the object `root` in the storage.
  - The documentation MUST say what happens to versions that someone published after a backup.
    - These versions are lost.
    - Their teams publish them again, and name the new numbers in the code of their apps.
    - The current version of each lock is again the version from the backup. Its owner checks it (FR-064).
- **FR-057**: Signatures
  - p2p-m MUST sign everything that it puts into the storage.
  - The signature MUST cover the number and the SHA-256 of every file.
    - It covers a file directly, or through another file that names its SHA-256 and that the signature covers.
  - p2p-m MUST check the signature of the bundle that it finds in the storage (FR-056).
  - A node that uses the storage MUST check the signature before it uses a bundle, and also when it reads its saved bundle.
    - No setting can switch this off.
  - If the check fails, the node MUST refuse that bundle and report the problem.
  - The signing key MUST NOT be in the storage, in the database, or on a node.
  - Nodes hold only the key for checking.
    - The team sets this key on the host of each node, and also on the host of each p2p-m.
    - Two (2) of these keys can be valid at a time, so that the team can replace the signing key.
  - Each installation MUST have its own signing key.
    - Reason: A node in production otherwise accepts a bundle from staging.
  - The documentation MUST give this order for a new signing key:
    1. Give every node and every p2p-m the new key for checking.
    2. Give every p2p-m the new signing key. p2p-m MUST then put a new bundle into the storage under the next number.
       - Then ask for a bundle release. Its answer names a number (FR-056).
    3. Take the old key for checking from each node as soon as that node shows this number or a higher number.
    4. Take the old key for checking from every p2p-m too.
    - The contract of the settings has the times to wait, and the order after a loss.
- **FR-058**: Config file of a node
  - A node MUST read its settings from one (1) YAML file with the name `p2p-d.yml`.
  - The file begins with these two (2) settings:
    1. `poll_interval` is the time between two (2) looks for a newer bundle.
       - The default is five (5) seconds.
    2. `bundle` is the place of the bundle in the storage, such as R2 or S3.
       - It names the address of the storage, the region, the bucket, and the folder.
  - Every node also needs these two (2) settings:
    - the name of the environment, because every state code begins with it
    - the files with its certificate and the private key of the certificate (FR-020)
  - A node that uses the storage also needs the keys that check the signature of p2p-m (FR-057).
  - Every other setting is optional and has a default.
  - Changes reach the nodes with a delay (eventual consistency).
    - A change first waits for the next bundle release (FR-056).
    - It then needs about one (1) `poll_interval`, plus the time to load it.
    - Until then, a node decides with the bundle that it has. Removed access lasts that long.
    - On a node that cannot reach the storage, removed access lasts without a limit (FR-053).
      - This also applies to every node while p2p-m cannot reach the storage (FR-049).
    - A `poll_interval` longer than the default can break the times in SC-005.
  - The file MUST NOT hold a secret. It names the files that hold these secrets:
    - the key that reads the storage
    - the private key of the certificate
    - the admin secret of the node
  - A team can then keep the config file in a repository.
    - The team must protect the file there, because it says whose bundles the node trusts.
  - A node reads `p2p-d.yml` only at its start. A change in this file needs a restart.
    - If the team moves the bundle to another place, it also deletes the bundle at the old place.
      - Reason: A node with the old settings is then degraded, not healthy.
  - A node MUST read the files with the secrets again while it runs.
    - It MUST take over a new secret without a restart (FR-014, FR-020).
  - A file with a secret that `p2p-d.yml` names can be missing, empty, or incomplete. The node MUST then be degraded, and do this:
    - If the key for the storage does not work, a node that runs keeps the last key that worked.
      - A node that starts answers from its saved bundle (FR-053).
    - If the certificate and its private key do not fit together, a node that runs keeps the last pair that worked.
      - Without such a pair, a node refuses to start.
    - If the admin secret is not complete, the node refuses every dump and every load.
      - The command of the project makes this secret (FR-018). The node accepts no shorter secret.
  - `p2p-d.yml` can leave out two (2) of these files. The node is then not degraded.
    - Without a file for the key of the storage, the node uses the access of its host.
    - Without a file for the admin secret, the node refuses every dump and every load (FR-014).
  - A standalone node (FR-015) has `standalone: true` in place of these three (3) settings:
    - `poll_interval`
    - `bundle`
    - the keys that check the signature
  - A node MUST refuse to start in each of these cases:
    - the file has a setting that p2p-d does not know
    - the file has the same setting two (2) times
    - a setting has a wrong value, such as a `poll_interval` of zero (0)
    - a setting that the node needs is missing or empty, such as the bucket
      - Reason: A node with an incomplete file can otherwise wait for a bundle forever.
    - the file has `standalone` together with a setting that it replaces
  - The node MUST then name the setting, but never its value.
    - Reason: Someone can put a secret into the file by mistake.

- **FR-065**: Periodic work
  - p2p-d and p2p-m MUST NOT start work by themselves while they run.
    - They act only at a request, at their start, and at their stop.
    - Reason: Each action then has one (1) visible cause, and a person can repeat it by hand.
  - A scheduler calls one (1) operation for each kind of periodic work:
    1. p2p-d looks for a newer bundle (FR-050).
    2. p2p-d sends its decision records (FR-013).
    3. p2p-m makes a bundle release if a change waits, and looks at the bundle in the storage (FR-056).
       - The API of p2p-m also offers this operation (FR-028).
    4. p2p-m deletes the files that nothing uses any more from the storage (FR-037).
    5. p2p-m sends its log of changes (FR-048).
  - The program MUST decide what is due, not the scheduler.
    - Example: The scheduler calls a node every second. The node looks for a newer bundle only after each `poll_interval`.
  - Two (2) calls at the same time MUST NOT do the same work twice.
    - This also applies to calls at different p2p-m on the same database.
  - These operations MUST have a port of their own, the local port.
    - Only programs on the same host or in the same container can reach this port.
    - It needs no credential.
    - It offers only these operations and the health check.
  - The image of each program MUST contain a scheduler and its schedule.
    - Reason: A team can then start the image without anything else.
  - If the calls stop, the program MUST continue to answer, and its health check MUST say that it is degraded (FR-055).

### Key Entities

Rule: p2p works with these entities.
- **App**: a registered program
  - a permanent ID, a name, and metadata
  - one (1) secret for its whole life (FR-044)
- **Lock**: a permission check
  - a permanent ID, a name, a description, and metadata
  - the apps that own it, if it has an owner (FR-031)
  - a status, which says whether it can decide (FR-031)
  - its versions, and the highest version number that it has ever had
  - its current version, if it has one (1)
- **Version**: a numbered part of a lock that holds a policy, a contract, and data
  - a number within its lock, which p2p-m gives (FR-035)
  - a description, and the time of its publication
  - one (1) policy, which it finds by the SHA-256 of the file (FR-063)
  - where the policy comes from, if it is a built-in policy or a shared policy
    - For a shared policy, this is its ID, and the app that shared it if an app did.
  - a contract and its data sets
- **Policy**: one (1) self-contained Starlark file with the facts and data sets that it declares
  - It never changes.
- **Built-in policy**: a policy that comes with p2p (FR-061)
  - a name with a number, such as `caller_listed/1`
  - one (1) policy and its contract
  - It never changes.
- **Shared policy**: a policy that an app or the master key offers to all teams (FR-060)
  - a permanent ID, a name, a description, and the time when someone shared it
  - one (1) policy and its contract
  - the app that shares it, except if the master key shares it
  - It never changes, and it has no versions.
- **Contract**: the description of the data sets of a version
  - For each data set, it gives the parts of the keys, the shape of the values, and what they hold.
  - It never changes.
- **Data set**: a name within its version, and its entries
  - Its revision counts for all versions of the lock.
- **Association**: what one (1) app can do with one (1) lock
  - an access, which is none, `use`, `read`, `read_write`, or `owner` (FR-033)
  - the access that the app asks for, if it waits for an answer, and why and when it asked
- **App pass**: what an app shows to p2p-d to ask for decisions
  - Someone makes it from the secret of the app.
  - It ends only with the app (FR-017).
- **Data pass**: what a program of an app shows to p2p-m to find locks, read policies, and read or change entries
  - Someone makes it from the secret of the app.
  - It ends only with the app (FR-041).
- **Publish pass**: what a pipeline of an app shows to p2p-m to publish versions
  - Someone makes it from the secret of the app.
  - It works only at locks that the app owns.
  - It ends only with the app (FR-062).
- **Admin secret**: what a node asks for before it dumps or loads its bundle
  - Each node has its own.
  - It gives nobody authority in p2p-m.
- **Caller**: a text that names who or what is asking, such as a user, a service, or a device
  - The app states it.
- **Fact**: a value that the app sends about the thing that the caller wants to open, such as the organization of that thing
- **Bundle**: everything that a node needs to decide
  - apps, locks with all their versions and their current version, and which app can use which lock
  - the highest version number that each lock has ever had
  - each different policy file one (1) time (FR-063)
  - what the node needs to check app passes
  - a number (FR-050)
  - in the storage, also the ID of the installation (FR-047)
- **Storage**: the place where p2p-m puts the bundle and nodes fetch it
  - It holds only the bundle (FR-049).
- **Database**: the Postgres database where p2p-m keeps its complete state (FR-066)
  - Several p2p-m can use the same database.
- **Bundle release**: the step that puts all changes into the storage as one (1) signed bundle (FR-056)
- **Change by hand**: a change that a person makes with SQL in the database (FR-066)
- **Signing key**: what p2p-m signs with
  - It gives nobody authority in p2p-m.
- **Decision record**: what the nodes decided
- **Change record**: what changed in p2p-m
  - It is a log, and it is not in the storage (FR-048).

## Success Criteria *(mandatory)*

### Measurable Outcomes

Rule: p2p meets its goals when it passes all of these criteria.

- **SC-001 (speed)**: p2p-d matches or beats OPA v1.23.3 on every check in the list "Checks for SC-001".
  - Both systems run on the same machine, with the same processors and memory.
  - At full load, p2p-d handles at least as many questions per second as OPA.
  - Both systems then receive the same number of questions per second.
    - Measure the time within which ninety-nine percent (99%) of the answers arrive.
    - The time of p2p-d is not more than ten percent (10%) above the time of OPA.
    - Reason for this margin: This time varies between runs, even when OPA is compared with itself.
- **SC-002 (reliability)**: p2p-d gives no wrong answer under any fault in the list "Faults for SC-002".
  - Each output is what the policy gives for one (1) complete bundle that the node held.
  - Each fault also runs ten (10) times on p2p-d and on OPA v1.23.3. Compare the middle results.
    - The share of unanswered questions of p2p-d is not more than zero point one (0.1) percentage points above the share of OPA.
    - In fault 15, this margin is one (1) percentage point.
    - p2p-d crashes no more often than OPA.
    - Compare the time until each system answers from the newest bundle again.
    - The time of p2p-d is not more than ten percent (10%) above the time of OPA.
    - These margins only allow for differences between runs.
  - These results count as unanswered:
    - a success without a result, which OPA can return
    - a refusal because of overload
  - These results do not count against p2p-d:
    - the refusals that FR-008, FR-011, FR-052, and FR-054 require
    - the wait at the start in FR-053
- **SC-003 (mistake of a team)**: The mistakes of one (1) team do not disturb the locks of other teams.
  - Use the machine of SC-001.
  - For ten (10) minutes, a node receives half of the rate of questions that it can handle in the first check.
  - At the same time, one (1) lock receives one hundred (100) questions per second, and its policy never finishes.
  - At the same time, someone replaces a data set of another lock every second.
  - Every question still gets its correct answer within two hundred (200) ms, unless it is about the lock whose policy never finishes.
- **SC-004 (never open by accident)**: The protected block runs zero (0) times across a published set of failure tests. The set covers these cases:
  - every error in FR-006
  - every failure that FR-009 requires
  - every type of output other than `true`
  - a damaged answer
  - an answer about another lock or version
  - a timeout
  - a stopped node
  - a service that is not the real p2p-d
  - the test stand-in when the test allowed nothing
- **SC-005 (delivery)**: Twenty (20) nodes apply a change quickly after p2p-m acknowledges it.
  - Ninety-nine percent (99%) of the nodes apply it within ten (10) seconds.
  - All of the nodes apply it within thirty (30) seconds.
  - For the removal of one (1) entry, these times start when p2p-m receives the request.
  - This holds for each of these changes:
    - a new version
    - a switch of the current version (FR-064)
    - the removal of one (1) entry from a data set of one hundred thousand (100,000) entries
    - the replacement of that whole data set
  - This also holds while another app writes one hundred (100) MiB in each minute into another lock.
    - Above this load, a change can take longer, because p2p-m does not limit publications (FR-030).
  - p2p has no limit on the number of nodes, but it promises these times only for twenty (20).
    - Whoever runs more nodes measures the times on their own machines.
  - This does not hold in these two (2) cases:
    - p2p-m cannot reach the storage (FR-049)
    - a change by hand stops the bundle release, because data does not fit its contract (FR-066)
- **SC-006 (cut off)**: A node that cannot reach the storage gives the same answers as before.
  - The node cannot reach the storage for twenty-four (24) hours.
  - The node restarts two (2) times in that time.
  - The node is up to date within thirty (30) seconds after it reconnects.
- **SC-007 (taking access away)**: The removal of an entry from a lock takes one (1) change.
  - This also holds when several versions of the lock hold the data set under the same contract.
  - Every node that can reach the storage decides without that entry within the times in SC-005.
- **SC-008 (secrets)**: A search finds no secret, no pass, no signing key, no key to the storage, and no password of the database.
  - The test has two (2) steps:
    1. Create, use, misuse, and end every kind of secret and pass, with the most detailed logging on.
    2. Search logs, stored data, bundles, records, and error messages.
  - The search finds none of these secrets and passes.
  - The search finds neither the signing key, nor a key to the storage, nor the password of the database.
  - The search leaves out only the settings in which a machine keeps its own keys.
- **SC-009 (small package)**: The example in the documentation protects a block of Go code in a maximum of ten (10) lines.
  - This number does not include the block.
- **SC-010 (stepping in)**: A person with the master key can act on the lock of another team with one (1) request.
  - The person can delete a version, or remove an entry from it.
  - The deletion of the current version takes one (1) more request, which switches to another version or to none.
  - The removal of an entry takes one (1) more request, which reads the revision.
  - Neither action needs a confirmation (FR-028, FR-043).
  - Nodes that can reach the storage follow within the times in SC-005.
- **SC-011 (size)**: One (1) node stays under one (1) GB of memory.
  - The node holds all of this content:
    - ten thousand (10,000) locks that have two (2) versions each
      - Every version has a two (2) KB policy and one (1) KB of data.
      - No two (2) of these policy files are equal, because a node keeps equal files only one (1) time (FR-063).
    - one (1) more lock that has one hundred thousand (100,000) entries in each of three (3) versions
  - This also holds while someone replaces all entries of one (1) of these versions.
  - Measure the memory of OPA with the same policies and data in the same way, and publish it next to the result.
- **SC-012 (versions)**: Changes to other versions do not change the answers of a version.
  - The owner of a lock publishes ten (10) more versions, changes their entries, and deletes half of them.
  - During these changes, an app that names the first version gets the same answers to the same questions as before.
  - One (1) hour after the deletion of a version, search these places:
    - the database of p2p-m, with SQL
    - the storage
    - every node that can reach the storage and save bundles
  - The search finds neither the policy of that version nor the values of its entries.
    - One (1) exception exists. The search finds the policy file if another version or a shared policy has exactly the same file (FR-063).
  - The search leaves out backups, and the files and the log of Postgres (FR-037).

### Checks for SC-001

Sequence: These four (4) checks compare p2p-d with OPA.
1. Look up one (1) entry in a data set of one hundred thousand (100,000) entries.
   - Use the example of the project owner. May this caller modify an event in this project?
2. Do the same check with one million (1,000,000) entries.
3. Ask about one (1) lock out of ten thousand (10,000). Choose the lock at random for each question.
4. Do the first check two (2) more times while data changes.
   1. The first time, one (1) entry changes every five (5) seconds.
   2. The second time, someone replaces the whole data set every five (5) seconds.
   - OPA receives the same changes by its fastest method that gives correct answers.

Rule: Run each check in this way.
- Both systems use encrypted HTTP.
- Both systems send a record of every decision to the same kind of receiver, and lose no record.
- p2p-d runs as the project delivers it, with its limits and app passes on.
- Raise the limits on data where a check needs it.
- Set up OPA as an experienced user would do it:
  - access logs off
  - bundles saved to disk
  - signatures checked
  - for each check, the layout, store, and build settings that are the fastest and still correct
- The policies of OPA check the same associations as p2p-d does.
- Publish the settings, policies, and questions with the results.
- Compare answer times at fifty percent (50%) and at seventy-five percent (75%) of the rate of questions that OPA can handle in that check.
- Run each check a minimum of ten (10) times on each system, in alternating order.
- A check passes only if the result holds at the unfavourable end of the ninety-five percent (95%) confidence range.
- Compare OPA with itself in the same way. The check counts only if both ends of the range show these results:
  - less than five percent (5%) difference in questions per second
  - less than ten percent (10%) difference in answer times
- Check every answer.
- Before any timing, both systems must give the same correct answers to the same questions.

Rule: One (1) case does not count.
- p2p-d can be slower than OPA when a single policy tries a long list of rules in turn.
  - Reason: OPA keeps an index of such rules, and Starlark tries them in turn.
- The project owner accepts this, because a policy that runs from top to bottom is easier to read.
- An author who needs speed there writes the list as a table instead.
- Measure this case in both forms, and publish it next to the result.

### Faults for SC-002

Rule: Set up OPA in the same way as for SC-001.
- OPA looks for bundles in the same storage equally often.
- Steady load means half of the rate of questions that the slower system can handle in the first check.

Sequence: These fifteen (15) faults have fixed numbers.
1. A node starts with no saved bundle while p2p-m is down.
2. A node restarts with a saved bundle while it cannot reach the storage.
3. The nodes cannot reach the storage for one (1) hour under steady load. Then the storage returns.
4. A bundle arrives damaged, has a wrong signature, or contains a policy that does not load.
5. Someone puts an older bundle back into the storage.
6. The saved bundle is damaged, or the disk is full.
7. A policy loops until p2p-d stops it, or builds a huge text, number, or list in one (1) step.
   - Rego cannot loop forever, so OPA gets a policy that does a similar amount of work.
8. Changes arrive while a slow policy runs.
9. The system applies one thousand (1000) changes under steady load. Each change is a new version or a changed entry.
10. Someone replaces a data set of one million (1,000,000) entries under steady load.
11. The place that receives decision records stops responding.
12. Someone tells a node to stop while it is busy.
13. Someone kills a node and restarts it.
14. Questions arrive that are too large, too deeply nested, or compressed to hide their size.
15. Two (2) times as many questions arrive as the system can handle.

## Assumptions

Rule: This specification depends on these assumptions.
- **The app checks who the caller is, and the policy checks everything else.**
  - p2p knows nothing about people or tenants, so p2p cannot notice a mistake in either check.
  - The app must take the ID of the caller from a login that it checked.
    - Examples: a session, a signed token, or a trusted gateway
  - If the ID comes from an ordinary request field, anyone can name another person and get in.
  - If an app serves several tenants, such as organizations, the policy must check that the caller belongs to the tenant that the app names.
- **A mistake in a published policy belongs to its owner.**
  - The project owner decided this.
  - p2p gives owners four (4) ways to act:
    - publish a new version
    - switch the current version to another version or to none (FR-064)
    - delete the old version
    - change its entries in place
  - Apps that name a deleted version get "no decision" until their teams move.
- **The team of an app chooses its version, and answers for that choice.**
  - p2p never moves an app.
  - Nobody has to use the newest version.
  - A team that asks for the current version leaves this choice to the owner of the lock.
  - An app that can use a lock sees what its owner says about each version (FR-032).
- **A team that writes data keeps it right,** in every version that is in use.
  - p2p checks that entries match the contract, but not that they are true.
  - An empty or a wrong export can also match the contract.
  - Planning assumes data sets of a maximum of one hundred thousand (100,000) entries, or about five (5) MB.
- **A cut-off node keeps old permissions until it reconnects.**
  - The project owner chose this.
  - Such a node continues to use removed entries, ended associations, leaked secrets, and faulty policies.
  - If the node shares traffic with other nodes, a person who lost access can retry until the question reaches it.
  - The master key cannot reach the node.
  - Someone must stop that node or take it out of traffic.
- **While p2p-m or its database is down, nobody can read or change anything in p2p-m.**
  - Nodes continue to answer.
  - Nobody can take access away until both are back, not even with the master key.
- **While only the storage is down, p2p-m saves changes, but no node gets them.**
  - Access that someone removed works on the nodes until the storage is back, without a time limit (FR-049).
- **A person who controls the machines of p2p controls p2p.**
  - This includes their restarts and their clocks.
  - p2p does not defend against such a person.
- **A person who can change the database of p2p-m can change every decision.**
  - p2p-m signs what the database holds, and the nodes trust this signature.
  - This includes each person who can repair the tables with SQL (FR-066).
  - p2p does not defend against such a person.
  - A person who can read the database can read all policies and entries, but no secret and no pass.
- **Policy authors are colleagues who make mistakes, not attackers.**
  - Limits contain mistakes.
  - A deliberately hostile policy can still stop a node. A stopped node keeps the block closed.
  - Anyone who can reach p2p-m can create an app, publish a policy, and share a policy.
    - For this reason, let only the network of the company reach p2p-m.
- **An association means trust.**
  - An app that uses a lock trusts every owner of it. Each owner controls the entries and can delete a version.
  - The app also trusts every app that can write the data of the lock. An owner of the lock chooses these apps.
  - A team that cannot accept this creates its own lock.
- **The access `use` can reveal who gets in, and also the data of a lock.**
  - The project owner accepted this risk.
  - An app names the caller and the facts itself. With many questions, it finds out who gets in, for every ID that it can guess.
  - Time does not protect the data, because nodes answer fast. p2p does not limit the number of questions.
  - A policy that returns more than true or false can hand out its data directly.
  - These things help:
    - IDs that are hard to guess
    - the decision records, which show many questions of one (1) app (FR-013)
  - For this reason, give `use` only to an app that can know every answer of the lock (FR-033).
  - This also assumes that only the team that runs p2p controls the nodes, their admin secrets, the storage, and the database.
- **Trust in a shared policy means trust in its file, not in a name.**
  - Every app can share a policy, and a name can imitate another team (FR-060).
  - p2p-m checks that the policy loads, but not that it decides correctly.
  - The policy decides who gets in. It can also return all data of its version to every app with `use`.
  - For this reason, the owner of a lock reads the file first, and then answers for it as for its own code.
  - This trust covers only the file that the owner read.
    - A later mistake, a deletion, or a stolen secret of the team that shares it does not change the lock.
    - A correction does not reach the lock either, until its owner publishes it as a new version.
- **Every node holds the whole bundle in the first release of p2p.**
  - A person who takes over a node can read all policies and entries.
  - A person who can read the storage can read all policies and entries. The storage must be private for this reason.
  - A person who controls a node can also answer yes to the apps that ask it.
- **The team that runs p2p protects the database, the storage, and the signing key.**
  - If the database loses its data, the team restores a backup of the database.
    - This brings back access that someone removed after the backup.
    - Nodes take over this state as soon as a person decides that it counts (FR-056).
  - The storage needs no backup, because p2p-m can make the bundle again from its database and the signing key.
  - The signing key needs a separate backup, outside the storage and the database.
  - If the signing key is lost, every node needs a new key for checking.
- **Something calls the local port of each program every second.**
  - The images of p2p contain a scheduler for this (FR-065).
  - A team that starts a program without its image provides the scheduler itself.
  - Without these calls, a node never gets a newer bundle, and no program sends its records.
  - Without these calls, p2p-m makes a bundle release only when someone asks for it.
- **Each installation serves one (1) environment.**
  - Staging and production are separate installations, and each has its own locks and versions.
- **A policy that depends on the time gets the time from the app as a fact.**
- **The project owner chose Starlark, Go, HTTP, Postgres, and storage such as R2 or S3.**
  - OPA v1.23.3 is the version to compare with. It was the current release on 2026-12-21.
- **The default limits and time targets are proposals.**
  - They come from research.
  - Each of them is a target until [proof/RESULTS.md](../../proof/RESULTS.md) has a result for it.
