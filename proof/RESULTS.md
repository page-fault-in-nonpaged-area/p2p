# Results

What the tests showed for each success criterion of [spec.md](../specs/001-p2p-authorization/spec.md). [README.md](README.md) says how to run sections 2 to 4 again.

- **Programs:** p2p-d `e9cf23d`, p2p-m `afba43e`, OPA v1.23.3, Go 1.26.12. Section 5 says which numbers come from an earlier state.
- **Machine:** a virtual machine with 20 processors and 12 GB of memory, on a laptop. Other people work on it too. During the speed comparison, the faults, and SC-003, nothing else of p2p ran on it.
- **Date:** 2026-12-23.

## 1. In short

- **Passed:** nine (9) of the twelve criteria: SC-003, SC-004, and SC-006 to SC-012. SC-007 and SC-010 ran with two (2) nodes.
- **Open:** speed (SC-001), reliability (SC-002), and delivery to 100 nodes (SC-005).
- **Speed:** p2p-d answered about three times as many questions each second as OPA in the fastest setup that we found, and about four times as many as OPA with its default. This is no proof for SC-001 yet: only one of five checks ran with three of ten rounds, and OPA differed from itself by much more than 5%.
- **Reliability:** p2p-d gave no wrong answer in any fault, and never crashed. SC-002 is still open, because it wants ten rounds of each fault, and most faults ran one time. In 16 of 18 rows, p2p-d meets the targets (section 4).
- **Not tried:** a real storage such as R2 or S3. All tests use a test server for S3 (section 6).

**Two (2) points need the project owner:**
- **A run against a real storage**, R2 or S3 ([tasks.md](../specs/001-p2p-authorization/tasks.md), T052). It needs keys.
- **A review by a person from outside of the project** of the passes, the signatures, and the secrets (T055).

## 2. Every success criterion

| Criterion | How it is proven | Result |
|---|---|---|
| SC-001 speed | `run.sh`, section 3 | **Open.** p2p-d was 3.2 times as fast as OPA in the first check, with a 95% range of 1.5 to 6.7. Three rounds ran, not ten, and OPA differed from itself by more than 5% |
| SC-002 reliability | `faults`, `TestCompare`, section 4 | **Open.** No wrong answer and no crash in any fault. Against OPA, one to three rounds ran, not ten. In 16 of 18 rows, p2p-d meets the targets. In the other two, it answers 0.03 and 0.05 seconds later than OPA after a start |
| SC-003 mistake of a team | `faults`, `TestMistakeOfOneTeam`, with `-long -alone` | **Passed.** 12.2 million questions in ten minutes, all right, the longest after 42 ms. The limit is 200 ms |
| SC-004 never open by accident | The tests of `pkg/guard` in p2p-d, and `e2e`, `TestEveryReasonOfTheGuard`, with both real programs | **Passed.** The block stayed closed in all 182 failure cases of the package, and for every reason that a real node or a false one can cause |
| SC-005 delivery | `e2e`, `TestDeliveryToAHundredNodes` | **Open.** The test machine has too little memory for 100 nodes, and too few processors for 100 large replacements at the same time. In three runs with earlier programs of the same day, 32 to 89 nodes had each small change after 7.6 seconds at most, and 12 to 17 nodes had a replacement of 100,000 entries after 9.2 seconds at most. The limit is 10 seconds |
| SC-006 cut off | `TestANodeThatIsCutOffForADay` in p2p-d, and `faults`, `TestCutOff` | **Passed with a simulated clock:** 24 hours and two (2) restarts. The real program was cut off for two (2) minutes |
| SC-007 taking access away | `e2e`, `TestTakingAccessAway` | **Passed with two (2) nodes.** One change is enough, also for several versions. The time with 100 nodes is open, see SC-005 |
| SC-008 secrets | `e2e`, `TestNoSecretAnywhere`. `TestSearchFindsEveryForm` shows that the search finds each form of a secret | **Passed**, five (5) times. Nothing found in 4 MB of answers, logs, records, files, and requests to the storage. One more run ended before its search: many other checks ran on the machine, and the health check of p2p-m did not answer within one (1) second |
| SC-009 small package | `pkg/guard/readme_test.go` in p2p-d counts the lines of the example | **Passed** |
| SC-010 stepping in | `e2e`, `TestTakingAccessAway`, counts the requests with the master key | **Passed with two (2) nodes.** The time with 100 nodes is open, see SC-005 |
| SC-011 size | The check `memory` of the comparison, section 3 | **Passed.** p2p-d needed at most 896 MB in one round, also while someone replaced 100,000 entries. An earlier run of the same day had 895 MB. OPA needed 4,526 MB |
| SC-012 versions | `e2e`, `TestOtherVersionsChangeNothing`, with `-long` for the search after the deletion | **Passed.** Nothing of the deleted versions was left after 10 min 10 s. None of 71,520 answers about the other version was wrong |

## 3. Speed against OPA (SC-001, SC-011)

Three rounds of the first check, `entries-100k`. TLS and decision records are on for both systems, and each system has four processors. The table has the middle round, and in brackets the lowest and the highest one:

| System | Questions per second | Processor time for each | 99% of the answers within, at half of the load that OPA can take | Highest memory |
|---|---|---|---|---|
| **p2p-d** | 38,426 (31,647 to 41,496) | 91 µs | 0.61 ms | 104 MB |
| OPA with `GOGC=400` | 11,609 (9,170 to 14,281) | 343 µs | 24 ms | 1,283 MB |
| The same OPA, measured a second time | 10,470 (9,345 to 12,459) | 381 µs | 24 ms | 1,356 MB |
| OPA with the default of Go | 8,709 (8,655 to 9,747) | 457 µs | 37 ms | 288 MB |

- **p2p-d against OPA:** 3.2 times as many questions each second, with a 95% range of 1.5 to 6.7. Against OPA with the default of Go, 4.1 times as many (2.9 to 5.8).
- **All answers were right**, 12 million of them.
- **Why this does not prove SC-001.** OPA against itself gives 0.93, with a range of 0.37 to 2.31. SC-001 allows a difference of 5%. The test machine is a virtual machine on a laptop, and its processor changes its speed all the time. Even so, the slowest round of p2p-d was 2.2 times as fast as the fastest round of OPA.
- **Why OPA is slow for one answer in 100.** About half of this time comes from the garbage collector of Go: at full load, 99% of the answers came within 27 ms with `GOGC=400`, and within 47 ms with the default. We do not know where the other half comes from. Another buffer for the decision records (`buffer_type: event`) and smaller uploads did not make it better.

**One policy with 1,000 rules** (`rules`), two rounds. With the rules as a table, p2p-d answered 41,220 and 42,783 questions each second, and OPA 13,216 and 11,734. With a loop over all rules, p2p-d answered only 3,249 and 3,007. So a long list of rules belongs into a table.

**The size of SC-011** (`memory`), one round. p2p-d needed at most 896 MB and answered 18,060 questions each second. OPA needed 4,526 MB and answered 5,640.

**The checks `entries-1m`, `locks-10k`, `change-one`, and `change-all` have not run with these programs yet.**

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

SC-002 asks for ten rounds of each fault, and one hour for fault 3. This table has one (1) round of each fault, and three (3) rounds of fault 12, and one minute for fault 3. `faults` also runs every fault one time against p2p-d alone and checks more there: 37 tests passed, and none failed.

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
| 12. stop while busy | 3 + 3 | 2.294% | 2.195% | 0 | 0 | 0.5 s | 1.3 s | 0 | 0 |
| 12. stop without a new bundle | 3 + 3 | 1.628% | 1.937% | 0 | 0 | 0.4 s | 0.4 s | 0 | 0 |
| 13. kill and restart | 1 + 1 | 2.124% | 2.015% | 0 | 0 | 0.5 s | 1 s | 0 | 0 |
| 13. kill without a new bundle | 1 + 1 | 1.416% | 1.844% | 0 | 0 | 0.3 s | 0.5 s | 0 | 0 |
| 14. hostile questions | 1 + 1 | 0% | 3.989% | 0 | 0 | 5.3 s | 5.9 s | 0 | 0 |
| 15. two times too many questions | 1 + 1 | 53.777% | 88.831% | 0 | 0 | 5.6 s | 10.9 s | 0 | 0 |

Neither system crashed in any fault.

**Where p2p-d misses the target.** SC-002 allows p2p-d ten percent (10%) more time than OPA, and 0.1 percentage points more unanswered questions. p2p-d is outside of that in two (2) of the 18 rows. Three older rounds with earlier states of the same day show the same, so this is not chance.
- **Fault 13, a kill, with a new bundle.** 2.12% against 2.02%. A node looks for a newer bundle before it answers (FR-053), and SC-002 does not count this wait against p2p-d. Without a new bundle, p2p-d is faster than OPA.
- **Fault 1, a start without a saved bundle.** 0.45 s against 0.40 s. We do not know the cause yet.

**Fault 12, a stop, is repaired.** Before the last change of the programs, p2p-d left 2.97% unanswered with a new bundle, and OPA 2.31%. Now it is 2.29% against 2.19%, and without a new bundle 1.63% against 1.94%. The HTTP library looks only every 0.1 seconds whether the last connection has ended, one time for each of the two ports. Both services now end a connection without a request themselves. With a new bundle, p2p-d is only just within the allowed 0.1 percentage points. The rest is its look for a newer bundle before the first answer (FR-053), which SC-002 does not count.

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
- **Faults 12 and 13.** The share counts over 24 seconds, the same for both systems. In fault 12 with a new bundle, 2.29% of p2p-d are 0.55 seconds without an answer, and 2.19% of OPA are 0.53 seconds.
- **Fault 15.** Two times as many questions arrive as each system can handle. Both must refuse or lose about half of them. p2p-d stays below 200 ms for all its answers, and OPA does not. This run does not show that a node refuses early with 429. `TestFault15RefusesAtOnce` does.

## 5. Other numbers

| What | How | Result |
|---|---|---|
| Every operation and every state code of both APIs, asked from outside | `e2e`, `TestEveryOperation` | 23 of 23 for p2p-d, 207 of 207 for p2p-m |
| The guide [quickstart.md](../specs/001-p2p-authorization/quickstart.md), sections 3 to 11, step by step | `specs/001-p2p-authorization/tools/quickstart.py` | 447 checks, none wrong |
| Both container images with their compose files, from a clean checkout | a program that is not published | 206 checks, none wrong |
| Memory of the programs in these containers, with little data | the same | p2p-m at most 27 MB, a node at most 36 MB |
| A new container of a node, from `docker compose up` to its first right answer | the same | 1.7 s on a quiet machine, 3.0 s while many other checks ran |
| p2p-m inside of 2 GB: a new version with 1,000,000 entries | by hand | 39 s, at most 1,263 MB |
| p2p-m inside of 2 GB: 100 wrong contracts of 1 MiB at the same time | by hand | at most 253 MB |
| Killing p2p-m at random moments | `TestRandomLives` in p2p-m, with `P2P_TEST_LIVES` | 603 kills in 1,452 changes that happened, and 4,653 faults of the storage. No change was lost that p2p-m had confirmed |
| Random inputs for all readers of foreign bytes | the tests in p2p-d and p2p-m that begin with `Fuzz` | 64 tests for 30 seconds each, together 30 million inputs, and no finding. States of the last day had about 126 million more inputs |
| Known weaknesses in the libraries | `govulncheck ./...` in both | none (database of 2026-12-16) |

**Failed runs of the proof.** Four runs of the end-to-end tests failed this evening, and we found no mistake of the programs in them:
- One stopped at a health check that took longer than one second, see SC-008 in section 2.
- In two, `TestEveryOperation` counted a record that arrived two times as an error. This can happen when a stop interrupts `send_records`, and `records.md` allows it (chapter 2.5). It happened with the last programs and with the ones before. In 120 extra stops, no record was missing. The proof now accepts an identical record that arrives after the stop began, and nothing else.
- The message of one run was not kept, so we only suspect the same cause.

After the last repair of the proof, 15 complete runs passed, up to three at the same time. Ten (10) of them had the last programs, and five (5) the ones before.

**Which programs had which test.** The last change is the faster stop of both services. With this last state ran: all tests of both repositories, the end-to-end tests, and all 206 checks of both images. Fault 12 ran a few minutes earlier. After it, only the moment changed when the time limit of a stop begins.

The speed, the memory, all other faults, the random kills, and the random inputs ran one to two hours before, with p2p-d `f8b5418` and p2p-m `bf9fe77`. After them, only the code changed that accepts and ends connections. For each request, it now also takes a lock that belongs to this one connection. We have not measured yet what this costs.

These ran two to three hours before that, with p2p-d `1454ca1` and p2p-m `19a3667`: SC-003, the long search of SC-012, the guide, the 1.7 seconds of a new container, and the two rows about p2p-m with 2 GB. After them, only these parts of the programs changed:
- A name in a policy file can only have the letters `a` to `z` and `A` to `Z`, digits, and `_`.
- p2p-m makes no save by itself any more after an outage of the storage.
- Both images hold the licences of their libraries.

## 6. What this page does not prove

- **A real storage** (T052). All results come from a test server for S3 on the same machine. [README.md](README.md) has one command for R2 and S3, and it needs keys from the project owner. A real storage answers more slowly, so changes reach the nodes later than here.
- **A review from outside** (T055). Nobody outside of the project has reviewed the signatures, the passes, and the secrets.
- **Ten rounds of the speed comparison** (T049), on a machine that is quiet and always equally fast. They take about seven (7) hours.
- **Ten rounds of all faults** (T051). They take about 24 hours, because the storage is away for one hour in each round of fault 3. In section 4, this outage lasts one minute. The hour ran one time for p2p-d alone, with an earlier state of the same day (`9ec56f4`): 3.6 million questions, none wrong or without an answer, and the newest bundle one (1) second after the return.
- **100 nodes at the same time** (T054). They need 17 GB of free memory and about 45 processors.
- **Other machines.** The ratios to OPA can differ on another processor, and with a real network between the apps and the node.
- **A move of p2p-m to a second host.** The tests move it to another folder on the same machine.
- **A loss of power.** The tests kill programs, but they never cut the power of a disk.
