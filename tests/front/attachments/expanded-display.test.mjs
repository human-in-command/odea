import test from 'node:test';
import assert from 'node:assert/strict';
import * as P from '../../../web/js/attachments/attachments-pure.ts';

const person = { handle: 'alice@odea', agent_type: 'human' };
const agent = { handle: 'demo-claude@host', session_code: 'abcde' };
const at = (seconds) => `2026-10-10T13:44:${String(seconds).padStart(2, '0')}Z`;

function sent(id, display, author = person) {
  const name = `${id}.png`;
  return { id, kind: 'message', author, carrier: true, display, created_at: at(id),
    content: `1 attachment: ${name} (72 KB, image/png) — \`odea piece 1 ${id}\``,
    attachment: { id, name, type: 'image/png', size: 74000 } };
}
const said = (id) => ({ id, kind: 'message', author: person, content: 'Look', created_at: at(id) });
const reload = (items) => P.groupHumanCarriers(JSON.parse(JSON.stringify(items)));
const expandedIds = (m) => P.messageFiles(m).filter((f) => P.isExpandedFile(m, f)).map((f) => f.id);

test('a file sent expanded alone is not folded into the small line', () => {
  const [only] = reload([sent(1, 'large')]);
  assert.equal(P.isStandaloneCarrier(only), false);
  assert.deepEqual(expandedIds(only), [1]);
});

test('a file sent expanded with a text stays expanded after the merge', () => {
  const items = reload([sent(1, 'large'), said(2)]);
  assert.equal(items.length, 1);
  assert.deepEqual(expandedIds(items[0]), [1]);
});

test('several files sent expanded are each expanded', () => {
  const items = reload([sent(1, 'large'), sent(2, 'large'), said(3)]);
  assert.deepEqual(expandedIds(items[0]), [1, 2]);
  for (const m of reload([sent(1, 'large'), sent(2, 'large')])) assert.equal(P.isStandaloneCarrier(m), false);
});

test('only the files sent expanded are expanded in a merged message', () => {
  const items = reload([sent(1, 'inline'), sent(2, 'large'), said(3)]);
  assert.deepEqual(expandedIds(items[0]), [2]);
});

test('inline files and files from agents do not change', () => {
  const inline = sent(1, 'inline');
  const fromAgent = sent(1, 'large', agent);
  assert.equal(P.isStandaloneCarrier(inline), true);
  assert.equal(P.isStandaloneCarrier(fromAgent), true);
  assert.deepEqual(expandedIds(fromAgent), []);
  assert.deepEqual(expandedIds(reload([inline, said(2)])[0]), []);
});
