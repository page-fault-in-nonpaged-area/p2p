# Results

What the tests showed for each success criterion of [spec.md](../specs/001-p2p-authorization/spec.md). [README.md](README.md) says how to run sections 2 to 4 again.

- **Programs:** p2p-d `372ade6`, p2p-m `fca4901` with Postgres 18.7, OPA v1.23.3, Go 1.26.12.
- **Before Postgres:** the comparison with OPA (section 3), the faults against OPA (section 4), and SC-003 ran on 2026-12-23, most of it with p2p-d `e9cf23d`, and with the p2p-m of that time, which kept its state in files. After that, the way in which a node decides did not change. Section 6 has more about the states.
- **Machine:** a virtual machine with 20 processors and 12 GB of memory, on a laptop. Other people work on it too. During the speed comparison, the faults, and SC-003, nothing else of p2p ran on it.
- **Date:** 2026-12-23 to 2026-12-25.

## 1. In short

- **Passed:** ten (10) of the twelve criteria: SC-003 to SC-012. SC-007 and SC-010 ran with two (2) nodes.
- **Open:** speed (SC-001) and reliability (SC-002).
- **Speed:** In all five checks, p2p-d answered about three to four times as many questions each second as OPA in the fastest setup that we found. This is no proof for SC-001 yet: three of ten rounds ran, and OPA differed from itself by much more than 5%.
- **Reliability:** p2p-d gave no wrong answer in any fault, and never crashed. SC-002 is still open, because it wants ten rounds of each fault, and most faults ran one time. In 15 of 18 rows, p2p-d meets the targets (section 4).
- **Delivery:** every change reached all of 20 nodes within 6.7 seconds, and 10 are allowed. SC-005 asked for 100 nodes until 2026-12-25. On this machine, small changes reached 100 nodes within 6.1 seconds, but the replacement of 100,000 entries needed 13.3 seconds.
- **p2p-m on Postgres:** it serves 100 requests each second, alone and with three p2p-m on one database. At most, it made 189 small changes each second. No kill, no freeze, and no outage of the database cost a confirmed change (section 5).
- **Not tried:** a real storage such as R2 or S3. All tests use a test server for S3, except one small run against Garage (sections 6 and 7).

**Two (2) points need the project owner:**
- **A run against a real storage**, R2 or S3 ([tasks.md](../specs/001-p2p-authorization/tasks.md), T052). It needs keys.
- **A review by a person from outside of the project** of the passes, the signatures, and the secrets (T055).

## 2. Every success criterion

| Criterion | How it is proven | Result |
|---|---|---|
| SC-001 speed | `run.sh`, section 3 | **Open.** p2p-d was 2.9 to 4.3 times as fast as OPA in the five checks, and the lower end of each 95% range is above 1. But three rounds ran, not ten, and OPA differed from itself by more than 5% |
| SC-002 reliability | `faults`, `TestCompare`, section 4 | **Open.** No wrong answer and no crash in any fault. Against OPA, one to six rounds ran, not ten. In 15 of 18 rows, p2p-d meets the targets. In the other three, it answers 0.03 to 0.05 seconds later than OPA after a start |
| SC-003 mistake of a team | `faults`, `TestMistakeOfOneTeam`, with `-long -alone` | **Passed.** 12.2 million questions in ten minutes, all right, the longest after 42 ms. The limit is 200 ms |
| SC-004 never open by accident | The tests of `pkg/guard` in p2p-d, and `e2e`, `TestEveryReasonOfTheGuard`, with both real programs | **Passed.** The block stayed closed in all 182 failure cases of the package, and for every reason that a real node or a false one can cause |
| SC-005 delivery | `e2e`, `TestDeliveryToManyNodes`, with `-long -alone` | **Passed with 20 nodes.** Three rounds of each part. The limit is 10 seconds. Each small change reached all nodes within 5.9 seconds, and the replacement of 100,000 entries within 6.2. While another app wrote 127 to 141 MiB in each minute, it was 6.2 and 6.7 seconds. **More nodes, with an earlier form of this test:** Each small change reached 100 nodes within 6.1 seconds. The replacement reached 99% of them after 13.1 to 13.3 seconds: it costs each node 1.6 seconds of work, and the machine has 20 processors for 100 nodes. While another app wrote 100 MiB in each minute, only 74 nodes fitted into the memory. Small changes then needed 7.4 seconds at most, and the replacement 19.0 to 23.7, because each node had 3.5 seconds of work |
| SC-006 cut off | `TestANodeThatIsCutOffForADay` in p2p-d, and `faults`, `TestCutOff` | **Passed with a simulated clock:** 24 hours and two (2) restarts. The real program was cut off for two (2) minutes |
| SC-007 taking access away | `e2e`, `TestTakingAccessAway` | **Passed with two (2) nodes.** One change is enough, also for several versions. In the test of SC-005, the removal of one entry reached 20 nodes within 6.1 seconds, and 100 nodes within 6.0 |
| SC-008 secrets | `e2e`, `TestNoSecretAnywhere`. `TestSearchFindsEveryForm` shows that the search finds each form of a secret | **Passed**, five (5) times. Nothing found in 4 MB of answers, logs, records, files, and requests to the storage. One more run ended before its search: many other checks ran on the machine, and the health check of p2p-m did not answer within one (1) second |
| SC-009 small package | `pkg/guard/readme_test.go` in p2p-d counts the lines of the example | **Passed** |
| SC-010 stepping in | `e2e`, `TestTakingAccessAway`, counts the requests with the master key | **Passed with two (2) nodes.** SC-005 has the times with 20 nodes |
| SC-011 size | The check `memory` of the comparison, section 3 | **Passed.** p2p-d needed at most 896 MB in one round, also while someone replaced 100,000 entries. An earlier run of the same day had 895 MB. OPA needed 4,526 MB |
| SC-012 versions | `e2e`, `TestOtherVersionsChangeNothing`, with `-long` for the search after the deletion | **Passed.** Nothing of the deleted versions was left after 10 min 10 s. None of 71,520 answers about the other version was wrong |

## 3. Speed against OPA (SC-001, SC-011)

Three rounds of each of the five checks. TLS and decision records are on for both systems, and each system has four processors. The numbers are the middle round, and the brackets have the 95% range.

| Check | p2p-d, questions per second | OPA | The same OPA, measured a second time | p2p-d to OPA | OPA to itself |
|---|---|---|---|---|---|
| `entries-100k` | 36,776 | 10,250 | 11,558 | **3.4** (1.9 to 5.8) | 1.04 (0.66 to 1.64) |
| `entries-1m` | 32,778 | 11,284 | 9,889 | **2.9** (1.6 to 5.3) | 0.93 (0.64 to 1.35) |
| `locks-10k` | 45,997 | 10,457 | 9,970 | **4.3** (1.8 to 10.2) | 0.91 (0.30 to 2.77) |
| `change-one` | 34,681 | 10,860 | 8,721 | **3.2** (3.1 to 3.4) | 0.86 (0.62 to 1.20) |
| `change-all` | 35,204 | 10,774 | 9,854 | **3.5** (2.6 to 4.7) | 1.02 (0.67 to 1.57) |

| Check | Processor time for each question, p2p-d | OPA | 99% of the answers within, p2p-d | OPA | Highest memory, p2p-d | OPA |
|---|---|---|---|---|---|---|
| `entries-100k` | 95 µs | 390 µs | 0.68 ms | 17 ms | 103 MB | 1,324 MB |
| `entries-1m` | 102 µs | 354 µs | 0.57 ms | 72 ms | 799 MB | 1,196 MB |
| `locks-10k` | 87 µs | 382 µs | 0.72 ms | 56 ms | 239 MB | 1,005 MB |
| `change-one` | 99 µs | 367 µs | 0.59 ms | 12 ms | 107 MB | 833 MB |
| `change-all` | 100 µs | 370 µs | 2.6 ms | 16 ms | 144 MB | 879 MB |

The times are from the phase with half of the load that OPA can take.

- **OPA with the default of Go** ran only in the first check, and answered 9,654 questions each second. p2p-d answered 3.7 times as many (2.9 to 4.8).
- **All answers were right**, 50 million of them.
- **Why this does not prove SC-001.** SC-001 allows a difference of 5% between OPA and itself, and wants ten rounds. The test machine is a virtual machine on a laptop, and its processor changes its speed all the time. Even so, in each check the slowest round of p2p-d was at least 2.2 times as fast as the fastest round of OPA.
- **Changes.** In `change-one` and `change-all`, the answers of p2p-d showed 45 of 48 changes, and those of OPA 41 and 42 of 51. If one look brings two changes, it counts as one.
- **Why OPA is slow for one answer in 100.** About half of this time comes from the garbage collector of Go: at full load of the first check, 99% of the answers came within 27 ms with `GOGC=400`, and within 47 ms with the default. We do not know where the other half comes from. Another buffer for the decision records (`buffer_type: event`) and smaller uploads did not make it better.

**One policy with 1,000 rules** (`rules`), two rounds. With the rules as a table, p2p-d answered 41,220 and 42,783 questions each second, and OPA 13,216 and 11,734. With a loop over all rules, p2p-d answered only 3,249 and 3,007. So a long list of rules belongs into a table.

**The size of SC-011** (`memory`), one round. p2p-d needed at most 896 MB and answered 18,060 questions each second. OPA needed 4,526 MB and answered 5,640.

### What each check does

| Check | What both systems do |
|---|---|
| `entries-100k` | Look up one entry in a data set of 100,000 entries: may this caller change an event in this project? |
| `entries-1m` | The same with 1,000,000 entries |
| `locks-10k` | Ask about one lock out of 10,000, a random one for each question |
| `change-one` | The first check, while one entry changes every five seconds |
| `change-all` | The first check, while someone replaces the complete data set every five seconds |
| `rules` | One policy with 1,000 rules. It does not count for SC-001, because Starlark tries such rules in turn. `node` has the rules as a table, and `node-loop` tries them in a loop |
| `memory` | The content of SC-011: 10,001 locks and more than 20,000 versions, while someone replaces 100,000 entries |

`node` is p2p-d as the project delivers it. On four processors, one version then gets only two decisions at the same time, one lock four, and all locks together 16. This keeps one team from slowing down all others.

### What is not the same on both sides

- p2p-d checks a pass with a signature for each question. OPA here lets everybody ask who reaches its port, because its own check of the caller (`system.authz`) would cost it more time.
- OPA gets the setup that was the fastest one with right answers in our tries. `opa/setups.json` has it for each check, and `opa/tried.json` has everything that we tried. These tries were short, and other work ran on the machine at the same time.
- OPA runs with `GOGC=400` here, except in `entries-1m` and `memory`. The garbage collector of Go then runs less often, so OPA is faster and needs more memory. `opa-default` is OPA with the default of Go. A node has no such setting.
- The program of OPA is the official one, which its project built with a newer version of Go.
- The questions come from the same machine, on other processors. `cmd/empty` shows that the generator can send many more questions than both systems can answer.

## 4. Faults against OPA (SC-002)

SC-002 asks for ten rounds of each fault, and one hour for fault 3. This table has one (1) round of each fault, and six (6) rounds of fault 12, and one minute for fault 3. `faults` also runs every fault one time against p2p-d alone and checks more there: 38 tests passed. One of them failed at first, because it still expected what p2p-m did before 2026-12-24 with a damaged `root`. We corrected the test, not the program, and it then passed two (2) times. Three more tests need `-opa` or `-long`, and did not run this time.

| Fault | Runs | Unanswered, p2p-d | OPA | Wrong answers, p2p-d | OPA | Newest bundle after, p2p-d | OPA | Crashes, p2p-d | OPA |
|---|---|---|---|---|---|---|---|---|---|
| 1. start without a saved bundle | 1 + 1 | 0% | 0% | 0 | 0 | 0.5 s | 0.4 s | 0 | 0 |
| 2. restart without the storage | 1 + 1 | 0% | 0% | 0 | 0 | 1.3 s | 3.4 s | 0 | 0 |
| 3. a long time without the storage | 1 + 1 | 0% | 0% | 0 | 0 | 1.3 s | 6.3 s | 0 | 0 |
| 4. damaged and foreign and broken bundles | 1 + 1 | 0% | 0% | 0 | 0 | 5.3 s | 5.4 s | 0 | 0 |
| 5. an older bundle comes back | 1 + 1 | 0% | 0% | 0 | 115,281 | 5.3 s | 5.4 s | 0 | 0 |
| 6. the disk is full | 1 + 1 | 0% | 0% | 0 | 0 | 5.3 s | 5.3 s | 0 | 0 |
| 6. the saved bundle is damaged | 1 + 1 | 0% | 0% | 0 | 0 | 0.3 s | 0.5 s | 0 | 0 |
| 7. policies without an end | 1 + 1 | 0% | 0% | 0 | 0 | 5.3 s | 5.4 s | 0 | 0 |
| 8. changes during a slow policy | 1 + 1 | 0% | 0.011% | 0 | 0 | 5.3 s | 6.6 s | 0 | 0 |
| 9. one thousand changes | 1 + 1 | 0% | 0% | 0 | 0 | 4.9 s | 4.6 s | 0 | 0 |
| 10. a new data set of one million entries | 1 + 1 | 0% | 0.021% | 0 | 0 | 8.3 s | 10.1 s | 0 | 0 |
| 11. the receiver of the records is silent | 1 + 1 | 0% | 1.495% | 0 | 0 | 5.3 s | 5.5 s | 0 | 0 |
| 12. stop while busy | 6 + 6 | 2.318% | 2.199% | 0 | 0 | 0.5 s | 1.2 s | 0 | 0 |
| 12. stop without a new bundle | 6 + 6 | 1.659% | 1.944% | 0 | 0 | 0.4 s | 0.5 s | 0 | 0 |
| 13. kill and restart | 1 + 1 | 2.124% | 2.015% | 0 | 0 | 0.5 s | 1 s | 0 | 0 |
| 13. kill without a new bundle | 1 + 1 | 1.416% | 1.844% | 0 | 0 | 0.3 s | 0.5 s | 0 | 0 |
| 14. hostile questions | 1 + 1 | 0% | 3.989% | 0 | 0 | 5.3 s | 5.9 s | 0 | 0 |
| 15. two times too many questions | 1 + 1 | 53.777% | 88.831% | 0 | 0 | 5.6 s | 10.9 s | 0 | 0 |

Neither system crashed in any fault.

**Where p2p-d misses the target.** SC-002 allows p2p-d ten percent (10%) more time than OPA, and 0.1 percentage points more unanswered questions. p2p-d is outside of that in three (3) of the 18 rows.
- **Fault 12, a stop, with a new bundle.** 2.32% against 2.20%. In the three rounds with the last programs, it was 2.32% against 2.29%, and in the three rounds before, 2.29% against 2.19%. Without a new bundle, p2p-d is faster than OPA.
- **Fault 13, a kill, with a new bundle.** 2.12% against 2.02%. Without a new bundle, p2p-d is faster than OPA.
- **Fault 1, a start without a saved bundle.** 0.45 s against 0.40 s. We do not know the cause yet.

A node looks for a newer bundle before its first answer (FR-053), and SC-002 does not count this wait against p2p-d. We think that it is the reason in faults 12 and 13, but we did not measure it separately. For faults 1 and 13, three older rounds with earlier states of the same day show the same, so this is not chance.

**Fault 12, a stop, was worse before.** With the programs before the last change, p2p-d left 2.97% unanswered with a new bundle and 2.43% without one, and OPA 2.31% and 1.84%. The HTTP library looks only every 0.1 seconds whether the last connection has ended, one time for each of the two ports. Both services now end a connection without a request themselves.

**One round is not enough for a single row.** In the three older rounds, 8,760 questions arrived each second, and these rows of OPA were different: it left 78 to 80% unanswered in fault 8, 74 to 76% in fault 11, and at most 0.02% in fault 14.

**What the columns count**
- *Unanswered*: every question without an answer within 200 ms, and every refusal because of overload.
- *Wrong answers*: a test in plain Go knows the right answer to each question, and which bundles the system can use at that moment.
- *Newest bundle after*: the time until every answer comes from the newest bundle again. Both systems look for a bundle every five seconds. The change always comes directly after a look of OPA, so the times of faults 4 to 7 are close to their highest value for both.
- The questions arrive at a steady rate, half of what the slower system can handle: here 6,798 each second, the same for both systems. Only fault 15 is different.

**What to know about single faults**
- **Fault 4.** p2p-d gets six kinds of damage, and OPA three, because a bundle of OPA is one file.
- **Fault 5.** Somebody puts an older bundle with a right signature back. p2p-d keeps its newer one and tells the health check. OPA takes the older bundle, so its answers are those of the older one. It has no rule about the order of bundles.
- **Fault 7.** The six policies are not the same in both systems, because Rego cannot loop forever. p2p-d ends four of them after less than 0.1 ms, so they cost it less than a normal question costs OPA.
- **Fault 8.** While a slow policy runs, OPA cannot finish a change of its data, and lets no new question begin until it has finished (`v1/storage/inmem/inmem.go`: `Commit` waits for all readers). p2p-d puts a new bundle beside the old one, and running questions keep the old one.
- **Fault 11.** With its default buffer for records, OPA packs records under a lock that every decision needs (`v1/plugins/logs/sizeBuffer.go`). If the receiver does not answer, this can take most of its time. With the setting `buffer_type: event`, OPA left at most 0.01% of the questions unanswered in two older rounds.
- **Faults 8 and 12.** p2p-d gets higher limits here, five (5) seconds and 10,000,000 steps for each decision. With the limits that the project delivers, it would stop the slow policy after 100 ms.
- **Faults 12 and 13.** The share counts over 24 seconds, the same for both systems. In fault 12 with a new bundle, 2.32% of p2p-d are 0.56 seconds without an answer, and 2.20% of OPA are 0.53 seconds.
- **Fault 15.** Two times as many questions arrive as each system can handle. Both must refuse or lose about half of them. p2p-d stays below 200 ms for all its answers, and OPA does not. This run does not show that a node refuses early with 429. `TestFault15RefusesAtOnce` does.

## 5. p2p-m on Postgres

Since 2026-12-24, p2p-m keeps everything in Postgres. Before, it kept its state in files of its own. The way in which a node decides did not change, so section 3 still holds.

**100 requests each second.** The project owner wants p2p-m to serve this. The test had 1,000 apps and 10,000 locks. For 60 seconds, 100 requests arrived each second. 27 of them were changes: single entries, new versions, access, new apps, and now and then a data set of 20,000 entries. The database wrote to a real disk, and nothing else ran on the machine. Every request succeeded, except two (2) that replaced the same data set at the same time and rightly got a 409.

| | One p2p-m | Three p2p-m on one database |
|---|---|---|
| A change of one entry, median | 9.5 ms | 9.2 ms |
| The same, 99% within | 60 ms | 35 ms |
| The same, the longest | 82 ms | 67 ms |
| Reading a lock, median, and 99% within | 5.4 ms, 15 ms | 5.6 ms, 13 ms |
| A new data set of 20,000 entries, median | 0.30 s | 0.29 s |
| From a change until its bundle is in the storage, median, and longest | 1.0 s, 1.2 s | 1.5 s, 3.0 s |
| Highest memory of each p2p-m | 103 MB | 88 MB |

Three p2p-m need longer for the storage. If another p2p-m sent the last bundle, the next one waits a second, so that no older bundle can arrive after a newer one.

**The highest rate.** The same data, and 1, 10, or 40 clients that send the next request at once after each answer, for 20 seconds each. Every request succeeded.

| | One p2p-m | Three p2p-m on one database |
|---|---|---|
| Changes of one entry, each second | 189 | 165 |
| The same, median with 10 clients | 50 ms | 54 ms |
| Reading a lock, each second | 508 | 553 |

More p2p-m do not make changes faster, because all changes go one after the other through one row of the database. They help if one of them fails.

**Large changes and answers.** The same machine, one p2p-m, while 50 small requests arrived each second.

| What | Time | Highest memory of p2p-m | What the small changes of others noticed |
|---|---|---|---|
| Store 100,000 entries | 1.6 s | 99 MB | 28 ms at most |
| Store 1,000,000 entries | 15.7 s | 659 MB | 0.5 s at most |
| Replace all of 1,000,000 entries by others | 18 to 21 s, on a busy machine | 603 MB | 1.3 s at most |
| 8 clients read 1,000,000 entries again and again | 5.8 s each | 1,047 MB | 0.2 s at most |
| 12 clients read a lock with 6,000 versions, 40 MB for each answer | 1.9 s each | 387 MB | not measured |
| Everything large at the same time: 1,000,000 new entries, 8 clients that read 1,000,000 entries, and 8 that read a lock with 3,000 versions | 18 s for the new entries | 1.6 GB | not measured |

Before we set a memory limit for the Go runtime, the last row needed 3.1 GB, and a container with 2 GB would have ended p2p-m.

**How we tried to break it.**

| What | How | Result |
|---|---|---|
| The new p2p-m answers as the one before Postgres | Both get the same requests one after the other, and a program compares each answer, each record, and each decision of a node. It is not published | 87,151 requests, 32,907 of them changed something. They try every operation with every credential. We found one mistake of the new program and repaired it. Three more runs with other requests found nothing, the last one with the programs above. The program also found all six (6) mistakes that we put in on purpose |
| The rules without HTTP and without a database | The same random calls go to the rules before Postgres and to the new ones. It is not published either | 643,973 calls. The only difference is one that we want: a search with broken UTF-8 now gets a 400 |
| The tables, the triggers, and all tests of p2p-m | Postgres 15 and 18 | passed on both. The tables and triggers alone also ran on 16 and 17 |
| Three p2p-m that die, freeze, and lose the database | A test that is not published, 12 runs on Postgres 15 and 18 | 34 kills, 59 times frozen for up to 40 seconds, 72 lost connections, 16 kills and restarts of Postgres, 15 times a Postgres that hangs, and 10 times no free connection. No confirmed change was lost, and every bundle in the storage was the exact state of its number. The longest time without a successful change was 40.5 s, while Postgres hung for 40 s |
| A Postgres that confirms before it writes (`synchronous_commit = off`) | 6 kills of Postgres | Before our repair, 30 of 513 confirmed apps were gone. Now p2p-m sets this itself, and none of 341 was gone |
| The cable of a p2p-m is cut in the middle of a change | Containers with a network of their own, Postgres 15 | The others go on after 13 s |
| Unusual settings of Postgres | 19 settings, such as another form of dates or a time limit | None of them changes what p2p-m stores or answers |
| Connections and copies | PgBouncer in the modes `session` and `transaction`, every kind of TLS, and `pg_dump` with `pg_restore`, also from 15 to 18 | All work. A copy that lacks released changes always stops p2p-m, as it should |

**Not tried:** Aurora, Cloud SQL, a Postgres with a second server behind it, a loss of power, and an update from one release of p2p-m to the next.

## 6. Other numbers

| What | How | Result |
|---|---|---|
| Every operation and every state code of both APIs, asked from outside | `e2e`, `TestEveryOperation` | 23 of 23 for p2p-d, 211 of 211 for p2p-m |
| The guide [quickstart.md](../specs/001-p2p-authorization/quickstart.md), sections 3 to 11, step by step | `specs/001-p2p-authorization/tools/quickstart.py` | 490 checks, none wrong |
| Both container images with their compose files and with several p2p-m on one database, from a clean checkout. Also every command of both guides for operators | a program that is not published | 289 checks, none wrong |
| Memory of these containers, with little data | the same | p2p-m at most 28 MB, a node at most 33 MB, without the page cache of the files |
| A new container of a node, from `docker compose up` to its first right answer | the same | 1.2 s |
| Killing p2p-m at random moments | `TestRandomLives` in p2p-m, with `P2P_TEST_LIVES=45`, on Postgres 15 and 18 | 488 kills in 4,426 changes that happened, 142 faults of the storage, and 1,247 times a lost statement or answer of the database. No change was lost that p2p-m had confirmed |
| Random inputs for all readers of foreign bytes | the tests in p2p-d and p2p-m that begin with `Fuzz` | 65 tests for 25 seconds each. The tests that got few inputs in this time ran again for 30 to 60 seconds, without the search for smaller inputs that held them up. Together 24.8 million inputs, and no finding. Earlier states had about 156 million more inputs |
| The final programs against Garage, a storage that speaks S3 | `e2e`, `TestStorage`, with `-storage` and `-small` | Every answer was right, with 63 requests. p2p-m released two (2) bundles and cleaned up, and two nodes decided with them. The test signs each request again, so this does not show that Garage accepts the signatures of p2p itself |
| All tests of p2p-m from a fresh clone, as its README says | `make test` and `make race`, with the Postgres that they start in Docker | All passed, 5,322 with the race detector, and none was skipped. Both containers and their network were gone afterwards, also after a mistake and after Ctrl-C |
| Two threads that use the same memory at the same time | the race detector of Go, over all tests of both programs, also with Postgres | nothing found |
| Known weaknesses in the libraries | `govulncheck ./...` in both programs, the guard, and the proof | none (database of 2026-12-16) |

**Which programs had which test.** The programs above ran all tests of both repositories, the tests in `e2e`, and SC-005 with 20 nodes. p2p-m also ran all of its tests with the race detector. These ran earlier:
- **The tests in `faults`, the guide, both images, the random kills, both comparisons with the p2p-m before Postgres, and the highest rate in section 5**, on 2026-12-25, with p2p-m `6abe77c`. Since then, only this changed in p2p-m: the tables refuse a version number that no bundle can hold, and a new series stops at this number.
- **The race detector over all tests of p2p-d**, on 2026-12-25, with p2p-d `840158f`. It ran again over the packages that changed after that.
- **SC-005 with 100 nodes, and the row "Everything large at the same time" of section 5**, on 2026-12-25, with p2p-m `55c6405`. After that, a last review found four (4) small mistakes in answers about large locks, and we repaired them.
- **The other parts of section 5, except the highest rate**, on 2026-12-24 and 2026-12-25, while we repaired what they found.
- **Section 3, and the comparison with OPA in section 4**, on 2026-12-23, with p2p-d `e9cf23d`. The parts `rules` and `memory` and most faults had p2p-d `f8b5418`. Since then, only this changed in p2p-d: a batch of records that somebody else already sent does not mix with the next one, entries become a file faster, and code went away that only the earlier p2p-m used.
- **SC-003, and the long search of SC-012**, on 2026-12-23, with p2p-d `1454ca1`.

## 7. What this page does not prove

- **A real storage** (T052). All results come from a test server for S3 on the same machine, except one small run against Garage (section 6). [README.md](README.md) has one command for R2 and S3, and it needs keys from the project owner. A real storage answers more slowly, so changes reach the nodes later than here.
- **A review from outside** (T055). Nobody outside of the project has reviewed the signatures, the passes, and the secrets.
- **Ten rounds of the speed comparison** (T049), here only three, on a machine that is quiet and always equally fast. They take about seven (7) hours.
- **Ten rounds of all faults** (T051). They take about 24 hours, because the storage is away for one hour in each round of fault 3. In section 4, this outage lasts one minute. The hour ran one time for p2p-d alone, with an earlier state of the same day (`9ec56f4`): 3.6 million questions, none wrong or without an answer, and the newest bundle one (1) second after the return.
- **Large changes for 100 nodes at the same time.** SC-005 no longer asks for this. The test needs 17 GB of free memory and about 45 processors (`-nodes 100`).
- **Other machines.** The ratios to OPA can differ on another processor, and with a real network between the apps and the node.
- **A move of the database to a second host.** The tests copy it into another database on the same machine.
- **A loss of power.** The tests kill programs, but they never cut the power of a disk.
