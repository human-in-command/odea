// The red sentence of a refused line must not send to the Machines view when the line shows
// "Approve and launch again" (#2176). The real window, a fake DOM, the network stubbed.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/participants/launch-approve-button-text.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../network/network-test-helpers.mjs';

installFakeDom({
  fetchHandler: async (url) => {
    const body = String(url).includes('/api/v3/ui/people') ? { me: { login: 'me@odea' }, organizations: [] } : {};
    return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
  },
});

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
const { tp } = await import('../../../web/js/i18n/i18n-pure.js');

const all = (node, out = []) => {
  out.push(node);
  for (const child of node.children || []) all(child, out);
  return out;
};
const settle = async () => { for (let i = 0; i < 10; i += 1) await new Promise((r) => setTimeout(r, 0)); };

test('a line refused for approval, with its button, does not send to the Machines view', async () => {
  const details = { machine_id: 10, machine: 'host', key: '/home/dev/app', path: '/home/dev/app', tool: 'claude-code' };
  const launch = async () => {
    throw Object.assign(new Error('refused'), { status: 409, body: { error: 'repository_needs_approval', why: 'raw', details } });
  };
  const NO_DATA = async () => null;
  participantsWindow({
    mode: 'ajout', tid: 7, subject: 'Sujet', inThread: 'ce fil', team: false,
    threadParticipants: [], initialDoor: 'lancer',
    candidats: async () => ({ sessions: [], agents: [], equipe: [] }), readOffers: NO_DATA,
    launch, onLaunched: NO_DATA, afterLaunches: NO_DATA,
    lines: [{ state: 'nouvelle', role: 'dev', machine: 'host', tool: 'claude-code', error: 'before',
      approval: { machine_id: 10, machine: 'host', key: '/home/dev/app', path: '/home/dev/app' }, exhausted: null }],
  }).open();
  await settle();
  const button = all(document.body).find((n) => n.tagName === 'BUTTON' && n.textContent === tp('cp.approve_launch'));
  assert.ok(button, 'the line offers to approve and launch again');
  button.click();
  await settle();
  const alerts = all(document.body).filter((n) => String(n.className).includes('cp-error') && !n.hidden);
  const text = alerts.map((n) => n.textContent).join(' ');
  assert.match(text, /\/home\/dev\/app/);
  assert.equal(text.includes('Machines'), false, text);
});
