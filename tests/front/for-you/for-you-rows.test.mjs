import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

installDom();
globalThis.addEventListener ??= () => {};
const { rowNode } = await import('../../../web/js/for-you/for-you-rows.js');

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
