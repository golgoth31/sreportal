#!/usr/bin/env bash
# Retry helm push on the same chart package. GHCR can 404 a just-uploaded
# manifest when Helm immediately tags it; repackaging creates a new digest
# and races again.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: $0 <chart-package.tgz> <oci-registry>" >&2
  exit 1
fi

package=$1
registry=$2
helm_bin=${HELM_BIN:-helm}
sleep_bin=${SLEEP_BIN:-sleep}
attempts=3
delays=(10 20)

attempt=1
while (( attempt <= attempts )); do
  if "$helm_bin" push "$package" "$registry"; then
    exit 0
  fi
  if (( attempt == attempts )); then
    echo "helm push failed after ${attempts} attempts" >&2
    exit 1
  fi
  delay=${delays[$((attempt - 1))]}
  echo "helm push failed (attempt ${attempt}/${attempts}), retrying in ${delay}s" >&2
  "$sleep_bin" "$delay"
  attempt=$((attempt + 1))
done
