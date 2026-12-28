/**
 * Turns the styled text of a capture into HTML. The 16 colors of the terminal
 * palette become CSS variables, every other color stays the one that was printed.
 */

type Style = {
	fg?: string | undefined;
	bg?: string | undefined;
	bold: boolean;
	dim: boolean;
	italic: boolean;
	underline: boolean;
	strike: boolean;
	reverse: boolean;
};

const plain: Style = { bold: false, dim: false, italic: false, underline: false, strike: false, reverse: false };

/** An SGR sequence, any other CSI sequence, or an OSC sequence such as a link. */
const sequence = /\x1b\[([0-9;:]*)m|\x1b\[[0-9;?]*[A-Za-ln-z]|\x1b\].*?(?:\x07|\x1b\\)/g;

/** Characters that fill two cells. They rarely have twice the width of the terminal font. */
const wide = /[ᄀ-ᅟ⺀-꓏가-힣豈-﫿︰-﹯＀-｠￠-￦]|\p{Emoji_Presentation}(?:‍\p{Emoji_Presentation})*/gu;

export function toHTML(line: string): string {
	return toRuns(line)
		.map(({ text, style }) => span(text, style))
		.join('');
}

/** Splits a line into pieces of one style each. */
export function toRuns(line: string): { text: string; style: Style }[] {
	const runs = [];
	let style = plain;
	let last = 0;

	for (const match of line.matchAll(sequence)) {
		runs.push({ text: line.slice(last, match.index), style });
		last = match.index + match[0].length;
		if (match[1] !== undefined) style = apply(style, match[1]);
	}

	runs.push({ text: line.slice(last), style });

	return runs.filter(({ text }) => text !== '');
}

/** The lines of a screen, without the blank lines around it. */
export function screenLines(screen: string): string[] {
	return trimBlank(screen.split('\n'));
}

/** The lines without the blank lines around them and without the indent they share. */
export function trimMargins(lines: string[]): string[] {
	const trimmed = trimBlank(lines);
	const indents = trimmed.filter((line) => plainText(line).trim() !== '').map((line) => line.search(/[^ ]/));
	const shared = Math.min(...indents);

	return trimmed.map((line) => line.slice(shared));
}

function trimBlank(screen: string[]): string[] {
	const lines = [...screen];
	while (lines.length > 0 && plainText(lines.at(-1) ?? '').trim() === '') lines.pop();
	while (lines.length > 0 && plainText(lines[0] ?? '').trim() === '') lines.shift();

	return lines;
}

/** The number of terminal cells that the longest of the lines takes. */
export function cellWidth(lines: string[]): number {
	return Math.max(
		1,
		...lines.map((line) => {
			const text = plainText(line).trimEnd();
			const pairs = text.match(wide)?.join('') ?? '';

			return [...text].length - [...pairs].length + 2 * (text.match(wide)?.length ?? 0);
		}),
	);
}

export function plainText(text: string): string {
	return text.replace(sequence, '');
}

function span(text: string, style: Style): string {
	if (text === '') return '';

	const content = text
		.replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c] ?? c)
		.replace(wide, '<span class="w2">$&</span>');

	const [fg, bg] = style.reverse ? [style.bg ?? 'var(--term-bg)', style.fg ?? 'var(--term-fg)'] : [style.fg, style.bg];

	const classes = [
		style.bold && 'b',
		style.dim && 'd',
		style.italic && 'i',
		style.underline && 'u',
		style.strike && 's',
	].filter(Boolean);
	const css = [fg && `color:${fg}`, bg && `background:${bg}`].filter(Boolean);

	if (classes.length === 0 && css.length === 0) return content;

	const attributes = [
		classes.length > 0 && `class="${classes.join(' ')}"`,
		css.length > 0 && `style="${css.join(';')}"`,
	].filter(Boolean);

	return `<span ${attributes.join(' ')}>${content}</span>`;
}

function apply(style: Style, parameters: string): Style {
	const next = { ...style };
	const codes = parameters.split(/[;:]/).map(Number);

	for (let i = 0; i < codes.length; i++) {
		const code = codes[i] ?? 0;

		if (code === 0) Object.assign(next, plain, { fg: undefined, bg: undefined });
		else if (code === 1) next.bold = true;
		else if (code === 2) next.dim = true;
		else if (code === 3) next.italic = true;
		else if (code === 4) next.underline = true;
		else if (code === 7) next.reverse = true;
		else if (code === 9) next.strike = true;
		else if (code === 22) next.bold = next.dim = false;
		else if (code === 23) next.italic = false;
		else if (code === 24) next.underline = false;
		else if (code === 27) next.reverse = false;
		else if (code === 29) next.strike = false;
		else if (code >= 30 && code <= 37) next.fg = indexed(code - 30);
		else if (code === 39) next.fg = undefined;
		else if (code >= 40 && code <= 47) next.bg = indexed(code - 40);
		else if (code === 49) next.bg = undefined;
		else if (code >= 90 && code <= 97) next.fg = indexed(code - 82);
		else if (code >= 100 && code <= 107) next.bg = indexed(code - 92);
		else if (code === 38 || code === 48) {
			const [color, used] = extended(codes.slice(i + 1));
			next[code === 38 ? 'fg' : 'bg'] = color;
			i += used;
		}
	}

	return next;
}

/** Reads the color after a 38 or 48 and returns it with the number of codes it took. */
function extended(codes: number[]): [color: string | undefined, used: number] {
	if (codes[0] === 5) return [indexed(codes[1] ?? 0), 2];
	if (codes[0] !== 2) return [undefined, 0];

	const hex = codes.slice(1, 4).map((value) => value.toString(16).padStart(2, '0'));

	return [`#${hex.join('')}`, 4];
}

/** A color of the 256 color palette: 16 of the terminal, a 6x6x6 cube and 24 grays. */
function indexed(index: number): string {
	if (index < 16) return `var(--ansi-${index})`;

	if (index >= 232) {
		const gray = 8 + (index - 232) * 10;

		return `rgb(${gray} ${gray} ${gray})`;
	}

	const level = (value: number) => (value === 0 ? 0 : 55 + value * 40);
	const cube = index - 16;

	return `rgb(${level(Math.floor(cube / 36))} ${level(Math.floor(cube / 6) % 6)} ${level(cube % 6)})`;
}
