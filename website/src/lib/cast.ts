import { toHTML } from './ansi.ts';
import type { Screencast } from './types.ts';

/**
 * A screencast as the player loads it. A frame starts with its time, the
 * column and row of the cursor (-1 while it is hidden) and the number of rows.
 * Pairs of a row and a line follow, one for each row that changed.
 */
export type Cast = { rows: number; lines: string[]; frames: number[][] };

export function toCast(cast: Screencast): Cast {
	let shown: number[] = [];

	const frames = cast.frames.map(({ at, screen, cursor }) => {
		const frame = [at, cursor?.[0] ?? -1, cursor?.[1] ?? -1, screen.length];
		for (const [row, line] of screen.entries()) {
			if (shown[row] !== line) frame.push(row, line);
		}

		shown = screen;

		return frame;
	});

	return { rows: usedRows(cast), lines: cast.lines.map(toHTML), frames };
}

/** The most rows any frame fills, so the player keeps its height. */
export function usedRows(cast: Screencast): number {
	return Math.max(...cast.frames.map((frame) => frame.screen.length));
}

/** The lines of the fullest frame: the menu of a prompt, not the line it leaves. */
export function poster(cast: Screencast): string[] {
	const blank = new Set(cast.lines.flatMap((line, i) => (line.trim() === '' ? [i] : [])));
	const filled = (screen: number[]) => screen.filter((line) => !blank.has(line)).length;

	const best = cast.frames.reduce((a, b) => (filled(b.screen) >= filled(a.screen) ? b : a));

	return best.screen.map((line) => cast.lines[line] ?? '');
}
