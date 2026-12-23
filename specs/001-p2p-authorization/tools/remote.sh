#!/usr/bin/env bash
# remote.sh <folder> <lane> <command>
# Copies a folder to the test machine and runs a command in it, such as
#   P2P_TEST_HOST=me@host remote.sh ../p2p-d records 'go test ./internal/...'
# P2P_TEST_HOST  user and host of the test machine, for ssh without a password
# P2P_SLOTS      how many commands can run there at the same time (6)
# P2P_LIMIT      seconds until a command is stopped (600)
# P2P_ALONE=1    takes all places, for a measurement
# Everything on the test machine is below ~/p2p-run. If ~/p2p-run/go is there, it is the Go that runs.
set -euo pipefail

host=${P2P_TEST_HOST:?set P2P_TEST_HOST to user@host}
from=$(realpath "$1")
lane=$2
shift 2
[[ $lane =~ ^[a-z0-9][a-z0-9_.-]*$ ]] || { echo "remote.sh: a wrong name of a lane: $lane" >&2; exit 2; }

ssh -o BatchMode=yes "$host" "mkdir -p p2p-run/lanes/$lane p2p-run/slots p2p-run/tmp"
rsync -a --delete --exclude .git --exclude /tmp/ -e 'ssh -o BatchMode=yes' "$from/" "$host:p2p-run/lanes/$lane/"

printf -v settings 'lane=%q slots=%q limit=%q alone=%q command=%q' \
  "$lane" "${P2P_SLOTS:-6}" "${P2P_LIMIT:-600}" "${P2P_ALONE:-0}" "$*"
ssh -o BatchMode=yes "$host" "$settings bash -s" <<'REMOTE'
set -u
run=$HOME/p2p-run
cd "$run/lanes/$lane" || exit 2
if [ -x "$run/go/bin/go" ]; then
  export GOROOT=$run/go PATH=$run/go/bin:$PATH
fi
export PATH=$run/bin:$PATH GOPATH=$run/cache/gopath GOCACHE=$run/cache/gocache GOMODCACHE=$run/cache/mod TMPDIR=$run/tmp
export GOTOOLCHAIN=local GIT_TERMINAL_PROMPT=0 GOPRIVATE='github.com/page-fault-in-nonpaged-area/*'
if [ "$alone" = 1 ]; then
  exec {queue}>"$run/slots/queue"
  flock "$queue"
  for i in $(seq 1 "$slots"); do
    exec {place}>"$run/slots/$i"
    flock "$place"
  done
  exec timeout "$limit" bash -c "$command" </dev/null
fi
export GOFLAGS=-p=6
exec {queue}>"$run/slots/queue"
flock "$queue"
while :; do
  for i in $(seq 1 "$slots"); do
    exec {place}>"$run/slots/$i"
    if flock -n "$place"; then
      exec {queue}>&-
      timeout "$limit" bash -c "$command" </dev/null
      exit $?
    fi
    exec {place}>&-
  done
  sleep 0.3
done
REMOTE
