import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

let rowNode, syncToolsUI, buildHistoryNodes, buildEndCard;

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevLang = currentAppLanguage();
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const { restore } = installDom();
    globalThis.addEventListener ??= () => {};
    ({ rowNode, syncToolsUI, buildHistoryNodes, buildEndCard } = await import('../../../web/js/for-you/for-you-rows.ts'));
    try {
      return await fn(t);
    } finally {
      setAppLanguage(prevLang);
      restore();
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
    }
  });
}

test('numeric system rows show an inline .pt-fr-sys-count pill next to the title', () => {
  const { restore } = installDom();
  try {
    const sys = { key: 'sys-join_requests', kind: 'system', rid: null, title: 'Join requests', author: '43', subject: '', at: '' };
    const node = rowNode(sys, 0, { rows: [sys], selected: sys.key });
    const badge = node.querySelector('.pt-fr-sys-count');
    assert.ok(badge, 'numeric system row displays inline count pill');
    assert.equal(badge.textContent, '43');

    const nonNumeric = { key: 'doc-1', kind: 'system', rid: null, title: 'Notes', author: 'Thread', subject: '', at: '', deck: true };
    const docNode = rowNode(nonNumeric, 0, { rows: [nonNumeric], selected: nonNumeric.key });
    assert.equal(docNode.querySelector('.pt-fr-sys-count'), null, 'non-numeric system row has no count pill');
  } finally {
    restore();
  }
});

test('syncToolsUI labels jump-back button for open items vs end card in FR and EN (#2757)', () => {
  const { dom, restore } = installDom();
  try {
    const makeBtn = () => {
      const btn = dom.makeEl('button');
      btn.setAttribute = (k, v) => { btn.attrs[k] = String(v); };
      return btn;
    };
    const posEl = dom.makeEl('span');
    const presentBtn = makeBtn();
    const histBtn = makeBtn();

    setAppLanguage('fr');
    syncToolsUI({
      posEl, presentBtn, histBtn, mode: 'decisions', openedHistory: null,
      pos: { index: 1, total: 2 }, inPending: false, pendingCount: 2,
      bounds: { atPast: true, awayFromPresent: 1, presentKey: 'q1' },
    });
    assert.equal(presentBtn.hidden, false);
    assert.equal(presentBtn.textContent, 'Revenir au premier non tranché');

    syncToolsUI({
      posEl, presentBtn, histBtn, mode: 'decisions', openedHistory: null,
      pos: { index: 0, total: 0 }, inPending: false, pendingCount: 0,
      bounds: { atPast: true, awayFromPresent: 3, presentKey: 'end' },
    });
    assert.equal(presentBtn.textContent, 'Revenir à la fin (3)');

    setAppLanguage('en');
    syncToolsUI({
      posEl, presentBtn, histBtn, mode: 'decisions', openedHistory: null,
      pos: { index: 1, total: 2 }, inPending: false, pendingCount: 2,
      bounds: { atPast: true, awayFromPresent: 4, presentKey: 'q1' },
    });
    assert.equal(presentBtn.textContent, 'Back to first open (4)');

    syncToolsUI({
      posEl, presentBtn, histBtn, mode: 'decisions', openedHistory: null,
      pos: { index: 0, total: 0 }, inPending: false, pendingCount: 0,
      bounds: { atPast: true, awayFromPresent: 1, presentKey: 'end' },
    });
    assert.equal(presentBtn.textContent, 'Back to end');
  } finally {
    setAppLanguage('fr');
    restore();
  }
});

test('syncToolsUI shows unanswered and aside shortcuts when pendingCount > 0 and when pendingCount === 0 (#2813)', () => {
  const { dom, restore } = installDom();
  try {
    const makeBtn = () => {
      const btn = dom.makeEl('button');
      btn.setAttribute = (k, v) => { btn.attrs[k] = String(v); };
      return btn;
    };
    const posEl = makeBtn();
    const presentBtn = makeBtn();
    const asideBtn = makeBtn();
    const histBtn = makeBtn();

    setAppLanguage('fr');
    syncToolsUI({
      posEl, presentBtn, asideBtn, asideCount: 2, overviewGroup: null, histBtn,
      mode: 'decisions', openedHistory: null, pos: { index: 2, total: 4 }, inPending: true, pendingCount: 4,
      bounds: { atPast: false, awayFromPresent: 0, presentKey: 'q1' },
    });
    assert.equal(posEl.hidden, false);
    assert.equal(posEl.textContent, '2 / 4');
    assert.equal(asideBtn.hidden, false);
    assert.equal(asideBtn.textContent, 'Mises de côté (2)');

    syncToolsUI({
      posEl, presentBtn, asideBtn, asideCount: 2, overviewGroup: null, histBtn,
      mode: 'decisions', openedHistory: null, pos: { index: 1, total: 4 }, inPending: false, pendingCount: 4,
      bounds: { atPast: true, awayFromPresent: 1, presentKey: 'q1' },
    });
    assert.equal(posEl.hidden, false);
    assert.equal(posEl.textContent, 'À répondre (4)');

    setAppLanguage('en');
    syncToolsUI({
      posEl, presentBtn, asideBtn, asideCount: 1, overviewGroup: 'aside', histBtn,
      mode: 'history', openedHistory: null, pos: { index: 0, total: 0 }, inPending: false, pendingCount: 0,
      bounds: { atPast: false, awayFromPresent: 0, presentKey: null },
    });
    assert.equal(posEl.hidden, true);
    assert.equal(asideBtn.hidden, false);
    assert.equal(asideBtn.textContent, 'Set aside (1)');
    assert.equal(asideBtn.attrs['aria-pressed'], 'true');
  } finally {
    setAppLanguage('fr');
    restore();
  }
});

test('buildHistoryNodes renders 3 sections with no Resume control, and buildEndCard notes reminded cards (#2813, #2820)', () => {
  const { restore } = installDom();
  try {
    setAppLanguage('fr');
    const rows = [
      { key: 'q1', kind: 'waiting', rid: 1, title: 'Open Q', author: 'A', subject: 'S1', at: '2026-12-27T10:00:00Z' },
      { key: 'q3', kind: 'reminded', rid: 3, title: 'Reminded Q', author: 'C', subject: 'S3', at: '2026-12-27T10:02:00Z' },
      { key: 'q4', kind: 'past', rid: 4, title: 'Done Q', author: 'D', subject: 'S4', at: '2026-12-27T10:03:00Z', by: 'you', answer: 'Option A' },
    ];
    const nodes = buildHistoryNodes({
      pendingCount: 1, doneCount: 1, rows, histRows: rows.filter((r) => r.kind !== 'waiting'),
      hasMore: false, reading: false, onOpenRow: () => {}, onLoadMore: () => {},
    });
    assert.deepEqual(nodes.map((n) => n.dataset?.overviewGroup), ['unanswered', 'aside', 'answered']);
    const asideSec = nodes[1];
    assert.equal(asideSec.querySelector('.p2-aside-resume'), null, 'no Resume all in Set aside');
    assert.equal(asideSec.querySelector('.p2-hist-badge.is-later'), null);
    assert.ok(asideSec.querySelector('.p2-hist-badge.is-reminded'));

    const end = buildEndCard({
      remindedCount: 1, doneCount: 1, hasPrev: true, hasNext: false, onMove: () => {},
    });
    assert.equal(end.querySelector('.pt-end-resume'), null, 'the end card offers no Resume');
    assert.ok(end.querySelector('.pt-end-p')?.textContent.includes('1 carte en rappel'), 'end card notes reminded card');
  } finally {
    setAppLanguage('fr');
    restore();
  }
});
