#!/usr/bin/env bash
# Regenerate the images of README.md and of the example READMEs, which live in
# the repository github.com/pterm/assets.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "${script_dir}/lib.sh"

repo_root="$(cd "${script_dir}/.." && pwd)"
list_file="${script_dir}/readme/images.txt"
demo_tape="${script_dir}/readme/demo.tape"
# A clone of github.com/pterm/assets, and its folder for this PTerm version. A
# new minor version gets a new folder, here and in scripts/examplesreadme.go.
assets_repo="${PTERM_ASSETS:-${repo_root}/../assets}"
version_dir="${assets_repo}/v0.13"
assets_dir="${version_dir}/readme"
examples_dir="${version_dir}/examples"

# The tour fills the README's width at 80 columns. The mode grid has two
# images side by side, so they are about half as wide, and the narrow one
# narrower still.
tour_cols=80
modes_cols=42
narrow_cols=28

# Geometry of the GIFs that scripts/screenshots.sh records with vhs: cells
# of 9 by 19 pixels, and the first one 33 pixels from the left edge and 34
# from the top. The stills have cells of 8.4 pixels and margins of 20 and
# 16; the GIF margins are larger by the same factor, so a GIF and a still of
# the same width show text of the same size.
gif_cell_width=9
gif_cell_height=19
gif_text_left=33
gif_text_top=34
gif_margin_x=21
gif_margin_y=17

# The grid of the hero recording, which is the window in demo.tape.
hero_grid='30 100'

# The hero GIFs above this size make the README slow to load.
hero_max_bytes=$((3 * 1024 * 1024))

# The work directory, global for the EXIT trap that removes it.
work=''

usage() {
	cat <<-EOF
		Usage: $(basename "$0") [options]

		Regenerates every image of README.md: the hero
		recording of _examples/demo/demo from scripts/readme/demo.tape, and the
		stills and GIFs of the examples in scripts/readme/images.txt, in dark and
		light, through scripts/screenshots.sh. The folder is replaced only when
		every capture succeeded; any failure exits non-zero.

		First it checks that each Go block of README.md is still an excerpt of
		the example linked below it, so the code matches its image.

		Runs the examples in a clean environment, so CI, AI_AGENT and the other
		variables that make PTerm static do not reach them.

		With --examples it renders the examples and
		writes the README files below _examples/ instead. Names such as
		table/demo limit it to these examples.

		Options:
		  --examples [name...]
		                   Render the examples and write their README files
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
	run "${work}/vtcapture" crop -in "$1" -out "$2" \
		-x "$((gif_text_left - gif_margin_x))" -width "$(($3 * gif_cell_width + 2 * gif_margin_x))" \
		-top "${gif_text_top}" -row-height "${gif_cell_height}" -margin "${gif_margin_y}"
}

# build_helper builds the capture helper, which crops GIFs.
build_helper() {
	(cd "${script_dir}/screenshots" && run go build -o "${work}/vtcapture" .)
}

# capture_all <out> <separator> <name...> captures examples in dark and light
# into <out>/<printer><separator><example>.<theme>.png, or .gif for one that
# moves.
capture_all() {
	local out="$1" separator="$2"
	shift 2
	local -a args=() moving=()
	local name base kind theme

	for name in "$@"; do
		args+=(--example "${name}")
	done
	rm -rf "${work}/dark" "${work}/light"
	capture "${work}/dark" --cols "${tour_cols}" --gif-theme dark "${args[@]}"

	if ((! dry_run)); then
		mapfile -t moving < <(jq -r '.examples[] | select(.kind != "static") | .name' "${work}/dark/manifest.json")
	fi
	if ((${#moving[@]} > 0)); then
		args=()
		for name in "${moving[@]}"; do
			args+=(--example "${name}")
		done
		capture "${work}/light" --cols "${tour_cols}" --gif-theme light "${args[@]}"
	fi

	for name in "$@"; do
		base="${out}/${name/\//${separator}}"
		run mkdir -p "$(dirname "${base}")"
		kind=static
		((dry_run)) || kind="$(jq -r --arg n "${name}" '.examples[] | select(.name == $n) | .kind' "${work}/dark/manifest.json")"
		for theme in dark light; do
			if [[ ${kind} == static ]]; then
				copy "${work}/dark/${name}.${theme}.png" "${base}.${theme}.png"
			else
				crop_gif "${work}/${theme}/${name}.gif" "${base}.${theme}.gif" "${tour_cols}"
			fi
		done
	done
}

# examples_readme [name...] captures the named examples, or all of them, into
# the assets clone and writes the README files below _examples/.
examples_readme() {
	local -a names=("$@")
	local name

	if ((${#names[@]} == 0)); then
		# The tour of demo/demo is the hero GIF of README.md.
		mapfile -t names < <(cd "${repo_root}/_examples" && find . -mindepth 3 -maxdepth 3 -name main.go |
			sed 's|^\./||; s|/main\.go$||' | grep -vx 'demo/demo' | sort)
	fi
	for name in "${names[@]}"; do
		need_file "${repo_root}/_examples/${name}/main.go" 'example'
	done

	section "Examples (${#names[@]})"
	build_helper
	capture_all "${work}/examples" / "${names[@]}"

	(($# > 0)) || run rm -rf "${examples_dir}"
	for name in "${names[@]}"; do
		run mkdir -p "${examples_dir}/${name%/*}"
		# An example that began or stopped moving changes its file type.
		run rm -f "${examples_dir}/${name}".{dark,light}.{png,gif}
		if ((dry_run)); then
			run cp "${work}/examples/${name}.*" "${examples_dir}/${name%/*}/"
		else
			cp "${work}/examples/${name}".* "${examples_dir}/${name%/*}/"
		fi
	done

	section 'README files'
	(cd "${repo_root}" && run go run scripts/examplesreadme.go -assets "${version_dir}")
	info 'Commit and push the images in the assets repository'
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
		printf 'stty size >grid\n'
		printf 'clear\n'
		printf 'env -i HOME=%q PATH=/usr/bin:/bin LANG=C.UTF-8 TERM=xterm-256color COLORTERM=truecolor PTERM_THEME=%q ./demo\n' "${HOME}" "${theme}"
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
	[[ $(<"${work}/grid") == "${hero_grid}" ]] ||
		die "The hero terminal has $(<"${work}/grid") rows and columns, not ${hero_grid}" 'Change Width and Height in scripts/readme/demo.tape'

	local size
	size="$(stat -c %s "${work}/demo.${theme}.gif" 2>/dev/null || stat -f %z "${work}/demo.${theme}.gif")"
	((size <= hero_max_bytes)) || warn "demo.${theme}.gif is $((size / 1024)) KB, more than $((hero_max_bytes / 1024)) KB"
}

main() {
	local hero=1 check_only=0 examples=0
	local -a names=()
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
		--examples) examples=1 ;;
		[!-]*) names+=("$1") ;;
		*) die "Unknown option: $1" 'See --help' ;;
		esac
		shift
	done

	((check_only)) || need go jq magick vhs ffmpeg rsvg-convert
	((check_only)) || [[ -d ${assets_repo}/.git ]] ||
		die "No clone of pterm/assets in ${assets_repo}" 'Run: git clone git@github.com:pterm/assets.git next to this repository, or set PTERM_ASSETS'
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

	if ((examples)); then
		examples_readme "${names[@]}"
		return 0
	fi
	((${#names[@]} == 0)) || die "Unexpected argument: ${names[0]}" 'See --help'

	section 'README code'
	check_readme
	((! check_only)) || return 0

	build_helper

	section 'Tour'
	capture_all "${stage}" - "${tour[@]}"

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
		info 'Building _examples/demo/demo'
		(cd "${repo_root}" && run go build -o "${work}/demo" ./_examples/demo/demo)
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
	success "Wrote $(find "${assets_dir}" -type f | wc -l | tr -d ' ') images, ${total} KB, to ${assets_dir}"
	info 'Commit and push them in the assets repository'
}

main "$@"
