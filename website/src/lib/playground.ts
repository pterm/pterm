import { plainText, screenLines, toHTML } from './ansi.ts';
import type { Playground } from './types.ts';

const files = import.meta.glob<{ default: Playground }>('/.generated/playground.json', { eager: true });

/** The captures for the landing page, or nothing before the first "pnpm generate". */
export const playgroundData: Playground | undefined = files['/.generated/playground.json']?.default;

/** The captures as the browser loads them, with every screen as HTML. */
export type PlaygroundData = { widths: number[]; screens: Record<string, string[]>; pipe: string };

export function toPlaygroundData({ widths, screens, pipe }: Playground): PlaygroundData {
	const html = (screen: string) => screenLines(screen).map(toHTML).join('\n');

	return {
		widths,
		screens: Object.fromEntries(Object.entries(screens).map(([look, list]) => [look, list.map(html)])),
		pipe: toHTML(plainText(pipe).trimEnd()),
	};
}
