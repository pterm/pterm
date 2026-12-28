/**
 * The syntax theme of the code blocks. Shiki needs plain colors, so these
 * repeat the tones of theme.go and the terminal palette.
 */
const tones = {
	text: '#CAD3F5',
	strong: '#E4E8FA',
	primary: '#A9A3FA',
	accent: '#23CEC5',
	success: '#6EDF87',
	warning: '#F4B63D',
	faint: '#93959A',
	muted: '#B5B5BB',
	background: '#1D2030',
};

export const codeTheme = {
	name: 'pterm',
	type: 'dark' as const,
	colors: { 'editor.background': tones.background, 'editor.foreground': tones.text },
	tokenColors: [
		{ scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: tones.faint } },
		{ scope: ['string', 'punctuation.definition.string'], settings: { foreground: tones.success } },
		{ scope: ['constant.numeric', 'constant.language', 'constant.character.escape'], settings: { foreground: tones.warning } },
		{ scope: ['keyword', 'storage', 'storage.type', 'keyword.control'], settings: { foreground: tones.primary } },
		{ scope: ['keyword.operator', 'punctuation'], settings: { foreground: tones.muted } },
		{ scope: ['entity.name.function', 'support.function', 'variable.function'], settings: { foreground: tones.accent } },
		{ scope: ['entity.name.type', 'support.type', 'entity.name.package', 'entity.name.import'], settings: { foreground: tones.strong } },
	],
};
