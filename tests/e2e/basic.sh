#!/bin/sh
set -eu
project=$(mktemp -d /tmp/crico.XXXXXXXX)
pid=
cleanup() {
 if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" || true; fi
 rm -rf "$project"
}
trap cleanup EXIT
cp examples/basic/* "$project/"
bin/demo-service --socket "$project/crico.sock" --data "$project/state.json" &
pid=$!
i=0
while [ ! -S "$project/crico.sock" ]; do
 kill -0 "$pid"
 i=$((i+1))
 [ "$i" -lt 100 ] || exit 1
 sleep .05
done
crico() { bin/crico --dir "$project" "$@"; }
crico doctor > /dev/null
crico manifest check > /dev/null
crico validate > /dev/null
crico plan --output json > "$project/report.json"
node -e 'const r=require(process.argv[1]);require("node:assert/strict").equal(r.result.steps[0].change,"create")' "$project/report.json"
if crico apply > /dev/null 2>&1; then exit 1; fi
crico apply --dry-run > /dev/null
test ! -e "$project/state.json"
crico apply --yes --output json > "$project/first.json"
run=$(node -p 'require(process.argv[1]).result.run.run_id' "$project/first.json")
crico status --run "$run" > /dev/null
crico resume --run "$run" --yes > /dev/null
op=$(node -p 'Object.values(require(process.argv[1]).Operations).find(o=>o.run_id===process.argv[2]).operation_id' "$project/state.json" "$run")
key=$(node -p 'Object.values(require(process.argv[1]).Bindings)[0].resource_key' "$project/state.json")
crico inspect --service storage --operation "$op" > /dev/null
crico import --service storage --address bucket.assets --key "$key" > "$project/export.txt"
crico drift --output json > "$project/drift.json"
crico diff > /dev/null
crico plan --target bucket.assets > /dev/null
crico fmt --check > /dev/null
crico docs generate --out reference > /dev/null
cmp "$project/reference/index.md" docs/reference/generated/index.md
cmp "$project/reference/schemas.json" docs/reference/generated/schemas.json
crico events dlq list --service storage > /dev/null
mkdir "$project/new-project"
bin/crico --dir "$project/new-project" init --project sample > /dev/null
crico plan --output json > "$project/after.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"noop")' "$project/after.json"
kill "$pid"
wait "$pid"
pid=
bin/demo-service --socket "$project/crico.sock" --data "$project/state.json" &
pid=$!
i=0
while [ ! -S "$project/crico.sock" ]; do
 kill -0 "$pid"
 i=$((i+1))
 [ "$i" -lt 100 ] || exit 1
 sleep .05
done
crico destroy --dry-run > /dev/null
if crico destroy --yes > /dev/null 2>&1; then exit 1; fi
crico destroy --yes --confirm-delete storage > /dev/null
cat > "$project/main.hcl" <<'HCL'
project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "undo" {
  service = "storage"
  name = "undo"
}
HCL
crico apply --yes --output json > "$project/original-run.json"
run=$(node -p 'require(process.argv[1]).result.run.run_id' "$project/original-run.json")
crico rollback --run "$run" --plan-out "$project/undo.json" > /dev/null
if crico apply --plan "$project/undo.json" --yes > /dev/null 2>&1; then exit 1; fi
crico apply --plan "$project/undo.json" --yes --confirm-delete storage > /dev/null
crico rollback --run "$run" --output json > "$project/repeated.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"completed")' "$project/repeated.json"
crico plan --output json > "$project/undone.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"create")' "$project/undone.json"
cat > "$project/main.hcl" <<'HCL'
project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "protected" {
  service = "storage"
  name = "protected"
  lifecycle { prevent_destroy = true }
}
HCL
crico apply --yes > /dev/null
if crico destroy --dry-run > /dev/null 2>&1; then exit 1; fi
sed 's/"protected" {/"renamed" {/' "$project/main.hcl" > "$project/new"
mv "$project/new" "$project/main.hcl"
cat >> "$project/main.hcl" <<'HCL'
moved {
  from = resource.bucket.protected
  to = resource.bucket.renamed
}
HCL
crico plan --output json > "$project/move.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"move")' "$project/move.json"
crico apply --yes --output json > "$project/moved.json" || [ "$?" -eq 2 ]
run=$(node -p 'require(process.argv[1]).result.run.run_id' "$project/moved.json")
next=$(node -p 'require(process.argv[1]).result.run.next_plan' "$project/moved.json")
crico continue --run "$run" --plan "$next" --yes > /dev/null
if crico destroy --dry-run > /dev/null 2>&1; then exit 1; fi
sed 's/prevent_destroy = true/prevent_destroy = false/' "$project/main.hcl" > "$project/new"
mv "$project/new" "$project/main.hcl"
crico plan --output json > "$project/unprotect.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"binding_update")' "$project/unprotect.json"
crico apply --yes > /dev/null
crico destroy --yes --confirm-delete storage > /dev/null
crico plan --output json > "$project/empty.json"
node -e 'require("node:assert/strict").equal(require(process.argv[1]).result.steps[0].change,"create")' "$project/empty.json"
cat > "$project/main.hcl" <<'HCL'
project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "origin" {
  service = "storage"
  name = storage::normalize("ORIGIN")
}
resource "bucket" "consumer" {
  service = "storage"
  name = resource.bucket.origin.outputs.url
}
action "restart" "web" {
  service = "storage"
  target = "web"
  depends_on = [resource.bucket.origin]
}
HCL
crico plan --output json > "$project/wave.json"
node -e 'require("node:assert/strict").deepEqual(require(process.argv[1]).result.steps.map(s=>s.change),["create","action","deferred"])' "$project/wave.json"
crico apply --yes --output json > "$project/run.json" || [ "$?" -eq 2 ]
run=$(node -p 'require(process.argv[1]).result.run.run_id' "$project/run.json")
next=$(node -p 'require(process.argv[1]).result.run.next_plan' "$project/run.json")
crico continue --run "$run" --plan "$next" --yes > /dev/null
test "$(wc -l < "$project/state.json.actions" | tr -d ' ')" = 1
crico apply --yes > /dev/null
test "$(wc -l < "$project/state.json.actions" | tr -d ' ')" = 2
crico destroy --dry-run --output json > "$project/destroy.json"
node -e 'require("node:assert/strict").deepEqual(require(process.argv[1]).result.steps.map(s=>s.address),["bucket.consumer","bucket.origin"])' "$project/destroy.json"
crico destroy --yes --confirm-delete storage > /dev/null
crico plan --lang ru
mv "$project/crico.manifest.yaml" "$project/original"
crico manifest update > /dev/null
crico manifest check > /dev/null
cat > "$project/main.hcl" <<'HCL'
project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "source" {
  service = "storage"
  name = "source"
}
data "region" "current" {
  service = "storage"
  name = resource.bucket.source.outputs.url
}
resource "bucket" "reader" {
  service = "storage"
  name = data.region.current.id
}
HCL
crico apply --yes --output json > "$project/data-run.json" || [ "$?" -eq 2 ]
run=$(node -p 'require(process.argv[1]).result.run.run_id' "$project/data-run.json")
next=$(node -p 'require(process.argv[1]).result.run.next_plan' "$project/data-run.json")
node -e 'require("node:assert/strict").ok(require(process.argv[1]).result.steps.some(s=>s.change==="read"))' "$next"
crico continue --run "$run" --plan "$next" --yes > /dev/null
crico destroy --yes --confirm-delete storage > /dev/null
cat > "$project/main.hcl" <<'HCL'
project "shop" {}
service "storage" { schema_version = "1" }
resource "bucket" "origin" {
  service = "storage"
  name = storage::normalize("ORIGIN")
}
HCL
sed 's/name = storage::normalize("ORIGIN")/name = false/' "$project/main.hcl" > "$project/bad"
mv "$project/bad" "$project/main.hcl"
if crico validate --output json > "$project/error.json"; then exit 1; fi
node -e 'if(require(process.argv[1]).status!=="error")process.exit(1)' "$project/error.json"
