
import assert from 'node:assert/strict';
import { test } from 'node:test';

const base = '../../../web/js/';
const R = await import(new URL(`${base}network/network-pure.js`, import.meta.url));
const A = await import(new URL(`${base}activity/activity-pure.js`, import.meta.url));
const G = await import(new URL(`${base}sessions/session-actions-pure.js`, import.meta.url));
const F = await import(new URL(`${base}plans/plan-metering.js`, import.meta.url));

test('scene: codex has its icon and OpenAI account', () => {
  assert.equal(R.toolOf('codex'), 'codex');
  assert.equal(R.accountOf('codex', 'gpt-6.1-sol'), 'openai');
  assert.equal(R.accountOf('codex', null), 'openai');
  // a GLM model always wins (the existing rule)
  assert.equal(R.accountOf('codex', 'glm-5.3'), 'glm');
});

test('label: "Codex"', () => {
  assert.equal(A.shortTool('codex'), 'Codex');
});

test('live effort: codex sets it at spawn, like claude-code', () => {
  assert.equal(G.noHotEffortCause('codex'),
    'l’effort d’une session codex se pose à son lancement ; la relève le reprend tel quel');
  assert.equal(G.noHotEffortCause('claude-code'),
    'l’effort d’une session claude-code se pose à son lancement ; la relève le reprend tel quel');
  assert.equal(G.noHotEffortCause('cursor-agent'), 'le niveau tient au modèle choisi au lancement');
});

test('plans: codex tokens go to provider openai', () => {
  const totals = { tools: [
    { tool: 'codex', points: [[0, 42]] },
    { tool: 'claude-code', points: [[0, 2]] },
  ] };
  const conso = F.tokensByProviderFromTotals(totals, 2);
  assert.deepEqual(conso.get('openai'), [42, 0]);
  assert.deepEqual(conso.get('anthropic'), [2, 0]);
});
