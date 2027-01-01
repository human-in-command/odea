import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from '../decks/fake-dom.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const ROUTE = (tid) => `/api/v3/ui/threads/${tid}/team`;

const node = (session_id, extra = {}) => ({
  session_id, code: `c${session_id}`, handle: `h${session_id}`, role: null, tool: 'claude-code',
  state: 'listening', hibernated: false, work_thread: null, children: null, ...extra,
});

async function mounted(tid, team) {
  const calls = [];
  const restore = installFakeDom(async (url) => {
    calls.push(url);
    return { status: 200, body: team };
  });
  const { sessionsFold } = await import('../../../web/js/threads/thread-delegations.ts');
  const fold = sessionsFold(tid);
  document.body.appendChild(fold);
  const toggle = fold.querySelector('button');
  const body = fold.querySelector('.ppl-group-list');
  const settle = () => new Promise((r) => setTimeout(r, 10));
  const finish = () => {
    if (toggle.getAttribute('aria-expanded') === 'true') toggle.click();
    restore();
  };
  return { calls, fold, toggle, body, settle, finish };
}

test('a folded section reads nothing from the team route', async () => {
  setAppLanguage('en');
  const view = await mounted(1101, { sessions: [node(1)], ended: 0, hidden: 0, omitted: 0 });
  try {
    await view.settle();
    assert.deepEqual(view.calls, []);
    assert.equal(view.toggle.getAttribute('aria-expanded'), 'false');
    assert.equal(view.body.hidden, true);
  } finally {
    view.finish();
  }
});

test('unfolded with no open session: the section says so, finished ones are not named', async () => {
  setAppLanguage('en');
  const view = await mounted(1102, { sessions: [], ended: 3, hidden: 0, omitted: 0 });
  try {
    view.toggle.click();
    await view.settle();
    assert.deepEqual(view.calls, [ROUTE(1102)]);
    assert.equal(view.toggle.getAttribute('aria-expanded'), 'true');
    assert.equal(view.body.hidden, false);
    assert.equal(view.body.querySelectorAll('.ppl').length, 0);
    assert.equal(view.body.textContent, 'No open session');
  } finally {
    view.finish();
  }
});

test('unfolded with open sessions: they are listed by name, hidden ones only counted', async () => {
  setAppLanguage('en');
  const view = await mounted(1103, { sessions: [node(7, { role: 'Builder', state: 'busy' })], ended: 1, hidden: 2, omitted: 0 });
  try {
    view.toggle.click();
    await view.settle();
    const rows = view.body.querySelectorAll('.ppl');
    assert.equal(rows.length, 1);
    assert.equal(rows[0].querySelector('.ppl-name').textContent, 'Builder');
    assert.equal(view.body.textContent.includes('No open session'), false);
    assert.equal(view.body.textContent.includes('finished'), false);
    assert.ok(view.body.textContent.includes('+2 hidden'));
  } finally {
    view.finish();
  }
});

test('only hidden sessions: the count stands alone, with no "none" text', async () => {
  setAppLanguage('en');
  const view = await mounted(1104, { sessions: [], ended: 0, hidden: 2, omitted: 0 });
  try {
    view.toggle.click();
    await view.settle();
    assert.equal(view.body.querySelectorAll('.ppl').length, 0);
    assert.equal(view.body.textContent, '+2 hidden');
  } finally {
    view.finish();
  }
});
