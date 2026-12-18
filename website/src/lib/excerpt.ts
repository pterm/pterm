import { findExample } from './examples.ts';

/**
 * Cuts lines out of the main.go of an example: from the first line that
 * contains "from" through the next one that contains "to", without the shared
 * indent. A marker that is gone fails the build, so an excerpt never drifts
 * away from the program.
 */
export function excerpt(id: string, from: string, to: string = from): string {
	const code = findExample(id).files[0]?.code ?? '';
	const lines = code.split('\n');

	const start = lines.findIndex((line) => line.includes(from));
	if (start < 0) throw new Error(`_examples/${id}/main.go has no line with "${from}"`);

	const end = lines.findIndex((line, i) => i >= start && line.includes(to));
	if (end < 0) throw new Error(`_examples/${id}/main.go has no line with "${to}" after "${from}"`);

	return dedent(lines.slice(start, end + 1)).join('\n');
}

function dedent(lines: string[]): string[] {
	const indents = lines.filter((line) => line.trim() !== '').map((line) => line.match(/^\t*/)?.[0].length ?? 0);
	const shared = Math.min(...indents);

	return lines.map((line) => line.slice(shared));
}
