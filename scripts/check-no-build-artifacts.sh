#!/usr/bin/env bash
set -euo pipefail

# These paths are generated locally or by CI and must never be committed.
tracked_artifacts=()
while IFS= read -r -d '' path; do
  case "$path" in
    .gocache/*|.gocache|*/node_modules/*|*/.next/*|coverage/*|*/coverage/*|*.test|*.out|*.coverprofile|*.exe|*.dll|*.so|*.dylib)
      tracked_artifacts+=("$path")
      ;;
  esac
done < <(git ls-files -z)

if ((${#tracked_artifacts[@]})); then
  printf 'Generated build artifacts must not be tracked:\n' >&2
  printf '  %s\n' "${tracked_artifacts[@]}" >&2
  exit 1
fi

echo "No generated build artifacts are tracked."
