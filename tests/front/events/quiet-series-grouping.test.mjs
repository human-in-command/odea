import test from 'node:test';
import assert from 'node:assert/strict';
import { mergeEvents } from '../../../web/js/events/events-pure.ts';
import {
  EVENT_DISPLAY_LEVEL,
  eventDisplayLevel,
  groupDisplayLevel,
  groupEventSeries,
  seriesSummaryText,
} from '../../../web/js/events/events-series-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { installDom } from '../for-you/for-you-fake-dom.mjs';

globalThis.addEventListener ??= () => {};

const sys = (id, event, event_data = {}, created_at = '2026-12-29T21:00:00Z', thread_id = 7) => ({
  id,
  thread_id,
  kind: 'system',
  event,
  event_data,
  content: '',
  created_at,
});

const handoffReq = (id, handoffId, predecessor, createdAt) => sys(id, 'invited', {
  cause: 'handoff',
  handoff: { handoff_id: handoffId, stage: 'launch_requested', predecessor },
}, createdAt);

const handoffDone = (id, handoffId, predecessor, successor, createdAt) => sys(id, 'invited', {
  cause: 'handoff',
  handoff: { handoff_id: handoffId, predecessor, successor, trigger: 'auto', context: 310000, threshold: 300000 },
}, createdAt);

const handoffNote = (id, handoffId, predecessor, createdAt) => sys(id, 'invited', {
  cause: 'handoff',
  handoff: { handoff_id: handoffId, stage: 'note_deposited', predecessor, trigger: 'auto', context: 310000, threshold: 300000 },
}, createdAt);

test('EVENT_DISPLAY_LEVEL is a closed list covering every contract event name', () => {
  const names = Object.keys(EVENT_DISPLAY_LEVEL);
  assert.equal(names.length, 44);
  const valid = new Set(['foreground', 'quiet', 'grouped']);
  for (const name of names) {
    const level = eventDisplayLevel(sys(1, name, {}));
    assert.ok(valid.has(level), `${name} -> ${level}`);
  }
});

test('foreground events: unsettled docs, alerts, failures, suspended, and running handoff', () => {
  assert.equal(eventDisplayLevel(sys(1, 'document', { actor: { name: 'a@m' }, title: 'Plan' })), 'foreground');
  assert.equal(eventDisplayLevel(sys(2, 'document', { actor: { name: 'a@m' }, title: 'Plan' }), { settled: true }), 'grouped');
  assert.equal(eventDisplayLevel(sys(3, 'launch_failed', { reason: 'poste muet' })), 'foreground');
  assert.equal(eventDisplayLevel(sys(4, 'launch_failed', { abandoned_auto: 3 })), 'foreground');
  assert.equal(eventDisplayLevel(sys(5, 'invited', { cause: 'credit_exhausted', credit: { session: 's@m', provider: 'google', suspended: true } })), 'foreground');
  assert.equal(eventDisplayLevel(handoffReq(6, 101, 'a@m#PO', '2026-12-29T21:31:00Z')), 'foreground');
});

test('one handoff in two lines (launch_requested + takeover with same handoff_id) merges into one quiet line', () => {
  setAppLanguage('fr');
  const m1 = handoffReq(10, 42, 'tactique-claude@host#Product owner Tactique', '2026-12-29T21:31:00Z');
  const m2 = handoffDone(11, 42, 'tactique-claude@host#Product owner Tactique', 'tactique-gemini@host#Product owner Tactique', '2026-12-29T21:31:05Z');
  const merged = mergeEvents([m1, m2]);
  assert.equal(merged.length, 1);
  assert.deepEqual(merged[0].members.map((x) => x.id), [10, 11]);
  assert.equal(groupDisplayLevel(merged[0]), 'grouped');

  const items = groupEventSeries(merged);
  assert.equal(items.length, 1);
  assert.equal(items[0].kind, 'series');
  assert.deepEqual(items[0].icons, ['handoff_relais']);
  assert.equal(items[0].repeatCount, 0);
  assert.equal(items[0].lastCreatedAt, '2026-12-29T21:31:05Z');
  assert.deepEqual(items[0].memberIds, [10, 11]);
});

test('interleaved parallel handoffs and note_deposited merge cleanly into one series', () => {
  const n1 = handoffNote(1, 42, 'a@m#S1', '2026-12-29T21:00:00Z');
  const r1 = handoffReq(2, 42, 'a@m#S1', '2026-12-29T21:00:01Z');
  const r2 = handoffReq(3, 43, 'b@m#S2', '2026-12-29T21:00:02Z');
  const d1 = handoffDone(4, 42, 'a@m#S1', 'a2@m#S1', '2026-12-29T21:00:05Z');
  const d2 = handoffDone(5, 43, 'b@m#S2', 'b2@m#S2', '2026-12-29T21:00:06Z');

  const merged = mergeEvents([n1, r1, r2, d1, d2]);
  assert.equal(merged.length, 3);
  assert.deepEqual(merged[1].members.map((x) => x.id), [2, 4]);
  assert.deepEqual(merged[2].members.map((x) => x.id), [3, 5]);

  const items = groupEventSeries(merged);
  assert.equal(items.length, 1);
  assert.equal(items[0].kind, 'series');
  assert.deepEqual(items[0].icons, ['handoff_note', 'handoff_relais']);
  assert.equal(items[0].entries.length, 3);
});

test('series of 5 handoffs groups into one line with repeatCount 5 and last timestamp', () => {
  const msgs = [];
  for (let i = 0; i < 5; i++) {
    const t1 = `2026-12-29T22:${10 + i * 2}:00Z`;
    const t2 = `2026-12-29T22:${10 + i * 2}:05Z`;
    msgs.push(handoffReq(100 + i * 2, 200 + i, 'a@m#PO', t1));
    msgs.push(handoffDone(101 + i * 2, 200 + i, 'a@m#PO', 'b@m#PO', t2));
  }
  const items = groupEventSeries(mergeEvents(msgs));
  assert.equal(items.length, 1);
  assert.equal(items[0].kind, 'series');
  assert.deepEqual(items[0].icons, ['handoff_relais']);
  assert.equal(items[0].repeatCount, 5);
  assert.equal(items[0].lastCreatedAt, '2026-12-29T22:18:05Z');
});

test('series mixing handoff, settled document, and feedback keeps icon order without repeatCount', () => {
  const m1 = handoffReq(1, 50, 'a@m#PO', '2026-12-29T21:48:00Z');
  const m2 = handoffDone(2, 50, 'a@m#PO', 'b@m#PO', '2026-12-29T21:48:05Z');
  const m3 = sys(3, 'document', { actor: { name: 'tactique-claude@host' }, title: 'Musiques', document_id: 99 }, '2026-12-29T21:59:00Z');
  const m4 = sys(4, 'document', { actor: { name: 'louis@odea' }, title: 'Musiques', feedback: true, document_id: 99 }, '2026-12-29T22:02:00Z');

  const items = groupEventSeries(mergeEvents([m1, m2, m3, m4]), (m) => (m.id === 3 ? { settled: true } : null));
  assert.equal(items.length, 1);
  assert.equal(items[0].kind, 'series');
  assert.deepEqual(items[0].icons, ['handoff_relais', 'document', 'feedback']);
  assert.equal(items[0].repeatCount, 0);
  assert.equal(items[0].lastCreatedAt, '2026-12-29T22:02:00Z');
});

test('message in the middle splits a series, and running/failed/suspended handoffs stay in foreground', () => {
  const h1 = handoffDone(1, 10, 'a@m#S1', 'b@m#S1', '2026-12-29T21:00:00Z');
  const msg = { id: 2, kind: 'message', content: 'Hello', created_at: '2026-12-29T21:01:00Z' };
  const h2 = handoffDone(3, 11, 'a@m#S2', 'b@m#S2', '2026-12-29T21:02:00Z');
  const running = handoffReq(4, 12, 'a@m#S3', '2026-12-29T21:03:00Z');
  const failed = sys(5, 'launch_failed', { reason: 'poste muet' }, '2026-12-29T21:04:00Z');
  const suspended = sys(6, 'launch_failed', { abandoned_auto: 2 }, '2026-12-29T21:05:00Z');

  const items = groupEventSeries(mergeEvents([h1, msg, h2, running, failed, suspended]));
  assert.equal(items.length, 6);
  assert.equal(items[0].kind, 'series');
  assert.equal(items[1].kind, 'pass');
  assert.equal(items[2].kind, 'series');
  assert.equal(items[3].kind, 'pass');
  assert.equal(items[4].kind, 'pass');
  assert.equal(items[5].kind, 'pass');
});

test('seriesSummaryText builds accessible summary for single and multi-event groups', () => {
  setAppLanguage('fr');
  const h1 = handoffDone(1, 10, 'a@m#S1', 'b@m#S1', '2026-12-29T21:00:00Z');
  const h2 = handoffDone(2, 11, 'a@m#S2', 'b@m#S2', '2026-12-29T21:05:00Z');
  const h3 = handoffDone(3, 12, 'a@m#S3', 'b@m#S3', '2026-12-29T21:10:00Z');
  const h4 = handoffDone(4, 13, 'a@m#S4', 'b@m#S4', '2026-12-29T21:15:00Z');
  const [series] = groupEventSeries(mergeEvents([h1, h2, h3, h4]));
  assert.equal(series.kind, 'series');
  const summary = seriesSummaryText(series, '21:15');
  assert.match(summary, /et 2 autres \(21:15\)$/);
});

test('DOM: quiet series toggle, persistence across refresh, real-time addEvent, refreshPillsDocuments, and anchors', async () => {
  setAppLanguage('fr');
  const dom = installDom();
  try {
    const { createEventPills } = await import('../../../web/js/messages/messages-events.ts');
    const msgsById = new Map();
    const pills = createEventPills({
      getMsgsById: () => msgsById,
      renderText: (t) => [document.createTextNode(t)],
      renderMessageEl: (m) => {
        const d = document.createElement('div');
        d.className = 'msg';
        d.dataset.mid = String(m.id);
        return d;
      },
    });

    const m1 = handoffReq(10, 42, 'a@m#PO', '2026-12-29T21:31:00Z');
    const m2 = handoffDone(11, 42, 'a@m#PO', 'b@m#PO', '2026-12-29T21:31:05Z');
    msgsById.set(m1.id, m1);
    msgsById.set(m2.id, m2);

    const origCreate = document.createElement.bind(document);
    document.createElement = (tag) => {
      const el = origCreate(tag);
      Object.defineProperty(el, 'lastElementChild', {
        get() { return el.children[el.children.length - 1] || null; },
      });
      Object.defineProperty(el, 'previousElementSibling', {
        get() {
          const p = el.parentNode;
          if (!p) return null;
          const idx = p.children.indexOf(el);
          return idx > 0 ? p.children[idx - 1] : null;
        },
      });
      el.replaceWith = (...nodes) => {
        const p = el.parentNode;
        if (!p) return;
        const idx = p.children.indexOf(el);
        p.children.splice(idx, 1, ...nodes);
        for (const n of nodes) n.parentNode = p;
        el.parentNode = null;
      };
      Object.defineProperty(el, 'hidden', {
        get() { return el.getAttribute('hidden') !== null; },
        set(v) { if (v) el.setAttribute('hidden', ''); else if (el.attrs) delete el.attrs.hidden; },
      });
      return el;
    };
    const box = document.createElement('div');
    box.className = 'messages';
    document.querySelectorAll = (s) => (s === '.messages .msg-sys.evt-document' ? box.querySelectorAll('.msg-sys.evt-document') : box.querySelectorAll(s));
    document.querySelector = (s) => document.querySelectorAll(s)[0] || null;

    const el1 = pills.addEvent(box, m1);
    assert.ok(!el1.className.includes('msg-sys-quiet'));
    const el2 = pills.addEvent(box, m2);
    assert.equal(box.children.length, 1);
    assert.ok(el2.className.includes('msg-sys-quiet'));

    const btn = el2.querySelector('.msg-sys-quiet-btn');
    const list = el2.querySelector('.msg-sys-quiet-list');
    assert.equal(btn.getAttribute('aria-expanded'), 'false');
    assert.ok(btn.getAttribute('aria-label').includes('PO'));
    assert.ok(btn.getAttribute('title').includes('PO'));
    assert.equal(list.hidden, true);
    btn.onclick();
    assert.equal(btn.getAttribute('aria-expanded'), 'true');
    assert.equal(list.hidden, false);

    const anchorSpan = el2.querySelectorAll('.msg-sys-quiet-row .msg-ancre').find((n) => String(n.dataset.mid) === '10');
    assert.ok(anchorSpan);

    const m3 = handoffDone(12, 43, 'a@m#PO', 'c@m#PO', '2026-12-29T21:35:00Z');
    msgsById.set(m3.id, m3);
    const el3 = pills.addEvent(box, m3);
    assert.equal(box.children.length, 1);
    assert.equal(el3.querySelector('.msg-sys-quiet-btn').getAttribute('aria-expanded'), 'true');
    assert.equal(el3.querySelector('.msg-sys-quiet-list').hidden, false);

    pills.resetThreadDocs(true);
    const [rebuiltSeries] = groupEventSeries(mergeEvents([m1, m2, m3]));
    const afterRefresh = pills.seriesEl(rebuiltSeries);
    assert.equal(afterRefresh.querySelector('.msg-sys-quiet-btn').getAttribute('aria-expanded'), 'true');
    pills.resetThreadDocs(false);
    const afterSwitch = pills.seriesEl(rebuiltSeries);
    assert.equal(afterSwitch.querySelector('.msg-sys-quiet-btn').getAttribute('aria-expanded'), 'false');

    const local = document.createElement('div');
    local.dataset.localId = 'loc-1';
    box.appendChild(local);
    const m4 = handoffDone(13, 44, 'a@m#PO', 'd@m#PO', '2026-12-29T21:36:00Z');
    msgsById.set(m4.id, m4);
    pills.addEvent(box, m4, local);
    assert.equal(box.children.length, 2);
    assert.equal(box.children[1], local);

    const docMsg = sys(20, 'document', { actor: { name: 'a@m' }, title: 'Spec', document_id: 77 }, '2026-12-29T21:40:00Z');
    msgsById.set(docMsg.id, docMsg);
    pills.refreshPillsDocuments(7, [{ genre: 'travail', key: 'd77', id: 77, titre: 'Spec', nature: 'read', state: 'filed', reader: { state: 'filed' } }]);
    box.removeChild(local);
    pills.addEvent(box, docMsg);
    assert.equal(box.children.length, 1);
    assert.ok(box.children[0].className.includes('evt-document'));

    pills.refreshPillsDocuments(7, [{ genre: 'travail', key: 'd77', id: 77, titre: 'Spec', nature: 'read', state: 'new', blocks: 1 }]);
    assert.equal(box.children.length, 2);
    assert.ok(box.children[1].className.includes('msg-sys-c'));

    const box2 = document.createElement('div');
    box2.className = 'messages';
    const r1 = handoffReq(30, 61, 'a@m#PO', '2026-12-29T22:00:00Z');
    const d1 = handoffDone(31, 61, 'a@m#PO', 'b@m#PO', '2026-12-29T22:00:05Z');
    const r2 = handoffReq(32, 62, 'a@m#PO', '2026-12-29T22:01:00Z');
    const d2 = handoffDone(33, 62, 'a@m#PO', 'c@m#PO', '2026-12-29T22:01:05Z');
    for (const x of [r1, d1, r2, d2]) msgsById.set(x.id, x);
    pills.addEvent(box2, r1);
    pills.addEvent(box2, d1);
    pills.addEvent(box2, r2);
    const coalesced = pills.addEvent(box2, d2);
    assert.equal(box2.children.length, 1);
    assert.equal(coalesced.querySelector('.msg-sys-quiet-count').textContent, '×2');
  } finally {
    if (typeof dom === 'function') dom();
    else dom?.restore?.();
  }
});
