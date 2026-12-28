import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';
import { migration, site } from './src/data/site.ts';
import { codeTheme } from './src/lib/code-theme.ts';

const replace = (name: string) => `./src/overrides/${name}.astro`;

export default defineConfig({
	site: site.url,
	trailingSlash: 'always',
	// Keeps the space between words and links that a line break in the source stands for.
	compressHTML: true,
	redirects: { '/docs/ai-skills/': '/docs/coding-agents/' },
	devToolbar: { enabled: false },
	integrations: [
		starlight({
			title: site.name,
			favicon: '/favicon.svg',
			description: site.description,
			customCss: ['./.generated/theme.css', './src/styles/site.css', './src/styles/terminal.css'],
			components: {
				Footer: replace('Footer'),
				Hero: replace('Hero'),
				Head: replace('Head'),
				Header: replace('Header'),
				SiteTitle: replace('SiteTitle'),
				ThemeProvider: replace('Nothing'),
				ThemeSelect: replace('Nothing'),
			},
			credits: false,
			social: [],
			editLink: { baseUrl: `${site.repository}/edit/main/website/` },
			disable404Route: true,
			// Links on the headings of MIGRATION.md, which is not in the folder of the docs.
			markdown: { processedDirs: ['..'] },
			sidebar: [
				{ label: 'Start', items: ['docs', 'docs/printers'] },
				{
					label: 'Guides',
					items: ['docs/composition', 'docs/live-output', 'docs/prompts', 'docs/output-modes', 'docs/coding-agents', 'docs/theming', 'docs/testing'],
				},
				{ label: 'More', items: [{ label: migration.title, link: '/docs/migrate/' }, { label: 'Examples', link: '/examples/' }] },
			],
			expressiveCode: {
				themes: [codeTheme],
				useStarlightDarkModeSwitch: false,
				useStarlightUiThemeColors: false,
				defaultProps: { frame: 'none' },
				styleOverrides: {
					borderRadius: '0',
					borderWidth: '0',
					codeFontFamily: 'var(--font-mono)',
					codeFontSize: '0.875rem',
					codeLineHeight: '1.65',
					codePaddingInline: '1.25rem',
					codePaddingBlock: '1rem',
					uiFontFamily: 'var(--font-mono)',
					frames: { frameBoxShadowCssValue: 'none' },
				},
			},
		}),
	],
});
