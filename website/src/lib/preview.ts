import { readFile } from 'node:fs/promises';
import satori from 'satori';
import sharp from 'sharp';
import { cellWidth, toRuns } from './ansi.ts';
import palette from '../../.generated/palette.json';

type Style = Record<string, string | number>;
type Node = { type: string; props: { style: Style; children?: Node[] | string } };

const font = (name: string) => readFile(`src/fonts/og/${name}.ttf`);

const fonts = [
	{ name: 'Mono', data: await font('jetbrains-mono-700'), weight: 700 as const },
	{ name: 'Mono', data: await font('jetbrains-mono-400'), weight: 400 as const },
	{ name: 'Marks', data: await font('marks-cascadia-400'), weight: 400 as const },
	{ name: 'Sans', data: await font('inter-400'), weight: 400 as const },
];

/** Output taller than this is cut: the image has a fixed height. */
const maxLines = 9;

const box = (style: Style, children?: Node[] | string): Node => ({
	type: 'div',
	props: { style: { display: 'flex', ...style }, ...(children === undefined ? {} : { children }) },
});

/** Draws the image that shows when somebody shares a page: 1200 by 630 pixels. */
export async function drawPreview({ title, text, lines }: { title: string; text: string; lines: string[] }): Promise<Buffer> {
	const shown = lines.slice(0, maxLines);
	const fontSize = Math.min(25, Math.floor(1010 / (cellWidth(shown) * 0.6)));

	const output = shown.map((line) =>
		box(
			{ height: Math.round(fontSize * 1.28), whiteSpace: 'pre' },
			toRuns(line).map(({ text, style }) =>
				box(
					{
						whiteSpace: 'pre',
						color: concrete(style.fg) ?? palette.foreground,
						...(concrete(style.bg) ? { backgroundColor: concrete(style.bg) ?? '' } : {}),
					},
					// Satori drops the spaces at the end of a box, but not these.
					text.replaceAll(' ', '\u00a0'),
				),
			),
		),
	);

	const rail = `linear-gradient(to bottom, ${palette.primary}, ${palette.accent})`;

	const image = box({ width: 1200, height: 630, backgroundColor: palette.background, color: palette.foreground }, [
		box({ position: 'absolute', left: 56, top: 78, width: 3, height: 482, backgroundImage: rail }),
		box({ position: 'absolute', left: 56, top: 78, width: 34, height: 3, backgroundColor: palette.primary }),
		box({ position: 'absolute', left: 56, top: 557, width: 34, height: 3, backgroundColor: palette.accent }),
		box({ flexDirection: 'column', width: 1080, height: 630, marginLeft: 112, paddingTop: 52, overflow: 'hidden' }, [
			box({ fontFamily: 'Mono', fontWeight: 700, fontSize: title.length > 22 ? 62 : 76, letterSpacing: '-0.05em', color: palette.strong }, title),
			box({ marginTop: 10, width: 980, fontFamily: 'Sans', fontSize: 28, lineHeight: 1.35 }, clamp(text)),
			box({ flexDirection: 'column', marginTop: 34, fontFamily: 'Mono, Marks', fontSize }, output),
		]),
		box({ position: 'absolute', left: 112, bottom: 48, width: 1088, height: 46, backgroundColor: palette.background }, [
			box({ alignItems: 'center', fontFamily: 'Mono', fontWeight: 700, fontSize: 30, letterSpacing: '-0.03em', color: palette.accent }, 'pterm.sh'),
		]),
	]);

	const svg = await satori(image as never, { width: 1200, height: 630, fonts });

	return sharp(Buffer.from(svg)).png({ palette: true }).toBuffer();
}

/** The sentences that fit on three lines. */
function clamp(text: string): string {
	const words = text.slice(0, 170);
	if (words === text) return text;

	return words.slice(0, Math.max(words.lastIndexOf('. ') + 1, words.lastIndexOf(' '))).replace(/[,:]$/, '');
}

/** Drops colors that only the page knows, such as var(--ansi-1). */
function concrete(color: string | undefined): string | undefined {
	return color?.startsWith('var') ? undefined : color;
}
