// Thread lines written as typed JSON (#1163) read on screen as they always did. The
// fixture is written by the Go test TestTypedRowsMatchTheLegacyRowsOnTheServer: the wire
// row of each event, as the messages endpoint serves it. The expected sentences were
// frozen from the screens before the typed read (typed-rows-expected.json); the lines
// the screens had no sentence for (they showed the server's text) have a sentence now.
process.env.TZ = 'UTC';

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { eventRendering } from '../../web/js/events/events-pure.js';
import { setAppLanguage } from '../../web/js/i18n/i18n-pure.js';

const cases = JSON.parse(readFileSync(new URL('./fixtures/typed-rows.json', import.meta.url), 'utf8'));
const expected = JSON.parse(readFileSync(new URL('./fixtures/typed-rows-expected.json', import.meta.url), 'utf8'));

function render(row, locale) {
  setAppLanguage(locale);
  const r = eventRendering({
    id: 1, kind: 'system', event: row.event || undefined, event_data: row.event_data, content: row.content || '',
  });
  return r ? r.texte : row.content;
}

test('every case has its frozen sentences', () => {
  for (const c of cases) assert.ok(expected[c.name], `${c.name} has no expected sentence`);
});

for (const c of cases) {
  for (const locale of ['fr', 'en']) {
    test(`${c.name} [${locale}]`, () => {
      assert.equal(render(c.row, locale), expected[c.name][locale]);
    });
  }
}
