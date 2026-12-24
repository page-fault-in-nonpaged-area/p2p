# Proof over both programs

This module tests p2p-d, p2p-m, and the guard together. It uses them only from outside, as a team or a stranger would. It also compares p2p-d with OPA v1.23.3. [RESULTS.md](RESULTS.md) has the results.

The folders `p2p-d` and `p2p-m` must lie next to `p2p`, because the tests and tools build the programs from there.

| Folder | What it shows |
|---|---|
| `lab` | Starts the real programs with TLS, a storage that speaks S3, a receiver of records, and a scheduler. All tests here use it |
| `e2e` | Every operation and every state code against the API files, rights of each level, delivery to nodes, secrets, versions, and the guard |
| `faults` | The faults of SC-002, with the same faults against OPA |
| `cmd`, `opa`, `policies`, `question`, `tally` | The speed comparison (SC-001, SC-011) |

## Run the tests

- The tests need Go 1.26 and the S3 server `versitygw` in the `PATH`. Install it with `go install github.com/versity/versitygw/cmd/versitygw@v1.12.0`.
- While the repositories are private, set `GOPRIVATE=github.com/page-fault-in-nonpaged-area/*`.

```
go test ./lab ./e2e/...           # 2 to 3 minutes
go test ./e2e -long -timeout 60m  # also waits until the files of deleted versions are gone
go test ./e2e -long -alone -run TestDeliveryToAHundredNodes -timeout 60m -v  # SC-005. Only on a quiet machine
```

- The test with 100 nodes needs 17 GB of free memory, and about 45 processors. A replaced data set of 100,000 entries costs each node up to two (2) seconds of processor time, and all nodes do this work at the same time.
- On a smaller machine, it starts as many nodes as fit, says how many, and skips the result. Without `-alone`, it uses only a tenth of the processors.
- Every program listens only on addresses of the own machine that begin with `127.`, and every file is in a temporary folder.
- `lab/other.go` writes bundles that p2p-m would never write, such as one with a wrong signature. Only for this, the tests use `pkg/contract` and `pkg/credential` of p2p-d.

## Run the faults

Each fault of [SC-002](../specs/001-p2p-authorization/spec.md) has a test with its number, such as `TestFault05OlderBundle`. While the fault happens, a load asks questions and checks every answer against plain Go.

```
go test ./faults -timeout 30m                               # every fault once, against p2p-d only
go test ./faults -alone -timeout 30m                        # the same, and also judges times. Only on a quiet machine
go test ./faults -opa <program> -run TestCompare -timeout 4h  # the same faults against OPA, 3 rounds
```

- For a comparison that counts, add `-long` and a longer `-timeout`. Then it runs 10 rounds, and the outage of fault 3 lasts one (1) hour in each of them. `TestLongOutage` does this hour once for p2p-d alone.
- `-results <file>` writes one line of JSON for each run. With `-run 'TestCompare/Fault(01|02)'`, you can split a comparison into parts that write to the same file. Such a part does not measure the rate, so give all parts the same `-rate`.
- `-rate <number>` sets the questions each second. Without it, the comparison first measures what the slower system can do, and takes half of it. It measures after 40 seconds of full load, because many processors run faster for the first half minute.
- `TestMistakeOfOneTeam` (SC-003) also takes `-rate`. Give it half of the questions that `node` answers in the check `entries-100k` of the speed comparison.
- `TestFault06FullDisk` puts the data folder on a small volume of Docker (64 MB in memory), so it needs Docker and the image `alpine:3.23`. Without Docker it skips.
- `TestCutOff` (SC-006) cuts a node off for two (2) minutes. `-cut-off 24h` makes it a full day.

## Run against a real storage

All other tests use a test server for S3. `TestStorage` also runs against a real storage, such as Cloudflare R2 or Amazon S3. It shows how this storage answers, and how fast p2p-m and one node are with it.

You need Linux and everything from "Run the tests", also `versitygw`. Use a machine with a good connection and a right clock. The test uses no proxy.

**1. Make two new, empty buckets.** One is for the bundle, and one is for the own part of p2p-m. Turn on no versioning, no object lock, and no rule that deletes objects.

**2. Make a key for these two buckets only.** It must read, list, write, and delete objects, and nothing else. You can also use one key for each bucket.

- R2: an API token of R2 with the permission "Object Read & Write", for these two buckets only. Cloudflare then shows an access key ID and a secret access key.
- S3: a user with an access key and this policy. Put in the names of your buckets:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {"Effect": "Allow", "Action": "s3:ListBucket", "Resource": ["arn:aws:s3:::BUCKET-1", "arn:aws:s3:::BUCKET-2"]},
    {"Effect": "Allow", "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"], "Resource": ["arn:aws:s3:::BUCKET-1/*", "arn:aws:s3:::BUCKET-2/*"]}
  ]
}
```

**3. Write two files outside of the repository.** Only you may read them:

```
mkdir -m 700 ~/p2p-storage
cd ~/p2p-storage
touch key.yml places.yml
chmod 600 key.yml places.yml
```

`key.yml` has the key:

```yaml
access_key_id: YOUR-KEY-ID
secret_access_key: YOUR-SECRET
```

`places.yml` has the two places. `credentials_file` is the complete path of `key.yml`, and `~` does not work there:

```yaml
bundle:
  endpoint: https://ACCOUNT-ID.r2.cloudflarestorage.com
  region: auto
  bucket: BUCKET-1
  credentials_file: /home/YOU/p2p-storage/key.yml
own_part:
  endpoint: https://ACCOUNT-ID.r2.cloudflarestorage.com
  region: auto
  bucket: BUCKET-2
  credentials_file: /home/YOU/p2p-storage/key.yml
```

- R2 shows the endpoint in the settings of the bucket. Leave out the name of the bucket at its end.
- For S3, the endpoint is `https://s3.REGION.amazonaws.com`, and the region is the one of the bucket, such as `eu-central-1`.
- The file has no `folder`, because the test makes a folder of its own.

**4. Run this command in the folder `proof`:**

```
go test ./e2e -run TestStorage -storage ~/p2p-storage/places.yml -v -timeout 30m
```

This longer command also waits until the files of a deleted version are gone from the storage. It takes 10 to 15 minutes more:

```
go test ./e2e -run TestStorage -storage ~/p2p-storage/places.yml -v -long -timeout 90m
```

- The test first checks both files. If something is wrong, it says what, and sends nothing.
- Then it lists, writes, reads, and deletes one (1) small object in each bucket. If one of these requests fails, the test stops there. The message says which bucket and which request it was.
- Against the test server, it takes one (1) minute. A real storage answers more slowly, so expect some minutes.
- It sends about 3,800 requests: 1,650 PUTs, 1,590 DELETEs, 560 GETs, and 13 lists. It writes about 40 MB and reads about 40 MB. The storage can charge a small amount for this.

**5. Send the output.** It has two tables: the answers of the storage, and the times of p2p-m and one node. The line after them says whether everything was right. If the run failed, send the lines above the tables too.

- The output has no endpoint, no bucket, no account, and no key. In their place it says `(hidden)`.
- "(wrong)" stands after an answer that p2p cannot use in this place. This is a result too, so send it.
- 429 means "too many requests". In the row with the fast PUTs, it is a right answer.
- p2p-m writes at most one time in each second, and a node looks every five (5) seconds. Times up to about six (6) seconds until the node decides are thus normal. The limit is 10 seconds (SC-005).
- To test R2 and S3, make a `places.yml` for each, and run the command two times. The first table is always about the bucket of `bundle`.

**6. Clean up.** Near its beginning, the output names a folder, such as `p2p-proof-1a2b3c4d`. The test works only in this folder, in both buckets, and deletes it at its end, also after a failure. Then it says for each bucket that the folder is empty. It asks one time for a bucket with a random name, which does not exist.

If you stopped the test with Ctrl-C, if it was killed, or if the output says so, up to 1,500 objects are still there. Delete the folder in both buckets. The [AWS CLI](https://aws.amazon.com/cli/) can do this for S3 and for R2. Put in the folder from the output, your buckets, and your endpoint. The first command asks for the key, the secret, and the region:

```
aws configure --profile p2p-proof
aws s3 rm s3://BUCKET-1/p2p-proof-1a2b3c4d/ --recursive --profile p2p-proof --endpoint-url https://ACCOUNT-ID.r2.cloudflarestorage.com
aws s3 rm s3://BUCKET-2/p2p-proof-1a2b3c4d/ --recursive --profile p2p-proof --endpoint-url https://ACCOUNT-ID.r2.cloudflarestorage.com
```

- After such an end, also delete the folders `/tmp/TestStorage*` and `/tmp/p2p-lab-*` on your machine. The first ones name your endpoint and your buckets, but have no key for the storage.
- When you need no more runs, delete the key, the two buckets, and the folder `~/p2p-storage`. `aws configure` also wrote the key into `~/.aws/credentials`.

## Compare the speed

One command, in the folder `proof`. `<folder>` is any folder for the programs, the data, and the results:

    ./run.sh <folder> once      # 1 round of every check, to see that all answers are right
    ./run.sh <folder> short     # 3 rounds, about an hour, for a first look
    ./run.sh <folder> full      # 10 rounds, about 7 hours, counts for SC-001. It ends with 3 rounds of SC-011
    ./run.sh <folder> memory    # only the 3 rounds of SC-011

The folder `p2p-d` must lie next to `p2p`, because the tools build it and use its packages. OPA is built one time.

The check `memory` needs 8 GB of free memory, because OPA needs more than 4.5 GB in it. Each system runs in a container that gets at most 7 GB. `-memory` changes this limit.

The setups of OPA in `opa/setups.json` were the fastest ones in short tries. Other work ran on the machine at the same time. In runs of about a minute, OPA was faster with `GOGC=400` than with the default of Go, and needed more memory. So `opa` has this setting, and `opa-default` is the same setup without it. The checks `entries-1m` and `memory` keep the default, because the test machine does not have enough memory. Run `./choose.sh <folder>` on a quiet machine first, and write the fastest ones there.

The command builds everything, makes the data, runs all checks, and prints a page with the losses first. `<folder>/results/<time>/` then holds the page, one JSON line for each run, the setups, and the policies. The questions are in `<folder>/work/<check>/`.

### Parts

| Folder | What it does |
|---|---|
| `cmd/gen` | Makes the data, the questions, and the bundles of both systems. The expected answers come from plain Go, not from one of the systems |
| `cmd/storage`, `cmd/receiver` | The S3 storage and the receiver of records, one program each for both systems |
| `cmd/load` | Asks the questions and checks each answer completely |
| `cmd/run` | Starts one system at a time in a container, runs all phases, and writes one line |
| `cmd/report` | Makes the page from the lines |
| `cmd/empty` | A server that does nothing, to prove that the generator is not the limit |
| `opa` | `setups.json` has the setup of each check. `tried.json` has everything that was tried |

### Rules of a run

- Both systems get the same processors, the same memory, and an empty folder for their data.
- Before the timing, a run asks each question once, and also asks with an app that cannot use the lock, without a pass, with the pass of another app, with a pass that nobody has, and with a text that is no pass.
- The phases are: warm-up with full load, full load, and then 50 percent and 75 percent of what OPA can do.
- Many processors run faster for the first half minute after a pause. So the warm-up takes 30 seconds, and the full load comes directly after it. Both systems then run at the speed that the processor can hold.
- After the stop, the receiver must have exactly the records of all answers. The run compares the number and a sum of the hashes of all decision IDs.
- A run is void if other work uses more than one processor. Then it is repeated.
- The order changes in each round. OPA runs two times in each round, and the second one is the control. A check counts only if OPA differs from itself by less than 5 percent in questions per second, and by less than 10 percent in times.
