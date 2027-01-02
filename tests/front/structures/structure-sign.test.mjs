import assert from 'node:assert/strict';
import { after, test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { chooseStructure, shownStructure } from '../../../web/js/structures/structure-catalog-pure.ts';
import { chosenCrew } from '../../../web/js/structures/structure-lists-pure.ts';
import { seatMark, seatsBySession, signsSig, structureChipTipKey } from '../../../web/js/structures/structure-sign-pure.ts';

const { restore } = installDom();
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
globalThis.dispatchEvent ??= () => true;
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
const { pplChip } = await import('../../../web/js/participants/participants.ts');
const { creatorWithoutAuthor, holdSigns, originSign, seatSign, structureChip } = await import('../../../web/js/structures/structure-sign.ts');
const { wakeupsBanner } = await import('../../../web/js/wakeups/wakeups-display.ts');
const { merge, classifyCard } = await import('../../../web/js/documents/documents-thread-pure.ts');
setAppLanguage('fr');

const crew = { structure_id: 3, structure_name: 'Support client', crew_id: 5, crew_name: 'Jour' };
const origin = (kind, structureId = 3) => ({ crew_id: 5, structure_id: structureId, version: 1, kind, key: 'k' });
const seated = { session_id: 7, agent_type: 'claude', session_code: 'ab12', handle: 'd@odea', repo: 'odea',
  name: 'Diagnostic', session_role: 'Diagnostic', structure_seat: { key: 'tech', name: 'Technique' } };
const thread = { id: 12, crew, structure_origin: origin('thread'), participants: [seated, { session_id: 8 }] };

function descendants(node, out = []) {
  for (const child of node.children || []) { out.push(child); descendants(child, out); }
  return out;
}
const signsIn = (node) => descendants(node).filter((child) => child.classList?.contains('st-sign'));

test('only a thread the structure created says so; an attached one says it was attached', () => {
  assert.equal(structureChipTipKey(thread), 'fil.structure_created');
  assert.equal(structureChipTipKey({ crew }), 'fil.structure_attached');
  assert.equal(structureChipTipKey({ crew, structure_origin: origin('template') }), null);
  assert.equal(structureChipTipKey({}), null);
});

test('a thread with no author is created by the structure only when the structure created it', () => {
  assert.equal(creatorWithoutAuthor(thread), 'la structure');
  for (const other of [{ crew }, { crew, structure_origin: origin('template') }, {}]) {
    assert.equal(creatorWithoutAuthor(other), '—');
  }
});

test('the seat name is written only when it differs from the name shown', () => {
  assert.deepEqual(seatMark({ key: 'a', name: 'Accueil' }, 'Support client', 'accueil '),
    { label: '', tip: 'Accueil, Support client' });
  assert.equal(seatMark({ key: 't', name: 'Technique' }, 'Support client', 'Diagnostic').label, 'Technique');
});

test('no seat is read on a thread outside any structure', () => {
  assert.equal(seatsBySession({ participants: [seated] }).size, 0);
  assert.deepEqual([...seatsBySession(thread).keys()], ['ab12']);
  assert.notEqual(signsSig(thread), signsSig({ participants: [seated] }));
});

test('a thread without a structure gets no chip, no seat and no sign', () => {
  holdSigns({ participants: [{ session_id: 7 }] });
  assert.equal(structureChip({}), null);
  assert.equal(seatSign(seated, 'Diagnostic'), null);
  assert.equal(originSign({ body: 'by hand' }), null);
  assert.equal(signsIn(pplChip({ ...seated, structure_seat: undefined }, null, () => {}, false, false, null)).length, 0);
});

test('a structure thread names the structure, and marks the seat of each agent', () => {
  holdSigns(thread);
  assert.equal(structureChip(thread).textContent, 'Structure Support client');
  const [sign] = signsIn(pplChip(seated, null, () => {}, false, false, null));
  assert.equal(sign.textContent, 'Technique');
  assert.equal(sign.getAttribute('aria-label'), 'Technique, Support client');
  assert.equal(seatSign({ session_id: 8 }, 'Relevés'), null);
  assert.equal(seatSign(seated, 'Diagnostic', 99), null);
  assert.equal(seatSign(seated, 'Technique', 12).textContent, '');
  assert.ok(sign.classList.contains('st-named'));
  assert.equal(seatSign(seated, 'Technique', 12).classList.contains('st-named'), false);
});

test('a message written before a relay keeps the seat through the session code', () => {
  holdSigns(thread);
  assert.ok(seatSign({ session_id: 7, session_code: 'ab12' }, 'Diagnostic'));
  assert.ok(seatSign({ session_id: 3, session_code: 'ab12' }, 'Diagnostic'));
  assert.equal(seatSign({ session_id: 7, session_code: 'zz99' }, 'Diagnostic'), null);
});

test('a wake-up carries the sign only when the structure set it', () => {
  holdSigns(thread);
  const wakeup = { number: 1, body: 'check', next_at: '2030-01-02T07:40:00Z' };
  assert.equal(signsIn(wakeupsBanner([wakeup], () => {})).length, 0);
  const [sign] = signsIn(wakeupsBanner([{ ...wakeup, structure_origin: origin('seat') }], () => {}));
  assert.equal(sign.getAttribute('aria-label'), 'Structure Support client');
  assert.equal(originSign({ structure_origin: origin('seat', 9) }).getAttribute('aria-label'), 'Structure');
});

test('a pinned document keeps its structure origin through the merged list', () => {
  const deck = { id: 41, title: 'Rules', nature: 'read', pinned_at: '2030-01-02T07:40:00Z' };
  const [pin] = classifyCard(merge([], null, [{ ...deck, structure_origin: origin('document') }])).epingles;
  assert.ok(originSign(pin, false));
  assert.equal(originSign(classifyCard(merge([], null, [deck])).epingles[0], false), null);
});

test('the link of a retired crew still opens its structure, on a crew that remains', () => {
  chooseStructure(crew.structure_id);
  assert.equal(shownStructure([{ id: 2 }, { id: 3 }]).id, 3);
  assert.equal(chosenCrew([{ id: 6 }], crew.crew_id).id, 6);
});

test('a reinforced session carries originSign only when structure_origin is present', () => {
  assert.equal(originSign({ id: 5, state: 'listening' }), null);
  const sign = originSign({ id: 6, state: 'listening', structure_origin: origin('seat') });
  assert.ok(sign);
  assert.ok(sign.classList.contains('st-sign'));
});

after(() => restore());
