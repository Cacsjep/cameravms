// The changelog page is the repository's CHANGELOG.md (Keep a Changelog), read at build time, so the page and the
// release notes are one text. Only the few Markdown forms the changelog uses are understood.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

export type Section = { title: string; items: string[] };
export type Version = { version: string; date: string; unreleased: boolean; sections: Section[] };

export function changelog(): Version[] {
	const text = readFileSync(join(process.cwd(), '..', 'CHANGELOG.md'), 'utf-8') // builds run in website/;
	const out: Version[] = [];
	let version: Version | undefined;
	let section: Section | undefined;
	for (const line of text.split(/\r?\n/)) {
		const release = /^## \[(?<v>[^\]]+)\](?:\s*-\s*(?<d>\S+))?/.exec(line);
		if (release) {
			const v = release.groups!.v;
			version = { version: v, date: release.groups!.d ?? '', unreleased: v.toLowerCase() === 'unreleased', sections: [] };
			section = undefined;
			out.push(version);
			continue;
		}
		const heading = /^### (.+)/.exec(line);
		if (heading && version) {
			section = { title: heading[1].trim(), items: [] };
			version.sections.push(section);
			continue;
		}
		const item = /^[-*] (.+)/.exec(line);
		if (item && section) section.items.push(item[1].trim());
	}
	return out;
}

/** Inline Markdown of one entry: `code` and [links](url); everything else is text. */
export function inline(s: string): string {
	const esc = (t: string) => t.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
	return esc(s)
		.replace(/`([^`]+)`/g, '<code>$1</code>')
		.replace(/\[([^\]]+)\]\((https?:[^)\s]+)\)/g, '<a href="$2">$1</a>')
}
