import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

installDom();
globalThis.addEventListener ??= () => {};
const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.js');
const { rowNode, syncToolsUI } = await import('../../../web/js/for-you/for-you-rows.js');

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
