import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  JOURNAL_KINDS, journalKind, journalLine, journalPath,
} from '../../../web/js/admin/admin-console-journal-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const entry = (over) => ({
  id: 1, kind: 'team_created', at: '2026-12-30T10:00:00Z', actor_login: 'ada', actor_name: null,
  subject: null, team: null, organization: null, sign_in: null, ...over,
});

test('every kind of entry has a label in both languages', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    for (const kind of JOURNAL_KINDS) {
      assert.notEqual(tp(`adm.journal_kind_${kind}`), `adm.journal_kind_${kind}`, `${lang} ${kind}`);
    }
  }
});

test('only a listed kind filters the journal', () => {
  assert.equal(journalKind('machine_linked'), 'machine_linked');
  assert.equal(journalKind('thread_closed'), '');
  assert.equal(journalPath(''), '/api/v3/admin/journal?limit=200');
  assert.equal(journalPath('sign_in'), '/api/v3/admin/journal?limit=200&kind=sign_in');
});

test('an action names who acted and on what, without repeating', () => {
  setAppLanguage('en');
  const line = journalLine(entry({ team: 'Core', organization: 'Core' }));
  assert.equal(line.who, 'ada');
  assert.equal(line.label, 'Team created');
  assert.deepEqual(line.details, ['Core']);
  assert.equal(journalLine(entry({ actor_login: null })).who, 'Server');
});

test('a failed sign-in is flagged', () => {
  setAppLanguage('en');
  const line = journalLine(entry({
    kind: 'sign_in', actor_login: null,
    sign_in: { ok: false, ip: '203.0.113.5', origin: 'public', browser: '', method: 'passkey', new_ip: true },
  }));
  assert.equal(line.tone, 'warn');
  assert.ok(line.details.includes('203.0.113.5'));
  assert.ok(line.details.includes('passkey'));
});
