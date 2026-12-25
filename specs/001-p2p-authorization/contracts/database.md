# The database of p2p-m

This document is for two (2) groups: the people who run p2p, and the builders. It says what a person can repair with SQL, and what each change causes.

- `database.sql` owns the tables. If this document disagrees with it, `database.sql` wins.
- `storage-format.md` owns the numbers, the revisions, and the bundle release. `records.md` owns the log of changes. `config.md` owns the settings `database` and `database_password_file`.
- **By hand** means: with SQL, and not through p2p-m.
- If p2p-m can do a change with its API, use the API. p2p-m then checks everything.

## 1. Who can change which table

| Table | What it holds | By hand |
|---|---|---|
| `apps` | Apps and the digests of their secrets and passes | yes |
| `locks` | Locks, and which version is current | yes |
| `associations` | Which app has which access to which lock | yes |
| `association_requests` | Requests for access that wait for an owner | yes |
| `policy_versions` | Versions of the policy of each lock, with their contracts | yes |
| `shared_policies` | Policies that a team shares with others | yes |
| `policy_data` | The data sets of each version | yes |
| `policy_data_entries` | The entries of each data set, one (1) row for each key | yes |
| `policy_files` | Each different policy file one (1) time | only read |
| `installation` | The ID, the number of the newest change, and the digest of the master key | only read, and only four (4) columns |
| `bundle_release` | The newest bundle, and what the last bundle release found | only read |
| `change_log` | Lines of the log of changes that p2p-m has not sent yet | only read |
| `bundle_parts`, `removed_entries`, `schema_migrations` | What p2p-m needs for itself | no |

- **p2p-m counts some columns itself. Leave them out of every statement.** They are `since` in `associations`, `changed` in `policy_data_entries`, and in `policy_data` the columns `changed`, `all_changed`, `revision`, `forgotten`, `entry_count`, and `entry_bytes`.
- The text of a stored policy file can never change. A new policy needs a new version, with the API.
- If nothing uses a policy file any more, the tables delete it themselves.

## 2. What happens after a change by hand

1. **It gets a number**, as every other change. All statements of one (1) transaction have one (1) number together. A statement that finds no row takes a number too. `ROLLBACK` takes the number back.
2. **It leaves a line in the log of changes**, for each statement and each table (`records.md`, section 3.2). The line has the time, the user of the database, the table, and the operation. It never has a key or a value.
3. **It can make all revisions outdated.** This happens if the statement touches `policy_versions`, `policy_data`, or `policy_data_entries`, also through a deletion in another table. p2p-m then refuses every change that names a revision from before, in every lock. The programs read the data again, and send their change again.
4. **p2p-m counts the space again** before its next change, if point 3 applies. The change by hand itself has no limit. If an app then has more than its limit, p2p-m refuses its next change that needs more space.
5. **The nodes have it after the next bundle release**, normally within seconds. `POST /v1/bundle/release` answers 200 when the storage has it. A node has it when `bundle` in its health check has this number or a higher one.

**Every other change waits until you end your transaction.** p2p-m refuses a change that waits for ten (10) seconds. So write `BEGIN`, the statements, and `COMMIT` directly one after the other. If you forget `COMMIT`, Postgres ends your transaction after fifteen (15) seconds without a statement, and nothing changed.

This statement shows the number of the newest change, the number that the storage has, and the problem of the last bundle release:

```sql
SELECT i.count, r.released, r.problem, r.problem_detail FROM installation i, bundle_release r;
```

## 3. Who checks what

**The tables refuse this at once:**

- an ID, a name, a description, a reason, or metadata with a wrong form or a wrong length
- an access that does not exist, or a second access of one (1) app to one (1) lock
- a reference to an app, a lock, a version, or a policy file that is not there
- the deletion of the current version
- a version whose number is not from 1 to 9007199254740990. No bundle can hold a higher one
- a `next_version` that is not higher than `highest_version`, or that is higher than 9007199254740991
- a key that is empty, has an empty text, or is there two (2) times
- a key with more than 2,600 bytes. Each of its texts counts eight (8) more
- a contract or a value that is no JSON

**Only p2p-m checks this:**

| Mistake | What p2p-m does |
|---|---|
| An entry does not fit its contract, or a contract is no contract | **It makes no bundle release. The changes of all teams wait, also the end of an access.** The health check says so. The column `problem_detail` of `bundle_release` names the place, with the statement of section 2. A request that needs a contract that is none gets 503 with `not_ready`. After the correction, p2p-m goes on without help |
| A contract does not fit its policy | Nothing. The nodes refuse this one (1) version, and their health check says so |
| A version is higher than `highest_version` of its lock | It takes the highest number that exists as `highest_version`, and gives the next version a higher one. The bundle release goes on |
| A lock has version 9007199254740990, or a `next_version` of 9007199254740991 | It can give this lock no new number. Each new version of this lock gets 503 with `not_ready`. Everything else goes on, also in this lock. To repair it, delete the wrong version. Then set `highest_version` to the highest number that is left, and `next_version` to a number that this lock never had |
| A current version has a data set that is not filled | Nothing. A policy that reads this data set gives no decision, so the app keeps its block closed |
| A lock has no owner | Nothing. Only the master key can then change the lock |
| An app is over a limit | It refuses the next change that needs more space |

## 4. Users of the database

**p2p-m has a user of its own.** It owns the database and all tables, and is no superuser. The administrator of the database makes both one (1) time, before the first start of p2p-m:

```sql
CREATE ROLE p2p_m LOGIN PASSWORD '…';
GRANT p2p_m TO CURRENT_USER;
CREATE DATABASE p2p OWNER p2p_m ENCODING 'UTF8';
```

Only an administrator who is no superuser needs the second line, as with a managed database. p2p-m makes the tables itself at its first start.

**Each person has a user of their own,** and never uses the one of p2p-m. The name of this user is in the log of changes. The administrator runs this one (1) time in the database `p2p`, after the first start of p2p-m:

```sql
CREATE ROLE p2p_repair NOLOGIN;
GRANT SELECT, INSERT, UPDATE, DELETE ON apps, locks, associations, association_requests,
    policy_versions, shared_policies, policy_data, policy_data_entries TO p2p_repair;
GRANT SELECT ON policy_files, bundle_release, change_log TO p2p_repair;
GRANT SELECT (id, series, count, changed_by_hand) ON installation TO p2p_repair;
```

And this for each person:

```sql
CREATE ROLE anna LOGIN PASSWORD '…' IN ROLE p2p_repair;
ALTER ROLE anna SET idle_in_transaction_session_timeout = '15s';
```

Before the restore of a backup into an empty database, only the first line of `p2p_repair` works, because the tables are missing. The backup brings the rights.

With these rights, a person cannot change the number of the newest change, the log of changes, or a stored policy file. They cannot switch off the triggers that count and log a change.

## 5. Examples

Every example takes one (1) number. "Lines" are the lines in the log of changes.

**Give an app access to a lock**, and end its request:

```sql
BEGIN;
INSERT INTO associations (lock_id, app_id, access) VALUES ('lock_b7x4t1n8', 'app_k3v9q2m7', 'read');
DELETE FROM association_requests WHERE lock_id = 'lock_b7x4t1n8' AND app_id = 'app_k3v9q2m7';
COMMIT;
```

- Two (2) lines, for `associations` and `association_requests`. No revision is outdated.
- If the app has an access already, Postgres refuses the `INSERT`. Then use `UPDATE associations SET access = 'read' WHERE lock_id = 'lock_b7x4t1n8' AND app_id = 'app_k3v9q2m7';`.

**Remove an entry** from version 1:

```sql
DELETE FROM policy_data_entries e USING policy_data d
WHERE e.policy_data_id = d.id AND d.lock_id = 'lock_b7x4t1n8' AND d.version = 1
    AND d.name = 'roles' AND e.key = ARRAY['acme', '43'];
```

- One (1) line. All revisions are outdated, and p2p-m counts the space again.
- Each version has its own entries. Without `d.version = 1`, the entry goes from every version of the lock.

**Switch the current version**, but only to one whose data sets are all filled:

```sql
UPDATE locks SET current_version = 1
WHERE id = 'lock_b7x4t1n8' AND NOT EXISTS (
    SELECT FROM policy_data WHERE lock_id = 'lock_b7x4t1n8' AND version = 1 AND NOT filled);
```

- One (1) line. No revision is outdated.
- `UPDATE 0` means that the current version is still the same, because the lock is not there or a data set is not filled. The number and the line come all the same. If the version is not there, Postgres refuses the statement.
- Apps that name a version in their code stay on it.

**Delete a lock:**

```sql
DELETE FROM locks WHERE id = 'lock_b7x4t1n8';
```

- Its access, requests, versions, data sets, and entries go too, and so do policy files that nothing else uses. Nobody can undo this.
- One (1) or more lines for each of these tables. All revisions are outdated, also those of other locks.
- The nodes answer with the HTTP status 404 after the next bundle release. Every app that uses this lock then keeps its block closed.

**Rename an app:**

```sql
UPDATE apps SET name = 'billing' WHERE id = 'app_k3v9q2m7';
```

- One (1) line. No revision is outdated. The bundle gets a new number, and its other content stays the same.
- The API cannot do this.

## 6. What Postgres must have

- Version 15 or newer, with the encoding UTF8. No extension.
- One (1) database for one (1) installation. Every p2p-m of this installation uses it.
- A user that owns the database and its tables, and is no superuser.
- The primary server. p2p-m does not work with a copy that only follows another server.
- `session_replication_role` must not be `replica` for the user of p2p-m. Otherwise the triggers are off, and p2p-m refuses every request.
- p2p-m sets everything else that it needs in each transaction, such as the form of dates, the limits of time, and `synchronous_commit = on`. The settings of the server, the database, and the user do not change what it stores.
- A backup. `commands.md`, section 3.6, says what to do after someone restores it.

**A release of p2p-m can bring changes of the tables.** Each change is an SQL file with a number, and the table `schema_migrations` holds the numbers that ran. `p2p-m serve` and each host command run the missing ones before they use the tables.

- The files 0001 to 0099 only add something, such as a table or a column. The same holds inside of each later hundred. So an older p2p-m with the same hundred works with the tables of a newer one, and you can go back to it after an update.
- The first file of the next hundred can change what is there. A p2p-m that knows only lower hundreds then refuses every request, and says `The stored state comes from a newer release. Update p2p-m.`

## 7. What nobody protects against

**Whoever can write to the database decides.** p2p-m signs what is in the tables, and the nodes trust this signature.

- Each person with the rights of section 4 can give every app every access. With the digest of an own secret, they can act as any app.
- A superuser, and the user of p2p-m, can also switch off the triggers. Their change then has no number and no line in the log of changes.
- No row has a signature, so p2p-m cannot tell a repair from an attack.
- Whoever can create functions in the schema `public` can change what p2p-m reads and writes. Only the owner of the database can do this by default. Do not give anyone else this right.
- A person who can only read the database sees all policies and entries, but no secret and no pass.
- Everyone with a login can hold up p2p-m, for example with a lock that they never release. No change gets lost, and the health check says what waits.
- A deletion takes the content away from every query at once. The files, the log, and the backups of Postgres can keep it for longer.

## 8. When a p2p-m hangs

**Postgres ends what a p2p-m leaves open,** and the other p2p-m go on. No change gets lost.

| What happens to this p2p-m | When the others go on |
|---|---|
| Its process ends | At once |
| It hangs between two statements of a change | After three (3) seconds |
| It hangs between two statements of a bundle release | After fifteen (15) seconds |
| Its machine or its network is gone | After fifteen (15) seconds |
| Its process freezes exactly while it sends a large statement, for example through `docker pause` | With Postgres 17 or newer, a change ends after thirty (30) seconds. With Postgres 15 and 16, and in a bundle release, it ends when you end the process |

In the last case the machine still answers, so Postgres waits for the rest of the statement. If you cannot find the process, this statement shows its address and ends its connection. Run it as the superuser or as the user of p2p-m:

```sql
SELECT client_addr, pg_terminate_backend(pid) FROM pg_stat_activity
WHERE datname = 'p2p' AND application_name = 'p2p-m' AND state = 'active'
    AND wait_event = 'ClientRead' AND query_start < now() - interval '30 s';
```

It can also hit a very large change that arrives at this moment. Its program then gets a 503, and sends the change again.
