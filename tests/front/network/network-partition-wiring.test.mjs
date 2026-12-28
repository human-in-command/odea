import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './network-test-helpers.mjs';
import { HOUR, MINUTE, session, work } from './network-temporal-fixtures.mjs';

const asked = [];
const now = Date.now();
const iso = (ms) => new Date(ms).toISOString();
const sessions = [session('a', { role: 'Keeper' }), session('a2', { role: 'Builder', launcher_code: 'a', started_at: iso(now - 5 * HOUR) }),
  session('b', { repo: 'beta' }), session('c', { repo: 'gamma' })];
const answers = {
  '/api/v3/activity/history': () => ({ sessions: [work('a', now - 2 * HOUR, 500), work('b', now - 3 * HOUR, 400)] }),
  '/api/v3/ui/message-history': () => ({ since: iso(now - 25 * HOUR), until: iso(now), next_until: null, lives: { sessions: [] }, messages: [
    { id: 1, at: iso(now - 2 * HOUR), thread_id: 4, author_code: 'a', author_human: false, reader_codes: ['a2', 'b'] },
    { id: 2, at: iso(now - 90 * MINUTE), thread_id: 4, author_code: null, author_human: true, reader_codes: ['a2'] }] }),
};
const env = installFakeDom();
env.mountNetworkDom();
globalThis.fetch = async (path) => {
  asked.push(path);
  const body = answers[path.split('?')[0]]?.() ?? {};
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
};
const frames = [];
globalThis.requestAnimationFrame = (fn) => { frames.push(fn); return frames.length; };
const settled = async () => {
  for (let i = 0; i < 6; i += 1) { await new Promise((resolve) => { setTimeout(resolve, 5); }); for (const fn of frames.splice(0)) fn(performance.now()); }
};

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { renderNetwork } = await load('network/network.js');
const { setCurrent } = await load('shell/state.js');
const { setOverviewData } = await load('network/network-view-state.js');
const { setAppLanguage } = await load('i18n/i18n-pure.ts');
const { selectRendered } = await load('network/network-renders.js');
const { applyRendered } = await load('network/network-render-switch.js');
const { bundle3d, sceneHidden } = await load('network/network-bundle.js');

const $ = (sel) => env.doc.querySelector(sel);
const names = () => env.doc.querySelectorAll('.pt-name').map((el) => el.children[0].textContent);
const bundles = () => env.doc.head.childNodes.filter((n) => String(n.src).includes('agora-3d'));

setCurrent('reseau');
setAppLanguage('en');
setOverviewData({ sharing: { active: false }, teams: [], window: { h: 24, buckets: 12, bucket_min: 120,
  counts: {}, sessions, threads: [{ id: 4, subject: 'Sync' }], humans: [], guests: [] } });

test('the Partition is drawn without WebGL nor the 3D bundle, with the choice of the view', async () => {
  selectRendered('partition');
  renderNetwork();
  await settled();
  assert.equal(bundle3d, 'absent');
  assert.equal(bundles().length, 0);
  assert.equal($('#graph-wrap .no-webgl'), null);
  assert.equal($('.gtool-view').value, 'partition');
  assert.deepEqual(names(), ['alpha', 'beta']);
  assert.equal($('.pt-idle-project').textContent, 'gamma0');
  assert.equal(env.doc.querySelectorAll('.pt-river').length, 2);
  assert.equal(env.doc.querySelectorAll('.pt-bridge').length, 1);
  assert.equal($('.pt-note').textContent, '');
});

test('a phone shows it too', () => {
  env.setMedia((q) => q === '(max-width: 899px)');
  assert.equal(sceneHidden(), false);
  env.setMedia(() => false);
});

test('a name opens its project, then a session its sheet; Escape comes back', async () => {
  const alpha = $('.pt-name');
  alpha.onclick();
  await settled();
  assert.deepEqual(names(), ['Keeper', 'Builder']);
  assert.equal($('.pt-project').value, '=alpha');
  $('.partition').dispatchEvent({ type: 'keydown', key: 'Escape', stopPropagation() {} });
  await settled();
  assert.deepEqual(names(), ['alpha', 'beta']);
});

test('a new reading keeps the names in place, so the keyboard keeps its focus', async () => {
  const before = env.doc.querySelectorAll('.pt-name');
  renderNetwork();
  await settled();
  assert.deepEqual(env.doc.querySelectorAll('.pt-name').map((el, i) => el === before[i]), [true, true]);
});

test('the texts follow the language', async () => {
  setAppLanguage('fr');
  env.win.dispatchEvent({ type: 'odea:lang' });
  await settled();
  assert.equal($('.pt-project').children[0].textContent, 'Tous les projets');
  assert.equal($('.pt-names').dataset.humans, 'Humains');
});

test('a longer period reads its own sessions; going back to the Circuit removes the picture', async () => {
  $('.pt-windows').children[2].click();
  await settled();
  assert.ok(asked.some((p) => p.includes('/ui/overview?window_h=168')));
  assert.equal(localStorage.getItem('odea-partition-window'), '168');
  applyRendered('circuit');
  assert.equal($('.partition'), null);
  assert.equal($('#graph-wrap').classList.contains('rendered-partition'), false);
});
