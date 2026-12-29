import test from 'node:test';
import assert from 'node:assert/strict';
import { mergeEvents } from '../../../web/js/events/events-pure.ts';
import {
  groupEventSeries,
  seriesInlineLabel,
} from '../../../web/js/events/events-series-pure.ts';
import { installDom } from '../for-you/for-you-fake-dom.mjs';

globalThis.addEventListener ??= () => {};

const sys = (id, event, event_data = {}, created_at = '2026-12-29T21:00:00.123456Z', thread_id = 7) => ({
  id,
  thread_id,
  kind: 'system',
  event,
  event_data,
  content: '',
  created_at,
});

const participantMsg = (id, created_at = '2026-12-29T21:00:20Z') => ({
  id,
  thread_id: 7,
  kind: 'message',
  sender: 'alice@odea',
  content: 'hello',
  created_at,
});

test('quiet + quiet in the same minute merge onto one line preserving icon order and entries', () => {
  const m1 = sys(1, 'goal', { actor: { name: 'a@m' }, goal: 'Ship' }, '2026-12-29T21:00:05.123456Z');
  const m2 = sys(2, 'renamed', { actor: { name: 'a@m' }, title: 'New title' }, '2026-12-29T21:00:45.654321Z');
  const items = groupEventSeries(mergeEvents([m1, m2]));
  assert.equal(items.length, 1);
  assert.equal(items[0].kind, 'series');
  assert.equal(items[0].entries.length, 2);
  assert.deepEqual(items[0].icons, ['goal_set', 'fil_renomme']);
  assert.equal(items[0].lastCreatedAt, '2026-12-29T21:00:45.654321Z');
  assert.equal(seriesInlineLabel(items[0]), null);
});

test('quiet + quiet in different minutes or with invalid timestamps stay on separate lines', () => {
  const m1 = sys(1, 'goal', { actor: { name: 'a@m' }, goal: 'Ship' }, '2026-12-29T21:00:59Z');
  const m2 = sys(2, 'renamed', { actor: { name: 'a@m' }, title: 'New title' }, '2026-12-29T21:01:00Z');
  const m3 = sys(3, 'access_changed', { actor: { name: 'a@m' } }, 'not-a-date');
  const items = groupEventSeries(mergeEvents([m1, m2, m3]));
  assert.equal(items.length, 3);
  assert.equal(items[0].entries.length, 1);
  assert.equal(items[1].entries.length, 1);
  assert.equal(items[2].entries.length, 1);
});

test('quiet + grouped and grouped + quiet merge in the same minute, separate in different minutes', () => {
  const q1 = sys(1, 'goal', { actor: { name: 'a@m' }, goal: 'Ship' }, '2026-12-29T21:00:05Z');
  const g1 = sys(2, 'joined', { actor: { name: 'a@m' } }, '2026-12-29T21:00:15Z');
  const q2 = sys(3, 'renamed', { actor: { name: 'a@m' }, title: 'T2' }, '2026-12-29T21:00:45Z');
  const q3 = sys(4, 'access_changed', { actor: { name: 'a@m' } }, '2026-12-29T21:01:05Z');

  const items = groupEventSeries(mergeEvents([q1, g1, q2, q3]));
  assert.equal(items.length, 2);
  assert.equal(items[0].kind, 'series');
  assert.equal(items[0].entries.length, 3);
  assert.deepEqual(items[0].icons, ['goal_set', 'arrivee', 'fil_renomme']);
  assert.equal(seriesInlineLabel(items[0]), null);
  assert.equal(items[1].entries.length, 1);
});

test('grouped + grouped still merge across minutes, and foreground or participant messages split series', () => {
  const g1 = sys(1, 'joined', { actor: { name: 'a@m' } }, '2026-12-29T21:00:05Z');
  const g2 = sys(2, 'left', { actor: { name: 'a@m' } }, '2026-12-29T21:05:05Z');
  const fg = sys(3, 'launch_failed', { reason: 'offline' }, '2026-12-29T21:05:10Z');
  const q1 = sys(4, 'goal', { actor: { name: 'a@m' }, goal: 'Ship' }, '2026-12-29T21:05:15Z');
  const pm = participantMsg(5, '2026-12-29T21:05:20Z');
  const q2 = sys(6, 'renamed', { actor: { name: 'a@m' }, title: 'T2' }, '2026-12-29T21:05:25Z');

  const items = groupEventSeries(mergeEvents([g1, g2, fg, q1, pm, q2]));
  assert.equal(items.length, 5);
  assert.equal(items[0].kind, 'series');
  assert.equal(items[0].entries.length, 2);
  assert.equal(items[1].kind, 'pass');
  assert.equal(items[2].kind, 'series');
  assert.equal(items[3].kind, 'pass');
  assert.equal(items[4].kind, 'series');
});

test('refreshPillsDocuments merges downgraded document pill with adjacent quiet neighbors', async () => {
  const { createEventPills } = await import('../../../web/js/messages/messages-events.ts');
  const env = installDom();
  try {
    const msgs = new Map();
    const docMsg = sys(10, 'document', {
      actor: { name: 'a@m' },
      document_id: 42,
      title: 'Plan',
      deck: true,
      audience: 'human',
    }, '2026-12-29T21:00:10Z');
    const remarkMsg = sys(11, 'document_remark', {
      actor: { name: 'b@m' },
      document_id: 42,
      title: 'Plan',
    }, '2026-12-29T21:00:20Z');
    msgs.set(10, docMsg);
    msgs.set(11, remarkMsg);

    const pills = createEventPills({
      getMsgsById: () => msgs,
      renderText: (t) => [document.createTextNode(t)],
      renderMessageEl: () => document.createElement('div'),
    });

    const origCreate = document.createElement.bind(document);
    document.createElement = (tag) => {
      const el = origCreate(tag);
      Object.defineProperty(el, 'lastElementChild', {
        get() { return el.children[el.children.length - 1] || null; },
      });
      Object.defineProperty(el, 'previousElementSibling', {
        get() {
          if (!el.parentNode) return null;
          const idx = el.parentNode.children.indexOf(el);
          return idx > 0 ? el.parentNode.children[idx - 1] : null;
        },
      });
      Object.defineProperty(el, 'nextElementSibling', {
        get() {
          if (!el.parentNode) return null;
          const idx = el.parentNode.children.indexOf(el);
          return idx >= 0 && idx < el.parentNode.children.length - 1 ? el.parentNode.children[idx + 1] : null;
        },
      });
      return el;
    };

    const box = document.createElement('div');
    box.className = 'messages';
    document.querySelectorAll = (sel) => (
      sel === '.messages .msg-sys.evt-document'
        ? [...box.children].filter((c) => c.matches('.msg-sys.evt-document'))
        : []
    );

    pills.addEvent(box, docMsg);
    pills.addEvent(box, remarkMsg);
    assert.equal(box.children.length, 2);
    assert.equal(box.children[0].matches('.msg-sys-quiet'), false);

    pills.refreshPillsDocuments(7, [
      {
        id: 42,
        genre: 'travail',
        title: 'Plan',
        blocks: 1,
        audience: 'human',
        state: 'reviewed',
        reader: { state: 'answered' },
      },
    ]);

    assert.equal(box.children.length, 1);
    const mergedEl = box.children[0];
    assert.equal(mergedEl.matches('.msg-sys-quiet'), true);
    assert.equal(mergedEl.dataset.fus, '10,11');
  } finally {
    env.restore();
  }
});
