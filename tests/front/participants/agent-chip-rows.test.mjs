import assert from 'node:assert/strict';
import { after, test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';

const { restore } = installDom();
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
globalThis.dispatchEvent ??= () => true;
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
const { pplChip } = await import('../../../web/js/participants/participants.js');

const agent = {
  agent_type: 'claude',
  session_id: 7,
  session_code: 'ab12',
  handle: 'lead@odea',
  name: 'Lead Abonnements & Chiffrement',
  repo: 'odea',
  model: 'claude-opus-5-6',
  role: 'member',
};

function rowsOf(chip) {
  const first = chip.children.find((c) => c.classList.contains('ppl-l1'));
  const second = chip.children.find((c) => c.classList.contains('ppl-l2'));
  return { first, second };
}

function descendants(el, out = []) {
  for (const c of el.children || []) { out.push(c); descendants(c, out); }
  return out;
}

test('an agent row keeps its icon, name and menu on the first row, and its activity on the second', () => {
  const chip = pplChip(agent, null, () => {}, false, false, null);
  const { first, second } = rowsOf(chip);
  assert.ok(first, 'first row present');
  assert.ok(second, 'second row present');
  assert.ok(first.children.some((c) => c.classList.contains('lm')), 'marker on the first row');
  assert.ok(first.children.some((c) => c.classList.contains('ppl-name')), 'name on the first row');
  assert.ok(first.children.some((c) => c.classList.contains('gs-more')), 'menu button on the first row');
  assert.equal(descendants(first).some((c) => c.classList?.contains('ppl-act')), false, 'no activity on the first row');
  assert.ok(second.children.some((c) => c.classList.contains('ppl-act')), 'activity on the second row');
});

test('a hibernated agent shows no activity line', () => {
  const chip = pplChip({ ...agent, hibernated: true, session_id: 8 }, null, () => {}, false, false, null);
  assert.equal(descendants(chip).some((c) => c.classList?.contains('ppl-act')), false);
});

after(() => restore());
