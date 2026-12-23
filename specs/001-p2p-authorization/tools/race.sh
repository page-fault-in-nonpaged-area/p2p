#!/usr/bin/env bash
# race.sh <repository> <lane> <packages> [test flags such as -test.run=X]
# Builds the test programs here with the race detector, which needs a C compiler, and runs them on the test machine.
# It uses the settings of remote.sh.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
from=$(realpath "$1")
lane=$2
packages=$3
shift 3
printf -v flags '%q ' "$@"

export CGO_ENABLED=1 GIT_TERMINAL_PROMPT=0 GOPRIVATE='github.com/page-fault-in-nonpaged-area/*'
cd "$from"
out=build/output/race
mkdir -p "$out"
: >"$out/list"
go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}} {{.Dir}}{{end}}' $packages |
  while read -r path folder; do
    [ -n "$path" ] || continue
    name=$(tr / _ <<<"${path#*nonpaged-area/}").test
    echo "$name ${folder#"$from"/}" >>"$out/list"
  done
xargs -P 6 -L 1 sh -c 'go test -race -c -o "build/output/race/$0" "./$1"' <"$out/list"

"$here/remote.sh" "$from" "$lane" "status=0
root=\$PWD
while read -r name folder; do
  if (cd \"\$folder\" && \"\$root/$out/\$name\" -test.timeout=300s $flags) >\"\$root/$out/\$name.txt\" 2>&1; then
    echo \"ok   \$folder\"
  else
    status=1
    echo \"FAIL \$folder\"
    tail -60 \"\$root/$out/\$name.txt\"
  fi
done <\"\$root/$out/list\"
exit \$status"
