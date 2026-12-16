/**
 * Fails when a page of the built site links to a page, a file or a heading of
 * the site that does not exist.
 */
import { existsSync } from 'node:fs';
import { glob, readFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';

const dist = resolve(import.meta.dirname, '../dist');
const origin = 'https://pterm.sh';

const pages = new Map<string, { links: string[]; ids: Set<string> }>();

for await (const file of glob('**/*.html', { cwd: dist })) {
	const html = await readFile(join(dist, file), 'utf8');
	const attributes = (pattern: RegExp) => [...html.matchAll(pattern)].map((match) => match[1] ?? '');

	pages.set(`/${file.replace(/index\.html$/, '')}`, {
		links: attributes(/\s(?:href|src|data-src)="([^"]*)"/g).map((link) => link.replaceAll('&amp;', '&')),
		ids: new Set(attributes(/\sid="([^"]*)"/g)),
	});
}

const broken: string[] = [];

for (const [path, { links }] of pages) {
	for (const link of links) {
		const url = new URL(link, origin + path);
		if (url.origin !== origin) continue;

		const target = pages.get(url.pathname);
		const heading = decodeURIComponent(url.hash.slice(1));

		if (!target && !existsSync(join(dist, url.pathname))) broken.push(`${path}: ${link} does not exist`);
		else if (target && heading && !target.ids.has(heading)) broken.push(`${path}: ${link} has no such heading`);
		else if (!target && !url.pathname.includes('.')) broken.push(`${path}: ${link} needs a slash at the end`);
	}
}

if (broken.length > 0) {
	console.error(`${broken.length} broken links:\n${broken.join('\n')}`);
	process.exit(1);
}

console.log(`checked the links of ${pages.size} pages`);
