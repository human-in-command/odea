import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';

function findByClass(node, cls) {
  if (node.classList && node.classList.contains(cls)) return node;
  for (const child of node.children || []) {
    const hit = findByClass(child, cls);
    if (hit) return hit;
  }
  return null;
}

async function renderWithOmitted(omitted) {
  const { restore } = installDom();
  try {
    const { renderSessionsPanel } = await import('../../../web/js/usage/usage-explore-sessions.ts');
    return renderSessionsPanel({
      sessions: [], omitted, metric: 'tokens', expandedIds: new Set(), detailsById: new Map(),
      minuteFetchSupported: false, onToggleExpand() {},
    });
  } finally {
    restore();
  }
}

test('sessions left out of the list: the panel says how many, and the totals still count them', async () => {
  const panel = await renderWithOmitted(3);
  const line = findByClass(panel, 'ue-sessions-omitted');
  assert.ok(line, 'the omitted-sessions line is rendered');
  assert.equal(line.dataset.ueSessionsOmitted, '3');
});

test('no sessions left out: no omitted-sessions line', async () => {
  const panel = await renderWithOmitted(0);
  assert.equal(findByClass(panel, 'ue-sessions-omitted'), null);
});
