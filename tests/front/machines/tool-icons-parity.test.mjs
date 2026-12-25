// Every connectable tool must have its own icon across all rendering surfaces, derived from
// web/js/machines/tool-icons.js (#920).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { TOOLS, ICONS } = await import(STATIC + 'js/core/tools.js');
const { DRAWN_ICONS } = await import(STATIC + 'js/network/network-icons.js');
const { toolOf } = await import(STATIC + 'js/network/network-pure.js');
const { TOOL_STROKES } = await import(STATIC + 'js/participants/participants-gauge.js');
const { DRAWINGS } = await import(STATIC + 'js/machines/tool-icons.js');

test('every connectable tool has a drawing of its own in the three places', () => {
  const connectable = Object.entries(TOOLS).filter(([, f]) => f.provider);
  assert.ok(connectable.length >= 9, 'the connectable tools are all in the sheet');
  for (const [id, f] of connectable) {
    assert.ok(f.icon, `${id} has an icon`);
    assert.notEqual(f.icon, 'autre', `${id} falls back to the neutral icon`);
    assert.ok(Object.hasOwn(ICONS, f.icon), `${id}: ${f.icon} is not in ICONS`);
    assert.ok(DRAWN_ICONS.includes(f.icon), `${id}: ${f.icon} is not drawn in the Network view`);
    assert.ok(Object.hasOwn(TOOL_STROKES, f.icon), `${id}: ${f.icon} is not drawn beside a participant`);
    assert.ok(Object.hasOwn(DRAWINGS, id), `${id} has no mark on the Subscriptions screen`);
  }
});

test('OpenCode, Mistral Vibe and Grok draw their own icon (#920)', () => {
  assert.deepEqual([toolOf('opencode'), toolOf('vibe'), toolOf('grok')], ['opencode', 'vibe', 'grok']);
  assert.deepEqual([TOOLS.opencode.icon, TOOLS.vibe.icon, TOOLS.grok.icon],
    ['opencode', 'vibe', 'grok']);
});
