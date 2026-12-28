import { docsLoader } from '@astrojs/starlight/loaders';
import { docsSchema } from '@astrojs/starlight/schema';
import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

export const collections = {
	docs: defineCollection({ loader: docsLoader(), schema: docsSchema() }),
	/** The agent skills of the repository, which the page about coding agents lists. */
	skills: defineCollection({
		loader: glob({ base: '../skills', pattern: '*/SKILL.md', generateId: ({ entry }) => entry.split('/')[0] ?? entry }),
		schema: z.object({ name: z.string(), description: z.string() }),
	}),
	/** MIGRATION.md, the source of /docs/migrate/. */
	guides: defineCollection({ loader: glob({ base: '..', pattern: 'MIGRATION.md', generateId: () => 'migration' }) }),
};
