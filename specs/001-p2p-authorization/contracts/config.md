# Settings of p2p-d and p2p-m

This document says what stands in `p2p-d.yml` and `p2p-m.yml`, what the named files hold, and what each program writes when it refuses to start.

- FR-058 gives the rules for a node. The same rules hold for p2p-m, because no requirement describes the config file of p2p-m.
- Complete examples: `p2p-d.example.yml` for a node with storage, `p2p-m.example.yml` for p2p-m, and [the standalone form](#4-standalone-node) below. The two files are beside this document. The repository of each program holds an unchanged copy of its example, in `config/p2p-d.example.yml` or `config/p2p-m.example.yml`. The tests of the program load this copy.
- "Service" means both programs. "Setting" means one name in the config file, written with its group, such as `bundle.bucket`.

## 1. Where the settings come from

1. A service reads exactly one YAML file. The flag `--config <path>` names it.

   | Program | Default path |
   |---|---|
   | `p2p-d` | `/etc/p2p/p2p-d.yml` |
   | `p2p-m`, all its commands (`serve`, `init`, `master-key`) | `/etc/p2p/p2p-m.yml` |

   Example: `p2p-m init --config /srv/p2p/p2p-m.yml`
2. Nothing else sets a setting: no environment variable and no other flag. A service does not replace `$NAME` or `${NAME}` in the file. Two (2) libraries read environment variables, and these are the only exceptions:
   - The S3 library finds the access of the host to the storage, if a group names no `credentials_file`. The endpoint and the region still come only from the config file.
   - Go reads `SSL_CERT_FILE` and `SSL_CERT_DIR`. The first one replaces the file with the certificate authorities of the host, and the second one replaces the folders with them. If only one is set, Go still uses the other place of the host. This counts for the storage, for the receiver of the records, and for the database of p2p-m if its address has no `sslrootcert`.

   The library for the database also knows variables that begin with `PG`, such as `PGPASSWORD`. p2p-m removes all of them before it uses the library, so none of them has an effect.

   p2p uses no proxy, neither for the storage nor for the receiver of the records. It ignores `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY`. A host that reaches the internet only through a proxy cannot use p2p.
3. A service reads the config file once, at its start. A change needs a restart (FR-058).
4. The config file never holds a secret. It names the files that do (FR-058).
5. The command `p2p` reads no config file.
6. Every command of p2p-m checks the complete config file, also the settings that it does not use, such as `log_level` for `init`. A host then has one form of the file, not several.

## 2. Form of the file

| Rule | Example that is right | Example that is wrong |
|---|---|---|
| UTF-8, one YAML document, a maximum of 64 KiB | | a second document after `---` |
| The order of settings does not count. The files begin with the settings that FR-058 names only for the reader | | |
| No anchor, no alias, no tag, no merge key | `listen: 0.0.0.0:8443` | `listen: *address` |
| An unknown setting stops the start | `listen` | `lisen` |
| A setting that is there two times stops the start, also with the same value | | |
| An empty text, an empty list, an empty group, and null count as empty, and stop the start, also for an optional setting | leave the line out | `records:` |

The kinds of values:

| Kind | Exact form | Right | Wrong |
|---|---|---|---|
| Text | plain or in quotation marks, not as a block text with `\|` or `>`. Capital letters count | `dev`, `"dev"`, `info` | `INFO` for `log_level` |
| Duration | `^[1-9][0-9]*(ms\|s\|m\|h)$`, one number and one unit | `5s`, `100ms` | `5`, `0s`, `1m30s`, `1.5s`, `5 s` |
| Size | `^[1-9][0-9]*(KiB\|MiB\|GiB)$`. 1 KiB is 1,024 bytes | `50MiB` | `50MB`, `50`, `0MiB`, `50 MiB` |
| Whole number | `^[1-9][0-9]*$`, without quotation marks | `10000` | `10_000`, `0`, `1e4`, `"10000"` |
| Path | begins with `/`, is not `/`, has no `.` or `..` part, no double slash, no slash at its end, no control character, a maximum of 4,096 bytes | `/run/secrets/p2p/admin` | `admin`, `/run/../admin` |
| Place for records | `stdout`, a path, or an address that begins with `https://` and has a host, without user, password, query, or fragment (`records.md`, section 4.1) | `stdout`, `/var/log/p2p/records.jsonl`, `https://logs.example.com/p2p/decisions` | `stderr`, `syslog`, `http://logs.example.com` |
| Address to listen on | an IP address and a port from 0 to 65535. IPv6 stands in square brackets and in quotation marks | `0.0.0.0:8443`, `"[::]:8443"` | `:8443`, `localhost:8443` |

- Zero never means "no limit". No limit can be switched off.
- With port 0, the system picks a free port. The service writes the real address of each port into its program log. Only tests need this.

## 3. Settings of p2p-d

"Form" says in which form of the file a setting can stand: S for a node with storage, A for a standalone node.

| Setting | Kind | Default | Allowed values | Form | Meaning |
|---|---|---|---|---|---|
| `poll_interval` | duration | `5s` | `1s` to `1h` | S | The time from the start of one look for a newer bundle to the start of the next one (FR-050). The command `pull_bundle` decides from it whether a look is due, and a call that comes at most 250 ms too early counts. Three looks do not wait for it (`storage-format.md`, section 9.1). A value above `5s` can break the times in SC-005 |
| `bundle` | group | none, needed | the five settings below | S | The place of the bundle |
| `bundle.endpoint` | text | none, needed | `https://`, a host name or IPv4 address, and an optional port. No user, path, query, or slash at the end. A maximum of 255 characters | S | The address of the storage. A plain `http://` address is wrong, because all traffic is encrypted (FR-020) |
| `bundle.region` | text | none, needed | `^[a-z0-9-]{1,64}$` | S | R2 takes `auto` |
| `bundle.bucket` | text | none, needed | `^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$` | S | |
| `bundle.folder` | text | none, needed | parts of `A-Z a-z 0-9 . _ -` with one `/` between them, no part `.` or `..`, a maximum of 512 characters | S | Example: `p2p/dev`. The root file is then the object `p2p/dev/root` |
| `bundle.credentials_file` | path | none | a path | S | The key for the storage. Without this setting, the node uses the access of its host |
| `check_keys` | list | none, needed | one or two different keys. Each is the base64 form of the 32 bytes of an Ed25519 public key, 44 characters with the `=` at the end | S | They check the signature of p2p-m (FR-057). The order does not count |
| `environment` | text | none, needed | `^[a-z0-9]{1,32}$` | S, A | The first part of every state code (FR-059) |
| `certificate_file` | path | none, needed | a path | S, A | The certificate and the certificates between it and its root |
| `certificate_key_file` | path | none, needed | a path. It can be the same file as `certificate_file` | S, A | The private key of the certificate |
| `standalone` | the word `true` | none | only `true`, without quotation marks | A | Marks the standalone form (FR-015) |
| `start_wait` | duration | `10s` | `1s` to `5m` | S | How long a node looks for a newer bundle at its start before it uses the saved one (FR-053). The node calls `pull_bundle` one time before it opens its ports, and this call ends after `start_wait` at the latest. If `start_wait` ends the call before the bundle is complete, the next call goes on with the files that are still missing, and does not wait for `poll_interval` |
| `admin_secret_file` | path | none | a path | S, A | Without it, the node refuses every dump and every load (FR-014) |
| `listen` | address | `0.0.0.0:8443` | see section 2 | S, A | The public port, with TLS. It has the operations of the API |
| `local_listen` | address | `127.0.0.1:8081` | an address of the loopback interface: in `127.0.0.0/8`, or `"[::1]:<port>"`. `0.0.0.0:8081` is wrong | S, A | The local port, without TLS and without a credential. It has only `POST /v1/bundle/pull`, `POST /v1/records/send`, and `GET /health` (FR-065). The scheduler calls it, so it must know the same address. Who changes this setting in a container also sets `P2P_LOCAL_LISTEN` for the scheduler (`commands.md`, section 1.8) |
| `data_folder` | path | `/var/lib/p2p-d` | a path | S, A | Where the node saves its bundle (FR-051) |
| `records` | place for records | `stdout` | see section 2 | S, A | Where the decision records go (FR-013) |
| `records_token_file` | path | none | a path. Only with an `https://` address in `records`, else it is a wrong setting | S, A | The token for the receiver of the records (`records.md`, section 4.1) |
| `log_level` | text | `info` | `error`, `warn`, `info`, `debug` | S, A | The lowest level in the log for people (`records.md`, section 6.1) |
| `limits` | group | all defaults | the settings below | S, A | |
| `limits.decision_time` | duration | `100ms` | `1ms` to `10s` | S, A | Running time of one decision (FR-011) |
| `limits.decision_steps` | whole number | `100000` | 1,000 to 100,000,000 | S, A | Starlark steps of one decision (FR-011) |
| `limits.decision_memory` | size | `4MiB` | `1MiB` to `1GiB` | S, A | Memory that one decision builds up (FR-011) |
| `limits.question_size` | size | `64KiB` | `1KiB` to `16MiB` | S, A | The body of a question (FR-008). A larger one gets the state `0001-400-00`. The facts of a question count in `limits.decision_memory` too (`policy-file.md`, section 7), so much larger questions can need a higher value there |
| `limits.wait_when_busy` | duration | `50ms` | `1ms` to `1s` | S, A | How long a question waits for a free place before the node refuses it (FR-012) |
| `limits.decisions_at_once` | whole number | 4 x P | 1 to 100,000 | S, A | Decisions at the same time, in total (FR-012) |
| `limits.decisions_at_once_per_lock` | whole number | P | 1 to 100,000 | S, A | The same for any one lock (FR-012) |
| `limits.decisions_at_once_per_version` | whole number | P / 2, rounded down, but at least 1 | 1 to 100,000 | S, A | The same for any one version (FR-012) |

- P is `runtime.GOMAXPROCS(0)` at the start of the node. In a container it follows the processor limit of the container.
- The node lowers the limit for a lock to the total, and then the limit for a version to the limit for a lock. A file that sets only the total is therefore never wrong.
- The three defaults with P passed the check for SC-003. The ten rounds of SC-001 are open ([proof/RESULTS.md](../../../proof/RESULTS.md)).

## 4. Standalone node

A standalone node has `standalone: true` in place of `poll_interval`, `bundle`, and `check_keys` (FR-058). `start_wait` cannot stand there either, because the node looks nowhere. Every other setting of section 3 can. This is a complete file:

```yaml
standalone: true
environment: dev
certificate_file: /run/secrets/p2p/node.crt
certificate_key_file: /run/secrets/p2p/node.key
admin_secret_file: /run/secrets/p2p/admin   # optional, but without it nobody can load a bundle
```

- If `standalone` is in the file, the file counts as the standalone form, whatever the value is. `standalone: false` is a wrong value. A node with storage leaves the setting out.
- A node keeps the bundle of each form in a folder of its own inside `data_folder`. A node that changes its form therefore never uses the bundle that it saved in the other form (FR-015).

## 5. Settings of p2p-m

| Setting | Kind | Default | Allowed values | Meaning |
|---|---|---|---|---|
| `bundle` | group | none, needed | as in section 3 | Where p2p-m puts the bundle. The nodes name the same endpoint, bucket, and folder |
| `bundle.endpoint`, `.region`, `.bucket`, `.folder` | text | none, needed | as in section 3 | |
| `bundle.credentials_file` | path | none | a path | This key can read, list, write, and delete |
| `database` | text | none, needed | an address of Postgres, by the rules below this table | The database that holds the complete state of p2p-m (FR-066). Every p2p-m of one (1) installation names the same database |
| `database_password_file` | path | none | a path | The password for `database`. Without this setting, p2p-m sends no password |
| `signing_key_file` | path | none, needed | a path | p2p-m signs the bundle with it (FR-057) |
| `check_keys` | list | none, needed | as in section 3 | They check the bundle that p2p-m finds in the storage. One of them belongs to the signing key |
| `environment` | text | none, needed | `^[a-z0-9]{1,32}$` | The first part of every state code (FR-059). Nothing compares it with the nodes |
| `certificate_file` | path | none, needed | a path | |
| `certificate_key_file` | path | none, needed | a path | |
| `listen` | address | `0.0.0.0:8444` | see section 2 | The public port, with TLS. It has the operations of the API. Another port than p2p-d, so that both can run on one host |
| `local_listen` | address | `127.0.0.1:8082` | as in section 3 | The local port, without TLS and without a credential. It has only `POST /v1/bundle/release`, `POST /v1/storage/clean`, `POST /v1/log/send`, and `GET /health` (FR-065). The scheduler calls it, so it must know the same address. Who changes this setting in a container also sets `P2P_LOCAL_LISTEN` for the scheduler (`commands.md`, section 1.8) |
| `change_log` | place for records | `stdout` | see section 2 | Where the log of changes goes (FR-048) |
| `change_log_token_file` | path | none | a path. Only with an `https://` address in `change_log`, else it is a wrong setting | The token for the receiver of the log (`records.md`, section 4.1) |
| `log_level` | text | `info` | `error`, `warn`, `info`, `debug` | The lowest level in the log for people (`records.md`, section 6.1) |
| `limits` | group | all defaults | the settings below | What p2p holds at one time (FR-030) |
| `limits.apps` | whole number | `10000` | 1 to 1,000,000 | Apps |
| `limits.locks_per_app` | whole number | `100` | 1 to 1,000,000 | Locks that one app owns |
| `limits.lock_space_per_app` | size | `50MiB` | `1MiB` to `2GiB` | Policies, contracts, data, and the descriptions of the versions of all locks that one app owns (`data-model.md`, section 7). A lock without an owner has this space for itself |
| `limits.shared_policies_per_app` | whole number | `100` | 1 to 1,000,000 | Shared policies of one app. The master key has no such limit |
| `limits.shared_policy_space_per_app` | size | `5MiB` | `1MiB` to `2GiB` | Files and contracts of these shared policies. The master key has no such limit |
| `limits.bundle_size` | size | `250MiB` | `1MiB` to `2GiB` | The whole bundle, as the storage holds it. Every node keeps it in memory |

- **The address in `database`** has the usual form of Postgres, such as `postgres://p2p_m@db.example.com:5432/p2p`.
  - It begins with `postgres://` or `postgresql://`.
  - It can have only these parts: the host, the port, the user, the name of the database, `sslmode`, and `sslrootcert`. The host, the user, and the name of the database are needed. Without a port, 5432 counts.
  - A password in it, every other part, such as `options`, and a missing needed part are a wrong value. The same holds for a file in `sslrootcert` that p2p-m cannot read. The line for the mistake never shows the address (section 9).
  - `sslmode` and `sslrootcert` stand behind a `?`, such as `postgres://p2p_m@db.example.com:5432/p2p?sslrootcert=/etc/p2p/database-ca.crt`.
  - **Without `sslmode`, `verify-full` counts.** p2p-m then encrypts the connection, and checks the certificate and the name of the server. A `sslmode` in the address counts as it is written. `require` encrypts, but does not check the server. `disable` does not encrypt, so use it only in a network that nobody else can reach (FR-020).
  - `sslrootcert` is the path of a file with the certificate authorities for this check. Without it, those of the host count.
- **The user in `database`** owns the database and all its tables. It needs no other right and no extension. p2p-m makes the tables itself (`commands.md`, section 3.1). People who change something by hand get a user of their own, never this one. Use Postgres 15 or newer, with the encoding UTF8.
- **A lower limit deletes nothing.** If p2p already holds more than a new limit allows, p2p-m starts, and refuses only the changes that FR-030 lets a limit refuse.
- **A limit reaches the nodes only through the bundle.** A node has no setting for the size of the bundle, because it trusts the signature.
- **Memory.** p2p-m keeps its state in the database, and not in memory. It needs memory for a bundle release, for large changes, and for large answers (section 10). In our tests, a p2p-m needed about 100 MB for normal work, 660 MB for a change with 1,000,000 entries, and 1,050 MB for four (4) answers with 1,000,000 entries at the same time. With all of this and large answers about locks together, it was 1.6 GB. No limit counts the metadata and the descriptions of all apps and locks together.
- **Memory of policies and contracts.** Every node keeps each policy ready to run. p2p-m loads all policies one time, at the first bundle release after its start, and again after a change by hand. An ordinary file needs about five times its size in memory, and a file with nothing but tiny functions about 35 times. A contract needs up to six times its size in p2p-m. The limits count only the size of the files, so an app that wants to do harm can fill the memory within its limits. This is one more reason to let only the network of the company reach p2p-m.

## 6. Files that the settings name

A service follows symbolic links and reads a maximum of 64 KiB of each file. A larger file counts as unusable. For a file with one line, the service removes one line end (`\n` or `\r\n`) at the end, and nothing else. It does not check who can read the file. The documentation tells the team to give this right only to the user of the service.

| Setting | What the file holds | Made by |
|---|---|---|
| `bundle.credentials_file` | YAML with the form of section 2 and these texts: `access_key_id`, `secret_access_key`, and optionally `session_token`. Each value has only visible ASCII characters without spaces | The storage |
| `certificate_file` | PEM, one or more blocks `CERTIFICATE`, the one of the service first | The certificate authority |
| `certificate_key_file` | PEM, one private key as PKCS#8, PKCS#1, or SEC 1 | The team |
| `signing_key_file` | One line: `p2p_sk_` and 43 characters base64url without `=`. They are the 32 bytes of the Ed25519 seed | `p2p signing-key` |
| `admin_secret_file` | One line: `p2p_ad_` and 43 characters base64url without `=` | `p2p admin-secret` |
| `records_token_file`, `change_log_token_file` | One line: a token of 1 to 4,096 visible ASCII characters | The receiver of the records |
| `database_password_file` | One line: a password of 1 to 16,384 visible ASCII characters | The administrator of the database |

`p2p signing-key` also prints the line for `check_keys`. Examples with no real secret:

```yaml
# /run/secrets/p2p/storage
access_key_id: EXAMPLEKEYID
secret_access_key: EXAMPLESECRET
```

```text
p2p_sk_EXAMPLE000000000000000000000000000000000000
p2p_ad_EXAMPLE000000000000000000000000000000000000
```

Rights of the keys for the storage:

| Key | Rights |
|---|---|
| Node, for the bundle | Read objects and list the bucket. On S3: `s3:GetObject` and `s3:ListBucket`. Without the right to list, S3 answers 403 in place of 404 for an object that does not exist |
| p2p-m, for the bundle | Read, list, write, and delete objects |

If `credentials_file` is in the config file, the service never uses the access of its host, also not when the file is missing. A mistake in a rollout then cannot switch to another account without a sign.

## 7. What a service reads again while it runs

A service reads a file with a secret or a certificate when it uses it. It then takes over new content without a restart (FR-020, FR-058).

- **A look.** The service looks at every file of the table except the config file: at its start, at each health check, and at each use that the table names. It looks at one file at most once a second. A use in between takes the result of the last look. This time is fixed. No setting exists for it. The certificate and its private key have one look together.
- **Two uses at the same time.** Only one look at a file runs at a time. Another use does not wait for it, and takes the result of the look before. A slow disk then does not hold up every TLS handshake.
- **One exception.** Every dump and every load opens and reads the file with the admin secret itself, also within the same second, and also if nothing seems to have changed. It compares only with what it read itself. A new admin secret must replace the old one at once (FR-014).
- **When a look reads.** A look opens nothing if the path still leads to the same file, with the same size and the same time of its last change. Otherwise the service opens the file by its path and reads all of it. It takes the size and the time from the open file before it reads the content, so the next look notices a change during the read. It also reads the file at each look while the file is unusable, because a corrected right does not change this time.
- **New content.** The service compares it with the content that it uses. If both are the same, the service keeps what it uses, and drops a newer key for the storage that did not work. A new key that the storage refused is not in use, so the service tries it again, as below.

| File | Used at | Unusable at the start | Unusable while the service runs |
|---|---|---|---|
| `p2p-d.yml`, `p2p-m.yml` | only the start | The service refuses to start | Not noticed until the next start |
| Key for the storage, node | the start of each look for a newer bundle (`pull_bundle`) | The node starts, uses its saved bundle, and is degraded | It keeps the last key that worked, and is degraded |
| Key for the storage, p2p-m | each call of `release_bundle` that looks at the storage, and each `clean_storage` | p2p-m starts, accepts changes, and is degraded, because it cannot make a bundle release | It keeps the last key that worked, and is degraded |
| Password of the database | each new connection to the database | p2p-m starts, and is not ready, because it cannot use its database | It keeps the last usable password, and is degraded. Open connections go on |
| Certificate and its private key | each TLS handshake. If one of the two files changed, the service reads both | The service refuses to start | It keeps the last pair that worked, and is degraded |
| Signing key | each call of `release_bundle` | p2p-m refuses to start | It keeps the last key that worked, and is degraded |
| Admin secret | every dump and every load | The node starts, refuses every dump and load, and is degraded | The same. The old secret does not work any more |
| Token for records or for the log of changes | each call of `send_records` or `send_log` | The service starts, and is degraded. Its records wait as if the receiver did not answer | It keeps the last token that worked, and is degraded |

**A key for the storage that is unusable at the start:** the service sends no request to this place, and never uses the access of the host in its place. Its health check has both the text for the file and the text for a refused key: D23 with D7, or M13 with M4 (`records.md`, section 7).

"Unusable" means missing, not readable, too large, empty, or not in the form of section 6. Also:

- **Key for the storage.** The answer of the storage to a request with a new key says whether the key works.
  - 200, 204, 304, or 404 with the code `NoSuchKey`: the new key works. Until then, the last key that worked stays in memory (`credentials.md`, section 7).
  - 401 or 403: the new key is unusable. The service then sends the same request with the last key that worked. It tries the new key again with the first request after its next look at the file. The storage changes nothing when it answers 401 or 403, so this is also safe for a write.
  - Every other answer, such as 429, 5xx, or a timeout, proves nothing. The same holds for 403 with the code `RequestTimeTooSkewed`, because then the clock of the host is wrong, and not the key. The service keeps both keys, and uses the new one for the next request.
- **Access of the host to the storage.** If the host cannot get its own access while the service runs, this counts as a refused key: D7 or M4 (`records.md`, section 7). The next look tries again. Section 9 has the case at the start.
- **Password of the database.** p2p-m puts it into each new connection, so a new password needs no restart. Open connections go on with the old one. First change the password in Postgres, and then replace the file. In between, new connections fail. A new file in `sslrootcert` needs a restart.
- **Certificate.** A pair is unusable if the private key does not belong to the first certificate, or if this certificate is not valid yet by the clock of the host. Reason: every client refuses such a certificate, and the old pair still works. The service takes over the new pair when its time begins. An expired certificate is usable, and makes the service degraded through the rule about its lifetime (FR-055). During a renewal the two files can differ for a moment. The service then keeps the old pair until a later look finds a pair that fits. New connections use the new pair. Open connections stay.
- **Signing key.** A new key is unusable if its public key is not in `check_keys`. After p2p-m takes over a new key, the next call of `release_bundle` makes a bundle release under the next number, also without a change (FR-057). It does the same after a start, if another key signed the newest root. A bundle release takes the key one time, at its beginning. While several p2p-m have different keys, they can sign in turns, until each one has the new file.
- **Admin secret.** The node keeps no old secret. If the file is unusable at a dump or a load, the node refuses this request (FR-014).
- **Token for records or for the log of changes.** Only the form of section 6 counts. "The last token that worked" is the last one with the right form. If the receiver answers 401 or 403, the token is not unusable, and the service does not go back to an older token. `records.md`, section 4.4, says what happens then.

Without `admin_secret_file`, `credentials_file`, `database_password_file`, `records_token_file`, or `change_log_token_file` in the config file, nothing is unusable, and the service is not degraded for this reason (FR-058).

The service writes one of these texts into `problems` of its health check, and one time into its program log when the problem begins:

| Problem | Text of p2p-d | Text of p2p-m |
|---|---|---|
| Key for the storage | `The node cannot use the file with the key for the storage.` | `p2p-m cannot use the file with the key for the bundle.` |
| Password of the database | | `p2p-m cannot use the file with the password of its database.` |
| Certificate or its private key | `The node cannot use the files with its certificate.` | `p2p-m cannot use the files with its certificate.` |
| Admin secret | `The node cannot use the file with its admin secret.` | |
| Signing key | | `p2p-m cannot use the file with its signing key.` |
| Token for records or for the log of changes | `The node cannot use the file with the token for its records.` | `p2p-m cannot use the file with the token for its log of changes.` |
| Public key of the signing key is not in `check_keys` | | `The new signing key does not belong to a key in check_keys.` |

Order for a new signing key, with these files (FR-057). A p2p-m without the new key in `check_keys` cannot judge a bundle that another one signed with it. It then makes no bundle release (M28 in `records.md`, section 7.3), so do step 1 completely before step 2:

1. Add the new public key to `check_keys` of every node and of p2p-m, and restart them one after the other.
2. Replace the content of `signing_key_file` of every p2p-m. p2p-m needs no restart. Wait until the log of every p2p-m has the line `A file with a secret was read again.` for `signing_key_file`.
3. Call `POST /v1/bundle/release` until the answer has the status 200, and note its number. Go on only if the health check of every p2p-m then shows no problem with the signing key. Take the old key out of `check_keys` of each node that has shown this number or a higher one for at least one (1) minute and has no problem with its bundle, and restart it. Reason: a node uses a new bundle shortly before it saves it, and a node that could not save still has the old signature on its disk.
4. Take the old key out of `check_keys` of p2p-m, and restart it.

**After a loss of the signing key**, the order is the same, except for one (1) thing. p2p-m does not start without the file, so in step 1 restart the nodes first. Then stop every p2p-m, put the new file into its place, and start them again. The first bundle release after this start already has the new signature. Then go on with step 3.

## 8. Folders and places for records

- **`data_folder` of a node.** The node creates the folder with the right 0700 if it is missing. One process at a time uses it. The process holds a lock (`flock`) on the file `lock` in it until it ends.
  - A node that cannot create the folder or write into it starts without the lock, and is degraded (FR-051). It tries to take the lock before each later save, and saves nothing without it (`storage-format.md`, section 9.3).
  - In the images, `/var/lib/p2p-d` and `/var/log/p2p`, the folder for a file with records, belong to the user 10001. With another user number in the container, mount a folder of that user. A new volume of the image belongs to the user 10001.
- **`stdout`.** Only records go there, one JSON object on each line. The program log goes to stderr. Both services follow this rule.
- **A path in `records` or `change_log`.** The service creates the file with the right 0600, and adds to its end. At the start of each call of `send_records` or `send_log`, it checks whether the path still names the open file. If not, it opens the path again, so that a program can rotate the file.
  - A node that cannot open the file starts. Its records wait in memory. When the buffer is full, new records are lost, and `records_lost` counts them (FR-013, and `records.md`, section 2.5).
  - `p2p-m serve` that cannot open the file refuses to start, because it must record every accepted change (FR-048).
  - With several p2p-m, `change_log` should be `stdout` or an HTTPS address. A file belongs to one host, so it holds only the lines that the p2p-m on this host sent.
- **An address in `records` or `change_log`.** The service sends the records with POST to exactly this address (`records.md`, section 4.3). It does not contact the receiver before it has a record. A receiver that does not answer, or a wrong token file, never stops a start.

## 9. Refused start

The steps of a start, in this order. The first step with a mistake ends the start.

1. The arguments.
2. The config file. The service names every mistake in it, not only the first one.
3. The files without which it cannot work: the certificate with its private key, then for p2p-m the signing key. The commands `init` and `master-key` skip the certificate. This step names only its first mistake.
4. For `p2p-d`: the lock on `data_folder`, and then the name of its host. Then each program reads the settings of its host for the storage, if `bundle` has no `credentials_file`. The command `master-key` needs no storage, so it leaves this out.
5. For `p2p-m serve`: the file in `change_log`, if it is a path.
6. For `p2p-d` and `p2p-m serve`: the address in `listen`, and then the one in `local_listen`.

Between steps 4 and 6, a node with storage calls `pull_bundle` one time. The result of this call never ends the start. `start_wait` limits its time (section 3). `p2p-m serve` looks at the root in the storage one time between steps 5 and 6, for a maximum of 5 seconds (`commands.md`, section 3.3). This look never ends the start either.

Rules for the output:

- Every mistake is one line on stderr. The program writes nothing to stdout.
- The exit status is 2 for steps 1 and 2, and 1 for steps 3 to 6.
- A line never shows a value, or a text from the YAML package or from the operating system (FR-058). Such texts can repeat a part of the file.
- Mistakes with a line number come first, in the order of the lines. Missing settings follow, in the order of section 3 or 5.
- If a group is missing or wrong, the service does not also name the settings in it.
- `<program>` is `p2p-d` or `p2p-m`. `<path>` is the path of the config file as `--config` gave it.

A line has one of these forms:

```text
<program>: cannot start: <path>, line <number>, <setting>: <text>
<program>: cannot start: <path>, line <number>: <text>
<program>: cannot start: <path>, <setting>: <text>
<program>: cannot start: <path>: <text>
<program>: cannot start: <text>
```

### Step 1, arguments (last form)

| Case | `<text>` |
|---|---|
| Unknown flag, unknown command, or missing value of p2p-d | `The arguments are wrong. Use p2p-d --config <path>.` |
| The same for p2p-m | `The arguments are wrong. Use p2p-m serve, init, or master-key, with --config <path>.` |

`<path>` stands in these two texts literally.

### Step 2, config file

| Case | Line number | Setting | `<text>` |
|---|---|---|---|
| Missing file | no | no | `The file does not exist.` |
| No right to read it | no | no | `The service has no right to read the file.` |
| A folder | no | no | `The path is a folder.` |
| Any other failure to read | no | no | `The file cannot be read.` |
| Larger than 64 KiB | no | no | `The file is larger than 64 KiB.` |
| Empty, only comments, or null | no | no | `The file is empty.` |
| Not YAML, or not UTF-8 | if known | no | `The file is not valid YAML.` |
| A list or a single text in place of settings | yes | no | `The file must be a list of settings with a colon after each name.` |
| A second document | no | no | `The file has more than one YAML document.` |
| Unknown setting whose own name fits `^[a-z_]{1,40}$` | yes | yes | `<program> does not know this setting.` |
| Any other unknown setting | yes | no | `<program> does not know the setting on this line.` |
| The same setting again | the second place | yes | `The setting is there more than once.` |
| Empty | yes | yes | `The setting is empty.` |
| Anchor, alias, or tag | yes | yes. No for an anchor or a tag on the whole file | `Write the value itself, without an anchor, an alias, or a tag.` |
| Wrong value or wrong kind | yes | yes | `The value is wrong. It must be <form>.` |
| `standalone` with `poll_interval`, `bundle`, `check_keys`, or `start_wait` | that of the other setting | the other setting | `The setting cannot be together with standalone.` |
| `records_token_file` without an `https://` address in `records` | that of `records_token_file` | `records_token_file` | `The setting needs an address with https in records.` |
| `change_log_token_file` without an `https://` address in `change_log` | that of `change_log_token_file` | `change_log_token_file` | `The setting needs an address with https in change_log.` |
| A needed setting is missing | no | yes | `The setting is missing.` |

- The name of an unknown setting can itself be a secret that someone put there by mistake. Names of p2p have only small letters and underscores. Every secret of p2p has a digit in its prefix, so the service never prints one.
- "Without an address" includes a file without `records` or `change_log`, because the default is `stdout`. If the value of `records` or `change_log` is wrong itself, the service names only this mistake, and not the token setting.
- One setting gives only one line. The first case that fits counts, in this order: unknown, more than once, together with standalone, anchor or alias or tag, empty, wrong value. The rules between two settings come last.
- For a wrong key in `check_keys`, the line number is that of the key. For a wrong number of keys or two equal keys, it is that of `check_keys`.

`<form>` is one of these texts:

| Setting | `<form>` |
|---|---|
| `bundle`, `limits` | `a group of settings` |
| `poll_interval` | `a duration from 1s to 1h, such as 5s` |
| `bundle.endpoint` | `an address with https and without a path, such as https://s3.eu-central-1.amazonaws.com` |
| `bundle.region` | `the name of a region, such as auto or eu-central-1` |
| `bundle.bucket` | `the name of a bucket, such as p2p-bundles` |
| `bundle.folder` | `a folder without a slash at its start or end, such as dev` |
| `database` | `an address without a password, such as postgres://p2p_m@db.example.com:5432/p2p` |
| `check_keys` | `a list of one or two different public keys in base64` |
| `environment` | `1 to 32 small letters or digits, such as dev` |
| Every setting that ends in `_file` | `an absolute path, such as /run/secrets/p2p/node.crt` |
| `standalone` | `true` |
| `start_wait` | `a duration from 1s to 5m, such as 10s` |
| `listen` of p2p-d | `an IP address and a port, such as 0.0.0.0:8443` |
| `listen` of p2p-m | `an IP address and a port, such as 0.0.0.0:8444` |
| `local_listen` of p2p-d | `a loopback address and a port, such as 127.0.0.1:8081` |
| `local_listen` of p2p-m | `a loopback address and a port, such as 127.0.0.1:8082` |
| `data_folder` | `an absolute path, such as /var/lib/p2p-d` |
| `records`, `change_log` | `stdout, an absolute path, or an address with https, such as https://logs.example.com/p2p` |
| `log_level` | `error, warn, info, or debug` |
| `limits.decision_time` | `a duration from 1ms to 10s, such as 100ms` |
| `limits.decision_steps` | `a whole number from 1000 to 100000000` |
| `limits.decision_memory` | `a size from 1MiB to 1GiB, such as 4MiB` |
| `limits.question_size` | `a size from 1KiB to 16MiB, such as 64KiB` |
| `limits.wait_when_busy` | `a duration from 1ms to 1s, such as 50ms` |
| `limits.decisions_at_once`, `limits.decisions_at_once_per_lock`, `limits.decisions_at_once_per_version` | `a whole number from 1 to 100000` |
| `limits.apps`, `limits.locks_per_app`, `limits.shared_policies_per_app` | `a whole number from 1 to 1000000` |
| `limits.lock_space_per_app` | `a size from 1MiB to 2GiB, such as 50MiB` |
| `limits.shared_policy_space_per_app` | `a size from 1MiB to 2GiB, such as 5MiB` |
| `limits.bundle_size` | `a size from 1MiB to 2GiB, such as 250MiB` |

Example: `p2p-d.example.yml` with real values for its two placeholders, and then with `poll_interval: 0s`, an empty bucket, `lisen` in place of `listen`, `decision_steps: 100_000`, and without the line `environment`:

```text
p2p-d: cannot start: /etc/p2p/p2p-d.yml, line 5, poll_interval: The value is wrong. It must be a duration from 1s to 1h, such as 5s.
p2p-d: cannot start: /etc/p2p/p2p-d.yml, line 9, bundle.bucket: The setting is empty.
p2p-d: cannot start: /etc/p2p/p2p-d.yml, line 21, lisen: p2p-d does not know this setting.
p2p-d: cannot start: /etc/p2p/p2p-d.yml, line 29, limits.decision_steps: The value is wrong. It must be a whole number from 1000 to 100000000.
p2p-d: cannot start: /etc/p2p/p2p-d.yml, environment: The setting is missing.
```

The placeholders in both example files are wrong values (`ACCOUNT_ID` has an underscore, and `BASE64_OF_THE_PUBLIC_KEY` is not a key). A service that gets an example file unchanged refuses it, and names these lines.

### Steps 3 to 6 (third form, with the setting)

| Setting in the line | Case | `<text>` |
|---|---|---|
| `certificate_file`, `certificate_key_file`, `signing_key_file` | Not readable, or empty | The first five texts of step 2, or `The file is empty.` |
| `certificate_file` | No certificate in it, or the first one is damaged | `The file has no certificate.` |
| `certificate_file` | The time of the first certificate has not begun | `The certificate is not valid yet.` |
| `certificate_key_file` | No private key in it, or it is damaged, or it has a password | `The file has no private key.` |
| `certificate_key_file` | It does not belong to the certificate | `The private key does not belong to the certificate.` |
| `signing_key_file` | Wrong form | `The file has no complete signing key.` |
| `signing_key_file` | Public key not in `check_keys` | `The signing key does not belong to a key in check_keys.` |
| `data_folder` | Another process holds the lock | `Another p2p-d uses this folder. Stop it first.` |
| none, so the last form | p2p-d cannot read the name of its host. The records need it | `The name of this host cannot be read.` |
| `bundle` | The place has no `credentials_file`, and the settings of the host for the storage cannot be read, such as a profile that is missing or has half a key. The library for the storage reads most other broken files without an error. The service then starts, and its health check says that the storage refuses the key | `The access of this host to the storage cannot be read.` |
| `change_log` | It cannot open the file, or the path is no regular file, such as a named pipe | `The service cannot write to this file.` |
| `listen`, `local_listen` | The port is taken | `Another program uses this address.` |
| `listen`, `local_listen` | Any other failure | `The service cannot use this address.` |

Example: `p2p-d: cannot start: /etc/p2p/p2p-d.yml, certificate_key_file: The private key does not belong to the certificate.`

A missing key for the storage, a missing password of the database, a missing admin secret, a missing token for the records, a database, a storage, or a receiver that does not answer, and a damaged saved bundle never stop a start (FR-053, FR-058). The host commands of p2p-m need the database, and `init` also needs the storage. `commands.md` says how they end.

## 10. Numbers without a setting

A new setting needs a reason (constitution, principle VI). These numbers are fixed in the code:

| Number | Value | Why it is fixed |
|---|---|---|
| Shortest time between two looks at the same named file (section 7) | 1 s | Everyone can ask for the health check and begin a TLS handshake. Many requests must not become as many reads |
| Longest time without a call of a local operation before the health check is degraded | 60 s. The time begins when the service opens the local port, and again with each call. `GET /health` does not count | The scheduler calls every second or every minute. A longer pause means that it stopped |
| Time after which a call of `send_records` or `send_log` begins no new batch | 1 s. The last call of `send_records`, at the stop of a node, has its own time (next row) | The scheduler calls again after one second. A try that runs goes on to its own end (`records.md`, sections 2.5 and 3.6) |
| Time for the stop of p2p-d | A maximum of 6 s for the requests that run, and then a maximum of 3 s for the last call of `send_records` (`commands.md`, section 4) | Together this is less than the 10 s that Docker waits |
| Time for the stop of p2p-m | A maximum of 20 s for everything (`commands.md`, section 3.3) | A change and a bundle release that run can still end |
| Limits for loading a policy | 10,000 steps plus 10 for each byte of the file, and 4,096 bytes of memory plus 64 for each byte of the file (`policy-file.md`, section 8) | p2p-m, every node, and `p2p check` must come to the same verdict (FR-036). `limits.decision_steps` and `limits.decision_memory` apply only to decisions |
| Next try to load a refused policy | 1 min | FR-052 |
| Time between two roots that p2p-m puts into the storage | at least 1 s, for all p2p-m with one database together | R2 allows no more |
| Time between two looks at the root in the storage, if nothing changes | 5 s | A write that came late, or another p2p-m, can have replaced the root |
| Longest time of one call that makes a bundle release | 1 h | A first upload can take long on a slow line. What is missing then comes with the next call. Nothing is lost |
| Time that a call of `POST /v1/bundle/release` waits while another call or another p2p-m makes a bundle release | 30 s. Then the answer has the state `000y-503-03` | Most releases take a second or less. The caller sends the request again |
| Age of the last bundle release before the health check is degraded | 31 s | One late write or one p2p-m that stopped in the middle is no reason for an alarm |
| Time that a stopped p2p-m waits after somebody deleted the object `root` | 60 s | If another p2p-m still writes there, its root comes back in this time, and the stop stays (`commands.md`, section 3.6) |
| Connections of each p2p-m to the database | 10 for requests, and one more each for the bundle release, the health check, and a large change | Requests that wait can then never stop the other three. Three p2p-m stay far below the 100 connections that Postgres allows by default |
| Time for a new connection to the database, and for the read of the health check | 5 s and 2 s | A database that does not answer must not hold up a request for long |
| Limits of a change in the database | 10 s of waiting for a lock, 3 s without a statement, and with Postgres 17 or newer 30 s for the whole transaction. A large change has these limits only from the moment when it takes its number. A bundle release also has the 3 s while it holds up changes | Every change locks the same row. A p2p-m that hangs in the middle must not stop the changes of all others |
| Time after which Postgres ends the connection of a machine that is gone, while a transaction runs | 15 s. p2p-m sets `tcp_user_timeout`, `tcp_keepalives_idle`, and `tcp_keepalives_interval` for its own transactions | Without it, Postgres waits for two hours if the machine disappears in the middle of a statement |
| `synchronous_commit` in the transactions of p2p-m | `on`, also if the server, the database, or the user has `off` | With `off`, a crash of Postgres can lose changes that already have a 2xx |
| Time after which Postgres ends the transaction of a person who does nothing in it, after a change by hand | 15 s | A forgotten `COMMIT` must not stop everybody else |
| Memory limit of the Go runtime in p2p-d (`debug.SetMemoryLimit`) | The larger one of 900,000,000 bytes and one and a half (1.5) times the live heap (`/gc/heap/live:bytes` of `runtime/metrics`). The live heap is the one of the last garbage collection, so a larger bundle counts from the next collection on. The node sets the limit at its start, after each new snapshot, and at each call of `pull_bundle`. `GOGC` stays at 100, also if the environment names another value | Without it, the heap grows to two (2) times the live data. SC-011 allows 1 GB, and a real node with its content needed 895 MB at the highest point. The second value keeps a node with a larger bundle from collecting all the time. Two (2) times would have no effect, because the runtime collects there anyway |
| Deletion of files that nothing names | after 10 min, within 1 h. `clean_storage` works every 10 min | FR-037 |
| Memory limit of the Go runtime in p2p-m (`debug.SetMemoryLimit`) | 1,500,000,000 bytes, set at the start of `serve`, also if the environment names another value | Without it, a p2p-m with large changes and large answers at the same time needed 3.1 GB, and a container with 2 GB would end it. With it, the same work needed 1.6 GB and took up to a third longer. The runtime then collects more often. It never refuses memory, so more work than this still goes on |
| Largest document of a load | 4 GiB | The node checks the admin secret before it reads the body, so this only stops mistakes. A larger one gets the state `0003-400-00`. A load can need up to twenty times its size as memory. While the node reads it, every other load and the work of `pull_bundle` wait. Only someone with the admin secret can cause this |
| Largest body of a request to p2p-m, except `change_data` | 1 MiB (1,048,576 bytes) | `create_app` needs no credential. A larger body gets the state `400-00` of the operation, and p2p-m stops reading |
| Largest body of `change_data` | two (2) times `limits.lock_space_per_app`, plus 1 MiB | The same, with the state `000i-400-00`. JSON can write an entry longer than its canonical form |
| Most entries and keys in one request of `change_data` with `replace_all` | 1,000,000 together | A small entry such as `{}` needs much more memory than its text. p2p-m counts them before it decodes the body. More get the state `000i-400-00` |
| Most entries and keys in one request of `change_data` without `replace_all` | 100,000 together, and with `all_versions` each of them counts one time for each version that the request covers | Postgres needs about 14 µs to store one entry, and every other change waits meanwhile. 100,000 of them take one to two seconds. A `replace_all` stores its entries before it takes its number, so nobody waits for that. More get the state `000i-400-00` |
| Longest key of an entry | 2,600 bytes, and each of its parts counts 8 bytes more | An index of Postgres takes no longer key |
| Most names and values in one request of `change_data`, at every depth | 10,000,000 together | A single entry can hold millions of small values, and each of them needs up to one hundred (100) bytes of memory. p2p-m counts them in the same way. More get the state `000i-400-00` |
| Most names and values in one request of `create_app` or `create_lock` | 10,000 together | `create_app` needs no credential, and 1 MiB of small pairs needs twenty-eight (28) MiB when it is decoded. p2p-m counts them before it decodes the body. More get the state `400-00` of the operation |
| Bodies of `change_data` above 1 MiB that p2p-m holds in memory at the same time | 2 | A client that stops in the middle of its body loses its place after 60 s, and a slow client after a maximum of 5 min. Two (2) such clients at the same time hold up the large changes of all others. p2p-m cannot stop someone who does this on purpose, because everybody who reaches p2p-m can create an app. For this reason, let only the network of the company reach p2p-m. A body of 1 MiB or less needs no such place |
| Bodies of `change_data` above 1 MiB, or with more than 10,000 names and values, that p2p-m decodes and saves at the same time | 1 | Each of them can need much memory. A body of 1 MiB with nothing but empty entries needs 100 MiB. The others wait for one of the two places and for this one. They wait for a maximum of the time that their request has, and then get the state `000i-503-0e` |
| Changes with more than 10,000 rows to write in the database, such as a large `replace_all` or `copy_data`, at the same time | 1 for each p2p-m, with a connection of its own | 1,000,000 entries take about 16 s. p2p-m stores them before the change takes its number, so the small changes go on meanwhile. The others wait for a maximum of the time that their request has. Then a `change_data` gets the state `000i-503-0e`, and a `publish_policy` gets `000f-503-09`. Nothing changed |
| Tries of one `copy_data` with many entries | 3 | If the source changes during the copy in a way that the copy cannot take over, such as a `replace_all`, p2p-m begins again. After the third try, the answer has the state `000f-503-09`, and nothing changed |
| Changes that work in the database at the same time | 2 for each p2p-m, and one large change | Only one of all changes can go on at a time, so more would only take connections away from the reads. If this p2p-m hangs, each of them holds up the others for 3 s, so 9 s together. This is shorter than the 10 s of waiting for a lock, so a change of another p2p-m that already waits still gets its turn. The other changes wait for a place, for a maximum of the time that their request has. Then the answer has the short name `not_ready`, and nothing changed |
| Contracts above 64 KiB that p2p-m decodes and checks at the same time | 1 for `share_policy`, and 1 for `publish_policy` | While p2p-m decodes a contract, it can need thirty times the size of its text, and also for a contract that it then refuses. The others wait, for a maximum of the time that their request has. Then the answer has the short name `not_ready`, and nothing changed. A smaller contract never waits |
| Reads of a data set with more than 1 MiB at the same time | 4 | p2p-m reads all entries into its memory before it answers, so that a slow reader holds no transaction in the database. The others wait for a place, for a maximum of the time that their request has, and then get the state `000h-503-05` with the text `Other reads of large data sets are not done yet. Try again later.` A client that stops reading loses its place after 60 s, and a slow one after 5 min. A smaller data set needs no place |
| Answers of `show_lock` and `update_lock` about a lock whose policy files and descriptions have more than 1 MiB together, at the same time | 4 | The answer shows the facts and the description of every version, so it can have more than 40 MB. The same rules as in the row above. The states are `000a-503-05` and `0007-503-06`, with the text `Other answers about large locks are not done yet. Try again later.`, and then nothing changed. A lock with less needs no place |
| Time for the header of a request | 5 s for p2p-d, 10 s for p2p-m | A client that sends nothing must not hold a connection. After this time, the service closes it. A part of a header gets a plain 408 before that. A connection on which no byte of a request ever arrived gets no answer, because a client that connects early could take it for the answer to its first question. Such a client sends its question again on a new connection. The time runs from the end of the TLS handshake, which has the same time for itself and gets no answer after it, and on an open connection from the first byte of the next request. Before the service closes a connection after an answer, it reads and discards what the client still sends for a maximum of 500 ms. Otherwise the answer can get lost. This holds for every answer that closes the connection, also for a plain 400, 408, or 431 |
| Time for the body of a request | For a question to p2p-d, what the header left of its 5 s, so both have 5 s together. 5 min for p2p-m, none for a load | The same. After this time, the answer has the state `400-00` of the operation, and the service closes the connection. If no byte of the body arrived, the answer has no state (`credentials.md`, section 9) |
| Time in which a client must take the next 64 KiB of an answer, both services | 60 s | A client that does not read must not hold a connection, or one of the places for large answers of p2p-m |
| Time in which a client must send the next 64 KiB of a load (`load_bundle`), or of a body of `change_data` that has one of the two places in memory | 60 s | A load has no limit for its whole body, and a body of `change_data` keeps its 5 min. A client that stops sending must not hold up every later load, or the large changes of others |
| Largest header of a request, with its first line, both services | 8,192 bytes | A larger one gets a plain 431 |
| Time for an answer of p2p-m at `listen`, from the end of the body to the last byte of the answer | 5 min | A slow reader keeps the entries that it reads in memory. After this time, p2p-m ends the context of the request and closes the connection. A change that waits, or that the database has not completed yet, then ends, and nothing changes. If the database completes it at this moment, the request gets its answer first. The reader of an answer that comes after the 5 min has 60 s for it. An operation at `local_listen` has no such limit, because it goes on to its own end |
| Time that a connection can stay open without a request, both services | 60 s, from the end of the last answer. A client without a valid credential gets no second request (`credentials.md`, section 4) | The guard keeps an idle connection for 30 s (`guard.md`, section 13). If the service closed it earlier, a question could meet a connection that is just closing |
| Open connections, both services | no limit | Each one needs about 54 KB of memory. With a limit, a stranger could fill all places and keep out the apps. So let only the network of the apps reach a node, only the network of the company reach p2p-m, and give the container memory beyond the bundle |
| Address form for the bucket | path style, `https://<endpoint>/<bucket>/<folder>/<object>` | It works with R2, S3, and the test server |
| Certificate authorities | those of the host. `SSL_CERT_FILE` and `SSL_CERT_DIR` can name other places for them (section 1) | A team with its own authority adds it on the host, or names it through one of these variables. A new authority needs a restart. No setting can switch the check off (FR-020) |

FR-058 does not have these settings of a node. The table says why each one exists, also the matching setting of p2p-m:

| Setting | Reason |
|---|---|
| `start_wait` | FR-053 calls its ten seconds a default, and the team can change every default |
| `local_listen` | The operations for the scheduler need a port that nothing outside the host or the container can reach. Another program can already use the default port |
| `records_token_file` of p2p-d, `change_log_token_file` of p2p-m | A receiver with HTTPS can ask for a token, and the config file must not hold a secret (FR-058) |
| `log_level` | A person who looks for a fault needs more lines than the default gives |
| `limits.decisions_at_once`, `limits.decisions_at_once_per_lock`, `limits.decisions_at_once_per_version` | FR-012 asks for these three limits. The right number depends on the machine and the policies |

## 11. For the code

- `internal/p2p-d/internalconfig` and `internal/p2p-m/internalconfig` each offer `Load(path string) (Config, []string)`. The texts are the complete lines of step 2. If there is one, the `Config` is empty.
- The shared part is in `internal/common/yamlfile` of the repository `p2p-d`. p2p-m uses its tracked copy of this code in `third_party/p2p-d/`, through a package in `pkg/`. Both folders above use it, and so does the repository `objectstore` of p2p-d for the file with the key for the storage.
- **`yamlfile` never opens a file.** Its caller opens the file, reads a maximum of `yamlfile.MaxBytes+1` bytes, and gives them to `yamlfile.Parse`. If the caller cannot open or read the file, it takes one of the texts `yamlfile.Missing`, `NoRight`, `Folder`, or `Unreadable`. Reason: `internal/common` holds only helpers without input and output.
- The caller gives `Check` its table of settings. `yamlfile` finds these cases of step 2, and gives the line, the name, and the text:
  - `Parse`, for the file: too large, empty, not YAML, not a list of settings, a second document
  - `Check`, for a setting: unknown, the same one again, together with `standalone` (`Setting.Refused`), with an anchor, an alias, or a tag, empty, a wrong value, or missing
- Each `internalconfig` gives its table of settings, checks only the rules between two settings (with `Refuse`), converts the texts, and fills in the defaults. It imports no YAML package, and builds none of the checks above again.
- The values for the stop (section 10) are in a YAML file that is embedded in each program: `stop_order`, `stop_deadline`, and for p2p-d also `send_wait`. They are no settings. `service/application.go` reads this file, so it also uses the YAML package. Beside `yamlfile` and tests, no other code does.
- `yamlfile` loads the YAML into a `yaml.Node`, and checks it against the table. It does not decode into a struct. `yaml.Load` into a `yaml.Node` accepts a repeated name, so `yamlfile` looks for repeated names itself. It takes the line of a YAML mistake from `Mark.Line` of `*yaml.LoadError`, and never gives its message.
- For `yaml.Load`, a file with a second document gives `*yaml.LoadErrors` and a filled node. An empty file gives the same type and an empty node.
- `Config` holds durations as `time.Duration`, sizes as `int64` bytes, and whole numbers as `int64`. All defaults are filled in, so no other code knows a default. This also holds for `poll_interval` and `start_wait` of a standalone node, which uses neither.

`internal/p2p-d/internalconfig`:

```go
package internalconfig

type Config struct {
	Standalone         bool
	PollInterval       time.Duration
	StartWait          time.Duration
	Bundle             Place
	CheckKeys          []ed25519.PublicKey
	Environment        string
	CertificateFile    string
	CertificateKeyFile string
	AdminSecretFile    string
	Listen             netip.AddrPort
	LocalListen        netip.AddrPort
	DataFolder         string
	Records            string
	RecordsTokenFile   string
	LogLevel           string
	Limits             Limits
}

type Place struct {
	Endpoint, Region, Bucket, Folder, CredentialsFile string
}

type Limits struct {
	DecisionTime              time.Duration
	DecisionSteps             int64
	DecisionMemory            int64
	QuestionSize              int64
	WaitWhenBusy              time.Duration
	DecisionsAtOnce           int64
	DecisionsAtOncePerLock    int64
	DecisionsAtOncePerVersion int64
}
```

`internal/p2p-m/internalconfig`:

```go
package internalconfig

type Config struct {
	Bundle               Place
	Database             string
	DatabasePasswordFile string
	SigningKeyFile       string
	CheckKeys            []ed25519.PublicKey
	Environment          string
	CertificateFile      string
	CertificateKeyFile   string
	Listen               netip.AddrPort
	LocalListen          netip.AddrPort
	ChangeLog            string
	ChangeLogTokenFile   string
	LogLevel             string
	Limits               Limits
}

type Place struct {
	Endpoint, Region, Bucket, Folder, CredentialsFile string
}

type Limits struct {
	Apps                    int64
	LocksPerApp             int64
	LockSpacePerApp         int64
	SharedPoliciesPerApp    int64
	SharedPolicySpacePerApp int64
	BundleSize              int64
}
```

An empty text in `CredentialsFile`, `DatabasePasswordFile`, `AdminSecretFile`, `RecordsTokenFile`, or `ChangeLogTokenFile` means that the setting is not in the file. `Database` holds the address from the file, with `sslmode=verify-full` if it names no `sslmode`. `Records` and `ChangeLog` hold the text from the file: `stdout`, a path, or an address. `LogLevel` is one of the four words.
