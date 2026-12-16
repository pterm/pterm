/** One program below _examples/, as scripts/examplesreadme.go -json prints it. */
export type Example = {
	printer: string;
	name: string;
	summary: string;
	files: { name: string; code: string }[];
};

/** What the screen showed over time, as scripts/screenshots writes it with -frames. */
export type Screencast = {
	cols: number;
	rows: number;
	lines: string[];
	frames: { at: number; screen: number[]; cursor?: [column: number, row: number] }[];
};

/** The output of an example at one width. Only an example that redraws has a cast. */
export type Screen = { columns: number; screen: string; cast?: Screencast };

/** The output of one example. Agent is what a coding agent reads, for the examples the pages show that way. */
export type Capture = { key: string; live: boolean; wide: Screen; narrow: Screen; agent?: string };

/** The output of one example by look, with one screen for each width. */
export type Playground = {
	example: string;
	widths: number[];
	screens: Record<string, string[]>;
	pipe: string;
};

export type FuncDoc = { name: string; signature: string; synopsis: string };

/** The reference of one type, as scripts/apidocs.go prints it. */
export type TypeDoc = {
	name: string;
	synopsis: string;
	html: string;
	constructors: FuncDoc[];
	methods: FuncDoc[];
};

export type API = { types: TypeDoc[]; needs: { words: string; api: string }[] };
