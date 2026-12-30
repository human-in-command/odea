
import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';

import { modelName, accountFilling, trendText, trendPaths, handoffLines, launchLines,
         LIST_MAX, PROJECT_KINDS, levelsPanelPath, nextProjectKind } from '../../../web/js/plans/levels-panel-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const NAMES = new Map([['anthropic', 'Claude'], ['google', 'Google']]);

const VIEW = {
  levels: [
    { rank: 10, reason: 'best_quota', chosen: { model: 'glm-5.3', effort: '', provider: 'zai', rank: 10 }, candidates: [] },
    { rank: 30, reason: 'best_quota', chosen: { model: 'claude-opus-5-5', effort: 'medium', provider: 'anthropic', rank: 30 }, candidates: [] },
    { rank: 40, reason: 'fallback', chosen: { model: 'claude-opus-5-5', effort: 'medium', provider: 'anthropic', rank: 30 },
      candidates: [
        { model: 'gemini-4-neon-xhigh', effort: '', provider: 'google', reason: 'suspended', filling: 12 },
        { model: 'claude-opus-5-5', effort: 'high', provider: 'anthropic', reason: 'out_of_catalog', filling: 3 },
      ] },
    { rank: 50, reason: 'best_quota', chosen: { model: 'claude-fable-5-2', effort: '', provider: 'anthropic', rank: 50 }, candidates: [] },
  ],
  accounts: [
    { provider: 'zai', label: 'GLM Coding Plan', order: 1, state: 'active', filling: 0, trend_24h: 0, used: 21.6, resets_at: '2026-01-04T00:00:00Z', history: [0, 1, 0] },
    { provider: 'anthropic', label: 'Claude Max', order: 2, state: 'active', filling: 22.4, trend_24h: 3.8, used: 88, resets_at: '2026-01-01T07:00:00Z', history: [23, null, 18, 22] },
    { provider: 'google', label: 'Google (x)', order: null, state: 'suspended', filling: 78, trend_24h: -32, used: 75, resets_at: null, history: [] },
  ],
  sessions: [
    { id: 1, code: 'aaaaa', name: 'Builder', model: 'claude-opus-5-5', effort: 'medium', level: 'advanced' },
    { id: 2, code: 'bbbbb', name: '', model: 'claude-opus-5-5', effort: 'high', level: 'expert' },
    { id: 3, code: 'ccccc', name: 'Idle one', model: 'claude-opus-5-5', effort: 'medium', level: 'advanced' },
  ],
  handoffs: [
    { id: 9, at: '2026-01-01T00:00:00Z', name: 'Lead', trigger: 'auto', thread_id: 7, session_id: 4,
      from: { model: 'gemini-4-neon-high', effort: 'high' }, to: { model: 'claude-opus-5-5', effort: 'medium' } },
    { id: 8, at: '2026-01-01T00:00:00Z', name: 'Other', trigger: 'manual', thread_id: null, session_id: 4,
      from: { model: '', effort: '' }, to: { model: 'glm-5.3', effort: '' } },
  ],
  launches: [
    { id: 5, at: '2026-01-01T00:00:00Z', name: 'Audit', level: 'expert', fallback: true, model: 'claude-opus-5-5', effort: 'medium', thread_id: 12 },
    { id: 4, at: '2026-01-01T00:00:00Z', name: 'Build', level: 'advanced', fallback: false, model: 'claude-opus-5-5', effort: 'medium', thread_id: 13 },
    { id: 3, at: '2026-01-01T00:00:00Z', name: 'Fixed', level: '', fallback: false, model: 'claude-opus-5-5', effort: 'high', thread_id: null, session_id: null },
  ],
};

beforeEach(() => setAppLanguage('en'));

afterEach(() => setAppLanguage('fr'));

test('a model is named with its effort, given apart or in its identifier', () => {
  assert.equal(modelName('claude-opus-5-5', 'high'), 'Opus 5.5 · high');
  assert.equal(modelName('claude-opus-5-5-high', ''), 'Opus 5.5 · high');
  assert.equal(modelName('claude-opus-5-5-high', 'high'), 'Opus 5.5 · high');
  assert.equal(modelName('gemini-4-neon-xhigh', null), 'Neon 4 · xhigh');
  assert.equal(modelName('account:plan/GLM-5.3', ''), 'GLM 5.3');
  assert.equal(modelName('glm-5.3', ''), 'GLM 5.3');
  assert.equal(modelName('claude-sonnet-5-5', undefined), 'Sonnet 5.5');
  assert.equal(modelName('', 'high'), '');
});



test('how full a subscription is', () => {
  assert.deepEqual(accountFilling(VIEW, 'anthropic'), { filling: 22, trend: '↗ +4', history: [23, null, 18, 22] });
  assert.equal(accountFilling({ accounts: [{ provider: 'zai', filling: null, history: [1, 2] }] }, 'zai').filling, null);
  assert.equal(accountFilling(VIEW, 'google'), null);
  assert.equal(accountFilling(VIEW, 'cursor'), null);
  assert.equal(accountFilling(null, 'zai'), null);

  const multi = {
    accounts: [
      { id: 10, provider: 'anthropic', filling: 20, trend_24h: 2, history: [18, 20] },
    ],
  };
  assert.deepEqual(accountFilling(multi, 10, 'anthropic'), { filling: 20, trend: '↗ +2', history: [18, 20] });
  assert.equal(accountFilling(multi, 11, 'anthropic'), null);
});

test('the trend says nothing without a reference point', () => {
  assert.equal(trendText(null), '');
  assert.equal(trendText(undefined), '');
  assert.equal(trendText(0.3), '=');
  assert.equal(trendText(-11.6), '↘ −12');
});

test('the trend line breaks at a gap, and its top is 100 or more', () => {
  const p = trendPaths([0, 100, null, 50, 50], 40, 23);
  assert.equal((p.line.match(/M/g) || []).length, 2);
  assert.ok(p.line.startsWith('M0.0 21.5L10.0 1.5'));
  assert.deepEqual(trendPaths([null, 5, null], 40, 23), { line: '', area: '' });
  assert.deepEqual(trendPaths([], 40, 23), { line: '', area: '' });
  assert.ok(trendPaths([0, 200], 40, 23).line.endsWith('40.0 1.5'));
});

test('a handoff and a launch open their thread, else their session', () => {
  const hs = handoffLines(VIEW);
  assert.deepEqual(hs.map((x) => x.href), ['/threads/7', '/sessions#s4']);
  assert.deepEqual([hs[0].how, hs[0].from, hs[0].model], ['auto', 'Neon 4 · high', 'Opus 5.5 · medium']);
  assert.equal(hs[1].how, 'requested');
  assert.equal(hs[1].from, '');
  const same = { model: 'claude-opus-5-5', effort: 'high' };
  assert.equal(handoffLines({ handoffs: [{ from: same, to: same }] })[0].from, '');

  const ls = launchLines(VIEW);
  assert.deepEqual(ls.map((x) => x.how), ['Expert, fallback', 'Advanced', 'imposed']);
  assert.deepEqual(ls.map((x) => x.warn), [true, false, false]);
  assert.deepEqual(ls.map((x) => x.href), ['/threads/12', '/threads/13', null]);
  assert.equal(ls[2].model, 'Opus 5.5 · high');
  assert.equal(launchLines({ launches: Array(20).fill(VIEW.launches[0]) }).length, LIST_MAX);
  assert.deepEqual(handoffLines(null), []);
});

test('the switch offers no project first, then the three marks the server accepts', () => {
  assert.deepEqual(PROJECT_KINDS, ['none', 'open', 'no_supervised', 'client_zdr']);
});

test('the panel path carries project_marks for a kind, and none for no project', () => {
  assert.equal(levelsPanelPath('none'), '/api/v3/ui/model-selection/panel');
  assert.equal(levelsPanelPath('open'), '/api/v3/ui/model-selection/panel?project_marks=open');
  assert.equal(levelsPanelPath('no_supervised'), '/api/v3/ui/model-selection/panel?project_marks=no_supervised');
  assert.equal(levelsPanelPath('client_zdr'), '/api/v3/ui/model-selection/panel?project_marks=client_zdr');
});

test('arrows wrap around the switch, Home and End go to its ends, other keys do nothing', () => {
  assert.equal(nextProjectKind('none', 'ArrowRight'), 'open');
  assert.equal(nextProjectKind('client_zdr', 'ArrowRight'), 'none');
  assert.equal(nextProjectKind('none', 'ArrowLeft'), 'client_zdr');
  assert.equal(nextProjectKind('open', 'ArrowDown'), 'no_supervised');
  assert.equal(nextProjectKind('open', 'ArrowUp'), 'none');
  assert.equal(nextProjectKind('no_supervised', 'Home'), 'none');
  assert.equal(nextProjectKind('none', 'End'), 'client_zdr');
  assert.equal(nextProjectKind('open', 'Enter'), null);
});
