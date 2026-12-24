# How to go on with p2p with ultracode

This page is for the main session, which starts the agents. The rules for each agent are in [plan.md](./plan.md#rules-for-everyone-who-changes-the-code), and the work is in [tasks.md](./tasks.md). A task with a tick is finished.

## Before the first run

1. The three repositories `p2p`, `p2p-d`, and `p2p-m` lie side by side, and the session starts in `p2p`.
2. This machine has Go 1.26, Python 3, `rsync`, and a C compiler for the race detector.
3. A test machine with Linux is there. It needs `ssh` without a password, `bash`, `flock`, and Go 1.26 in the path or in `~/p2p-run/go`:

   ```sh
   export P2P_TEST_HOST=me@host
   ```

   The tests of `p2p-m` also need a Postgres there, version 15 or newer. `P2P_TEST_DATABASE` on the test machine names its address. Each test makes a database of its own in it.

4. The list is right:

   ```sh
   python3 specs/001-p2p-authorization/tools/tasks.py check
   ```

## The order to give

Type this in Claude Code, in the repository `p2p`:

> ultracode: go on with p2p as in specs/001-p2p-authorization/workflow.md.

`/speckit-implement` also works. It reads the same `tasks.md`, and must follow this page. `/speckit-converge` compares the code with the documents, and adds a task for everything that is missing.

## One round

Repeat this until no task is left.

1. **Ask what can start.**

   ```sh
   python3 specs/001-p2p-authorization/tools/tasks.py next --max 8
   ```

   The answer is JSON with four lists: `lanes` (ready), `later` (ready, but over the maximum), `alone` (exclusive or long), and `needs_a_person`.
2. **Start the workflow** `p2p-build` with this JSON as `args`, and add `work`, an empty folder for the copies. Give it as a JSON value, not as text:

   ```text
   Workflow({ name: "p2p-build", args: { lanes: [ ... ], work: "/path/to/an/empty/folder" } })
   ```

   Each lane gets one builder in a copy of its own, and then a second agent who attacks and repairs the result.
3. **Read the reports.** First settle every entry in `contractProblems`, and write the decision into the contract. If it changes what p2p does, ask the project owner first.
4. **Put the copies together.** Take the files that `take` names from the copy of each lane. For everything in `deviations`, compare the file with the repository and with the other lanes.
5. **Run everything again**, now for the complete repository:

   ```sh
   tools=specs/001-p2p-authorization/tools
   $tools/remote.sh ../p2p-d gate-d 'go vet ./... && go test -count=1 ./...'
   $tools/race.sh ../p2p-d gate-d ./...
   make -C ../p2p-d standards
   ```

   The same for `p2p-m`. After a change of the shared code, first run `make -C ../p2p-m shared`.

   For `p2p-m`, the test machine must have `P2P_TEST_DATABASE`. A skipped test counts as a failure there.
6. **Tick and save.** Commit only if the project owner allowed commits.

   ```sh
   python3 specs/001-p2p-authorization/tools/tasks.py tick T001 T002
   ```

7. **Do the lanes under `alone` yourself**, one after the other, while no workflow runs. `P2P_ALONE=1` takes the whole test machine.

A lane that is not finished stays open, and the next round starts it again with only its open tasks. After the second failed round, stop and look for the mistake in the documents.

## Limits

| Limit | Value | Why |
|---|---|---|
| Lanes in one run | 8 | With their second agents, this is what one person can still read and put together |
| Commands at the same time on the test machine | 6 (`P2P_SLOTS`) | Its processors and its memory |
| Measurements | alone (`P2P_ALONE=1`) | Other work changes the numbers |

## Agent teams instead of a workflow

The same list works for an agent team: one member for each lane from `tasks.py next`, and one more member who only checks. Give each member the text of its lane (`tasks.py show T001 T002`) and the rules in `plan.md`. The lead settles the open points, puts the copies together, and ticks.

## When something goes wrong

| What you see | What to do |
|---|---|
| Two lanes changed the same declaration | Compare both with the repository. Keep the one that the contract needs, and run the tests of both lanes |
| A shared format is wrong | Correct the contract first, then the code and its examples, and run the tests of every package that uses it |
| `remote.sh` waits for a long time | All places are in use. Look for a test that does not end. Stop only processes that this project started |
| A workflow stopped in the middle | Start it again with `resumeFromRunId`. Finished agents are not started again |
| A success criterion is missed | Report the numbers. The project owner decides |
