#!/usr/bin/env bash
# Shows how many questions the generator can ask, with a server that does nothing. Compare it with the rate of the faster system: it must be at least two times that.
# Usage, in the folder with bin/ and work/: prove-generator.sh <processors of the server> <processors of the generator> [threads] [connections]
set -euo pipefail
taskset -c "$1" bin/empty -listen 127.0.0.1:28443 -certificate work/keys/server.crt -key work/keys/server.key & server=$!
trap 'kill $server; wait $server 2>/dev/null || true' EXIT
sleep 1
ask() {
    taskset -c "$cpus" bin/load -workload work/entries-100k -address 127.0.0.1:28443 -authority work/keys/ca.crt -threads "$threads" -connections "$connections" \
        -form '{"system":"empty","path":"/v1/data/locks/{lock}/allow"}' -phases "$1" | jq -c 'select(.phase and .phase != "warm") | {phase, rate, per_second, p50_us, p99_us, late_p99_us, idle_share, unsent, wrong}'
}
cpus=$2 threads=${3:-6} connections=${4:-60}
ask '[{"name":"warm","seconds":1},{"name":"fixed","rate":20000,"seconds":3},{"name":"fixed","rate":60000,"seconds":3},{"name":"full","seconds":4}]'
