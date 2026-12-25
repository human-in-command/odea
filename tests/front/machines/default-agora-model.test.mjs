// Default model rule (#1039): "Launch" opens on agora_model; "Tool default" resolves to the catalog default so the proposed model is launched.

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

const CURSOR = [
  { id: 'auto', label: 'Auto', default: true },
  { id: 'gpt-6', label: 'GPT-6' },
  ...Array.from({ length: 20 }, (_, i) => ({ id: `m-${i}`, label: `Modèle ${i}` })),
  { id: 'claude-sonnet-5-5-high', label: 'Claude Sonnet 5.5 High' },
];
const ZCODE = [
  { id: 'account:zai-individual-coding-plan/GLM-5.3', label: null, default: false },
  { id: 'account:zai-individual-coding-plan/GLM-5.3-Flash', label: null, default: false },
];
const OFFRE_CURSOR = { machine: 'host', tool: 'cursor-agent', models: CURSOR,
  agora_model: 'claude-sonnet-5-5-high' };
const OFFRE_ZCODE = { machine: 'host', tool: 'zcode', models: ZCODE,
  agora_model: 'account:zai-individual-coding-plan/GLM-5.3-Flash' };

test('initial model is Odea default if present in catalog', () => {
  assert.equal(P.initialModel(OFFRE_CURSOR), 'claude-sonnet-5-5-high');
  assert.equal(P.initialModel(OFFRE_ZCODE), 'account:zai-individual-coding-plan/GLM-5.3-Flash');
  assert.equal(P.initialModel({ ...OFFRE_CURSOR, agora_model: 'parti' }), '');
  assert.equal(P.initialModel({ ...OFFRE_CURSOR, agora_model: null }), '');
  assert.equal(P.initialModel({ models: CURSOR }), '');
  assert.equal(P.initialModel(null), '');
});

test('button names the preselected model readably', () => {
  const a = OFFRE_CURSOR.agora_model;
  assert.equal(P.chosenModelLabel(CURSOR, a, a), 'Claude Sonnet 5.5 High · défaut Odea');
  const z = OFFRE_ZCODE.agora_model;
  assert.equal(P.chosenModelLabel(ZCODE, z, z), 'GLM-5.3-Flash · défaut Odea');
  assert.equal(P.chosenModelLabel(CURSOR, '', a), 'Défaut de l’outil · Auto');
  assert.equal(P.chosenModelLabel(CURSOR, 'gpt-6', a), 'GPT-6');
});

test('launch body states the choice, and "Défaut de l’outil" explicitly', () => {
  const a = OFFRE_CURSOR.agora_model;
  assert.deepEqual(P.launchFields(a, CURSOR, a), { model: a });
  assert.deepEqual(P.launchFields('gpt-6', CURSOR, a), { model: 'gpt-6' });
  assert.deepEqual(P.launchFields('', CURSOR, a), { model: 'auto' });
  assert.deepEqual(P.launchFields('', CURSOR, null), { model: 'auto' });
  assert.deepEqual(P.launchFields('', CURSOR, 'parti'), { model: 'auto' });
  assert.deepEqual(P.launchFields('', CURSOR), { model: 'auto' });
});

test('on thread creation, ref-based model follows the same rule', () => {
  const a = OFFRE_CURSOR.agora_model;
  assert.equal(P.creationModel(a, CURSOR, a), a);
  assert.equal(P.creationModel('gpt-6', CURSOR, a), 'gpt-6');
  assert.equal(P.creationModel('', CURSOR, a), 'auto');
  assert.equal(P.creationModel('', CURSOR, null), 'auto');
  assert.equal(P.creationModel('parti', CURSOR, null), 'auto');
});
