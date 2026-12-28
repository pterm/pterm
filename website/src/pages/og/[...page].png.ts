import type { APIRoute, GetStaticPaths } from 'astro';
import { getCollection } from 'astro:content';
import { migration, site } from '../../data/site.ts';
import { screenLines, trimMargins } from '../../lib/ansi.ts';
import { poster } from '../../lib/cast.ts';
import { exampleId, findCapture, printers } from '../../lib/examples.ts';
import { drawPreview } from '../../lib/preview.ts';

/** The example whose output stands on the preview of a page of the docs. */
const docExamples: Record<string, string> = {
	'docs/composition': 'columns/demo',
	'docs/live-output': 'progressbar/demo',
	'docs/coding-agents': 'spinner/static',
	'docs/prompts': 'select/demo',
	'docs/output-modes': 'spinner/static',
	'docs/theming': 'theme/demo',
	'docs/printers': 'table/demo',
};

export const getStaticPaths = (async () => {
	const docs = await getCollection('docs');

	const pages = [
		{ page: 'index', title: site.tagline, text: site.description, example: 'status/demo' },
		{
			page: 'examples',
			title: 'PTerm examples',
			text: 'Every PTerm printer with output and code.',
			example: 'table/demo',
		},
		{ page: 'docs/migrate', title: migration.title, text: migration.description, example: 'status/demo' },
		...docs.map(({ id, data }) => ({
			page: id,
			title: data.title,
			text: data.description ?? '',
			example: docExamples[id] ?? 'status/demo',
		})),
		...printers.map((printer) => ({
			page: `examples/${printer.slug}`,
			title: printer.title,
			text: printer.intro,
			example: printer.examples[0] ? exampleId(printer.examples[0]) : '',
		})),
	];

	return pages.map(({ page, ...props }) => ({ params: { page }, props }));
}) satisfies GetStaticPaths;

export const GET: APIRoute = async ({ props }) => {
	const { title, text, example } = props as { title: string; text: string; example: string };
	const screen = findCapture(example)?.wide;
	const lines = screen?.cast ? trimMargins(poster(screen.cast)) : screenLines(screen?.screen ?? '');

	const image = await drawPreview({ title, text, lines });

	return new Response(new Uint8Array(image), { headers: { 'Content-Type': 'image/png' } });
};
