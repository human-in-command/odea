import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './network-test-helpers.mjs';
import { HOUR, MINUTE, session, work } from './network-temporal-fixtures.mjs';

const now = Date.now();
const iso = (ms) => new Date(ms).toISOString();
const sessions = [
  session('dup', { session_id: 101, role: 'Lead A', repo: 'alpha', started_at: iso(now - 10 * HOUR) }),
  session('dup', { session_id: 202, role: 'Lead B', repo: 'alpha', started_at: iso(now - 8 * HOUR) }),
  session('kid', { session_id: 303, role: 'Worker', repo: 'alpha', launcher_code: 'dup', launcher_session_id: 202, started_at: iso(now - 4 * HOUR) }),
  session('b', { session_id: 404, role: 'Beta', repo: 'beta', started_at: iso(now - 9 * HOUR) }),
  session('c', { session_id: 505, role: 'Gamma', repo: 'gamma', started_at: iso(now - 9 * HOUR) }),
];
const answers = {
  '/api/v3/activity/history': () => ({
    sessions: [
      { id: 101, code: 'dup', slices: work('dup', now - 2 * HOUR, 500).slices },
      { id: 202, code: 'dup', slices: work('dup', now - 3 * HOUR, 420).slices },
      { id: 404, code: 'b', slices: work('b', now - 3 * HOUR, 360).slices },
    ],
  }),
  '/api/v3/ui/message-history': () => ({
    since: iso(now - 25 * HOUR),
    until: iso(now),
    next_until: null,
    lives: {
      sessions: [
        { session_id: 101, session_code: 'dup', started_at: iso(now - 10 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] },
        { session_id: 202, session_code: 'dup', started_at: iso(now - 8 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] },
        { session_id: 303, session_code: 'kid', started_at: iso(now - 4 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] },
      ],
    },
    messages: [
      { id: 1, at: iso(now - 2 * HOUR), thread_id: 4, author_code: 'dup', author_session_id: 101, author_human: false, reader_codes: ['dup', 'b'], reader_session_ids: [202, 404] },
      { id: 2, at: iso(now - 2 * HOUR + 5000), thread_id: 4, author_code: 'dup', author_session_id: 202, author_human: false, reader_codes: ['dup', 'kid'], reader_session_ids: [101, 303] },
      { id: 3, at: iso(now - 90 * MINUTE), thread_id: 4, author_code: null, author_human: true, reader_codes: ['dup', 'b'], reader_session_ids: [202, 404] },
      { id: 4, at: iso(now - 2 * HOUR + 9000), thread_id: 4, author_code: 'kid', author_session_id: 303, author_human: false, reader_codes: ['dup'], reader_session_ids: [202] },
    ],
  }),
};

const env = installFakeDom();
env.mountNetworkDom();
globalThis.fetch = async (path) => {
  const body = answers[path.split('?')[0]]?.() ?? {};
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
};
const frames = [];
globalThis.requestAnimationFrame = (fn) => { frames.push(fn); return frames.length; };
const settled = async () => {
  for (let i = 0; i < 6; i += 1) {
    await new Promise((resolve) => { setTimeout(resolve, 5); });
    for (const fn of frames.splice(0)) fn(performance.now());
  }
};

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { renderNetwork } = await load('network/network.ts');
const { setCurrent } = await load('shell/state.ts');
const { setOverviewData } = await load('network/network-view-state.ts');
const { setAppLanguage } = await load('i18n/i18n-pure.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { bundle3d } = await load('network/network-bundle.ts');

const $ = (sel) => env.doc.querySelector(sel);
const $$ = (sel) => env.doc.querySelectorAll(sel);
const names = () => $$('.pt-name').map((el) => el.children[0].textContent);

setCurrent('reseau');
setAppLanguage('en');
setOverviewData({
  sharing: { active: false },
  teams: [],
  window: {
    h: 24, buckets: 12, bucket_min: 120, counts: {},
    sessions, threads: [{ id: 4, subject: 'Sync' }], humans: [], guests: [],
  },
});

test('toggling Partition to Dial renders a pure 2D SVG dial without WebGL and persists the mode', async () => {
  selectRendered('partition');
  renderNetwork();
  await settled();
  assert.equal(bundle3d, 'absent');
  assert.equal($$('.pt-mode').length, 2);
  assert.equal($('.partition').classList.contains('dial'), false);

  $$('.pt-mode')[1].click();
  await settled();
  assert.equal(localStorage.getItem('odea-partition-mode'), 'dial');
  assert.equal($('.partition').classList.contains('dial'), true);
  assert.equal($('.pt-hours').hidden, true);
  assert.equal($$('.dl-ring').length, 2);
  assert.equal($$('.dl-crown').length, 1);
  assert.equal($$('.dl-bridge').length, 1);
  assert.equal($('.dl-hub-value').textContent, '4');
  const anchors = new Set($$('.dl-hour, .dl-now-text').map((el) => el.getAttribute('text-anchor')));
  assert.ok(anchors.has('start') && anchors.has('end'), 'hemispherical text-anchor attributes applied');
  assert.deepEqual(names(), ['alpha', 'beta']);
});

test('clicking a dial ring focuses hierarchical lineages indexed by session_id and hub click zooms back out', async () => {
  const ring = $('.dl-ring');
  $('.pt-stage').dispatchEvent({ type: 'click', target: ring, clientX: 200, clientY: 200 });
  await settled();
  assert.equal($('.pt-project').value, '=alpha');
  assert.deepEqual(names(), ['Lead A', 'Lead B', 'Worker']);
  const hubLabels = $$('.dl-hub-label').map((el) => el.textContent);
  assert.deepEqual(hubLabels, ['3 messages', '3 sessions']);
  const lineageIds = $$('.dl-lineage').map((el) => Number(el.getAttribute('data-session-id')));
  assert.deepEqual(lineageIds, [101, 202, 303]);
  assert.equal($$('.dl-launch').length, 1);

  $$('.pt-name')[1].onclick();
  await settled();
  assert.equal($('#ov-grid').dataset.tiroir, 'fiche');
  assert.ok($('#ov-threads-panel').textContent.includes('Lead B'));

  const hubBack = $('.dl-hub-back');
  assert.ok(hubBack);
  $('.pt-stage').dispatchEvent({ type: 'click', target: hubBack, clientX: 200, clientY: 200 });
  await settled();
  assert.equal($('.pt-project').value, '*');
  assert.equal($$('.dl-ring').length, 2);
});

test('dial updates labels on language switch, handles hover and pin, and adapts to phone width', async () => {
  setAppLanguage('fr');
  env.win.dispatchEvent({ type: 'odea:lang' });
  await settled();
  assert.equal($$('.pt-mode')[1].textContent, 'Cadran');
  assert.equal($('.partition').getAttribute('aria-label'), 'Cadran 24 heures de l’activité');

  const scroll = $('.pt-scroll');
  scroll.clientWidth = 358;
  scroll.clientHeight = 420;
  env.win.dispatchEvent({ type: 'odea:theme' });
  await settled();
  assert.equal($('.partition').classList.contains('narrow'), true);
  assert.equal($$('.dl-ring').length, 2);

  const observer = env.resizeObservers.find((o) => o.targets.includes(scroll));
  assert.ok(observer, 'scroll ResizeObserver registered');
  const svgHeightBefore = $('.pt-picture').getAttribute('height');
  scroll.clientHeight = 820;
  observer.trigger();
  assert.equal(frames.length, 0, 'height-only growth in narrow dial mode does not re-trigger redraw');
  assert.equal($('.pt-picture').getAttribute('height'), svgHeightBefore);

  scroll.clientWidth = 340;
  observer.trigger();
  assert.equal(frames.length, 1, 'width change in narrow dial mode schedules redraw');
  await settled();
  assert.equal($('.pt-picture').getAttribute('width'), '340');
  scroll.clientWidth = 358;
  observer.trigger();
  await settled();

  const root = $('.partition');
  const origRect = root.getBoundingClientRect.bind(root);
  root.getBoundingClientRect = () => ({ left: 14, top: -120, right: 374, bottom: 620, width: 360, height: 740 });
  $('.pt-stage').dispatchEvent({ type: 'pointermove', pointerType: 'mouse', target: $('.pt-picture'), clientX: 240, clientY: 180 });
  assert.equal($('.pt-tip').hidden, false);
  const tipLeft = Number.parseFloat($('.pt-tip').style.left);
  const tipTop = Number.parseFloat($('.pt-tip').style.top);
  assert.ok(tipLeft >= 8 && tipLeft + $('.pt-tip').offsetWidth <= 360 - 8, `tip left ${tipLeft} stays inside card`);
  assert.equal(tipTop, 314, 'tip top tracks scrolled position inside relative .partition.dial');
  assert.ok($$('.dl-cursor-line').length === 1);
  $('.pt-stage').dispatchEvent({ type: 'pointerleave', target: $('.pt-stage') });
  assert.equal($('.pt-tip').hidden, true);
  root.getBoundingClientRect = origRect;

  $('.pt-stage').dispatchEvent({ type: 'click', target: $('.dl-ring'), clientX: 200, clientY: 180 });
  await settled();
  assert.deepEqual($$('.dl-hub-label').map((el) => el.textContent), ['3 msg', '3 sessions']);
  $('.pt-stage').dispatchEvent({ type: 'click', target: $('.dl-hub-back'), clientX: 179, clientY: 151 });
  await settled();
});

test('switching back to Partition restores rivers and keeps the chosen period', async () => {
  $$('.pt-mode')[0].click();
  await settled();
  assert.equal(localStorage.getItem('odea-partition-mode'), 'partition');
  assert.equal($('.partition').classList.contains('dial'), false);
  assert.equal($('.pt-hours').hidden, false);
  assert.equal($$('.pt-river').length, 2);
});
