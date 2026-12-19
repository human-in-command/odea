// Render driver for tools/events_corpus.py: reads normalised corpus rows
// (JSONL: id, kind, event, event_data, content), renders each one with the
// `eventRendering` of the checkout given by --root, in French and in
// English, and writes the golden lines (JSONL: id, event, locale, family,
// tone, who, text). A measurement harness, not a test: run it on the
// before checkout and on the after checkout, then diff the two files with
// `events_corpus.py compare`.

import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

function flag(name) {
  const at = process.argv.indexOf(name);
  if (at === -1 || at + 1 >= process.argv.length) {
    console.error(`events_render: missing ${name}`);
    process.exit(2);
  }
  return process.argv[at + 1];
}

const corpusPath = flag('--corpus');
const outPath = flag('--out');
const root = flag('--root');

const i18n = await import(pathToFileURL(join(root, 'web/js/i18n-pure.js')).href);
const events = await import(pathToFileURL(join(root, 'web/js/events-pure.js')).href);

const lines = (await readFile(corpusPath, 'utf8'))
  .split('\n')
  .filter((line) => line.trim() !== '')
  .map((line) => JSON.parse(line));

const out = [];
for (const row of lines) {
  const message = {
    id: row.id,
    kind: 'system',
    event: row.event || undefined,
    event_data: row.event_data,
    content: row.content || '',
  };
  for (const locale of ['fr', 'en']) {
    i18n.setAppLanguage(locale);
    const rendered = events.eventRendering(message);
    out.push({
      id: row.id,
      event: row.event || null,
      locale,
      family: rendered ? rendered.famille : null,
      tone: rendered ? rendered.ton : null,
      who: rendered ? rendered.qui : null,
      text: rendered ? rendered.texte : message.content,
    });
  }
}

await writeFile(outPath, out.map((row) => JSON.stringify(row)).join('\n') + '\n', 'utf8');
