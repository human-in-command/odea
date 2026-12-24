import test from 'node:test';
import assert from 'node:assert/strict';

import { watchedDrafts } from '../../../web/js/decks/decks-review-pure.js';

function store() {
  const blocks = new Map();
  return {
    read: (id) => blocks.get(id) || '',
    has: (id) => blocks.has(id),
    keep: (id, v) => { if (v) blocks.set(id, v); else blocks.delete(id); },
  };
}

test('#2452: a typed draft is kept without a redraw of the field, and tells the answers list it changed', () => {
  const calls = [];
  const drafts = watchedDrafts(store(), (id, changed, typed) => calls.push({ changed, typed }));
  drafts.type(7, 'ê');
  drafts.type(7, 'êt');
  assert.equal(drafts.read(7), 'êt');
  assert.deepEqual(calls, [{ changed: false, typed: true }, { changed: false, typed: true }]);
});

test('#2452: a kept draft still asks for a redraw when it appears or disappears, and not when it is only edited', () => {
  const calls = [];
  const drafts = watchedDrafts(store(), (id, changed, typed) => calls.push({ changed, typed }));
  drafts.keep(7, 'T');
  drafts.keep(7, 'Ta');
  drafts.keep(7, '');
  assert.deepEqual(calls, [
    { changed: true, typed: false },
    { changed: false, typed: false },
    { changed: true, typed: false },
  ]);
});
