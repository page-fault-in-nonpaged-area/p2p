# Credentials, TLS, and who can do what

This document fixes the form of every secret, pass, and key, who accepts it, when it ends, and in which order p2p-m checks a request. Two (2) agents that follow it build parts that fit.

- Sources: FR-014, FR-016 to FR-020, FR-041, FR-044 to FR-047, FR-055 to FR-058, FR-060, FR-062, FR-065, and both API files. If this text and an API file disagree, the API file wins.
- State codes are short here. `000a-403-03` means `<environment>/p-p2pm-000a-403-03`.
- Words such as `bad_request` and `not_proven` name the cause of a state code, as `x-causes` in the API files. An answer does not hold them. It has only `message` and `state`, and a program decides from the state code.
- `commands.md` owns the words, options, and texts of the commands. `config.md` owns the settings, the forms of the files, and the texts in `problems`. `database.sql` owns the columns for the digests, and `storage-format.md` owns the fields of the bundle. This document says what they must hold.

## 1. Forms

Rule: A secret or a pass is a prefix of seven (7) characters and forty-three (43) characters of base64url without padding. The whole text has fifty (50) characters, all ASCII. The forty-three (43) characters stand for exactly thirty-two (32) bytes.

| Kind (word in code and logs) | Prefix | The 32 bytes are | Example |
|---|---|---|---|
| `app_secret` | `p2p_as_` | random | `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` |
| `app_pass` | `p2p_ap_` | derived from the secret | `p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU` |
| `data_pass` | `p2p_dp_` | derived from the secret | `p2p_dp_Xp3IIYOcBzaDwmENtubie8wj1FTkuBGgPWIS5TfsOA8` |
| `publish_pass` | `p2p_pp_` | derived from the secret | `p2p_pp_MF5XdHZ4hKwZybb-linejtVCRfjG2N45bBsDQirjonA` |
| `master_key` | `p2p_mk_` | random | `p2p_mk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` |
| `admin_secret` | `p2p_ad_` | random | `p2p_ad_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` |

All examples here are for tests only. Everybody knows them.

**Form check.** A text has the right form only if this expression matches the whole text:

```
\Ap2p_(as|ap|dp|pp|mk|ad)_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]\z
```

- The last character has only sixteen (16) possible values, because its two (2) lowest bits must be zero. Every 32 bytes thus have exactly one (1) text.
- Capital letters count. `P2P_AS_...` is wrong.
- Always run this check before you decode. The base64 decoder of Go skips line breaks, also in its strict mode, so it accepts texts that this check refuses.

**Signing key and check key.** These are keys of a machine. They are not credentials, and no service accepts them in a request.

| Key | Form | Example |
|---|---|---|
| Signing key | `p2p_sk_` and forty-three (43) characters, with the same rules as above. The 32 bytes are the seed of an Ed25519 key. | `p2p_sk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` |
| Check key | The 32 bytes of the public key in standard base64 with padding, forty-four (44) characters. It is not secret. | `A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=` |

**Digest.** A digest is the SHA-256 of the complete ASCII text, with its prefix and without a line break. In JSON it is sixty-four (64) small hexadecimal characters. In memory it is `[32]byte`.

## 2. How each one is made

| What | Who makes it | How |
|---|---|---|
| Secret of an app | p2p-m, in `create_app` | 32 bytes from `crypto/rand`. The answer shows it one (1) time (FR-028). |
| App pass, data pass, publish pass | The team, with `p2p pass app`, `p2p pass data`, or `p2p pass publish`. No contact with p2p-m (FR-017, FR-041, FR-062). | HKDF, see below |
| Digests of the three (3) passes | p2p-m, in `create_app`, from the secret that it just made | HKDF, then SHA-256. A pass thus works before anyone uses the secret. |
| Master key | `p2p-m init` and `p2p-m master-key`, only on the host of p2p-m (FR-047) | 32 bytes from `crypto/rand`. The command shows it one (1) time, after the database has its digest. |
| Admin secret | `p2p admin-secret` (FR-018) | 32 bytes from `crypto/rand` |
| Credentials for a standalone node | `p2p credentials` (FR-018) | It makes a secret, derives the app pass and its digest, and forgets the secret. A standalone node has no use for a secret. The pass goes into a file, and `app` with `pass_digest` goes to standard output. |
| Signing key and check key | `p2p signing-key` | 32 bytes from `crypto/rand` as the seed, then `ed25519.NewKeyFromSeed` |

**Derivation of a pass**

```
pass = prefix + base64url(HKDF-SHA256(ikm, salt, info, 32 bytes))
```

- `ikm` is the 32 decoded bytes of the secret. It is not the text with the prefix.
- There is no salt. In Go this is `hkdf.Key(sha256.New, ikm, nil, info, 32)`.
- `info` is ASCII, without a line break: `p2p app pass v1`, `p2p data pass v1`, or `p2p publish pass v1`.
- The same secret always gives the same pass. A new pass therefore never ends an old one.
- A pass is never a plain SHA-256 of the secret. p2p-m stores that value, so a copy of its database would then hold passes that work.

What `p2p credentials` gives, for the bundle document of a standalone node:

| Field | Example | Goes to |
|---|---|---|
| `app` | `app_k3v9q2m7` | the app, and `apps[].app` in the document |
| `app_pass` | `p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU` | only the app |
| `pass_digest` | `a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f` | `apps[].pass_digest` in the document |

A command reads a secret only from standard input or from a file, never from an argument. `commands.md` has the rules.

## 3. What is stored

| Place | What it holds | What it never holds |
|---|---|---|
| Database of p2p-m, table `apps`, for each app | `secret_digest`, `app_pass_digest`, `data_pass_digest`, `publish_pass_digest` | the secret or a pass |
| Database of p2p-m, table `installation`, one (1) time | `master_key_digest` | the master key |
| Bundle, for each app | `pass_digest`, which equals `app_pass_digest` | the other digests, and anything about the master key (FR-019, FR-047) |
| Memory of a node | the digests of all app passes, and the digest of its own admin secret | |
| Files on the hosts | see section 7 | |

- In the database, a digest is 32 bytes and not a text in hexadecimal characters.
- Nobody can use a digest as a credential. A service hashes what it receives, so a digest in the header has a wrong form.
- **Whoever can write to the database decides.** With a digest of an own secret in `apps`, a person has all the rights of this app (`database.md`).
- A deleted app leaves no digest in any table. Its secret then gets the same answer as a secret that never existed.
- The table `installation` also holds `revision_key`, which makes the check value of revisions. It is not a credential. `storage-format.md`, section 7.3, owns its use.

**No secret in any text.** Logs, records, errors, and health checks hold the kind (`data_pass`) and the ID of the app, never a credential and never a digest.
- `credential.Hide` is the only function that hides a credential in a text (section 12). Every text from a request goes through it before it goes into a message, a log, or a record.
- It replaces every match of `(?i)p2p_[a-z]{2}_[a-z0-9_-]*` with `p2p_[hidden]`. Capital letters do not count, so it also hides `P2P_AS_AAEC`. The characters U+017F and U+212A count as letters too, because a comparison without regard to capital letters treats them so.
- Example: `The parameter p2p_[hidden] is not known.`

## 4. How a service reads and compares a credential

The header has this form: `Authorization: Bearer p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU`

1. The request must have exactly one (1) header `Authorization`.
2. Its value must be the word `Bearer`, exactly one (1) space, and the credential. Capital letters in `Bearer` do not count. Nothing can follow the credential.
3. The credential must pass the form check of section 1.
4. The prefix must be one that the service looks up. For p2p-m these are `p2p_as_`, `p2p_dp_`, `p2p_pp_`, and `p2p_mk_`. For `ask` it is `p2p_ap_`. For a dump and a load it is `p2p_ad_`.
5. The service computes the SHA-256 of the text and compares it:

| Service | Compared with | How |
|---|---|---|
| p2p-m, secrets and passes | the digests in the table `apps` | one (1) lookup with all 32 bytes |
| p2p-m, master key | `master_key_digest` | `subtle.ConstantTimeCompare` |
| p2p-d, app pass | a map from digest to app, part of the snapshot | one (1) lookup with all 32 bytes |
| p2p-d, admin secret | the digest of the file content | `subtle.ConstantTimeCompare` |

- A lookup is safe here. An attacker cannot choose the digest of a text on purpose, so the time of a lookup does not lead to a secret.
- A service never decodes a credential from a request. Only `create_app` and the command `p2p` work with the 32 bytes.
- If a step from 1 to 5 fails, the answer is 401. It is the same whether or not an app exists (FR-016).
- Every 401 has the headers `WWW-Authenticate: Bearer` and `Connection: close`.
- Every other answer that a client gets without a valid credential also closes the connection: the health check, a plain 404 or 405, `create_app`, `release_bundle`, and every 503. Reason: an open connection needs about 54 KB of memory, and a stranger could otherwise keep each one open for a minute. This makes an attack harder, but does not stop it: a silent connection still stays for 5 to 10 seconds. So only the network of the apps may reach a node, and only the network of the company may reach p2p-m.
- A credential in an address or in a body is never read as a credential. The request then has no proof, and gets 401. At an operation without a credential, it has an unknown parameter or field.
- `create_app`, `release_bundle`, both health checks, and the local port (section 5) do not look at the header at all, also if it is wrong.

**Connections.** A connection proves nothing. Each request carries its own credential, and the service checks each one. FR-044 and FR-047 say that the end of a credential also ends its connections. This is how: the next request on such a connection gets 401, and `Connection: close` then ends the connection. Before that request, the open connection can do nothing.

## 5. Who accepts what

| Prefix | p2p-m, operations with a credential | p2p-d, `ask` | p2p-d, `dump_bundle` and `load_bundle` |
|---|---|---|---|
| `p2p_as_` | accepted | 401 | 401 |
| `p2p_dp_` | accepted for six (6) operations, else 403 | 401 | 401 |
| `p2p_pp_` | accepted for `publish_policy`, else 403 | 401 | 401 |
| `p2p_mk_` | accepted | 401 | 401 |
| `p2p_ap_` | 401 | accepted | 401 |
| `p2p_ad_` | 401 | 401 | accepted |
| missing, repeated, wrong form, `p2p_sk_`, other prefix | 401 | 401 | 401 |

- The data pass works for `list_locks`, `show_lock`, `show_policy`, `read_policy_file`, `read_data`, and `change_data`.
- "Accepted" means that the digest must also fit. Otherwise the answer is 401.
- p2p-m gives 403 for a wrong kind only to a pass that is valid. A data pass that nobody made gets 401 at every operation.
- p2p-m gives 401 to an app pass without a lookup, because the API says that it never accepts one.

**Messages for 401**

| Service | Case | `message` |
|---|---|---|
| p2p-m | no header, or steps 1 and 2 fail | `The credential is missing.` |
| p2p-m | `p2p_ap_` | `p2p-m does not accept an app pass.` |
| p2p-m | `p2p_ad_` | `p2p-m does not accept the admin secret of a node.` |
| p2p-m | everything else | the text of the example in the API, such as `The credential is not valid.` |
| p2p-d, `ask` | no header, or steps 1 and 2 fail | `The app pass is missing.` |
| p2p-d, `ask` | `p2p_as_` | `This is the secret of an app. A node accepts only an app pass.` |
| p2p-d, `ask` | everything else | `The app pass is not valid.` |
| p2p-d, dump and load | no header, or steps 1 and 2 fail | `The admin secret is missing.` |
| p2p-d, dump and load | everything else, also if the node has no admin secret | `The admin secret is not valid.` |

After a 401, the service uses `FromHeader` of section 12 with the same header, and picks the row in this way:
1. `found` is false: the row for the missing credential.
2. `valid` is true: the row for the prefix, if there is one.
3. Everything else, also a wrong form such as `p2p_as_` with 42 characters: the row "everything else".

**State codes and order at p2p-d**

| Operation | 401 | Order |
|---|---|---|
| `ask` | `p-p2pd-0001-401-02`, `app_not_proven` | 1. usable bundle (503), 2. app pass (401), 3. form (400), 4. lock (404), 5. access of the app (403), 6. version (404), 7. the policy is loaded (422), 8. facts (422), 9. a free place (429), 10. the run of the policy. `records.md`, section 2.2, has the code of each step |
| `dump_bundle` | `p-p2pd-0002-401-02`, `admin_secret_not_proven` | The admin secret comes before everything else. A node without a bundle then answers 200 with the body `{"apps":[],"locks":[]}`, `ETag: "0-0"`, and `P2p-State: <env>/p-p2pd-0002-200-01`. A first load can name this number with `If-Match: "0-0"`. |
| `load_bundle` | `p-p2pd-0003-401-02`, `admin_secret_not_proven` | 1. admin secret (401), 2. a node that pulls (409), 3. form of `If-Match` (400), 4. number in `If-Match` (412), 5. form of the body (400), 6. content (422): policies, contracts, entries, a repeated ID, version, key, or digest, and a `current_version` that is not in `versions`, 7. exchange of the bundle. The node reads the body only after step 4. |

- `If-Match` has exactly one (1) number of a bundle in quotation marks, such as `"1766390400-4711"`. Everything else is `bad_request`: no quotation marks, `*`, `W/`, a list, or the header two (2) times. Without the header, the steps 3 and 4 do not apply.
- A body of more than 4 GiB is a mistake in step 5, `0003-400-00`.
- A number that is not the number of the present bundle gives `0003-412-04`, also a higher one.
- Only one (1) `load_bundle` or `pull_bundle` changes the bundle at a time. A load waits for its turn before step 4, and keeps it to the end. After a faster load, a load with the old number in `If-Match` thus gets `0003-412-04` in step 4. A load without `If-Match` replaces the bundle of the faster one, and gets the next number (`storage-format.md`, section 10).

The Go package accepts only a text with the prefix `p2p_ap_` and the right form. With `Options.PassFile`, everything else is an error when the program makes the guard. With `Options.Pass`, `New` does not call the function, and a wrong text gives `app_pass_unavailable` at the check (`guard.md`, sections 3 and 6). The package thus never sends the secret of an app (FR-017).

**The local port.** Each program has a second listener for its scheduler, with the address in `local_listen` (FR-065).
- It speaks HTTP without TLS and without a credential, because nothing outside the host or the container can reach it. The program accepts only an address of the loopback interface for it.
- It has only the operations for the scheduler and `GET /health`. No other operation of the API files is there.
- The public port does not have the operations for the scheduler. It answers them with the plain 404 of section 9.
- The steps of section 9 do not apply to the local port. The rules before these steps do.

## 6. When each one ends

| Credential | Ends when | How fast |
|---|---|---|
| Secret of an app, data pass, publish pass | someone deletes the app (FR-044) | as soon as the database has the deletion, in every p2p-m |
| App pass | someone deletes the app | when a node takes over the bundle with the deletion. A cut-off node accepts it without a time limit (FR-053), and so does a node that no scheduler calls. |
| App pass on a standalone node | someone loads a document without its digest | with the load |
| Master key | `p2p-m master-key` makes a new one | as soon as the database has the new digest, in every p2p-m |
| Admin secret | its file on the host has other content | with the next dump or load |
| Signing key | its check key is gone from every node and from p2p-m | with the restart of each of them (section 8) |

Nothing expires by time. Only certificates do.

**Master key.** `commands.md` has the steps of `p2p-m master-key`. These rules follow from it:
- It runs beside `p2p-m serve`. Every request reads the digest from the database, so no p2p-m accepts the old key after that.
- The new digest is a change as any other, with the next number, and the log gets the record "master key replaced" (FR-047).
- After someone restores a backup of the database, the old master key and all apps from the time of the backup are back. Always run `p2p-m master-key` after that. Delete each app again that someone deleted since the backup.

## 7. Files with secrets

`config.md` has the forms of these files and the texts in `problems`.

**A service reads a file when it uses it.** `config.md`, section 7, names the uses of each file. A health check also looks at every file. The service looks at a file at most once a second, and a use in between takes the result of the last look. A look reads the file again only if it changed or is unusable. The admin secret has a stricter rule below.

| Service | Setting | Content | While the service runs, a missing or wrong file means |
|---|---|---|---|
| p2p-d | `admin_secret_file` | one (1) admin secret | The node refuses every dump and load. It does not keep the old admin secret. |
| p2p-d | `bundle.credentials_file` | a key that can only read | It keeps the last key that worked. |
| p2p-m | `bundle.credentials_file` | a key that can read, list, write, and delete | It keeps the last key that worked. |
| p2p-m | `database_password_file` | the password of its user of the database | Open connections go on. A new connection uses the last usable content. |
| p2p-d | `records_token_file` | the token for the place that receives decision records | It keeps the last token that worked. |
| p2p-m | `change_log_token_file` | the token for the place that receives the log of changes | It keeps the last token that worked. |
| p2p-m | `signing_key_file` | the signing key | It keeps the last key. |
| both | `certificate_file`, `certificate_key_file` | the certificate and its private key | It keeps the last pair. |

In each of these cases the service is degraded (FR-058). At its start, a service without a certificate pair refuses to start, and so does p2p-m without a signing key.

**Which repository reads which file.** It opens, checks, and reads the file again itself.

| Repository | Files |
|---|---|
| `objectstore` of p2p-d | the key for the storage |
| `hostfiles` of p2p-d | the certificate with its private key, and the admin secret |
| `recordlog` of p2p-d | the token for the decision records |
| `objectstore`, which p2p-m shares with p2p-d | the key for the storage |
| `hostfiles` of p2p-m | the certificate with its private key |
| `state` of p2p-m | the signing key, the token for the log of changes, and the password of the database. No request carries a secret into the database. |

Rules for every repository that reads such a file:
- Look at each file and open it by its path every time. Mounted secrets are often changed by a new link, and an open file would stay the old one.
- A file changed if its path leads to another file (`os.SameFile`), or if its size or its time of change (`ModTime`) is another one. A file that appears or goes away also changed.
- Take these three (3) values from the open file, before you read its content. The next look then notices a change that happens during the read.
- Read an unusable file again at every look, also if these values are the same. Reason: a corrected right to read the file changes none of them.
- If two (2) calls need the same file at the same time, one (1) looks, and the other takes the last content without waiting. A slow disk then does not hold up every TLS handshake.
- Compare the SHA-256 of the content with that of the content in use. If both are the same, the service keeps what it uses, and drops a newer key for the storage that did not work. A refused newer key is thus dropped when the old content comes back.
- A key for the storage that got 401 or 403 is tried again with the first request after the next look at the file (`config.md`, section 7).
- A file with one (1) credential of p2p can have one (1) line break (`\n` or `\r\n`) at its end. Remove only this one. Then do the form check of section 1. A space, a second line break, or a byte order mark makes the file wrong.
- A token for records and the password of the database are not credentials of p2p, so section 1 does not apply to them. `config.md`, section 6, has their forms.
- `p2p-d` always reads `admin_secret_file` at each dump and each load, also if the last look is less than a second ago. Each dump and each load compares only with what it read itself. A new admin secret thus replaces the old one at once (FR-014).
- A new storage key counts as working when the storage answers 200, 204, 304, or 404 with the code `NoSuchKey` to it. Every other answer, such as 429, 5xx, or a timeout, proves nothing.
  - Until the new key works, the last key that worked stays in memory. A request that gets 401 or 403 with the new key then goes out one (1) more time with the last key that worked (`config.md`, section 7).
  - Example: sixty-four (64) requests go out with a wrong new key. One gets 503, and the others get 403. The new key does not count as working, and the old key stays.

## 8. TLS and key replacement

**Rules for every connection (FR-020)**

| Connection | The side that opens it checks |
|---|---|
| app to p2p-d, client to p2p-m | the certificate of the service against the roots of its host, and the name in the address |
| p2p-d to the storage, p2p-m to the storage | the same |
| p2p-m to its database | the same, unless the address in the setting `database` says something else (`config.md`) |

- The public port of p2p-d and p2p-m always has TLS. Only the local port of section 5 has none. An address of the storage or of a node must begin with `https://`.
- TLS 1.2 is the lowest version, for both sides. Everything else stays at the defaults of Go 1.26.
- Both services offer only HTTP/1.1.
- Only `sslmode` in the address of the database can switch the check of a certificate off. No other setting and no option can. `InsecureSkipVerify` is nowhere in the code, also not in tests. A test gives its own root.
- A company with its own root puts it into the roots of the host. A process reads them one (1) time, so a new root needs a restart.
- No client of p2p follows a redirect, because it could carry the credential to another place. For the guard, a redirect is "no decision".
- p2p asks no client for a certificate. The credential in the header is the only proof.

**A certificate that changes while a service runs**
1. `tls.Config.GetCertificate` gives the pair for each new connection. It first looks at both files, at most once a second.
2. If one (1) of them changed, or if the pair of the last look was unusable, it reads both files in one (1) go.
3. `tls.X509KeyPair` checks that they fit together. During a renewal they can differ for a moment. The service then keeps the old pair, and reads both again at each look until they fit.
4. If they fit, the new pair replaces the old one, also for this connection.
5. Open connections stay on the old certificate. Nobody closes them.

- An expired certificate is no reason to keep the old pair or to refuse a start. The service is then degraded. Its clients refuse it anyway, and the health check says why.
- `certificate_expires_at` is the end of the certificate in use. Only the first certificate in the file counts.
- A service is degraded if less than ten (10) percent of the lifetime is left: `NotAfter - now < (NotAfter - NotBefore) / 10`. For a certificate of ninety (90) days, this is the last nine (9) days.

**A new signing key (FR-057)**

`check_keys` is in the config files, and a service reads them only at its start. The steps 1, 3, and 4 therefore need restarts, one (1) service after the other.
1. Add the new check key as the second one on every node and on p2p-m. Restart them.
2. Replace the content of `signing_key_file` for every p2p-m. Wait until each p2p-m wrote the line `A file with a secret was read again.` with `signing_key_file` into its log. Then call `POST /v1/bundle/release` until the answer is 200, and note `bundle` of this answer. Go on only if the health check of every p2p-m then shows no problem with the signing key. p2p-m signs a new root with the new key under the next number, also without a change.
3. When a node has shown this number or a higher one for at least one (1) minute, and has no problem with its bundle, remove the old check key from it, and restart it. Reason for the minute: a node uses a new bundle shortly before it saves it.
4. Remove the old check key from p2p-m, and restart it.

- The next bundle release does this, if the present signing key did not sign the newest root (`storage-format.md`, section 8.9). An answer 200 of `POST /v1/bundle/release` means that the own signing key signed the root in the storage.
- While several p2p-m have different keys, they can sign in turns. The step 2 therefore waits for every p2p-m.
- A signature counts if one (1) of the check keys accepts it. The field `keyid` decides nothing.
- Each installation has its own signing key. A node never has one.
- After a leak, the order is the same. Until step 3, a node still accepts what the thief signs.
- After a loss, the new file must be there before p2p-m restarts in step 1 (`config.md`, section 7).

## 9. The order in which p2p-m checks

Rule: The first step that fails gives the answer. Nothing later runs.

These rules stand outside the steps, and hold for p2p-d and p2p-m.
- **An address or a method that this port does not have** gets a plain 404 or 405, without a body and without a state code. The service looks at this before step 1. It makes no record, and `metrics.refused` stays.
- **Broken HTTP** gets a plain 400, and a header that is too large gets a plain 431.
- **p2p-d ignores a query.** A body on an operation without one gets the usual answer, and then the service closes the connection.
- **If the header is not complete in time**, the answer is a plain 408 without a state code. If no byte of it arrived either, the service closes the connection without an answer (`config.md`, section 10).
- **If no byte of the body arrives in time**, the answer is a plain 408 without a state code, because the HTTP library has no request to name. `config.md`, section 10, has the times.
- **A request with both `Content-Length` and `Transfer-Encoding: chunked`** gets its answer, and then the service closes the connection. RFC 9112 asks for this.
- **A request that names `Transfer-Encoding`, but has no body that is chunked or has a `Content-Length` above 0,** gets a plain 400, and then the service closes the connection.
- **A client with HTTP/1.0** gets a dump as the bare document. The closed connection is its end.
- **A mistake in the code of p2p outside a policy** (a panic) has no state code. The service cuts the connection without an answer, writes the line `A mistake in p2p.` into its log for people, and goes on. The request counts in `metrics.refused`, on a node only if it is a question, and on p2p-m only if its time has not ended. A request to the local port never counts (`records.md`, chapter 5). The guard then has no decision. A panic while a policy runs is `policy_failed` (`policy-file.md`, section 11).

| Step | Question | Answer if not |
|---|---|---|
| 1 | Is p2p-m ready? It is not if its database does not answer, if the tables come from a newer release, if there is no installation, or if it stopped (`storage-format.md`, section 8.5) | 503 `not_ready` |
| 2 | Does the credential pass section 4? | 401 `not_proven` |
| 3 | Does the operation accept this kind? | 403 `not_allowed`, case "kind" |
| 4 | Does the whole request have the right form: IDs, query, body? For a deletion: are query and body absent? | 400 `bad_request` |
| 5 | Can this credential do this with this app, lock, or shared policy? | 403 `not_allowed`, or 404 `not_found` as section 10 says |
| 6 | Is everything else there that the request names, such as the version or the data set? | 404 `not_found` |
| 7 | Do the content and the state allow it? | 409 or 422 |
| 8 | When the change has its number: are the steps 2, 5, 6, and 7 still true? | the same codes as there |
| 9 | Did the database save it? | 503 `not_ready` if it surely did not, or 504 `outcome_unknown` if nobody knows |

- Step 1 comes before the credential. Reason: a p2p-m that stopped has perhaps an older database, and could otherwise accept the secret of an app that someone has deleted (FR-056).
- **The command does all steps, also the first ones. The port only passes values on.** It gives the command the values of the headers as they are, the query, the content type, and the body as a reader that nobody has read. The command proves the caller before it reads the body, so it reads the body only in step 4.
- No step waits for the storage. A success means that the database has the change (FR-049).
- A read uses one (1) state from step 2 to its answer, and has no steps 8 and 9.

**The form of a request** (step 4). Every mistake here is `bad_request`, with the case `400-00` of the operation.
- An unknown parameter is a mistake. So is a parameter that is there two (2) times, except `key` of `read_data`.
- `pending` and `confirm` accept exactly `true` and `false`. Everything else is a mistake, also `1`, `True`, and an empty text.
- An empty value of `after`, `lock`, `app`, or `copied_from` is a mistake. `copied_from` accepts the ID of a shared policy, the ID of an app, or the name of a built-in policy, such as `caller_listed/1`. Another form is a mistake.
- A name, a description, a reason, a key or a text of the metadata, and a key of an entry must not have the character U+0000. The same holds for the parameters `after`, `search`, and `key`. A value of an entry can have it.
- `key` of `read_data` compares complete texts from the start of the key. Example: `?key=acme&key=42`. More texts than the contract has, or an empty text, fit no entry. The answer is `000h-200-01` with an empty list and the revision.
- A body has a maximum of 1 MiB (1,048,576 bytes). For `change_data`, the maximum is two (2) times `limits.lock_space_per_app`, plus 1 MiB. p2p-m stops reading a longer body. This also holds for the two (2) forms below, with all their parts together. A body of `change_data` also has a maximum of 1,000,000 entries and keys together, and of 10,000,000 names and values at every depth. Without `replace_all`, the entries and keys times the versions that the change covers have a maximum of 100,000 (`data-model.md`, section 16).
- **The answer of `read_data` leaves p2p-m part by part**, as chunks. p2p-m reads all entries from the database before the answer begins, so that a slow client holds up nothing there. If p2p-m must stop after the answer began, it cuts the connection, and the JSON has no end. A client that takes more than five (5) minutes for the whole answer is cut off in the same way. After the last part, p2p-m closes the connection. A client with HTTP/1.0 gets the bare document, and the closed connection is its end. `show_lock` and `update_lock` answer in the same way if the policy files and the descriptions of the lock have more than 1 MiB together.

**The form of `publish_policy` and `share_policy`** is `multipart/form-data`. Another content type is a mistake, and so is everything that this table calls a mistake.

| Point | Rule |
|---|---|
| Parts | Only the names in `PolicyForm` or `SharedPolicyForm`, each one (1) time at most. An unknown or repeated part is a mistake. The order does not count. |
| Parts that must be there | `publish_policy`: `description`. `share_policy`: `name`, `description`, `file`, and `contract`. |
| Sources of `publish_policy` | Exactly one (1): `file` with `contract`, or `built_in`, or `shared_policy`. None, two (2), or `file` without `contract` is a mistake, and also `contract` without `file`. |
| `name`, `description` | UTF-8 text, used unchanged. A name has 1 to 200 characters, and a description has 1 to 4,000. |
| `built_in` | Exactly `caller_listed/1`. Another name is a mistake. |
| `shared_policy` | The form of an ID of a shared policy. An ID that p2p-m does not know is `000f-404-0c`. |
| `copy_data` | Exactly `true` or `false`. A missing part counts as `false`. |
| Content type and file name of a part | p2p-m ignores both, for every part (FR-036). |
| `file` | p2p-m keeps every byte. More than 262,144 bytes, wrong UTF-8, a zero byte, a character that hides code, or a mix of tabs and spaces at the beginning of the lines is no mistake in the form. It is `check_failed`. Only the maximum of the whole body comes first. |
| `contract` | JSON. `data-model.md`, section 9, says which mistakes are `bad_request` and which are `check_failed`. |

Example: a form with `description`, `built_in=caller_listed/1`, and `copy_data=yes` gets `000f-400-00`.

**Order inside step 7.** In `publish_policy`, the shared policy of step 6 is looked up only after the comparison with the newest version. A repeated request then works also after someone deleted the shared policy (FR-035).

| Operation | Order |
|---|---|
| `publish_policy` | the newest version is the same (`000f-200-02`), then the shared policy is unknown (`000f-404-0c`), then `000f-422-07`, then `000f-422-08` |
| `share_policy` | the app already shares the same (`000j-200-02`), then `000j-422-05`, then `000j-422-06` |
| `change_data` | `000i-422-07`, `000i-409-06`, `000i-422-08`, and `000i-409-05` last, because `needs_confirm` means that everything else is right |
| `set_current_version` | nothing to change (`000p-200-02`), then `000p-409-08` |

**The check when the change has its number (FR-045)**
1. The app of the credential must still be there. Otherwise 401.
2. If the right comes from the access to a lock, the access must still be enough, and `since` in `associations` must not be higher than the number of the newest change at step 2, before p2p-m read the body. Otherwise the answer is the 403 for a missing right, also if someone gave the access back in between.
3. p2p-m repeats the steps 5 to 7 against the state of that moment.

- Changes happen one after the other, for all p2p-m together. Nothing can change between this check and the end of the change.
- The command reads the number of the newest change at step 2, and puts it into `Right` (section 12). It never takes it from a later state. Reason: the access can end and come back while the body arrives.
- `since` is the number of the change that gave the access, or that last lowered it. A higher access keeps `since`. After an end, the access that someone gives back has a new `since`.
- An app needs no such number, because a deleted app never comes back.
- Rule 2 does not apply when an app asks for access or ends its own access, because this needs no right.
- For the master key, p2p-m compares the digest again. If it differs, the answer is 401. Section 12 has the types.

### Codes of each step

| Operation | Number | 1. Not ready | 2. Not proven | 3. Wrong kind | 4. Form | 5. and 6. Rights and existence | 7. State and content | 9. Outcome unknown |
|---|---|---|---|---|---|---|---|---|
| `create_app` | `0001` | `503-04` | none | none | `400-00`, `400-02` | none | `422-03` | `504-05` |
| `update_app` | `0002` | `503-06` | `401-03` | `403-0a` | `400-00`, `400-02` | `403-04`, `404-05` | `422-09` | `504-07` |
| `delete_app` | `0003` | `503-05` | `401-02` | `403-07` | `400-00` | `403-03`, `404-04` | none | `504-06` |
| `list_apps` | `0004` | `503-04` | `401-02` | `403-03` | `400-00` | none | none | none |
| `show_app` | `0005` | `503-05` | `401-02` | `403-06` | `400-00` | `403-03`, `404-04` | none | none |
| `create_lock` | `0006` | `503-07` | `401-03` | `403-04` | `400-00`, `400-02` | none | `422-06` | `504-08` |
| `update_lock` | `0007` | `503-06` | `401-03` | `403-0a` | `400-00`, `400-02` | `403-04`, `404-05` | `422-09` | `504-07` |
| `delete_lock` | `0008` | `503-05` | `401-02` | `403-07` | `400-00` | `403-03`, `404-04` | none | `504-06` |
| `list_locks` | `0009` | `503-04` | `401-02` | `403-06` | `400-00` | none | none | none |
| `show_lock` | `000a` | `503-05` | `401-02` | `403-06` | `400-00` | `403-03`, `404-04` | none | none |
| `list_associations` | `000b` | `503-04` | `401-02` | `403-03` | `400-00` | none | none | none |
| `set_access` | `000c` | `503-09` | `401-03` | `403-0b` | `400-00` | `403-04`, `403-05`, `404-06` | `422-08` | `504-0a` |
| `end_access` | `000d` | `503-05` | `401-02` | `403-08` | `400-00` | `403-03`, `403-07`, `404-04` | none | `504-06` |
| `show_policy` | `000e` | `503-05` | `401-02` | `403-06` | `400-00` | `403-03`, `404-04` | none | none |
| `publish_policy` | `000f` | `503-09` | `401-03` | `403-0b` | `400-00` | `403-04`, `404-05`, `404-0c` | `422-07`, `422-08` | `504-0a` |
| `delete_policy` | `000g` | `503-05` | `401-02` | `403-07` | `400-00` | `403-03`, `404-04` | `409-08` | `504-06` |
| `read_data` | `000h` | `503-05` | `401-02` | `403-06` | `400-00` | `403-03`, `404-04` | none | none |
| `change_data` | `000i` | `503-09`, and `503-0e` with step 4 | `401-02` | `403-0d` | `400-00` | `403-03`, `404-04` | `409-05`, `409-06`, `422-07`, `422-08` | `504-0a` |
| `share_policy` | `000j` | `503-07` | `401-03` | `403-04` | `400-00` | none | `422-05`, `422-06` | `504-08` |
| `list_shared_policies` | `000k` | `503-05` | `401-03` | `403-04` | `400-00` | none | none | none |
| `show_shared_policy` | `000l` | `503-05` | `401-02` | `403-03` | `400-00` | `404-04` | none | none |
| `delete_shared_policy` | `000m` | `503-06` | `401-02` | `403-04` | `400-00` | `403-03`, `404-05` | none | `504-07` |
| `read_policy_file` | `000n` | `503-06` | `401-02` | `403-04` | `400-00` | `403-03`, `404-05` | none | none |
| `read_shared_policy_file` | `000o` | `503-05` | `401-02` | `403-03` | `400-00` | `404-04` | none | none |
| `set_current_version` | `000p` | `503-09` | `401-04` | `403-06` | `400-00` | `403-05`, `404-07` | `409-08` | `504-0a` |
| `check_health` | `-` | none | none | none | none | none | none | none |

The answer of `check_health` has no state code, and the operation has none of these steps. The number of its function is only inside of the code (`commands.md`, section 5). It answers 200 or 503 with the health document. `create_app` has only the steps 1, 4, 7, 8, and 9.

Four (4) operations have two (2) codes with 400. If both apply, `400-00` wins.

| Operations | `400-02` | `400-00` |
|---|---|---|
| `create_app`, `create_lock` | A value in `metadata` is empty or not a text, or the metadata is too big. Too big means more than fifty (50) pairs, or a key or a text with more than five hundred (500) characters. | everything else, also an empty key in `metadata` |
| `update_app`, `update_lock` | `value` is not a text, or `key` or `value` has more than five hundred (500) characters. | everything else, such as a missing `key` or `value` |

## 10. Who can do what

How to read the tables:
- The number is the answer after the steps 1 to 4. Each 200 and 201 still needs the steps 6 to 9.
- A table without the column "No credential" takes the 401 from section 9.
- "App" means its secret. "Data pass" and "Publish pass" are valid passes.
- **As app** means the same answer as for the secret of the app with the same access.
- An unknown ID is an ID that never existed or that someone deleted. An app cannot see the difference.
- "Waits" means that the app has no access and that its request waits. A waiting request of an app that already has access changes nothing in these tables.

### Operations without a target

| Operation | No credential | App | Data pass | Publish pass | Master key |
|---|---|---|---|---|---|
| `create_app` | `0001-201-01` | same | same | same | same |
| `list_apps` | `0004-401-02` | `0004-200-05`, only itself | `0004-403-03` | `0004-403-03` | `0004-200-01`, all |
| `create_lock` | `0006-401-03` | `0006-201-01`, and it is the owner | `0006-403-04` | `0006-403-04` | `0006-201-01`, without an owner |
| `list_locks` | `0009-401-02` | `0009-200-05`, locks with `use` or more, and locks where its request waits | as app | `0009-403-06` | `0009-200-01`, all |
| `list_associations` | `000b-401-02` | `000b-200-05`, its own, and all of the locks that it owns | `000b-403-03` | `000b-403-03` | `000b-200-01`, all |
| `share_policy` | `000j-401-03` | `000j-201-01` or `000j-200-02`, for itself | `000j-403-04` | `000j-403-04` | `000j-201-01` or `000j-200-02`, without an app |
| `list_shared_policies` | `000k-401-03` | `000k-200-01`, all | `000k-403-04` | `000k-403-04` | `000k-200-01`, all |
| `check_health` | 200 or 503 | same | same | same | same |

- A filter such as `lock`, `app`, or `copied_from` with an ID that the caller cannot see gives an empty list with the same 200. No list has a code for "unknown".
- `copied_from` shows an app only locks where it has `read` or more.
- `search` keeps an item if one (1) of its texts contains the value. p2p-m compares both after `strings.ToLower`, so capital letters do not count. It looks at each text alone, and never at IDs.

  | Operation | Texts |
  |---|---|
  | `list_apps` | name, each key and each text of the metadata |
  | `list_locks` | name, description, each key and each text of the metadata |
  | `list_shared_policies` | name, description |

- An empty `search` counts as missing. Example: `search=BILL` finds the lock `Billing page`.
- `search` applies after the rights and before the pages. It never shows an item that the caller cannot see without it.
- `pending=true` shows an app only requests at locks that it owns.

### Operations on an app

| Operation | App, own ID | App, other or unknown ID | Data pass, publish pass | Master key, app is there | Master key, unknown ID |
|---|---|---|---|---|---|
| `show_app` | `0005-200-01` | `0005-403-03` | `0005-403-06` | `0005-200-01` | `0005-404-04` |
| `update_app` | `0002-200-01`, `0002-200-08` | `0002-403-04` | `0002-403-0a` | `0002-200-01`, `0002-200-08` | `0002-404-05` |
| `delete_app` | `0003-200-01` | `0003-403-03` | `0003-403-07` | `0003-200-01` | `0003-404-04` |

### Operations on a lock

| Operation | Unknown lock, or no access | Waits | `use` | `read` | `read_write` | `owner` |
|---|---|---|---|---|---|---|
| `show_lock` | `000a-403-03` | `000a-200-01`, view 1 | `000a-200-01`, view 2 | `000a-200-01`, view 3 | view 3 | view 3 |
| `update_lock` | `0007-403-04` | `0007-403-04` | `0007-403-04` | `0007-403-04` | `0007-403-04` | `0007-200-01`, `0007-200-08` |
| `delete_lock` | `0008-403-03` | `0008-403-03` | `0008-403-03` | `0008-403-03` | `0008-403-03` | `0008-200-01` |
| `show_policy` | `000e-403-03` | `000e-403-03` | `000e-403-03` | `000e-200-01` | `000e-200-01` | `000e-200-01` |
| `read_policy_file` | `000n-403-03` | `000n-403-03` | `000n-403-03` | `000n-200-01` | `000n-200-01` | `000n-200-01` |
| `publish_policy` | `000f-403-04` | `000f-403-04` | `000f-403-04` | `000f-403-04` | `000f-403-04` | `000f-201-01`, `000f-200-02` |
| `delete_policy` | `000g-403-03` | `000g-403-03` | `000g-403-03` | `000g-403-03` | `000g-403-03` | `000g-200-01` |
| `set_current_version` | `000p-403-05` | `000p-403-05` | `000p-403-05` | `000p-403-05` | `000p-403-05` | `000p-200-01`, `000p-200-02`, `000p-200-03` |
| `read_data` | `000h-403-03` | `000h-403-03` | `000h-403-03` | `000h-200-01` | `000h-200-01` | `000h-200-01` |
| `change_data` | `000i-403-03` | `000i-403-03` | `000i-403-03` | `000i-403-03` | `000i-200-01`, `000i-200-0b`, `000i-200-0c` | same as `read_write` |

The other credentials for the same operations:

| Operation | Data pass | Publish pass | Master key, lock is there | Master key, unknown lock |
|---|---|---|---|---|
| `show_lock` | as app | `000a-403-06` | `000a-200-01`, view 4 | `000a-404-04` |
| `update_lock` | `0007-403-0a` | `0007-403-0a` | as owner | `0007-404-05` |
| `delete_lock` | `0008-403-07` | `0008-403-07` | as owner | `0008-404-04` |
| `show_policy` | as app | `000e-403-06` | as owner | `000e-404-04` |
| `read_policy_file` | as app | `000n-403-04` | as owner | `000n-404-05` |
| `publish_policy` | `000f-403-0b` | as app | as owner | `000f-404-05` |
| `delete_policy` | `000g-403-07` | `000g-403-07` | as owner | `000g-404-04` |
| `set_current_version` | `000p-403-06` | `000p-403-06` | as owner | `000p-404-07` |
| `read_data` | as app | `000h-403-06` | as owner | `000h-404-04` |
| `change_data` | as app | `000i-403-0d` | as owner | `000i-404-04` |

What `show_lock` shows. `list_locks` shows the same without `versions`.

| View | Who | Fields beyond ID, name, description, metadata, and status |
|---|---|---|
| 0 | no access, and no request waits | nothing. `show_lock` refuses, and `list_locks` leaves the lock out |
| 1 | request waits | `access: none`, `asks_for` |
| 2 | `use` | `access`, `asks_for` if a request waits, `current_version`, `versions` with number, time, description, and facts |
| 3 | `read` or more | view 2, and `missing_data` in each version |
| 4 | master key | `current_version`, and `versions` as in view 3. No `access` and no `asks_for` |

Step 6 for a caller that passed step 5:

| What is not there | Answer |
|---|---|
| The version of `show_policy`, `delete_policy`, `read_policy_file`, `set_current_version` | `000e-404-04`, `000g-404-04`, `000n-404-05`, `000p-404-07` |
| The version or the data set of `read_data`, `change_data` | `000h-404-04`, `000i-404-04` |
| The shared policy that `publish_policy` names | `000f-404-0c` |

An app without the right gets the 403 also for a version that does not exist. It thus learns nothing about versions.

### `set_access`

Take the first row that fits. L is the access in the body. P is the access that the app in the address has now.

| # | Caller | Case | Answer |
|---|---|---|---|
| 1 | data pass, publish pass | any | `000c-403-0b` |
| 2 | app, own ID in the address | unknown lock | `000c-404-06` |
| 3 | app, own ID | L is P or less. This includes every L of an owner. | `000c-200-0c`. Nothing changes, and a waiting request stays. |
| 4 | app, own ID | L is more than P | `000c-200-02`. The request waits, and replaces the one before. If the waiting request already has the same access and the same reason, nothing changes: `asked_at` stays, and p2p-m saves and records nothing. |
| 5 | app, other ID | the caller does not own the lock, or the lock is unknown | `000c-403-04` |
| 6 | owner, other ID | the app is unknown | `000c-403-05` |
| 7 | owner, other ID | L is P or less | `000c-200-01`. A waiting request ends. |
| 8 | owner, other ID | L is more than P, and a waiting request asks for L or more | `000c-200-01`. The request ends. |
| 9 | owner, other ID | L is more than P, and no waiting request asks for L or more | `000c-403-05` |
| 10 | master key | the lock or the app is unknown | `000c-404-06` |
| 11 | master key | everything else | `000c-200-01`. A waiting request ends. |

- The order of access is none, `use`, `read`, `read_write`, `owner`.
- The rows 8 and 11 can still get `000c-422-08` if L is more than P (FR-030). `data-model.md`, section 16, has the limits.
  - If L is `owner`, the number and the space of the locks of the new owner count, also for the master key.
  - If P is none, the bundle gets one (1) more association. Any L then gets `000c-422-08` if the bundle is full, also from the master key.
  - A request that only waits (row 4) adds nothing to the bundle, so no limit stops it. No limit stops a lower access.

### `end_access`

Take the first row that fits.

| # | Caller | Case | Answer |
|---|---|---|---|
| 1 | data pass, publish pass | any | `000d-403-08` |
| 2 | app, own ID | unknown lock, or no access and no waiting request | `000d-404-04` |
| 3 | app, own ID | it is an owner | `000d-403-07` |
| 4 | app, own ID | everything else | `000d-200-01`. Access and request end. |
| 5 | app, other ID | the caller does not own the lock, or the lock is unknown | `000d-403-03` |
| 6 | owner, other ID | the app is unknown, or has no access and no waiting request | `000d-404-04` |
| 7 | owner, other ID | everything else, also if the app is an owner | `000d-200-01` |
| 8 | master key | the lock or the app is unknown, or no access and no waiting request | `000d-404-04` |
| 9 | master key | everything else, also for the last owner | `000d-200-01` |

### Operations on a shared policy

| Operation | App | Data pass, publish pass | Master key | Unknown ID, app and master key |
|---|---|---|---|---|
| `show_shared_policy` | `000l-200-01` | `000l-403-03` | `000l-200-01` | `000l-404-04` |
| `read_shared_policy_file` | `000o-200-01` | `000o-403-03` | `000o-200-01` | `000o-404-04` |
| `delete_shared_policy` | `000m-200-01` for its own, else `000m-403-03` | `000m-403-04` | `000m-200-01` | `000m-404-05` |

For `delete_shared_policy`, 404 comes before the 403 for a missing right. This reveals nothing, because every app can list all shared policies. For apps and locks it is the other way round.

## 11. Test vectors

These secrets are for tests only. A Go program (toolchain 1.26.12) made all values. A second program in Python with only `hmac` and `hashlib` gave the same texts and digests for the vectors 1 to 4, the master key, and the admin secret. Go alone made the signing keys. The second signing key is the published pair of RFC 8032, test 1.

**Vector 1**, the bytes 0 to 31. The 32 bytes: `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f`

| Kind | Text | Digest |
|---|---|---|
| `app_secret` | `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | `0deca3c57845012646af4be5b68f8b30410e022f1f69884ef2eb11bae0525805` |
| `app_pass` | `p2p_ap_xHJj-pAQouAQMIL3BSd_tljR7UwAbkxch7c4_KP__CU` | `a9c418b5e8549f053cea3d6e108ac1d950abd9f98b11903f6bd5930a569ac91f` |
| `data_pass` | `p2p_dp_Xp3IIYOcBzaDwmENtubie8wj1FTkuBGgPWIS5TfsOA8` | `7c448dd25635a8b67a6ecad45e1647f61d3a23a829b5dad560f723f71015784c` |
| `publish_pass` | `p2p_pp_MF5XdHZ4hKwZybb-linejtVCRfjG2N45bBsDQirjonA` | `28795dfedd17bd0757b831310cce94f7acbdec8169b70e239dd8422d4d7e9858` |

**Vector 2**, 32 bytes 0xff. The texts have many `_` and `-`. The 32 bytes: `ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff`

| Kind | Text | Digest |
|---|---|---|
| `app_secret` | `p2p_as___________________________________________8` | `9fb7c5e35f3623c1b91b16e89e474fcb2adddd89356f53403d071f082ac1a68f` |
| `app_pass` | `p2p_ap_S-_DfrqzY80vFipeE5VXy-cRzCxiZnsJ-0lMHOeiybc` | `6cfd9dabcc105f1a44271eb51d93d83518e3be56fdfb4e12a67e7b468ff73f09` |
| `data_pass` | `p2p_dp_akVLAoHW3tjbbTF4c54xpmCnbWewssWR2FpDLtLxqdA` | `6fa17f63f16c853700fe2e95514cf64270d5e7d3cb8ae8ea100ab6299d5ae861` |
| `publish_pass` | `p2p_pp_8MT35qfKPNYh7-T_pQqDXWoEbK3OfMXztlKLgLq3xyM` | `84ae616ef3b6bdbaa30696975deeb5a9874452c7bb20a8b9087f607a03bb958d` |

**Vector 3**, the example secret of the API. The 32 bytes: `11700c3cb134d34d34d34d34d34d34d34d34d34d34d34d34d34d34d34d34d34d`

| Kind | Text | Digest |
|---|---|---|
| `app_secret` | `p2p_as_EXAMPLE000000000000000000000000000000000000` | `be857396dd68930948bacf8fcce7cee32bb7ea6eb60e75db981e534c4dd9182e` |
| `app_pass` | `p2p_ap_YoZLlHdHnUzXE0CecQ__zSOw3Obu_wbaLgJMN42uKUo` | `3a56f686883e892e8045c5ad147e2f760e5616eeae63918b0f3dfc51d47f5734` |
| `data_pass` | `p2p_dp_oG4WiVoMKL7umW_BHs-MA5AFXnPFxR0o-QUIMpvVCgE` | `2f68b3ef591bc9df57f727385a1bdb84c7f0ef8c1f9aa1ddbb6d0c24d2a0b7dd` |
| `publish_pass` | `p2p_pp_mXfTA50cUfmKqkonmanPnlo_4cbz-CGznC-hpaYC_yU` | `08a3383a8b98030e5568c0077546f844dba1d00edd96a526359611934837b377` |

**Vector 4**, SHA-256 of the text `p2p test secret 4`. The 32 bytes: `122f20910b23f27284b88ac138fef907966a099042b8078931f9f5f28d6c248b`

| Kind | Text | Digest |
|---|---|---|
| `app_secret` | `p2p_as_Ei8gkQsj8nKEuIrBOP75B5ZqCZBCuAeJMfn18o1sJIs` | `11e3a308bb64dc4ac7d59f96538ac1781b3d8a878b5702f7a1548b89358bc2d5` |
| `app_pass` | `p2p_ap_JME5fGAwFSDSyXaI4CnWgUKw8x0mXSFnKKu9RL_DFnQ` | `7dc0e4b554d2eee93b52dc26eddbeb02672c4526230c94e3506a2836ac3437a4` |
| `data_pass` | `p2p_dp_0ADuVjwklDRbHC1oMXuMuDWrldApdEoV3x2Dz7SgsoA` | `4f879883c3520745853b48a3a37b0bce5f037dfd3400c8e03d6af0ce900b66d1` |
| `publish_pass` | `p2p_pp_J_CWilm93HtbuZfo6BYZE8RiJKourijf72UtGLjfrh4` | `92d6b5a683b32de6699d83e68b4bec6a819f66276f5f0c5943b0d6667f06f6a7` |

**Master key and admin secret**, both with the bytes 0 to 31

| Kind | Text | Digest |
|---|---|---|
| `master_key` | `p2p_mk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | `367dabe26d536aa8a5cbd15ce4257f93c92d473b9c9745f98f4630dbf52fc361` |
| `admin_secret` | `p2p_ad_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | `ef1029f290c2be0edd24feb64f33b9aad4d168e5943b4b719c6256982b10f47f` |

**Signing keys**

| Seed | Signing key | Check key |
|---|---|---|
| the bytes 0 to 31 | `p2p_sk_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | `A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=` |
| test 1 of RFC 8032, `9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60` | `p2p_sk_nWGxne_9WmC6hEr0kuwsxERJxWl7MmkZcDusAxyuf2A` | `11qYAYKxCrfVS/7TyWQHOg7hcvPapiMlrwIaaPcHURo=` |

**Texts that the form check must refuse**

| Text | Why |
|---|---|
| `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh` | forty-two (42) characters |
| `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8A` | forty-four (44) characters |
| `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=` | padding |
| `p2p_as_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh9` | the lowest two (2) bits of the last character are not zero. A decoder without strict mode accepts it. |
| `p2p_as_+AECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | standard base64 |
| `P2P_AS_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | capital letters in the prefix |
| `p2p_xx_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` | unknown prefix |
| vector 1 with `\n` at the end or after character 20 | line break. The strict decoder of Go accepts both. |

The value of `pass_digest` in the examples of `p2p-d.openapi.yml` is the digest of the app pass in vector 3. This pass belongs to the example secret in `p2p-m.openapi.yml`.

## 12. For the code

These names are in `internal/p2p-d/domain/v1/credential` of the repository `p2p-d`. p2p-m uses them through its copy of the shared code.

```go
type Kind string
type Digest [32]byte
type Text struct{ value string }

func New(kind Kind, random [32]byte) Text
func Parse(value string) (Text, bool)
func FromHeader(values []string) (text Text, found, valid bool)
func (t Text) Kind() Kind
func (t Text) Digest() Digest
func (t Text) Derive(pass Kind) (Text, error)
func (t Text) Reveal() string
func (t Text) String() string
func (t Text) GoString() string
func Hide(text string) string

func NewSigningKey(seed [32]byte) (file string, check string)
func ParseSigningKey(file string) (ed25519.PrivateKey, bool)

type Caller struct {
	Kind   Kind
	App    string
	Digest Digest
}

type Right struct {
	App     string
	Lock    string
	Counter uint64
}
```

- `Kind` has the words of section 1, and `none`. `Parse` does the form check for all six (6) prefixes.
- `FromHeader` does the steps 1 to 3 of section 4. `found` is false if step 1 or 2 fails. `valid` is false if step 1, 2, or 3 fails. If `valid` is false, `text` is empty, and its `Kind` is `none`.
- `String` and `GoString` give only the prefix, such as `p2p_as_[hidden]`. Only `Reveal` gives the text. Only `create_app`, the commands of `p2p` that make credentials, and the host commands call it.
- **A struct never has a `Text` in a field with a small first letter.** Reason: `fmt` cannot call `String` there, so `%v` prints the secret.
- `Derive` works only for an `app_secret`, and only gives the three (3) passes.
- The package does not read random bytes itself. The caller gives them, so that tests can use the vectors.
- `Hide` does the replacement of section 3. No other package has a function for this.
- The package does not import `regexp`, because the domain must not. `Parse`, `FromHeader`, and `Hide` look at the characters themselves. Their result is exactly the one of the expressions in the sections 1 and 3, for every text.
- `NewSigningKey` gives the text `p2p_sk_...` and the check key. `ParseSigningKey` does the form check with the prefix `p2p_sk_`. `Parse` refuses this prefix, so that no signing key can become a credential.
- **The caller goes with the change from the command to the database.** The command makes `Caller` at step 2 of section 9, from the values of the header. Its input has no types of the domain, because a port does not import the domain. `App` is empty for the master key. `create_app` makes a `Caller` with the kind `none` and nothing else.
- **`Right` goes the same way**, if the right comes from the access to a lock. `Counter` is the number of the newest change that the command read at step 2 of section 9. Example: `Right{App: "app_k3v9q2m7", Lock: "lock_b7x4t1n8", Counter: 4711}`.
- When the change has its number, p2p-m looks up `Caller.Digest` again, except for the kind `none`. If it does not belong to this app or to the master key any more, the answer is 401. Then it compares `since` with `Right.Counter`.
- `Caller.Digest` never goes into a log or a record. A record takes `Kind` and `App`.
- The guard is a module of its own, so it has its own copy of the form check for `p2p_ap_`. Its test uses the vectors.
