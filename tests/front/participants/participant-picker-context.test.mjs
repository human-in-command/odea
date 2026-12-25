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

test('participant picker displays unread from candidates and quotas, and addButton keeps team unread', async () => {
  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    const u = String(url);
    const body = u.includes('/api/v3/ui/quotas')
      ? { tool_accounts: [], unread: ['account_usage'] }
      : u.includes('/candidates')
        ? { sessions: [], agents: [], unread: ['project_index'] }
        : u.includes('/launch')
          ? { active: true, offers: [{ machine: 'box', tool: 'opencode', models: [{ id: 'm1', default: true }] }], unavailable: [] }
          : u.includes('/api/v3/ui/people')
            ? { me: { login: 'moi@odea' }, organizations: [] }
            : u.includes('/api/v3/ui/availabilities')
              ? { items: [] }
              : {};
    return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
  };
  try {
    const { addButton } = await import('../../../web/js/participants/participants-actions.js');
    const { unreadSentence } = await import('../../../web/js/core/unread-pure.js');
    const btn = addButton({ id: 9, subject: 'Team', scope: 'team', team: { id: 4, name: 'Core' }, participants: [] });
    btn.click();
    await new Promise((r) => setTimeout(r, 30));
    const launchLines = document.body.querySelectorAll('.error-line').map((n) => n.textContent);
    assert.ok(launchLines.includes(unreadSentence(['account_usage'])), 'quotas unread shown in tools grid');
    const doors = document.body.querySelectorAll('.fp-door');
    const sessionsBtn = doors[1];
    assert.ok(sessionsBtn, 'sessions door button rendered');
    sessionsBtn.click();
    const sessionLines = document.body.querySelectorAll('.error-line').map((n) => n.textContent);
    assert.ok(sessionLines.includes(unreadSentence(['project_index'])), 'candidates unread shown on team thread');
  } finally {
    globalThis.fetch = origFetch;
  }
});
