#!/usr/bin/env bash
# Regenerate every image of README.md in docs/assets/readme/ from the examples.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "${script_dir}/lib.sh"

repo_root="$(cd "${script_dir}/.." && pwd)"
list_file="${script_dir}/readme/images.txt"
demo_tape="${script_dir}/readme/demo.tape"
assets_dir="${repo_root}/docs/assets/readme"

# The tour fills the README's width at 80 columns. The mode grid has two
# images side by side, so they are about half as wide, and the narrow one
# narrower still.
tour_cols=80
modes_cols=42
narrow_cols=28

# Geometry of the GIFs that scripts/screenshots.sh records with vhs: font
# size 14, line height 1.2, 20 pixels of padding, and the first column 32
# pixels from the left edge. Cropping them to the margins of the stills
# makes a GIF and a still of the same width show text of the same size.
gif_font_size=14
gif_padding=20
gif_text_left=32
gif_margin=16

# The hero GIFs above this size make the README slow to load.
hero_max_bytes=$((3 * 1024 * 1024))

# The work directory, global for the EXIT trap that removes it.
work=''

usage() {
	cat <<-EOF
		Usage: $(basename "$0") [options]

		Regenerates every image of README.md in docs/assets/readme/: the hero
		recording of _examples/demo/demo from scripts/readme/demo.tape, and the
		stills and GIFs of the examples in scripts/readme/images.txt, in dark and
		light, through scripts/screenshots.sh. The folder is replaced only when
		every capture succeeded; any failure exits non-zero.

		First it checks that each Go block of README.md is still an excerpt of
		the example linked below it, so the code matches its image.

		Runs the examples in a clean environment, so CI, AI_AGENT and the other
		variables that make PTerm static do not reach them.

		Options:
		  --check          Only check the code blocks, capture nothing
		  --no-hero        Keep the hero recordings that are there
		  -h, --help       Show this help
		  -v, --verbose    Print what is happening in detail
		  -n, --dry-run    Show write operations without running them
	EOF
}

# capture <out> <args...> runs scripts/screenshots.sh into <out> and fails when
# one of its examples failed.
capture() {
	local out="$1"
	shift
	local -a flags=()
	((verbose)) && flags+=(--verbose)
	((dry_run)) && flags+=(--dry-run)

	bash "${script_dir}/screenshots.sh" --capture --out "${out}" "${flags[@]}" "$@"
	((dry_run)) && return 0

	# A run with variants writes one manifest per variant.
	local failed filter='.examples[] | select(.status != "ok" or (.kind != "static" and .gif_skipped != null))'
	local -a manifests=()
	mapfile -t manifests < <(find "${out}" -name manifest.json)
	((${#manifests[@]} > 0)) || die "No manifest.json in ${out}"
	failed="$(jq -s "[.[] | ${filter}] | length" "${manifests[@]}")"
	if ((failed > 0)); then
		jq -r "${filter} | \"\\(.name): \\(.error // .gif_skipped)\"" "${manifests[@]}" >&2
		die "${failed} capture(s) in ${out} failed"
	fi
}

# copy <from> <to> copies one capture into the staging folder; a missing file
# is a failed capture.
copy() {
	((dry_run)) || need_file "$1" 'capture'
	run cp "$1" "$2"
}

# go_text prints Go code without comment lines and whitespace, and without
# the comma before a closing bracket, so a call that the README wraps over
# several lines compares equal to the one-line call of the example.
go_text() {
	grep -v '^[[:space:]]*//' | tr -d '[:space:]' | sed 's/,)/)/g; s/,}/}/g'
}

# excerpt_of <block file> <main.go> is true when every part of the code
# block between "// ..." lines appears in main.go, in the same order.
excerpt_of() {
	local remaining part line
	remaining="$(go_text <"$2")"
	part=''
	while IFS= read -r line || [[ -n $line ]]; do
		if [[ $line =~ ^[[:space:]]*//\ \.\.\.$ ]]; then
			excerpt_part "${part}" || return 1
			part=''
		else
			part+="${line}"$'\n'
		fi
	done <"$1"
	excerpt_part "${part}"
}

# excerpt_part <code> finds one part of a block in remaining, the variable of
# excerpt_of, and moves remaining past it.
excerpt_part() {
	local want
	want="$(go_text <<<"$1")"
	[[ -n $want ]] || return 0
	if [[ $remaining != *"${want}"* ]]; then
		debug "not in the example: ${want}"
		return 1
	fi
	remaining="${remaining#*"${want}"}"
}

# check_readme fails when a Go block of README.md is no longer an excerpt of
# the example that the first link to _examples/ after it names, so the code
# on the page matches the images taken from that example.
check_readme() {
	local readme="${repo_root}/README.md" block="${work}/block.go" line example
	local in_block=0 pending=0 checked=0 stale=0
	need_file "${readme}" 'README'

	while IFS= read -r line; do
		if ((in_block)); then
			if [[ $line == '```' ]]; then
				in_block=0 pending=1
			else
				printf '%s\n' "${line}" >>"${block}"
			fi
		elif [[ $line == '```go' ]]; then
			in_block=1 pending=0
			: >"${block}"
		elif ((pending)) && [[ $line =~ href=\"(_examples/[^\"]+)\" ]]; then
			pending=0
			example="${BASH_REMATCH[1]}"
			checked=$((checked + 1))
			if [[ ! -f ${repo_root}/${example}/main.go ]] || ! excerpt_of "${block}" "${repo_root}/${example}/main.go"; then
				error "The code above the ${example} link in README.md is not in ${example}/main.go"
				stale=$((stale + 1))
			fi
		fi
	done <"${readme}"

	((stale == 0)) || die "${stale} code block(s) in README.md differ from their examples" 'Copy the changed lines from the example into README.md'
	info "${checked} code blocks match their examples"
}

# crop_gif <in> <out> <cols> cuts a vhs GIF down to the text it ever shows,
# with the margins of a still: full terminal width, and the rows from the first
# to the last one that holds something in any frame.
crop_gif() {
	local in="$1" out="$2" cols="$3" bg box bottom geometry

	if ((dry_run)); then
		run magick "${in}" -coalesce -crop '<geometry>' +repage -layers Optimize "${out}"
		return 0
	fi
	need_file "${in}" 'GIF'

	bg="$(magick "${in}[0]" -format '%[pixel:p{3,3}]' info:)"
	box="$(magick "${in}" -coalesce -fuzz 8% -fill black -opaque "${bg}" \
		-fill white +opaque black -evaluate-sequence max -format '%@' info:)"
	[[ $box =~ ^([0-9]+)x([0-9]+)\+([0-9]+)\+([0-9]+)$ ]] || die "No text found in ${in}"
	bottom=$((BASH_REMATCH[2] + BASH_REMATCH[4]))

	geometry="$(awk -v cols="${cols}" -v bottom="${bottom}" -v size="${gif_font_size}" \
		-v pad="${gif_padding}" -v left="${gif_text_left}" -v margin="${gif_margin}" 'BEGIN {
		line = size * 1.2
		rows = int((bottom - pad) / line + 0.999)
		width = int(cols * size * 0.6 + 2 * pad + 0.5)
		printf "%dx%d+%d+%d", width, int(rows * line + 2 * margin + 0.5), left - pad, pad - margin
	}')"
	debug "${in}: text box ${box}, crop ${geometry}"
	run magick "${in}" -coalesce -crop "${geometry}" +repage -layers Optimize "${out}"
}

# record_hero <theme> <work> records the demo in one theme into the staging
# folder.
record_hero() {
	local theme="$1" work="$2" theme_json

	if ((dry_run)); then
		run vhs "demo-${theme}.tape"
		return 0
	fi

	theme_json="$("${work}/vtcapture" theme -palette "${theme}")"
	{
		printf '#!/usr/bin/env bash\n'
		printf 'stty cols 100 rows 30\n'
		printf 'clear\n'
		# The demo takes three minutes at its own pace, too long for a
		# README, so the recording plays it faster.
		printf 'env -i HOME=%q PATH=/usr/bin:/bin LANG=C.UTF-8 TERM=xterm-256color COLORTERM=truecolor PTERM_THEME=%q ./demo --speed 1.85\n' "${HOME}" "${theme}"
		printf 'printf %q\n' '\033[?25l'
	} >"${work}/run.sh"
	chmod +x "${work}/run.sh"
	{
		printf 'Output "%s"\n' "${work}/demo.${theme}.gif"
		printf 'Set Theme %s\n' "${theme_json}"
		cat "${demo_tape}"
	} >"${work}/demo-${theme}.tape"

	(cd "${work}" && run env -u CI -u AI_AGENT -u AGENT vhs "demo-${theme}.tape") >"${work}/vhs-${theme}.log" 2>&1 || {
		tail -n 5 "${work}/vhs-${theme}.log" >&2
		die "Recording the ${theme} demo failed"
	}

	local size
	size="$(stat -c %s "${work}/demo.${theme}.gif" 2>/dev/null || stat -f %z "${work}/demo.${theme}.gif")"
	((size <= hero_max_bytes)) || warn "demo.${theme}.gif is $((size / 1024)) KB, more than $((hero_max_bytes / 1024)) KB"
}

main() {
	local hero=1 check_only=0
	while [[ $# -gt 0 ]]; do
		case "$1" in
		-h | --help)
			usage
			exit 0
			;;
		-v | --verbose) verbose=1 ;;
		-n | --dry-run) dry_run=1 ;;
		--check) check_only=1 ;;
		--no-hero) hero=0 ;;
		*) die "Unknown option: $1" 'See --help' ;;
		esac
		shift
	done

	((check_only)) || need go jq magick vhs ffmpeg rsvg-convert
	need_file "${list_file}" 'image list'
	need_file "${demo_tape}" 'demo tape'

	local -a tour=() modes=()
	local set name
	while read -r set name; do
		case "${set}" in
		'' | '#'*) ;;
		tour) tour+=("${name}") ;;
		modes) modes+=("${name}") ;;
		*) die "Unknown set in ${list_file}: ${set}" 'Use tour or modes' ;;
		esac
	done <"${list_file}"
	((${#modes[@]} <= 1)) || die "More than one modes example in ${list_file}"

	local stage
	work="$(mktemp -d)"
	trap 'rm -rf "${work}"' EXIT
	stage="${work}/stage"
	mkdir -p "${stage}"
	debug "work ${work}"

	section 'README code'
	check_readme
	((! check_only)) || return 0

	local -a tour_args=()
	for name in "${tour[@]}"; do
		tour_args+=(--example "${name}")
	done

	section 'Tour'
	capture "${work}/tour-dark" --cols "${tour_cols}" --gif-theme dark "${tour_args[@]}"

	local -a moving=()
	if ((! dry_run)); then
		mapfile -t moving < <(jq -r '.examples[] | select(.kind != "static") | .name' "${work}/tour-dark/manifest.json")
	fi
	if ((${#moving[@]} > 0)); then
		local -a light_args=()
		for name in "${moving[@]}"; do
			light_args+=(--example "${name}")
		done
		capture "${work}/tour-light" --cols "${tour_cols}" --gif-theme light "${light_args[@]}"
	fi

	local kind base theme
	for name in "${tour[@]}"; do
		base="${name/\//-}"
		kind=static
		((dry_run)) || kind="$(jq -r --arg n "${name}" '.examples[] | select(.name == $n) | .kind' "${work}/tour-dark/manifest.json")"
		if [[ ${kind} == static ]]; then
			for theme in dark light; do
				copy "${work}/tour-dark/${name}.${theme}.png" "${stage}/${base}.${theme}.png"
			done
		else
			crop_gif "${work}/tour-dark/${name}.gif" "${stage}/${base}.dark.gif" "${tour_cols}"
			crop_gif "${work}/tour-light/${name}.gif" "${stage}/${base}.light.gif" "${tour_cols}"
		fi
	done

	if ((${#modes[@]} > 0)); then
		section 'Output modes'
		name="${modes[0]}"
		capture "${work}/modes" --cols "${modes_cols}" --no-gif --example "${name}" \
			--variant truecolor --variant 16color --variant nocolor --variant ascii
		capture "${work}/narrow" --cols "${narrow_cols}" --no-gif --example "${name}"
		copy "${work}/modes/truecolor/${name}.dark.png" "${stage}/modes-dark.png"
		copy "${work}/modes/truecolor/${name}.light.png" "${stage}/modes-light.png"
		copy "${work}/modes/16color/${name}.dark.png" "${stage}/modes-16color.png"
		copy "${work}/modes/nocolor/${name}.dark.png" "${stage}/modes-nocolor.png"
		copy "${work}/modes/ascii/${name}.dark.png" "${stage}/modes-ascii.png"
		copy "${work}/narrow/${name}.dark.png" "${stage}/modes-narrow.png"
	fi

	if ((hero)); then
		section 'Hero'
		info 'Building _examples/demo/demo and the capture helper'
		(cd "${repo_root}" && run go build -o "${work}/demo" ./_examples/demo/demo)
		(cd "${script_dir}/screenshots" && run go build -o "${work}/vtcapture" .)
		for theme in dark light; do
			info "Recording the ${theme} demo"
			record_hero "${theme}" "${work}"
			copy "${work}/demo.${theme}.gif" "${stage}/demo.${theme}.gif"
		done
	else
		for theme in dark light; do
			copy "${assets_dir}/demo.${theme}.gif" "${stage}/demo.${theme}.gif"
		done
	fi

	section 'Assets'
	run rm -rf "${assets_dir}"
	run mkdir -p "${assets_dir}"
	run cp "${stage}"/* "${assets_dir}/"
	((dry_run)) && return 0

	local total
	total="$(du -sk "${assets_dir}" | awk '{print $1}')"
	success "Wrote $(find "${assets_dir}" -type f | wc -l | tr -d ' ') images, ${total} KB, to docs/assets/readme/"
}

main "$@"
