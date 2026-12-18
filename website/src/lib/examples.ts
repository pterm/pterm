import { printers as catalog } from '../data/printers.ts';
import type { API, Capture, Example, TypeDoc } from './types.ts';

const generated = import.meta.glob<{ default: unknown }>('/.generated/{examples,api}.json', { eager: true });
const captures = import.meta.glob<{ default: Capture }>('/.generated/captures/*/*.json', { eager: true });

function load<T>(name: string): T {
	const module = generated[`/.generated/${name}.json`];
	if (!module) throw new Error(`website/.generated/${name}.json is missing, run: pnpm generate`);

	return module.default as T;
}

export const api = load<API>('api');
export const examples = load<Example[]>('examples');

export function findExample(id: string): Example {
	const example = examples.find((e) => exampleId(e) === id);
	if (!example) throw new Error(`there is no example _examples/${id}`);

	return example;
}

export function exampleId(example: Example): string {
	return `${example.printer}/${example.name}`;
}

/** The output of an example, or nothing while the first "pnpm generate" still runs. */
export function findCapture(id: string): Capture | undefined {
	return captures[`/.generated/captures/${id}.json`]?.default;
}

/** One folder below _examples/ with all of its examples. */
export type Printer = {
	slug: string;
	title: string;
	group: string;
	examples: Example[];
	type: TypeDoc | undefined;
	/** One or two sentences about the printer. */
	intro: string;
	/** The words people search for, from the table in doc.go. */
	words: string[];
};

export const printers: Printer[] = [...Map.groupBy(examples, (e) => e.printer)].map(([slug, list]) => {
	const known = catalog[slug];
	const type = api.types.find((t) => t.name.toLowerCase() === (known?.type ?? slug).toLowerCase());

	return {
		slug,
		title: known?.title ?? type?.name ?? slug,
		group: known?.group ?? 'More',
		examples: list,
		type,
		// Some synopses lead into a code block, which the intro does not show.
		intro: known?.intro ?? type?.synopsis.replace(/:$/, '.') ?? '',
		words: type ? searchWords(type.name) : [],
	};
});

/** The printers by group, in the order of the groups in the catalog. */
export const groups = [...Map.groupBy(
	printers.toSorted((a, b) => rank(a.slug) - rank(b.slug)),
	(p) => p.group,
)].map(([name, list]) => ({ name, printers: list }));

function rank(slug: string): number {
	const index = Object.keys(catalog).indexOf(slug);

	return index < 0 ? Number.MAX_SAFE_INTEGER : index;
}

function searchWords(type: string): string[] {
	const name = new RegExp(`(^|[^A-Za-z])(New)?${type}($|[^A-Za-z])`);

	return api.needs.filter((need) => name.test(need.api)).map((need) => need.words);
}

/** "multiple-lines" and "custom_colors" as titles: "Multiple lines", "Custom colors". */
export function exampleTitle(example: Example): string {
	if (example.name === 'demo') return 'Demo';

	const words = example.name.replace(/[-_]/g, ' ').replace(/\b(csv|json)\b/g, (word) => word.toUpperCase());

	return words.charAt(0).toUpperCase() + words.slice(1);
}

export function sourceURL(path: string): string {
	return `https://github.com/pterm/pterm/blob/${branch}/${path}`;
}

const branch = 'main';

/** The sidebar of the explorer. */
export const explorerSidebar = [
	{ label: 'All examples', link: '/examples/' },
	...groups.map((group) => ({
		label: group.name,
		items: group.printers.map((printer) => ({ label: printer.title, link: `/examples/${printer.slug}/` })),
	})),
];
