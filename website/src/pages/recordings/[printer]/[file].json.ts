import type { APIRoute, GetStaticPaths } from 'astro';
import { toCast } from '../../../lib/cast.ts';
import { exampleId, examples, findCapture } from '../../../lib/examples.ts';

export const getStaticPaths = (() =>
	examples.flatMap((example) => {
		const capture = findCapture(exampleId(example));
		if (!capture) return [];

		const screens = new Map([capture.wide, capture.narrow].map((screen) => [screen.columns, screen]));

		return [...screens.values()].flatMap(({ columns, cast }) =>
			cast ? [{ params: { printer: example.printer, file: `${example.name}.${columns}` }, props: { cast } }] : [],
		);
	})) satisfies GetStaticPaths;

export const GET: APIRoute = ({ props }) => Response.json(toCast(props['cast']));
