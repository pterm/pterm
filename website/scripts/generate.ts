/**
 * Writes everything the site shows about PTerm to website/.generated: the
 * examples with their code, the API reference, the colors of the theme, and
 * what each example prints.
 *
 * The output comes from running the examples in the virtual terminal of
 * scripts/screenshots. A capture is kept until the binary of its example, its
 * keys or the capture tool change, so only the first run is slow.
 */
import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync } from 'node:fs';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { availableParallelism, homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { promisify } from 'node:util';
import type { Capture, Example, Playground, Screencast } from '../src/lib/types.ts';

const exec = promisify(execFile);

const root = resolve(import.meta.dirname, '../..');
const out = resolve(import.meta.dirname, '../.generated');

/** Columns of the two captures of an example. The narrow one fits a phone. */
const wideColumns = 80;
const narrowColumns = 44;

/** The size the tour is designed for, see scripts/readme/demo.tape. */
const tour = 'demo/demo';
const tourColumns = 100;

/** Rows of the terminal of a recording, and of one that only needs its last screen. */
const liveRows = 30;
const staticRows = 60;

/** Raise this when the way record and run capture an example changes. */
const captureFormat = '1';

const playgroundExample = 'columns/demo';

/** Examples that also run as a coding agent runs them: through a pipe, with AI_AGENT set. */
const agentExamples = new Set(['progressbar/multiple', 'confirm/demo']);

const terminalEnv = {
	HOME: homedir(),
	PATH: '/usr/bin:/bin',
	LANG: 'C.UTF-8',
	COLORFGBG: '15;0',
	TERM: 'xterm-256color',
	COLORTERM: 'truecolor',
};

const work = await mkdtemp(join(tmpdir(), 'pterm-site-'));

async function generate() {
	await mkdir(join(out, 'captures'), { recursive: true });

	const [examplesJSON, apiJSON] = await Promise.all([
		go('run', 'scripts/examplesreadme.go', '-json'),
		go('run', 'scripts/apidocs.go'),
	]);
	const examples = JSON.parse(examplesJSON) as Example[];

	await write('examples.json', examplesJSON);
	await write('api.json', apiJSON);

	const vtcapture = join(work, 'vtcapture');
	await go('build', '-C', 'scripts/screenshots', ...reproducible, '-o', vtcapture, '.');

	await writeColors(vtcapture);

	const toolHash = hash(await readFile(vtcapture), captureFormat);

	// Most runs wait for a sleep in the example, so more of them than there
	// are processors can be under way. The builds take the processors.
	const builds = limiter(Math.max(2, Math.floor(availableParallelism() / 3)));
	const runs = limiter(16);

	const failures: string[] = [];
	let cached = 0;

	const captures = examples.map(async (example) => {
		const id = `${example.printer}/${example.name}`;
		const target = join(out, 'captures', `${id}.json`);

		try {
			const binary = join(work, id.replace('/', '_'));
			await builds(() => go('build', ...reproducible, '-o', binary, `./_examples/${id}`));

			const keys = join(root, '_examples', id, 'keys.tape');
			const tape = existsSync(keys) ? keys : undefined;
			const key = hash(toolHash, await readFile(binary), tape ? await readFile(tape) : '', agentExamples.has(id) ? 'agent' : '');

			if (existsSync(target) && (JSON.parse(await readFile(target, 'utf8')) as Capture).key === key) {
				cached++;
			} else {
				const capture = await runs(() => record(vtcapture, binary, id, tape));
				const agent = agentExamples.has(id) ? await runs(() => runAsAgent(binary)) : undefined;
				await write(`captures/${id}.json`, JSON.stringify({ key, ...capture, agent }));
				console.log(`captured ${id}`);
			}

			if (id === playgroundExample) {
				await write('playground.json', JSON.stringify(await playground(vtcapture, binary)));
			}

			await rm(binary);
		} catch (error) {
			failures.push(`${id}: ${error instanceof Error ? error.message : String(error)}`);
		}
	});

	await Promise.all(captures);

	if (failures.length > 0) {
		throw new Error(`no capture of ${failures.length} examples:\n${failures.join('\n')}`);
	}

	console.log(`${examples.length} examples, ${cached} of them unchanged`);
}

async function record(vtcapture: string, binary: string, id: string, tape?: string): Promise<Omit<Capture, 'key'>> {
	if (id === tour) {
		const wide = await run(vtcapture, binary, { id, columns: tourColumns, rows: liveRows, tape });

		return { live: true, wide, narrow: wide };
	}

	const [wide, narrow] = await Promise.all(
		[wideColumns, narrowColumns].map((columns) => run(vtcapture, binary, { id, columns, tape })),
	);
	if (!wide || !narrow) throw new Error('unreachable: two widths give two captures');

	return { live: Boolean(wide.cast), wide, narrow };
}

type RunOptions = { id: string; columns: number; rows?: number; tape?: string | undefined };

/** Runs a binary once for its last screen, and once more as a recording if it redraws. */
async function run(vtcapture: string, binary: string, options: RunOptions) {
	const prefix = join(work, `${options.id.replace('/', '_')}-${options.columns}`);
	const keys = options.tape ? ['-keys', options.tape] : [];
	const redraws = `${prefix}.redraws`;
	const live = options.rows !== undefined || options.tape !== undefined;

	const capture = async (rows: number, ...flags: string[]) => {
		const args = ['run', '-cols', String(options.columns), '-rows', String(rows), '-timeout', '380s'];
		const { stdout } = await exec(vtcapture, [...args, ...keys, ...flags, '--', binary], {
			cwd: join(root, '_examples', options.id),
			env: terminalEnv,
			maxBuffer: 1 << 26,
		});

		return stdout;
	};

	if (!live) {
		const screen = await capture(staticRows, '-redraws', redraws);
		if ((await readFile(redraws, 'utf8')).trim() !== 'true') {
			return { columns: options.columns, screen };
		}
	}

	const frames = `${prefix}.json`;
	const screen = await capture(options.rows ?? liveRows, '-frames', frames);
	const cast = JSON.parse(await readFile(frames, 'utf8')) as Screencast;

	return { columns: options.columns, screen, cast };
}

/** Runs a binary without keys and returns the text a coding agent gets. */
async function runAsAgent(binary: string): Promise<string> {
	const { stdout } = await exec('sh', ['-c', '"$0" 2>&1 </dev/null', binary], {
		env: { ...terminalEnv, AI_AGENT: 'example' },
		timeout: 60_000,
	});

	return stdout;
}

/** Runs one example in many terminals, for the playground on the landing page. */
async function playground(vtcapture: string, binary: string): Promise<Playground> {
	const widths = Array.from({ length: 30 }, (_, i) => 34 + i * 2);
	const looks = {
		truecolor: {},
		ansi: { TERM: 'xterm', COLORTERM: '' },
		mono: { NO_COLOR: '1' },
		ascii: { PTERM_GLYPHS: 'ascii', NO_COLOR: '1' },
	};
	const limit = limiter(8);

	const screens = await Promise.all(
		Object.entries(looks).map(async ([look, env]) => {
			const list = await Promise.all(
				widths.map((columns) =>
					limit(async () => {
						const args = ['run', '-cols', String(columns), '--', binary];
						const { stdout } = await exec(vtcapture, args, { env: { ...terminalEnv, ...env } });

						return stdout;
					}),
				),
			);

			return [look, list] as const;
		}),
	);

	const { stdout: pipe } = await exec(binary, [], { env: { ...terminalEnv, COLORTERM: '' } });

	return { example: playgroundExample, widths, screens: Object.fromEntries(screens), pipe };
}

/**
 * Writes the colors of the site: the dark palette of theme.go and the terminal
 * palette that the recordings use. The pages read theme.css, and the preview
 * images, which are drawn without CSS, read palette.json.
 */
async function writeColors(vtcapture: string) {
	const theme = await readFile(join(root, 'theme.go'), 'utf8');
	const matches = theme.matchAll(/^\s*role(\w+):\s*\{ink\(0x([0-9A-F]{6}),/gm);
	const roles = Object.fromEntries([...matches].map(([, role = '', hex]) => [kebab(role), `#${hex}`]));
	if (!roles['primary'] || !roles['accent']) {
		throw new Error('found no palette in theme.go, has its format changed?');
	}

	const { stdout } = await exec(vtcapture, ['theme', '-palette', 'dark']);
	const terminal = JSON.parse(stdout) as Record<string, string>;
	const ansi = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'];
	const bright = ansi.map((name) => `bright${name.charAt(0).toUpperCase()}${name.slice(1)}`);

	const variables = [
		...Object.entries(roles).map(([role, hex]) => `--tone-${role}: ${hex};`),
		`--term-bg: ${terminal['background']};`,
		`--term-fg: ${terminal['foreground']};`,
		`--term-cursor: ${terminal['cursor']};`,
		...[...ansi, ...bright].map((name, i) => `--ansi-${i}: ${terminal[name]};`),
	];
	const palette = {
		background: terminal['background'],
		foreground: terminal['foreground'],
		strong: terminal['brightWhite'],
		primary: roles['primary'],
		accent: roles['accent'],
	};

	await write('theme.css', `:root {\n\t${variables.join('\n\t')}\n}\n`);
	await write('palette.json', JSON.stringify(palette));
}

function kebab(name: string): string {
	return name.replace(/(?<=[a-z])[A-Z]/g, (letter) => `-${letter}`).toLowerCase();
}

/** Flags that give the same binary for the same source, wherever it is built. */
const reproducible = ['-trimpath', '-buildvcs=false', '-ldflags=-s -w'];

async function go(...args: string[]): Promise<string> {
	const { stdout } = await exec('go', args, { cwd: root, maxBuffer: 1 << 26 });

	return stdout;
}

async function write(name: string, text: string) {
	const path = join(out, name);
	await mkdir(dirname(path), { recursive: true });

	// The dev server reloads on every write, so an unchanged file stays alone.
	if (existsSync(path) && (await readFile(path, 'utf8')) === text) return;

	await writeFile(path, text);
}

function hash(...parts: (string | Buffer)[]): string {
	const sum = createHash('sha256');
	for (const part of parts) sum.update(part);

	return sum.digest('hex');
}

/** Returns a function that runs at most max tasks at a time. */
function limiter(max: number) {
	const waiting: (() => void)[] = [];
	let active = 0;

	return async <T>(task: () => Promise<T>): Promise<T> => {
		if (active >= max) await new Promise<void>((next) => waiting.push(next));
		active++;

		try {
			return await task();
		} finally {
			active--;
			waiting.shift()?.();
		}
	};
}

try {
	await generate();
} finally {
	await rm(work, { recursive: true, force: true });
}
