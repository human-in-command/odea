// #943 — the line of an arrival says whether the participant came on its own or was invited,
// by whom, and why. Pure rendering only: no database, no browser.
import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { eventRendering } from '../../../web/js/events/events-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

const sys = (event, event_data = {}) => ({ id: 1, kind: 'system', event, event_data, content: '' });
const line = (event, data) => eventRendering(sys(event, data)).texte;

test('an agent that came on its own says why it entered', () => {
  setAppLanguage('fr');
  assert.equal(
    line('joined', { participant: 'odeo-vibe@host', reason: 'voir la capture du msg 42' }),
    'odeo-vibe est venu de lui-même : voir la capture du msg 42',
  );

  setAppLanguage('en');
  assert.equal(
    line('joined', { participant: 'odeo-vibe@host', reason: 'looking at the picture in msg 42' }),
    'odeo-vibe came on its own: looking at the picture in msg 42',
  );
});

test('the raw key the server stores (reason) says the same as the normalized one (raison)', () => {
  setAppLanguage('en');
  assert.equal(
    line('joined', { participant: 'odeo-vibe@host', reason: 'looking at the picture in msg 42' }),
    'odeo-vibe came on its own: looking at the picture in msg 42',
  );
});

test('the role comes first, the handle stays in the detail', () => {
  setAppLanguage('en');
  assert.equal(
    line('joined', { participant: 'odeo-vibe@host#Night watch', reason: 'relaying the note' }),
    'Night watch came on its own: relaying the note',
  );
});

test('an older event without a reason stops after the name, and nothing is invented', () => {
  setAppLanguage('fr');
  assert.equal(line('joined', { participant: 'odeo-vibe@host' }), 'odeo-vibe est venu de lui-même');
  setAppLanguage('en');
  assert.equal(line('joined', { participant: 'odeo-vibe@host' }), 'odeo-vibe came on its own');
});

test('an invited participant names the inviter and says why', () => {
  setAppLanguage('fr');
  assert.equal(
    line('invited', { invitee: 'aria@box#Rédactrice', actor: { name: 'po@box#PO' }, reason: 'relecture du plan' }),
    'Rédactrice invité par PO : relecture du plan',
  );

  setAppLanguage('en');
  assert.equal(
    line('invited', { invitee: 'aria@box#Writer', actor: { name: 'po@box#PO' }, reason: 'reviewing the plan' }),
    'Writer invited by PO: reviewing the plan',
  );
});

test('an invited participant without a reason names who invited, and stops there', () => {
  setAppLanguage('en');
  assert.equal(line('invited', { invitee: 'aria@box#Writer', actor: { name: 'lead@box' } }), 'Writer invited by Lead');
});

test('a launched session keeps its own line: launched by, and the imposed choice', () => {
  setAppLanguage('en');
  const text = line('joined', { cause: 'launch', participant: 'aria@box#Writer', actor: { name: 'lead@box' }, because: 'the human asked for it' });
  assert.equal(text, 'Writer joined the thread — launched by Lead: “the human asked for it”');
});
