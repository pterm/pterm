export const installCommand = 'go get github.com/pterm/pterm';

export const site = {
	name: 'PTerm',
	url: 'https://pterm.sh',
	tagline: 'Pretty terminal output for Go',
	description:
		'PTerm is a Go library for terminal output: status lines, tables, trees, charts, spinners, progress bars and prompts.',
	repository: 'https://github.com/pterm/pterm',
	reference: 'https://pkg.go.dev/github.com/pterm/pterm',
	author: { name: 'Marvin Wendt', url: 'https://marvinjwendt.com' },
} as const;

/** The page that shows MIGRATION.md. */
export const migration = {
	title: 'Migrate from v0.12',
	description:
		'How to move a Go program from PTerm v0.12 to v0.13: the steps, code before and after, a table of old and new names, and a prompt for coding agents.',
} as const;
