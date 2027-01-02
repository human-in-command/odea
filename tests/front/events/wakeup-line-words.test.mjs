
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { NOTICE_RENDERERS } from '../../../web/js/events/events-notices-pure.ts';

const line = (data) => NOTICE_RENDERERS.wake(data, /** @type {any} */ ({})).texte;
const set = (cadence) => line({ what: 'set', number: 3, text: 'go', cadence, actor: { kind: 'agent', name: 'a' } });
const stop = (reason) => line({ what: 'stop', number: 3, reason });

for (const [lang, cadences, stops] of [
  ['fr', {
    once: 'une fois', 'every 2h': 'toutes les 2 h', 'every 90m': 'toutes les 90 min', 'days 1,7': 'Lun, Dim',
  }, {
    withdrawn: 'Réveil 3 retiré', thread_closed: 'Réveil 3 arrêté : fil fermé',
    thread_archived: 'Réveil 3 arrêté : fil archivé',
    missing_recipient: 'Réveil 3 arrêté : plus aucun destinataire',
    ended_during_pause: 'Réveil 3 arrêté : terminé pendant la pause',
  }],
  ['en', {
    once: 'once', 'every 2h': 'every 2h', 'every 90m': 'every 90m', 'days 1,7': 'Mon, Sun',
  }, {
    withdrawn: 'Wake-up #3 withdrawn', thread_closed: 'Wake-up #3 stopped: thread closed',
    thread_archived: 'Wake-up #3 stopped: thread archived',
    missing_recipient: 'Wake-up #3 stopped: no recipient left',
    ended_during_pause: 'Wake-up #3 stopped: ended during pause',
  }],
]) {
  test(`a wake-up line is written in the language of the screen (${lang})`, () => {
    setAppLanguage(lang);
    for (const [code, words] of Object.entries(cadences)) assert.ok(set(code).endsWith(`— ${words}`), set(code));
    for (const [code, words] of Object.entries(stops)) assert.equal(stop(code), words);
    setAppLanguage('fr');
  });
}

test('empty-seat wake-up occurrence names seats only when visible and delivered_to is zero', () => {
  setAppLanguage('fr');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0, seats: ['desk'] }),
    'Réveil 3 : go (poste vide : desk)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0, seats: ['desk', 'billing'] }),
    'Réveil 3 : go (postes vides : desk, billing)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 1, seats: ['desk'] }),
    'Réveil 3 : go');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 1, seats: ['desk', 'billing'], empty_seats: ['billing'] }),
    'Réveil 3 : go (poste vide : billing)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0 }),
    'Réveil 3 : go');

  setAppLanguage('en');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0, seats: ['desk'] }),
    'Wake-up #3: go (no one on seat: desk)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0, seats: ['desk', 'billing'] }),
    'Wake-up #3: go (no one on seats: desk, billing)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 1, seats: ['desk', 'billing'], empty_seats: ['billing'] }),
    'Wake-up #3: go (no one on seat: billing)');
  assert.equal(line({ what: 'occurrence', number: 3, text: 'go', delivered_to: 0 }),
    'Wake-up #3: go');
  setAppLanguage('fr');
});

test('missed_during_pause renders the formatted due time and wake-up text without raw slug', () => {
  const payload = {
    what: 'stop',
    number: 4,
    reason: 'missed_during_pause',
    next_fire_at: '2027-01-02T10:30:00Z',
    text: 'Check deploy',
    actor: { kind: 'system' },
  };
  for (const [lang, expected] of [
    ['fr', /Réveil 4 manqué pendant la pause \(prévu le .+11:30\) : Check deploy/],
    ['en', /Wake-up #4 missed during pause \(was due .+11:30\): Check deploy/],
  ]) {
    setAppLanguage(lang);
    const rendered = line(payload);
    assert.match(rendered, expected);
    assert.ok(!rendered.includes('missed_during_pause'), rendered);
  }
  setAppLanguage('fr');
});

test('crew_paused event renders in FR and EN with seat display names', () => {
  const payload = { crew_id: 4, crew_name: 'Support', seats: ['Quality', 'Lead'] };
  setAppLanguage('fr');
  const fr = NOTICE_RENDERERS.crew_paused(payload, /** @type {any} */ ({}));
  assert.equal(fr.ton, 'warn');
  assert.match(fr.texte, /Support/);
  assert.match(fr.texte, /le poste « Quality » et le poste « Lead »/);

  setAppLanguage('en');
  const en = NOTICE_RENDERERS.crew_paused(payload, /** @type {any} */ ({}));
  assert.equal(en.ton, 'warn');
  assert.match(en.texte, /Support/);
  assert.match(en.texte, /seat “Quality” and seat “Lead”/);
  setAppLanguage('fr');
});
