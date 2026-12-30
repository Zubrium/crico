#!/bin/sh
set -eu
dir=$(mktemp -d /tmp/crico-multi.XXXXXXXX)
pids=""
cleanup_multi() {
 for pid in $pids; do kill "$pid" 2>/dev/null || true; wait "$pid" || true; done
 rm -rf "$dir"
}
trap cleanup_multi EXIT
cp examples/multi-service/*.yaml examples/multi-service/*.hcl "$dir/"
for name in origin edge; do
 bin/demo-service --service-id "$name-01" --socket "$dir/$name.sock" --data "$dir/$name.json" &
 pid=$!
 pids="$pids $pid"
 i=0
 while [ ! -S "$dir/$name.sock" ]; do
  kill -0 "$pid"
  i=$((i+1))
  [ "$i" -lt 100 ] || exit 1
  sleep .05
 done
done
multi_cli() { bin/crico --dir "$dir" "$@"; }
multi_cli manifest check > /dev/null
if multi_cli apply --yes --output json > "$dir/run.json"; then exit 1; else test "$?" = 2; fi
test ! -e "$dir/edge.json"
id=$(node -p 'require(process.argv[1]).result.run.run_id' "$dir/run.json")
plan=$(node -p 'require(process.argv[1]).result.run.next_plan' "$dir/run.json")
multi_cli continue --run "$id" --plan "$plan" --yes
node -e 'const b=Object.values(require(process.argv[1]).Bindings); require("node:assert/strict").deepEqual(b.map(x=>x.fields.name),["https://source.example.test"])' "$dir/edge.json"
multi_cli plan --output json > "$dir/plan.json"
node -e 'require("node:assert/strict").deepEqual(require(process.argv[1]).result.steps.map(x=>x.change),["noop","noop"])' "$dir/plan.json"
if multi_cli destroy --service-socket edge="$dir/origin.sock" --yes --confirm-delete edge,origin; then exit 1; fi
multi_cli destroy --yes --confirm-delete edge,origin
