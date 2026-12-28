#!/usr/bin/env bash
# shellcheck disable=SC2016 # Backticks in the summaries are Markdown.
# Compares the exported API of the root package with the committed baseline.
# With --update it rewrites the baseline instead; commit that change on
# purpose, together with the API change it records.
#
# Writes a Markdown section to $GITHUB_STEP_SUMMARY when it is set.
set -euo pipefail

cd "$(dirname "$0")/.."

baseline="testdata/api/pterm.txt"
summary="${GITHUB_STEP_SUMMARY:-/dev/null}"

has_root_package() {
  grep -qv '_test\.go$' < <(compgen -G '*.go')
}

if [[ "${1:-}" == "--update" ]]; then
  if ! has_root_package; then
    echo "The root package has no Go files, there is no API to record." >&2
    exit 1
  fi

  mkdir -p "$(dirname "$baseline")"
  go run scripts/apidump.go . >"$baseline"
  echo "Wrote $baseline. Review the diff and commit it with the API change."
  exit 0
fi

if ! has_root_package; then
  if [[ -f "$baseline" ]]; then
    echo "$baseline exists but the root package has no Go files." >&2
    printf '### API diff\n\nFailed: baseline exists, root package is gone.\n' >>"$summary"
    exit 1
  fi

  echo "No root package yet, nothing to compare."
  printf '### API diff\n\nSkipped: no root package yet.\n' >>"$summary"
  exit 0
fi

if [[ ! -f "$baseline" ]]; then
  echo "No API baseline at $baseline, skipping. Create it with: task api-update"
  printf '### API diff\n\nSkipped: no baseline at `%s` yet. Create it with `task api-update`.\n' "$baseline" >>"$summary"
  exit 0
fi

current="$(mktemp)"
trap 'rm -f "$current"' EXIT
go run scripts/apidump.go . >"$current"

if diff -u --label "$baseline" --label "current API" "$baseline" "$current" >"$current.diff"; then
  echo "The exported API matches $baseline."
  printf '### API diff\n\nThe exported API matches `%s`.\n' "$baseline" >>"$summary"
  rm -f "$current.diff"
  exit 0
fi

cat "$current.diff"
echo
echo "The exported API differs from $baseline."
echo "If the change is intended, run 'task api-update' and commit the new baseline."
{
  printf '### API diff\n\nThe exported API differs from `%s`. If intended, run `task api-update` and commit the baseline.\n\n' "$baseline"
  printf '```diff\n'
  cat "$current.diff"
  printf '```\n'
} >>"$summary"
rm -f "$current.diff"
exit 1
