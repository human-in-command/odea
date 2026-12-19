// Thread lines written as typed JSON (#1163) read like the legacy lines they
// replace. The fixture is written by the Go test TestTypedRowsMatchTheLegacyRowsOnTheServer:
// the wire row of each event in both shapes, after the server's normalization.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { eventRendering } from '../../web/js/events-pure.js';
import { setAppLanguage } from '../../web/js/i18n-pure.js';

const cases = JSON.parse(readFileSync(new URL('./fixtures/typed-rows.json', import.meta.url), 'utf8'));

function render(row, locale) {
  setAppLanguage(locale);
  const r = eventRendering({
    id: 1, kind: 'system', event: row.event || undefined, event_data: row.event_data, content: row.content || '',
  });
  return r ? r.texte : row.content;
}

for (const c of cases) {
  for (const locale of ['fr', 'en']) {
    test(`${c.name} [${locale}]`, () => {
      const typed = render(c.typed, locale);
      const legacy = render(c.legacy, locale);
      assert.ok(typed, 'the typed line renders something');
      if (c.raw) assert.equal(typed, c.content, 'the server text is shown');
      if (c.improved) assert.notEqual(typed, legacy, 'flagged as improved but renders as before');
      else assert.equal(typed, legacy);
    });
  }
}
