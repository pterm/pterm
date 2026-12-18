import type { APIRoute } from 'astro';
import { playgroundData, toPlaygroundData } from '../lib/playground.ts';

export const GET: APIRoute = () => {
	if (!playgroundData) return new Response('run: pnpm generate', { status: 404 });

	return Response.json(toPlaygroundData(playgroundData));
};
