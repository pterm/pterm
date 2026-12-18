#!/usr/bin/env bash
# shellcheck disable=SC2016 # Backticks in the summaries are Markdown.
# Builds every example below _examples/ and runs the non-interactive ones in
# static mode without color. An example counts as interactive when its folder
# has a ci.go or a keys.tape, which drive it with simulated key presses.
#
# A run passes when the program exits with status 0. An example that shows a
# failure and exits like a real tool declares its status with a line
# "//example:exit <status>" in its main.go.
#
# Writes a Markdown table to $GITHUB_STEP_SUMMARY when it is set.
set -euo pipefail

cd "$(dirname "$0")/.."

summary="${GITHUB_STEP_SUMMARY:-/dev/null}"
run_timeout="${EXAMPLE_TIMEOUT:-60}"

dirs=()
while IFS= read -r dir; do
  dirs+=("$dir")
done < <(find _examples -name main.go -exec dirname {} \; 2>/dev/null | sort -u)

if [[ ${#dirs[@]} -eq 0 ]]; then
  echo "No examples in _examples/, nothing to build."
  printf '### Examples\n\nSkipped: no `_examples/**/main.go` yet.\n' >>"$summary"
  exit 0
fi

bin_dir="$(mktemp -d)"
trap 'rm -rf "$bin_dir"' EXIT

# Without coreutils timeout (stock macOS) the examples run unbounded.
timeout_cmd=()
if command -v timeout >/dev/null; then
  timeout_cmd=(timeout "$run_timeout")
fi

failed=0
rows=()

for dir in "${dirs[@]}"; do
  bin="$bin_dir/${dir//\//_}"

  if ! go build -o "$bin" "./$dir"; then
    echo "FAIL build $dir"
    rows+=("| \`$dir\` | failed | not run |")
    failed=$((failed + 1))
    continue
  fi

  if [[ -e "$dir/ci.go" || -e "$dir/keys.tape" ]]; then
    echo "ok   build $dir (interactive, not run)"
    rows+=("| \`$dir\` | ok | skipped, interactive |")
    continue
  fi

  want="$(sed -n 's#^//example:exit \([0-9][0-9]*\)$#\1#p' "$dir/main.go" | head -n 1)"
  want="${want:-0}"

  status=0
  (cd "$dir" && PTERM_MODE=static NO_COLOR=1 ${timeout_cmd[@]+"${timeout_cmd[@]}"} "$bin" </dev/null >/dev/null) || status=$?

  if [[ $status -ne $want ]]; then
    echo "FAIL run   $dir (exit $status, want $want)"
    rows+=("| \`$dir\` | ok | failed, exit $status, want $want |")
    failed=$((failed + 1))
  else
    echo "ok   run   $dir"
    rows+=("| \`$dir\` | ok | ok |")
  fi
done

{
  printf '### Examples\n\n%d examples, %d failed.\n\n' "${#dirs[@]}" "$failed"
  printf '| Example | Build | Run |\n| --- | --- | --- |\n'
  printf '%s\n' "${rows[@]}"
} >>"$summary"

if [[ $failed -gt 0 ]]; then
  echo "$failed of ${#dirs[@]} examples failed."
  exit 1
fi

echo "All ${#dirs[@]} examples passed."
