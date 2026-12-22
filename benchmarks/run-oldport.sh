#!/bin/sh
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
old_root=${OLD_PORT_DIR:-"$repo_root/../simdjson/sj"}

if [ ! -f "$old_root/go.mod" ]; then
	echo "old port module not found at $old_root" >&2
	echo "set OLD_PORT_DIR to the simdjson-go module root" >&2
	exit 2
fi

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/sj-oldport-bench.XXXXXX")
cleanup() {
	rm -rf "$tmpdir"
}
trap cleanup EXIT HUP INT TERM

cp "$repo_root/benchmarks/oldport/oldport_bench_test.go" "$tmpdir/oldport_bench_test.go"
cat >"$tmpdir/go.mod" <<EOF
module sjoldportbench

go 1.27

require (
	github.com/sleepingeight/sj v0.0.0
	github.com/simdjson/simdjson-go v0.0.0
)

replace github.com/sleepingeight/sj => $repo_root
replace github.com/simdjson/simdjson-go => $old_root
EOF

cd "$tmpdir"
go test -tags oldport -run '^$' -bench . -benchmem "$@"
