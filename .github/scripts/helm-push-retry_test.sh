#!/usr/bin/env bash
# Tests for helm-push-retry.sh: retry helm push on the same chart package.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$ROOT/helm-push-retry.sh"
WORKDIR=$(mktemp -d)
trap 'rm -rf "$WORKDIR"' EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

pass() {
  echo "PASS: $*"
}

make_stub() {
  local fail_times=$1
  cat >"$WORKDIR/helm" <<EOF
#!/usr/bin/env bash
set -euo pipefail
log="$WORKDIR/helm.log"
count_file="$WORKDIR/helm.count"
count=0
if [[ -f "\$count_file" ]]; then
  count=\$(cat "\$count_file")
fi
count=\$((count + 1))
echo "\$count" >"\$count_file"
printf '%s\n' "\$*" >>"\$log"
if [[ "\$count" -le $fail_times ]]; then
  echo "Error: failed to perform \"Tag\" on destination: sha256:deadbeef: not found" >&2
  exit 1
fi
echo "Pushed: \$2"
exit 0
EOF
  chmod +x "$WORKDIR/helm"

  cat >"$WORKDIR/sleep" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"${SLEEP_LOG:?}"
EOF
  chmod +x "$WORKDIR/sleep"
}

run_retry() {
  HELM_BIN="$WORKDIR/helm" \
    SLEEP_BIN="$WORKDIR/sleep" \
    SLEEP_LOG="$WORKDIR/sleep.log" \
    "$SCRIPT" "$WORKDIR/sreportal-1.43.0.tgz" "oci://ghcr.io/golgoth31/sreportal/charts"
}

# Break: a successful first push is retried anyway.
test_succeeds_on_first_attempt() {
  rm -f "$WORKDIR/helm.log" "$WORKDIR/helm.count" "$WORKDIR/sleep.log"
  make_stub 0
  run_retry >/dev/null
  local calls
  calls=$(wc -l <"$WORKDIR/helm.log" | tr -d ' ')
  [[ "$calls" == "1" ]] || fail "expected 1 helm push, got $calls"
  [[ ! -f "$WORKDIR/sleep.log" ]] || fail "expected no sleep after first success"
  grep -qx 'push '"$WORKDIR"'/sreportal-1.43.0.tgz oci://ghcr.io/golgoth31/sreportal/charts' "$WORKDIR/helm.log" \
    || fail "helm push was not called with the original package and registry"
  pass "succeeds on first attempt"
}

# Break: a GHCR Tag 404 is not retried, or the retry rebuilds a different package.
test_retries_same_package_after_tag_race() {
  rm -f "$WORKDIR/helm.log" "$WORKDIR/helm.count" "$WORKDIR/sleep.log"
  make_stub 2
  run_retry >/dev/null 2>"$WORKDIR/retry.log"
  local calls
  calls=$(wc -l <"$WORKDIR/helm.log" | tr -d ' ')
  [[ "$calls" == "3" ]] || fail "expected 3 helm push attempts, got $calls"
  local unique
  unique=$(sort -u "$WORKDIR/helm.log" | wc -l | tr -d ' ')
  [[ "$unique" == "1" ]] || fail "retry used a different helm push command"
  grep -qx '10' "$WORKDIR/sleep.log" || fail "expected 10s sleep after first failure"
  grep -qx '20' "$WORKDIR/sleep.log" || fail "expected 20s sleep after second failure"
  pass "retries the same package after Tag race"
}

# Break: the script keeps retrying forever or reports success after three failures.
test_fails_after_three_attempts() {
  rm -f "$WORKDIR/helm.log" "$WORKDIR/helm.count" "$WORKDIR/sleep.log"
  make_stub 3
  if run_retry >/dev/null 2>"$WORKDIR/err.log"; then
    fail "expected retry script to fail after 3 unsuccessful pushes"
  fi
  local calls
  calls=$(wc -l <"$WORKDIR/helm.log" | tr -d ' ')
  [[ "$calls" == "3" ]] || fail "expected 3 helm push attempts, got $calls"
  pass "fails after three attempts"
}

# Break: missing arguments still invoke helm push.
test_requires_package_and_registry() {
  rm -f "$WORKDIR/helm.log" "$WORKDIR/helm.count" "$WORKDIR/sleep.log"
  make_stub 0
  if HELM_BIN="$WORKDIR/helm" SLEEP_BIN="$WORKDIR/sleep" SLEEP_LOG="$WORKDIR/sleep.log" \
    "$SCRIPT" >/dev/null 2>"$WORKDIR/err.log"; then
    fail "expected missing arguments to fail"
  fi
  [[ ! -f "$WORKDIR/helm.log" ]] || fail "helm push ran without package and registry"
  pass "requires package and registry"
}

[[ -x "$SCRIPT" ]] || fail "missing executable $SCRIPT"

test_succeeds_on_first_attempt
test_retries_same_package_after_tag_race
test_fails_after_three_attempts
test_requires_package_and_registry

echo "All helm-push-retry tests passed"
