import type { Cast } from './cast.ts';

/** How long the last frame stays before a recording starts again. */
const restartAfter = 2500;

/**
 * Plays the recording of an example as text. It loads when it gets close to
 * the screen, plays only while it is visible, and waits for the play button
 * when the reader prefers less motion.
 */
class PTermCast extends HTMLElement {
	#cast: Cast | undefined;
	#screen = this.querySelector<HTMLElement>('.screen')!;
	#button = this.querySelector('button')!;
	#range = this.querySelector('input')!;

	#rows: HTMLElement[] = [];
	#cursor = document.createElement('i');
	#frame = -1;
	#start = Number(this.dataset['start']);
	#time = this.#start;
	#lastTick = 0;
	#request = 0;

	/** False once the reader pressed pause, so scrolling does not start it again. */
	#wanted = !matchMedia('(prefers-reduced-motion: reduce)').matches;
	#visible = false;

	#observer = new IntersectionObserver(
		([entry]) => {
			this.#visible = entry?.isIntersecting ?? false;
			void this.#update();
		},
		{ rootMargin: '0px 0px -12% 0px' },
	);

	connectedCallback() {
		this.#cursor.className = 'cursor';
		this.querySelector<HTMLElement>('.controls')!.hidden = false;

		this.#button.addEventListener('click', () => {
			this.#wanted = !this.hasAttribute('data-playing');
			void this.#update();
		});

		this.#range.addEventListener('input', async () => {
			await this.#load();
			this.#seek(this.#start + (Number(this.#range.value) / 1000) * (this.#end - this.#start));
		});

		this.#observer.observe(this);
	}

	disconnectedCallback() {
		this.#observer.disconnect();
		cancelAnimationFrame(this.#request);
	}

	get #end(): number {
		return this.#cast?.frames.at(-1)?.[0] ?? 0;
	}

	get #done(): number {
		return Math.min((this.#time - this.#start) / (this.#end - this.#start), 1);
	}

	async #load() {
		if (this.#cast) return;

		const response = await fetch(this.dataset['src']!);
		this.#cast ??= (await response.json()) as Cast;
	}

	async #update() {
		const play = this.#wanted && this.#visible;
		if (play) await this.#load();

		// Loading takes time, so the recording may have left the screen since.
		const playing = play && this.#wanted && this.#visible;
		this.toggleAttribute('data-playing', playing);
		this.#button.ariaLabel = playing ? 'Pause the recording' : 'Play the recording';

		cancelAnimationFrame(this.#request);
		if (playing) {
			this.#lastTick = performance.now();
			this.#request = requestAnimationFrame(this.#tick);
		}
	}

	#tick = (now: number) => {
		this.#seek(this.#time + now - this.#lastTick);
		this.#lastTick = now;

		if (this.#time > this.#end + restartAfter) this.#seek(this.#start);

		this.#range.value = String(this.#done * 1000);
		this.#request = requestAnimationFrame(this.#tick);
	};

	#seek(time: number) {
		const { frames } = this.#cast!;

		if (time < this.#time || this.#frame < 0) this.#reset();
		this.#time = time;

		while ((frames[this.#frame + 1]?.[0] ?? Infinity) <= time || this.#frame < 0) {
			this.#frame++;
			this.#draw(frames[this.#frame]!);
		}

		this.#range.style.setProperty('--done', `${this.#done * 100}%`);
	}

	#reset() {
		this.#frame = -1;
		this.#rows = Array.from({ length: this.#cast!.rows }, () => document.createElement('div'));
		for (const row of this.#rows) row.textContent = '\n';
		this.#screen.replaceChildren(...this.#rows, this.#cursor);
	}

	#draw([, column = -1, row = -1, height = 0, ...changes]: number[]) {
		for (let i = 0; i < changes.length; i += 2) {
			this.#rows[changes[i]!]!.innerHTML = this.#cast!.lines[changes[i + 1]!] || '\n';
		}

		for (const unused of this.#rows.slice(height)) {
			if (unused.textContent !== '\n') unused.textContent = '\n';
		}

		this.#cursor.hidden = column < 0;
		this.#cursor.style.translate = `calc(${column} * var(--cell)) calc(${row} * 1lh)`;
	}
}

customElements.define('pterm-cast', PTermCast);
