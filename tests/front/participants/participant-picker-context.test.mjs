// The participants window ("Nouveau fil" and "+ Ajouter", participant-picker.js, #2108):
// opening it builds its context, and the launch panel draws its model picker at construction,
// so `ctx.modelPicker` must already be on the context when `createLaunch` runs. Fake DOM
// (network-test-helpers.mjs), real modules, network stubbed.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/participants/participant-picker-context.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../network/network-test-helpers.mjs';

// The people read answers an empty directory (no organization, no team); other reads, empty.
installFakeDom({
  fetchHandler: async (url) => {
    const body = String(url).includes('/api/v3/ui/people')
      ? { me: { login: 'moi@odea' }, organizations: [] }
      : {};
    return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
  },
});

// The fake <select> has no `options` list: a real one lists its <option> children.
const { document } = globalThis;
const createFake = document.createElement.bind(document);
document.createElement = (tag) => {
  const el = createFake(tag);
  if (String(tag).toLowerCase() === 'select') {
    Object.defineProperty(el, 'options', { get() { return this.children.filter((c) => c.tagName === 'OPTION'); } });
  }
  return el;
};

const { participantsWindow } = await import('../../../web/js/participants/participant-picker.js');

const NO_DATA = async () => null;
const NO_CANDIDATES = async () => ({ sessions: [], agents: [], equipe: [] });

test('"+ Ajouter" on an open thread: the window opens with its model picker', () => {
  const win = participantsWindow({
    mode: 'ajout', tid: 7, subject: 'Sujet', inThread: 'ce fil', team: false,
    threadParticipants: [], initialDoor: 'lancer',
    candidats: NO_CANDIDATES, readOffers: NO_DATA, launch: NO_DATA,
    onLaunched: NO_DATA, afterLaunches: NO_DATA,
  });
  assert.doesNotThrow(() => win.open());
});

test('"Nouveau fil": the window opens with its model picker', () => {
  const win = participantsWindow({
    subject: '', inThread: '', team: false,
    threadParticipants: [], initialDoor: 'lancer',
    candidats: NO_CANDIDATES, readOffers: NO_DATA, launch: NO_DATA,
    onLaunched: NO_DATA, afterLaunches: NO_DATA,
  });
  assert.doesNotThrow(() => win.open());
});
