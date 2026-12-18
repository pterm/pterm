/**
 * The filter of the example explorer. It hides what does not match and moves a
 * pointer over the rest, the way PTerm's Select does in a terminal. Without
 * JavaScript the page is the full list.
 */
class ExampleExplorer extends HTMLElement {
	#input = this.querySelector<HTMLInputElement>('input')!;
	#status = this.querySelector<HTMLElement>('[role=status]')!;
	#empty = this.querySelector<HTMLElement>('.empty')!;
	#cards = [...this.querySelectorAll<HTMLElement>('.card')];
	#all = this.#status.textContent;
	#current: HTMLElement | undefined;

	connectedCallback() {
		this.querySelector<HTMLElement>('.prompt')!.hidden = false;

		this.#input.value = new URLSearchParams(location.search).get('q') ?? '';
		this.#input.addEventListener('input', () => this.#filter());
		this.#input.addEventListener('keydown', (event) => this.#onKey(event));
		this.#input.addEventListener('blur', () => this.#point(undefined));
		this.#empty.querySelector('button')!.addEventListener('click', () => this.#clear());

		document.addEventListener('keydown', this.#onShortcut);
		if (this.#input.value) this.#filter();
	}

	disconnectedCallback() {
		document.removeEventListener('keydown', this.#onShortcut);
	}

	#onShortcut = (event: KeyboardEvent) => {
		const typing = event.target instanceof Element && event.target.closest('input, textarea, select, dialog');
		if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || typing) return;

		event.preventDefault();
		this.#input.focus();
	};

	#onKey(event: KeyboardEvent) {
		const visible = this.#cards.filter((card) => !card.hidden);
		const index = this.#current ? visible.indexOf(this.#current) : -1;

		switch (event.key) {
			case 'ArrowDown':
				this.#point(visible[(index + 1) % visible.length], true);
				break;
			case 'ArrowUp':
				this.#point(visible.at(index <= 0 ? -1 : index - 1), true);
				break;
			case 'Enter':
				this.#current?.querySelector<HTMLAnchorElement>('[data-match], h3 a')?.click();
				break;
			case 'Escape':
				this.#clear();
				break;
			default:
				return;
		}

		event.preventDefault();
	}

	#clear() {
		this.#input.value = '';
		this.#filter();
		this.#input.focus();
	}

	#filter() {
		const words = this.#input.value.toLowerCase().split(/\s+/).filter(Boolean);
		const matches = (element: HTMLElement) => words.every((word) => element.dataset['search']?.includes(word));

		for (const card of this.#cards) {
			const whole = matches(card);
			let found = whole;

			// The words can describe one example better than its printer. That
			// example is marked, and Enter opens it.
			for (const link of card.querySelectorAll<HTMLElement>('.variants a')) {
				const title = link.textContent.toLowerCase();
				const match = words.length > 0 && (whole ? words.every((word) => title.includes(word)) : matches(link));
				link.toggleAttribute('data-match', match);
				found ||= match;
			}

			card.hidden = !found;
		}

		for (const section of this.querySelectorAll('section')) {
			section.hidden = !section.querySelector('.card:not([hidden])');
		}

		const visible = this.#cards.filter((card) => !card.hidden);
		this.#empty.hidden = visible.length > 0;
		this.#status.textContent = words.length > 0 ? `${visible.length} of ${this.#cards.length} printers` : this.#all;
		this.#point(words.length > 0 ? visible[0] : undefined);

		const url = new URL(location.href);
		if (words.length > 0) url.searchParams.set('q', this.#input.value);
		else url.searchParams.delete('q');
		history.replaceState(history.state, '', url);

		// The results start below the prompt, also after a long list shrank.
		if (this.getBoundingClientRect().top < 0) this.scrollIntoView();
	}

	#point(card: HTMLElement | undefined, scroll = false) {
		this.#current?.removeAttribute('data-current');
		this.#current = card;
		card?.setAttribute('data-current', '');
		if (scroll) card?.scrollIntoView({ block: 'center' });
	}
}

customElements.define('example-explorer', ExampleExplorer);
