#!/usr/bin/env bash
# Capture screenshots of the PTerm examples and compose them into comparison sheets.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=lib.sh
source "${script_dir}/lib.sh"

repo_root="$(cd "${script_dir}/.." && pwd)"

((BASH_VERSINFO[0] >= 4)) || die "Needs bash 4 or newer, this is ${BASH_VERSION}"

# Fixed rendering inputs, so a capture of one version compares 1:1 with a
# capture of another.
default_cols=100
live_rows=30
static_rows=60
font_family='DejaVu Sans Mono, Noto Sans Mono CJK SC, Noto Color Emoji'
font_size=14
png_zoom=2
# vhs draws this font in cells of whole pixels. A window of the cells plus
# the rest below has exactly the grid the program is told, with the same
# margin on both sides. With another grid everything centered is off.
gif_cell_width=9
gif_cell_height=19
gif_rest_width=66
gif_rest_height=68
gif_theme=dark
themes=(dark light)

usage() {
	cat <<-EOF
		Usage: $(basename "$0") [--capture] [options]
		       $(basename "$0") --sheet <printer> --before <dir> --after <dir> --out <file>
		       $(basename "$0") --contact <file> --dir <dir> --printers <a,b,...> [--title <text>]
		       $(basename "$0") --sheets --after <dir> [--before <dir>] --out <dir>

		Renders the examples in <source>/_examples/<printer>/<example>/ to images and
		composes them into sheets for review.

		Capture writes <printer>/<example>.dark.png and .light.png for every example,
		plus <printer>/<example>.gif for live and interactive ones, the captured
		terminal text with its ANSI styles as <printer>/<example>.<theme>.ans, and a
		manifest.json listing every example, its kind, its files and its failures.
		A run over some examples merges into the manifest that is there.
		Each example runs once per theme in a ${default_cols} column terminal that reports the
		background of that theme, as a real terminal answers PTerm's background
		query, and sets COLORFGBG to match. Static examples are rendered in
		full, live and interactive ones as the last screen of ${live_rows} rows that held
		something.

		Kinds:
		  interactive              The folder has a keys.tape, which types the
		                           answers to its prompts (see Key tapes)
		  live                     The example redraws its output in place, as
		                           spinners and other live printers do; the capture
		                           sees that, so the example needs no marker
		  static                   Everything else

		Key tapes:
		  An interactive example types its keys from keys.tape in its folder, a VHS
		  tape that also drives its GIF. The capture reads these commands:
		    Type "text"            Type the text, one key per character
		    Sleep <duration>       Wait, as 500ms or 1.5s; a bare number is seconds
		    <Key> [count]          Press a key, count times. Keys: Enter, Tab, Space,
		                           Backspace, Escape, Up, Down, Left, Right, Home, End,
		                           PageUp, PageDown, Insert, Delete, F1 to F20, or one
		                           character
		    Ctrl+, Alt+, Shift+    Modifiers in front of a key, combined freely:
		                           Ctrl+D, Ctrl+[, Alt+b, Shift+Tab, Ctrl+Shift+Left
		  A command or key may carry a typing speed, as Down@100ms 3. Set, Output,
		  Hide, Show, Wait and the other VHS commands that type nothing are skipped;
		  anything else is an error. VHS sends the same bytes but knows fewer keys:
		  Home, End, the F keys and some modified keys are missing. A tape with one
		  of them gets PNGs and no GIF, and its manifest entry says why in
		  gif_skipped, as it does when GIFs are off or vhs is missing.

		Modes:
		  --capture                Render examples into the --out directory (default)
		  --sheet <printer>        Compose a before/after sheet for one printer
		  --contact <file>         Compose a contact sheet of several printers
		  --sheets                 Compose every sheet of a capture into the --out
		                           directory: contact[-<variant>].png per color mode
		                           and, with --before, sheet-<printer>.png per printer

		Capture options:
		  --source <dir>           Tree that holds _examples/ (default: this repo)
		  --out <dir>              Output directory (default: \$SCREENSHOTS_DIR, or
		                           .screenshots/ in this repo)
		  --example <p/e>          Capture only this example; repeatable, or a
		                           printer name for all of its examples
		  --env <KEY=VALUE>        Set for every example; repeatable. {theme} in the
		                           value becomes dark or light
		  --interactive-env <K=V>  Set for interactive examples only; repeatable
		  --color <level>          Color level the examples detect: truecolor, 256, 16
		                           or none (default: truecolor)
		  --glyphs <set>           Glyphs the examples draw: unicode or ascii
		                           (default: detected, which is unicode)
		  --cols <n>               Terminal width in columns (default: ${default_cols})
		  --variant <name>         Capture a variant of the snapshot matrix into
		                           <out>/<name>/, with the color, glyphs and width
		                           of that variant; repeatable. Names: truecolor,
		                           256color, 16color, nocolor, ascii (no color and
		                           ASCII glyphs), narrow (40 columns), or all
		  --timeout <seconds>      Kill an example after this long (default: 300)
		  --no-gif                 Skip the GIF recordings, which are also skipped
		                           when vhs or ffmpeg is missing
		  --gif-theme <theme>      Theme of the GIF recordings: dark or light
		                           (default: ${gif_theme})

		Sheet and contact options:
		  --before <dir>           Capture directory shown on the left (the baseline)
		  --after <dir>            Capture directory shown on the right
		  --dir <dir>              Capture directory for a contact sheet
		  --printers <a,b,...>     Printers on a contact sheet, in order
		  --title <text>           Heading of a contact sheet
		  --out <file|dir>         Image to write, or the directory for --sheets

		Options:
		  -h, --help               Show this help
		  -v, --verbose            Print what is happening in detail
		  -n, --dry-run            Show write operations without running them

		Exit status:
		  0                        Every example was captured
		  1                        A capture failed, or the run stopped on an
		                           error. The manifest still lists every example
		                           that was captured, and the failures
		  An example that exits non-zero by itself, as one that calls Fatal does,
		  is captured as usual: its manifest entry records the code in exit_code
		  and keeps status ok.
	EOF
}

# --- capture ------------------------------------------------------------------

# kind_of <example dir>: interactive for an example with a keys.tape, which
# drives its prompts. Any other example starts out static and turns live when
# the capture sees it redraw its output in place, as live printers do.
kind_of() {
	if [[ -f $1/keys.tape ]]; then
		printf 'interactive'
	else
		printf 'static'
	fi
}

# set_run_args <kind> sets run_args for a capture of that kind: the full
# output of a static example, the last screen of the others.
set_run_args() {
	run_args=(-cols "${cols}" -timeout "${timeout}s" -redraws "${work_dir}/redraws")
	if [[ $1 == static ]]; then
		run_args+=(-rows "${static_rows}")
	else
		run_args+=(-rows "${live_rows}" -screen-only)
	fi
	if [[ -f ${dir}/keys.tape ]]; then
		run_args+=(-keys "${dir}/keys.tape")
	fi
}

# colorfgbg <theme> prints the COLORFGBG value of a terminal with that
# background, so a program that reads it instead of asking the terminal picks
# the same theme.
colorfgbg() {
	case "$1" in
	light) printf '0;15' ;;
	*) printf '15;0' ;;
	esac
}

# The environment of one example run: a clean base, then --env, then the
# interactive extras. {theme} is substituted with the theme being captured.
example_env() {
	local kind="$1" theme="$2" pair
	printf '%s\n' "HOME=${HOME}" "PATH=${PATH}" 'LANG=C.UTF-8' "COLORFGBG=$(colorfgbg "${theme}")"
	# The variables of a real terminal with that many colors, which is what
	# the detection reads. FORCE_COLOR only sets a floor.
	case "${color}" in
	truecolor) printf '%s\n' 'TERM=xterm-256color' 'COLORTERM=truecolor' ;;
	256) printf '%s\n' 'TERM=xterm-256color' ;;
	16) printf '%s\n' 'TERM=xterm' ;;
	none) printf '%s\n' 'TERM=xterm-256color' 'NO_COLOR=1' ;;
	esac
	[[ -z ${glyphs} ]] || printf '%s\n' "PTERM_GLYPHS=${glyphs}"
	for pair in "${env_pairs[@]}"; do
		printf '%s\n' "${pair//\{theme\}/${theme}}"
	done
	if [[ $kind == interactive ]]; then
		for pair in "${interactive_env_pairs[@]}"; do
			printf '%s\n' "${pair//\{theme\}/${theme}}"
		done
	fi
}

# record_gif <name> <dir> <bin> <kind> <gif>
record_gif() {
	local name="$1" dir="$2" bin="$3" kind="$4" gif="$5" runner tape theme_json
	local -a envs=()

	runner="${work_dir}/run-${name//\//_}.sh"
	tape="${work_dir}/tape-${name//\//_}.tape"
	theme_json="$("${vtcapture}" theme -palette "${gif_theme}")"
	mapfile -t envs < <(example_env "${kind}" "${gif_theme}")

	{
		printf '#!/usr/bin/env bash\n'
		printf 'stty size >%q\n' "${work_dir}/grid"
		printf 'cd %q\n' "${dir}"
		printf 'clear\n'
		printf 'env -i'
		printf ' %q' "${envs[@]}" "${bin}"
		printf '\n'
		# The recording holds the last screen for a moment. Without a cursor it
		# shows what the program left and not a shell that waits for input.
		printf 'printf %q\n' '\033[?25l'
	} >"${runner}"
	chmod +x "${runner}"

	{
		printf 'Output "%s"\n' "${gif}"
		printf 'Set Shell bash\n'
		printf 'Set FontFamily "%s"\n' "${font_family}"
		printf 'Set FontSize %d\n' "${font_size}"
		printf 'Set LineHeight 1.2\n'
		printf 'Set Padding 20\n'
		printf 'Set Width %d\n' "$((cols * gif_cell_width + gif_rest_width))"
		printf 'Set Height %d\n' "$((live_rows * gif_cell_height + gif_rest_height))"
		printf 'Set Framerate 30\n'
		printf 'Set CursorBlink false\n'
		printf 'Set Theme %s\n' "${theme_json}"
		# The prompt is concealed: VHS still finds it to know the program ended,
		# and the last frames show no shell.
		printf 'Hide\nType "%s"\nEnter\n' "PS1='\\[\\e[8m\\]>\\[\\e[28m\\]'"
		printf 'Type "%s"\nEnter\nShow\n' "${runner}"
		if [[ -f ${dir}/keys.tape ]]; then
			cat "${dir}/keys.tape"
			printf '\n'
		fi
		printf 'Wait@%ss\nSleep 2s\n' "${timeout}"
	} >"${tape}"

	# VHS presses fewer keys than the capture helper, and sends the same bytes
	# for the ones it knows. A tape with another key gets no GIF.
	if [[ -f ${dir}/keys.tape ]]; then
		local -a missing=()
		mapfile -t missing < <("${vtcapture}" vhs-keys "${dir}/keys.tape" | sort -u)
		if ((${#missing[@]} > 0)); then
			printf 'VHS cannot press %s\n' "${missing[*]}"
			return 2
		fi
	fi

	debug "vhs ${tape}"
	(cd "${work_dir}" && run vhs "${tape}") >"${work_dir}/vhs.log" 2>&1 || {
		tail -n 5 "${work_dir}/vhs.log"
		return 1
	}
	if ((! dry_run)) && [[ $(<"${work_dir}/grid") != "${live_rows} ${cols}" ]]; then
		printf 'vhs opened a terminal of %s (rows, columns), not %s\n' "$(<"${work_dir}/grid")" "${live_rows} ${cols}"
		return 1
	fi
}

# capture_one <printer/example> renders one example and appends its manifest
# entry to the entries file.
capture_one() {
	local name="$1" dir kind bin raw err theme status='ok' error_text='' exit_code=0
	local -a files=() envs=() run_args=()

	dir="${source_dir}/_examples/${name}"
	kind="$(kind_of "${dir}")"
	bin="${work_dir}/bin/${name//\//_}"
	err="${work_dir}/err-${name//\//_}.log"
	run mkdir -p "${out_dir}/${name%%/*}"

	if ! (cd "${source_dir}" && run go build -o "${bin}" "./_examples/${name}") 2>"${err}"; then
		status='failed'
		error_text="build: $(tail -n 5 "${err}")"
	fi

	set_run_args "${kind}"

	local i=0
	while ((i < ${#themes[@]})); do
		theme="${themes[i]}"
		i=$((i + 1))
		[[ $status == ok ]] || break

		# Each theme gets a run of its own: the terminal reports the background
		# of the theme, and the example picks its palette from that answer.
		raw="${name}.${theme}.ans"
		mapfile -t envs < <(example_env "${kind}" "${theme}")
		if ! (cd "${dir}" && run env -i "${envs[@]}" "${vtcapture}" run "${run_args[@]}" -palette "${theme}" \
			-status "${work_dir}/status" -out "${out_dir}/${raw}" -- "${bin}") 2>"${err}"; then
			status='failed'
			error_text="run (${theme}): $(tail -n 5 "${err}")"
		elif [[ -s ${err} ]]; then
			# The helper reports replies it dropped because they came too late.
			debug "${name} (${theme}): $(<"${err}")"
		fi
		((dry_run)) || exit_code="$(<"${work_dir}/status")"

		# A static example that redrew is live: capture it again as one.
		if [[ $kind == static && $status == ok ]] && ((! dry_run)) && [[ $(<"${work_dir}/redraws") == true ]]; then
			debug "${name}: redraws, capturing it as live"
			kind=live
			set_run_args "${kind}"
			files=()
			i=0
			continue
		fi
		files+=("${raw}")

		if ((dry_run)); then
			files+=("${name}.${theme}.png")
			continue
		fi

		# A failed run still leaves its partial screen, which shows what went
		# wrong. An empty capture is painted too: a program that drew only on
		# the alternate screen leaves an empty terminal behind.
		if [[ -f ${out_dir}/${raw} ]]; then
			"${vtcapture}" paint -palette "${theme}" -cols "${cols}" -font "${font_family}" \
				-font-size "${font_size}" -in "${out_dir}/${raw}" -out "${work_dir}/frame.svg"
			rsvg-convert -z "${png_zoom}" -o "${out_dir}/${name}.${theme}.png" "${work_dir}/frame.svg"
			files+=("${name}.${theme}.png")
		fi
	done

	debug "${name}: kind ${kind}"

	# A live or interactive example without a GIF says why in the manifest,
	# so a still is never taken for the recording.
	local gif_skipped='' gif_status=0
	if [[ $status == ok && $kind != static ]]; then
		if ((no_gif)); then
			gif_skipped="${no_gif_reason}"
		else
			record_gif "${name}" "${dir}" "${bin}" "${kind}" "${out_dir}/${name}.gif" >"${err}" 2>&1 || gif_status=$?
			case "${gif_status}" in
			0) files+=("${name}.gif") ;;
			2) gif_skipped="$(head -n 1 "${err}")" ;;
			*)
				status='failed'
				error_text="gif: $(tail -n 5 "${err}")"
				;;
			esac
		fi
	fi

	if [[ $status == ok && -n $gif_skipped && $no_gif -eq 0 ]]; then
		flow_line "$(chip "${kind}" muted) ${name}" "no GIF: ${gif_skipped}"
	elif [[ $status == ok ]]; then
		flow_line "$(chip "${kind}" muted) ${name}"
	else
		flow_line "$(chip failed danger) ${name}" "${error_text%%$'\n'*}"
	fi

	((dry_run)) && return 0
	jq -n --arg name "${name}" --arg kind "${kind}" --arg status "${status}" --arg error "${error_text}" \
		--argjson exit_code "${exit_code}" --arg gif_skipped "${gif_skipped}" \
		'{name: $name, printer: ($name | split("/")[0]), example: ($name | split("/")[1]),
		  kind: $kind, status: $status, exit_code: $exit_code, files: $ARGS.positional,
		  gif_skipped: (if $gif_skipped == "" then null else $gif_skipped end),
		  error: (if $error == "" then null else $error end)}' \
		--args "${files[@]}" >>"${work_dir}/entries.jsonl"
}

# lock_manifest <manifest> waits until no other run writes the manifest, for
# up to a minute. mkdir is atomic everywhere, flock is missing on macOS.
lock_manifest() {
	local lock="$1.lock" tries=0
	until mkdir "${lock}" 2>/dev/null; do
		((++tries < 600)) || die "Another capture holds ${lock}" 'Remove it if no capture is running'
		sleep 0.1
	done
	manifest_lock="${lock}"
}

unlock_manifest() {
	[[ -z ${manifest_lock} ]] || rmdir "${manifest_lock}"
	manifest_lock=''
}

# The examples to capture, as printer/example, sorted.
select_examples() {
	local sel main rel
	if ((${#examples[@]} == 0)); then
		examples=('')
	fi
	for sel in "${examples[@]}"; do
		while IFS= read -r main; do
			rel="${main#"${source_dir}/_examples/"}"
			printf '%s\n' "${rel%/main.go}"
		done < <(find "${source_dir}/_examples/${sel}" -mindepth 0 -name main.go -path '*/_examples/*/*/main.go' 2>/dev/null)
	done | sort -u
}

capture() {
	need go jq rsvg-convert
	if ((! no_gif)) && ! { have vhs && have ffmpeg; }; then
		warn 'vhs or ffmpeg is missing, so no GIFs this run' 'PNGs of the final screen are still rendered'
		no_gif=1
		no_gif_reason='vhs or ffmpeg is missing'

	fi
	out_dir="${out_dir:-${SCREENSHOTS_DIR:-${repo_root}/.screenshots}}"
	need_dir "${source_dir}/_examples" 'examples directory'
	[[ $timeout =~ ^[0-9]+$ ]] || die "Not a number of seconds: ${timeout}"
	if have fc-list && ! grep -q 'DejaVu Sans Mono' < <(fc-list); then
		die 'Missing font: DejaVu Sans Mono' 'Install it (fonts-dejavu, or brew install --cask font-dejavu)'
	fi

	local -a names=() runs=()
	mapfile -t names < <(select_examples)
	((${#names[@]} > 0)) || die "No examples match: ${examples[*]}"

	# Without --variant one run captures with the flags as given.
	runs=("${variants[@]}")
	((${#runs[@]} > 0)) || runs=('')

	work_dir="$(mktemp -d)"
	trap 'rm -rf "${work_dir}"; unlock_manifest' EXIT
	vtcapture="${work_dir}/vtcapture"

	debug "source ${source_dir}"
	debug "out ${out_dir}"
	debug "work ${work_dir}"

	flow_start 'screenshots' "${#names[@]} examples from ${source_dir}"
	((dry_run)) && dry_banner
	flow_line 'Building the capture helper'
	(cd "${script_dir}/screenshots" && go build -o "${vtcapture}" .)
	mkdir -p "${work_dir}/bin"
	flow_gap

	local variant base="${out_dir}" total=0 failed=0
	for variant in "${runs[@]}"; do
		if [[ -n $variant ]]; then
			apply_variant "${variant}"
			out_dir="${base}/${variant}"
			flow_line "$(chip "${variant}" accent) color ${color}, glyphs ${glyphs:-detected}, ${cols} columns"
		fi
		capture_set "${names[@]}"
		flow_gap
	done

	if ((dry_run)); then
		flow_end 'Dry run finished'
	elif ((failed > 0)); then
		flow_end "Captured $((total - failed)) of ${total}, ${failed} failed, see manifest.json"
		exit 1
	else
		flow_done "Captured ${total} examples"
		flow_end "${base}"
	fi
}

# apply_variant <name> sets the color level, glyphs and width of one variant
# of the snapshot matrix (internal/vttest). Dark and light are captured in
# every variant.
apply_variant() {
	glyphs=''
	cols="${default_cols}"
	case "$1" in
	truecolor) color=truecolor ;;
	256color) color=256 ;;
	16color) color=16 ;;
	nocolor) color=none ;;
	ascii) color=none glyphs=ascii ;;
	narrow) color=truecolor cols=40 ;;
	*) die "Unknown variant: $1" "Use ${all_variants[*]} or all" ;;
	esac
}

# capture_set <names...> captures the examples into out_dir with the current
# settings, merges them into its manifest and adds to the totals.
capture_set() {
	run mkdir -p "${out_dir}"
	: >"${work_dir}/entries.jsonl"

	local name
	for name in "$@"; do
		capture_one "${name}"
	done

	((dry_run)) && return 0
	# A run over some examples updates their entries and keeps the others.
	# Runs into the same directory take turns, or the later one would write
	# its merge over the other's.
	local manifest="${out_dir}/manifest.json"
	lock_manifest "${manifest}"
	if [[ -f $manifest ]]; then
		jq -c '.examples[]' "${manifest}" >"${work_dir}/previous.jsonl"
	else
		: >"${work_dir}/previous.jsonl"
	fi

	# Each entry carries the settings of the run that captured it, since a
	# merged manifest holds entries of several runs.
	jq -s --arg source "${source_dir}" --arg date "$(date -Iseconds)" --argjson cols "${cols}" \
		--argjson env "$(printf '%s\n' "${env_pairs[@]}" | jq -R . | jq -s 'map(select(. != ""))')" \
		--slurpfile previous "${work_dir}/previous.jsonl" \
		--arg color "${color}" --arg glyphs "${glyphs}" \
		'map(. + {generated: $date, source: $source, cols: $cols, color: $color, glyphs: $glyphs, env: $env}) as $current
		| ($current | map(.name)) as $names
		| ([$previous[] | select(.name as $n | $names | index($n) | not)] + $current) | sort_by(.name)
		| {source: $source, generated: $date, cols: $cols, color: $color, glyphs: $glyphs, env: $env,
		  gifs: any(.[].files[]; endswith(".gif")),
		  summary: {
		    total: length,
		    static: map(select(.status != "failed" and .kind == "static")) | length,
		    live: map(select(.status != "failed" and .kind == "live")) | length,
		    interactive: map(select(.status != "failed" and .kind == "interactive")) | length,
		    failed: map(select(.status == "failed")) | length
		  },
		  examples: .}' "${work_dir}/entries.jsonl" >"${manifest}.tmp"
	mv "${manifest}.tmp" "${manifest}"
	unlock_manifest

	total=$((total + $(jq -s 'length' "${work_dir}/entries.jsonl")))
	failed=$((failed + $(jq -s 'map(select(.status == "failed")) | length' "${work_dir}/entries.jsonl")))
}

# --- sheets -------------------------------------------------------------------

label_font() {
	local file=''
	have fc-match && file="$(fc-match -f '%{file}' 'DejaVu Sans:bold' 2>/dev/null || true)"
	printf '%s' "${file:-DejaVu-Sans-Bold}"
}

# tile <png or empty> <label> <out> draws an image with a caption above it,
# or a placeholder when the image does not exist.
tile() {
	local png="$1" label="$2" out="$3"
	if [[ -f $png ]]; then
		magick "${png}" -background '#E6E6E6' -fill '#303030' -font "${font}" -pointsize 28 \
			-gravity northwest label:"${label}" +swap -append "${out}"
	else
		magick -size 600x120 xc:'#E6E6E6' -fill '#808080' -font "${font}" -pointsize 28 \
			-gravity center -annotate +0+0 "${label}: none" "${out}"
	fi
}

# sheet_one <printer> <before dir> <after dir> <out file> composes the
# before/after sheet of one printer: a row per example, dark above light.
sheet_one() {
	local printer="$1" before="$2" after="$3" out="$4" tmp="${work_dir}/sheet" example theme
	local -a names=() rows=()
	mkdir -p "${tmp}"

	mapfile -t names < <(
		find "${before}/${printer}" "${after}/${printer}" -name '*.dark.png' 2>/dev/null |
			sed 's#.*/##; s#\.dark\.png$##' | sort -u
	)
	((${#names[@]} > 0)) || die "No captures of ${printer} in ${before} or ${after}"

	for example in "${names[@]}"; do
		for theme in "${themes[@]}"; do
			tile "${before}/${printer}/${example}.${theme}.png" "before, ${theme}" "${tmp}/b.png"
			tile "${after}/${printer}/${example}.${theme}.png" "after, ${theme}" "${tmp}/a.png"
			magick "${tmp}/b.png" "${tmp}/a.png" -background '#E6E6E6' -gravity northwest -splice 24x0 -gravity north +append \
				"${tmp}/${example}.${theme}.png"
		done
		magick -background '#E6E6E6' -fill '#101010' -font "${font}" -pointsize 40 label:"${printer}/${example}" \
			"${tmp}/${example}.dark.png" "${tmp}/${example}.light.png" -gravity northwest -splice 0x24 -append \
			"${tmp}/${example}.png"
		rows+=("${tmp}/${example}.png")
		debug "composed ${printer}/${example}"
	done

	run mkdir -p "$(dirname "${out}")"
	run magick "${rows[@]}" -background '#E6E6E6' -gravity northwest -append -bordercolor '#E6E6E6' -border 24 +repage -depth 8 "${out}"
	rm -rf "${tmp}"
}

# contact_one <capture dir> <title> <out file> <printer...> composes a contact
# sheet: every example of the printers, dark and light side by side.
contact_one() {
	local dir="$1" title="$2" out="$3" tmp="${work_dir}/contact" printer png example i=0
	local -a cells=() row_files=()
	shift 3
	mkdir -p "${tmp}"

	for printer in "$@"; do
		for png in "${dir}/${printer}"/*.dark.png; do
			[[ -f $png ]] || {
				warn "No captures of ${printer} in ${dir}"
				break
			}
			example="$(basename "${png}" .dark.png)"
			i=$((i + 1))
			# Dark and light side by side at half size, captioned with the name.
			magick \( "${png}" "${png%.dark.png}.light.png" -resize 50% -background '#E6E6E6' -splice 12x0 +append \) \
				-background '#E6E6E6' -fill '#202020' -font "${font}" -pointsize 22 \
				label:"${printer}/${example}" +swap -gravity northwest -append "${tmp}/cell-${i}.png"
			cells+=("${tmp}/cell-${i}.png")
		done
	done
	((${#cells[@]} > 0)) || die "No captures found in ${dir}"

	# Two cells per row, each row as tall as its taller cell.
	for ((i = 0; i < ${#cells[@]}; i += 2)); do
		magick "${cells[@]:i:2}" -background '#E6E6E6' -gravity northwest -splice 32x0 -gravity north +append "${tmp}/row-${i}.png"
		row_files+=("${tmp}/row-${i}.png")
	done

	run mkdir -p "$(dirname "${out}")"
	run magick -background '#E6E6E6' -fill '#101010' -font "${font}" -pointsize 44 label:"${title}" \
		"${row_files[@]}" -gravity northwest -splice 0x32 -append -bordercolor '#E6E6E6' -border 24 +repage -depth 8 "${out}"
	rm -rf "${tmp}"
	debug "contact sheet ${out}: ${#cells[@]} examples"
}

# printers_in <capture dir> prints the printers that have captures, sorted.
printers_in() {
	find "$1" -mindepth 2 -maxdepth 2 -name '*.dark.png' 2>/dev/null | sed 's#/[^/]*$##; s#.*/##' | sort -u
}

# sheets_setup prepares the work directory and the label font of a sheet mode.
sheets_setup() {
	need magick
	work_dir="$(mktemp -d)"
	trap 'rm -rf "${work_dir}"' EXIT
	font="$(label_font)"
}

sheet() {
	[[ -n $before_dir && -n $after_dir ]] || die 'A sheet needs --before <dir> and --after <dir>'
	[[ -n $out_file ]] || die 'Missing --out <file>'
	sheets_setup

	section 'sheet' "${sheet_printer}"
	sheet_one "${sheet_printer}" "${before_dir}" "${after_dir}" "${out_file}"
	success "Wrote ${out_file}"
}

contact() {
	[[ -n $contact_dir ]] || die 'A contact sheet needs --dir <dir>'
	[[ -n $printers ]] || die 'A contact sheet needs --printers <a,b,...>'
	need_dir "${contact_dir}" 'capture directory'
	sheets_setup

	local -a list=()
	IFS=',' read -r -a list <<<"${printers}"
	section 'contact sheet' "${list[*]}"
	contact_one "${contact_dir}" "${contact_title:-${list[*]}}" "${out_file}" "${list[@]}"
	success "Wrote ${out_file}"
}

# sheets writes a before/after sheet for every printer of the after capture,
# and a contact sheet for the after capture and each variant folder in it.
sheets() {
	[[ -n $after_dir ]] || die 'Sheets need --after <dir>'
	[[ -n $out_dir ]] || die 'Sheets need --out <dir>'
	need_dir "${after_dir}" 'capture directory'
	[[ -z $before_dir ]] || need_dir "${before_dir}" 'baseline directory'
	sheets_setup

	local -a modes=() list=()
	local printer mode dir
	# A capture with --variant holds a folder per variant, each with a manifest.
	if [[ -f ${after_dir}/manifest.json ]]; then
		modes+=('')
	fi
	while IFS= read -r dir; do
		modes+=("$(basename "$(dirname "${dir}")")")
	done < <(find "${after_dir}" -mindepth 2 -maxdepth 2 -name manifest.json | sort)
	((${#modes[@]} > 0)) || die "No manifest.json in ${after_dir} or its folders" 'Point --after at the --out of a capture'

	flow_start 'sheets' "${after_dir}"
	((dry_run)) && dry_banner

	for mode in "${modes[@]}"; do
		dir="${after_dir}${mode:+/${mode}}"
		mapfile -t list < <(printers_in "${dir}")
		((${#list[@]} > 0)) || continue
		contact_one "${dir}" "${mode:-all examples}, $(jq -r '"color \(.color // "truecolor"), \(.cols) columns"' "${dir}/manifest.json")" \
			"${out_dir}/contact${mode:+-${mode}}.png" "${list[@]}"
		flow_line "$(chip contact accent) ${out_dir}/contact${mode:+-${mode}}.png" "${#list[@]} printers"
	done

	if [[ -n $before_dir ]]; then
		# Before/after sheets compare the default mode: the after capture
		# itself, or its truecolor folder.
		dir="${after_dir}"
		if [[ ! -f ${dir}/manifest.json ]]; then
			dir="${after_dir}/${modes[0]}"
			[[ ! -f ${after_dir}/truecolor/manifest.json ]] || dir="${after_dir}/truecolor"
		fi
		mapfile -t list < <(printers_in "${dir}")
		for printer in "${list[@]}"; do
			sheet_one "${printer}" "${before_dir}" "${dir}" "${out_dir}/sheet-${printer}.png"
		done
		flow_line "$(chip sheets accent) ${#list[@]} before/after sheets in ${out_dir}"
	fi

	flow_done "Wrote the sheets"
	flow_end "${out_dir}"
}

# --- main ---------------------------------------------------------------------

main() {
	mode=''
	source_dir="${repo_root}"
	out_dir=''
	out_file=''
	timeout=300
	no_gif=0
	examples=()
	no_gif_reason=''
	manifest_lock=''
	cols="${default_cols}"
	color=truecolor
	glyphs=''
	variants=()
	all_variants=(truecolor 256color 16color nocolor ascii narrow)
	env_pairs=()
	interactive_env_pairs=()
	sheet_printer=''
	before_dir=''
	after_dir=''
	contact_dir=''
	printers=''
	contact_title=''

	while [[ $# -gt 0 ]]; do
		case "$1" in
		-h | --help)
			usage
			exit 0
			;;
		-v | --verbose) verbose=1 ;;
		-n | --dry-run) dry_run=1 ;;
		--capture) mode=capture ;;
		--sheet)
			mode=sheet
			sheet_printer="${2:?--sheet needs a printer}"
			shift
			;;
		--sheets) mode=sheets ;;
		--contact)
			mode=contact
			out_file="${2:?--contact needs a file}"
			shift
			;;
		--source)
			source_dir="$(cd "${2:?--source needs a directory}" && pwd)"
			shift
			;;
		--out)
			out_dir="${2:?--out needs a path}"
			out_file="$2"
			shift
			;;
		--example)
			examples+=("${2:?--example needs a name}")
			shift
			;;
		--env)
			[[ ${2:-} == *=* ]] || die "--env needs KEY=VALUE, got: ${2:-}"
			env_pairs+=("$2")
			shift
			;;
		--interactive-env)
			[[ ${2:-} == *=* ]] || die "--interactive-env needs KEY=VALUE, got: ${2:-}"
			interactive_env_pairs+=("$2")
			shift
			;;
		--color)
			color="${2:?--color needs a level}"
			[[ $color =~ ^(truecolor|256|16|none)$ ]] || die "Unknown color level: ${color}" 'Use truecolor, 256, 16 or none'
			shift
			;;
		--glyphs)
			glyphs="${2:?--glyphs needs a set}"
			[[ $glyphs =~ ^(unicode|ascii)$ ]] || die "Unknown glyph set: ${glyphs}" 'Use unicode or ascii'
			shift
			;;
		--cols)
			cols="${2:?--cols needs a number}"
			[[ $cols =~ ^[1-9][0-9]*$ ]] || die "Not a number of columns: ${cols}"
			default_cols="${cols}"
			shift
			;;
		--variant)
			if [[ ${2:?--variant needs a name} == all ]]; then
				variants+=("${all_variants[@]}")
			else
				variants+=("$2")
			fi
			shift
			;;
		--timeout)
			timeout="${2:?--timeout needs seconds}"
			shift
			;;
		--gif-theme)
			gif_theme="${2:?--gif-theme needs a theme}"
			[[ $gif_theme =~ ^(dark|light)$ ]] || die "Unknown theme: ${gif_theme}" 'Use dark or light'
			shift
			;;
		--no-gif)
			no_gif=1
			no_gif_reason='--no-gif'
			;;
		--before)
			before_dir="${2:?--before needs a directory}"
			shift
			;;
		--after)
			after_dir="${2:?--after needs a directory}"
			shift
			;;
		--dir)
			contact_dir="${2:?--dir needs a directory}"
			shift
			;;
		--printers)
			printers="${2:?--printers needs a list}"
			shift
			;;
		--title)
			contact_title="${2:?--title needs text}"
			shift
			;;
		*) die "Unknown option: $1" 'See --help' ;;
		esac
		shift
	done

	case "${mode}" in
	capture) capture ;;
	sheet) sheet ;;
	contact) contact ;;
	sheets) sheets ;;
	*) capture ;;
	esac
}

main "$@"
