/**
 * Settings for single recordings. "still" is a text in the frame to show until
 * the recording plays, and playing starts behind the last frame with the text
 * of "after".
 */
export const recordings: Record<string, { still?: string; after?: string }> = {
	// The tour opens with a countdown and a slow title.
	'demo/demo': { still: 'Meter, Sparkline', after: 'The title of a program' },
};
