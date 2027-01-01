import { test } from 'node:test';
import assert from 'node:assert/strict';

import { applyGesture } from '../../../web/js/decks/decks-gestures-pure.ts';
import { onScreen, onVersion, releaseHeld, sendPath, shownBlocks, toldNewer, versionAsked, versionLine, versionToHold } from '../../../web/js/decks/decks-version-pure.ts';

const free = { selectedRound: null, heldRound: null, latestRound: 1, reader: { state: 'to_answer' } };

test('an unanswered version stays on an open screen when the next one arrives', () => {
  assert.equal(versionToHold({ round: 1, state: 'ready' }, { round: 2 }, free), 1);
  assert.equal(versionToHold({ round: 1 }, { round: 2 }, { ...free, reader: { state: 'answered' } }), null);
  assert.equal(versionToHold({ round: 1 }, { round: 2 }, { ...free, reader: { state: 'filed' } }), null);
  assert.equal(versionToHold(null, { round: 2 }, free), null);
  assert.equal(versionAsked({ selectedRound: null, heldRound: 1 }), 1);
  assert.deepEqual(onScreen({ round: 3, state: 'draft' }, 1), { round: 1, state: 'ready' });
});

test('a gesture names the version on the screen', () => {
  assert.equal(onVersion('/decks/4/feedback', 1), '/decks/4/feedback?round=1');
  assert.equal(onVersion('/decks/4/feedback', undefined), '/decks/4/feedback');
});

test('the next version hides what did not change, a previous one shows everything', () => {
  const blocks = [{ id: 1 }, { id: 2 }];
  const view = { since: 1, hidden: [1], removed: [{ id: 3, excerpt: 'Budget' }, { id: 4, excerpt: '' }] };
  assert.deepEqual(shownBlocks(blocks, view, null), [{ id: 2 }]);
  assert.deepEqual(shownBlocks(blocks, view, 1), blocks);
  assert.deepEqual(versionLine({ shown: 2, newest: 2, selectedRound: null, heldRound: null, view }),
    { previous: 1, reading: null, newer: false, removed: ['Budget', '#4'] });
  assert.equal(versionLine({ shown: 1, newest: 1, selectedRound: null, heldRound: null }), null);
  assert.equal(versionLine({ shown: 1, newest: 2, selectedRound: null, heldRound: 1 }).newer, true);
});

test('a page kept while away lets go of the version it held', () => {
  const state = { doc: { round: 1 }, sig: 'drawn', selectedRound: null, heldRound: 1, toldRound: 1 };
  releaseHeld(state);
  assert.equal(versionAsked(state), null);
  assert.equal(versionToHold(state.doc, { round: 2 }, { ...free, ...state }), null);
});

test('a send the server refuses for a newer version sends nothing more and keeps the version on screen', () => {
  const state = { doc: { round: 1 }, sig: '', busy: true, run: { stage: 'feedback', panels: [], sentDocument: '' }, heldRound: null };
  const effects = applyGesture(state, { type: 'send_refused', refusal: { body: { error: 'newer_version_ready' } } });
  assert.deepEqual(effects.map((e) => e.type), ['redraw', 'read_deck']);
  assert.equal(state.heldRound, 1);
  assert.equal(state.toldRound, 1);
  assert.equal(state.busy, false);
});

test('once told, the reader keeps the version with the next send', () => {
  assert.equal(sendPath('/decks/4/remarks', 1, null), '/decks/4/remarks?round=1');
  assert.equal(sendPath('/decks/4/remarks', 1, 1), '/decks/4/remarks?round=1&keep_version=true');
  assert.equal(sendPath('/decks/4/remarks', 2, 1), '/decks/4/remarks?round=2');
  assert.equal(toldNewer({ doc: { round: 1 } }, { body: { error: 'document_archived' } }), false);
});
