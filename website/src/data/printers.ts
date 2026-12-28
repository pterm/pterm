/**
 * Titles and groups of the example folders, in the order the explorer shows
 * them. A folder that is not listed still appears, below "More", with the name
 * of its type. Type is only set where the folder is not named after it, and
 * intro where there is no type whose doc text could introduce the page.
 */
export const printers: Record<string, { title: string; group: string; type?: string; intro?: string }> = {
	demo: {
		title: 'Demo',
		group: 'Overview',
		intro: 'A coffee ordering tool that uses most of PTerm, and a page with every static printer.',
	},

	status: { title: 'Status', group: 'Messages' },
	callout: { title: 'Callout', group: 'Messages' },
	slog: { title: 'Log handler', group: 'Messages', type: 'LogHandler' },
	summary: { title: 'Summary', group: 'Messages' },
	badge: { title: 'Badge', group: 'Messages' },
	chip: { title: 'Chip', group: 'Messages' },
	emptystate: { title: 'Empty state', group: 'Messages' },
	keyhints: { title: 'Key hints', group: 'Messages' },

	table: { title: 'Table', group: 'Data' },
	keyvalue: { title: 'Key-value list', group: 'Data' },
	tree: { title: 'Tree', group: 'Data' },
	bulletlist: { title: 'List', group: 'Data', type: 'List' },
	checklist: { title: 'Checklist', group: 'Data' },
	definitions: { title: 'Definitions', group: 'Data' },
	inspect: {
		title: 'Inspect',
		group: 'Data',
		intro: 'Inspect is a function that prints any Go value with the printer that fits it. Use it for debugging.',
	},

	barchart: { title: 'Bar chart', group: 'Charts' },
	piechart: { title: 'Pie chart', group: 'Charts' },
	sparkline: { title: 'Sparkline', group: 'Charts' },
	meter: { title: 'Meter', group: 'Charts' },
	heatmap: { title: 'Heatmap', group: 'Charts' },

	spinner: { title: 'Spinner', group: 'Live output' },
	progressbar: { title: 'Progress bar', group: 'Live output', type: 'Progress' },
	flow: { title: 'Flow', group: 'Live output' },
	area: { title: 'Area', group: 'Live output' },

	select: { title: 'Select', group: 'Prompts' },
	multiselect: { title: 'Multi-select', group: 'Prompts' },
	confirm: { title: 'Confirm', group: 'Prompts' },
	input: { title: 'Input', group: 'Prompts' },
	numberinput: { title: 'Number input', group: 'Prompts' },
	continue: { title: 'Continue', group: 'Prompts' },

	section: { title: 'Section', group: 'Layout' },
	header: { title: 'Header', group: 'Layout' },
	box: { title: 'Box', group: 'Layout' },
	columns: { title: 'Columns', group: 'Layout' },
	stack: { title: 'Stack', group: 'Layout' },
	inset: { title: 'Inset', group: 'Layout' },
	rule: { title: 'Rule', group: 'Layout' },
	paragraph: { title: 'Paragraph', group: 'Layout' },
	bigtext: { title: 'Big text', group: 'Layout' },

	theme: { title: 'Theme', group: 'Theming' },
};
