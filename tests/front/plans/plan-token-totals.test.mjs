// The ribbon totals route (GET /api/v3/ui/quotas/token-history) must give
// the same per-provider hourly figures as the former week of activity
// sessions. This file keeps the former aggregation as an oracle, simulates
// the server SQL grouping (input + output per tool and hour, window
// [start, until), zero hours dropped), and compares the two paths.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { TOOLS as SHEETS } from '../../../web/js/core/tools.js';
import { tokensByProviderFromTotals } from '../../../web/js/plans/plan-metering.js';

const START = Date.parse('2026-12-14T10:30:00Z');
const STEP_MS = 60 * 60 * 1000;
const atMin = (minFromStart) => new Date(START + minFromStart * 60000).toISOString();
const atHour = (h) => atMin(h * 60);

// Former tokensByProvider over activity/history sessions, kept as oracle.
function ancienTokensByProvider(hist, n) {
  const out = new Map();
  if (!hist || !Array.isArray(hist.sessions) || !(n > 0)) return out;
  const t0 = Date.parse(hist.start);
  const stepMs = (hist.step_min || 60) * 60 * 1000;
  if (Number.isNaN(t0)) return out;
  for (const s of hist.sessions) {
    const f = Object.hasOwn(SHEETS, s.tool) ? SHEETS[s.tool].provider : undefined;
    if (!f) continue;
    const series = out.get(f) || new Array(n).fill(0);
    for (const t of s.slices || []) {
      const dt = Date.parse(t.start);
      if (Number.isNaN(dt)) continue;
      const i = Math.floor((dt - t0) / stepMs);
      if (i >= 0 && i < n) series[i] += (t.input || 0) + (t.output || 0);
    }
    out.set(f, series);
  }
  return out;
}

// Simulated server grouping over the same slices (minute == slice start).
function serverTotalsFromSessions(hist, n) {
  const t0 = Date.parse(hist.start);
  const stepMs = (hist.step_min || 60) * 60 * 1000;
  const byTool = new Map();
  for (const s of hist.sessions) {
    for (const t of s.slices || []) {
      const dt = Date.parse(t.start);
      if (Number.isNaN(dt)) continue;
      const i = Math.floor((dt - t0) / stepMs);
      if (i < 0 || i >= n) continue; // window [start, start + n*step)
      const tokens = (t.input || 0) + (t.output || 0);
      const points = byTool.get(s.tool) || new Map();
      points.set(i, (points.get(i) || 0) + tokens);
      byTool.set(s.tool, points);
    }
  }
  const tools = [];
  for (const tool of [...byTool.keys()].sort()) {
    const points = [...byTool.get(tool).entries()]
      .filter(([, tokens]) => tokens > 0)
      .sort((a, b) => a[0] - b[0])
      .map(([hour, tokens]) => [hour, tokens]);
    if (points.length) tools.push({ tool, points });
  }
  return { start: hist.start, step_min: hist.step_min || 60, tools };
}

function normalized(map, n) {
  const out = {};
  for (const [provider, series] of map) out[provider] = series;
  return out;
}

// Absent provider == all-zero series: compare over the union of providers.
function assertSameTotals(label, hist, n) {
  const avant = ancienTokensByProvider(hist, n);
  const apres = tokensByProviderFromTotals(serverTotalsFromSessions(hist, n), n);
  const zeros = new Array(n).fill(0);
  for (const provider of new Set([...avant.keys(), ...apres.keys()])) {
    assert.deepEqual(apres.get(provider) || zeros, avant.get(provider) || zeros,
      `${label}: provider ${provider}`);
  }
  for (const [provider, series] of apres) {
    assert.deepEqual(series, avant.get(provider), `${label}: exact series ${provider}`);
  }
}

test('new totals match the former per-session aggregation', () => {
  const hist = {
    start: atHour(0), step_min: 60,
    sessions: [
      { id: 1, tool: 'claude-code', slices: [
        { start: atHour(0), input: 100, output: 50 },
        { start: atMin(150), input: 10 },
        { start: 'pas-une-date', input: 777, output: 777 },
      ] },
      { id: 2, tool: 'claude-code', slices: [
        { start: atMin(119), output: 20 },
        { start: atHour(3), input: 5, output: 5 },
      ] },
      { id: 3, tool: 'zcode', slices: [
        { start: atHour(1), input: 700, output: 300 },
        { start: atHour(0), input: 1, output: 1 },
      ] },
      { id: 4, tool: 'gemini', slices: [
        { start: atHour(2), input: 0, output: 0 },
      ] },
      { id: 5, tool: 'mystery-tool', slices: [
        { start: atHour(0), input: 999, output: 999 },
      ] },
      { id: 6, tool: 'cursor', slices: [
        { start: atHour(0), input: 42, output: 42 },
      ] },
    ],
  };
  assertSameTotals('mixed tools, unknown tool, empty hours', hist, 4);
  const apres = tokensByProviderFromTotals(serverTotalsFromSessions(hist, 4), 4);
  assert.deepEqual(apres.get('anthropic'), [150, 20, 10, 10]);
  assert.deepEqual(apres.get('zai'), [2, 1000, 0, 0]);
  assert.equal(apres.has('google'), false); // zero-only tool: absent means zero
});

test('period edges: first minute in, minute at the end out', () => {
  const hist = {
    start: atHour(0), step_min: 60,
    sessions: [
      { id: 1, tool: 'codex', slices: [
        { start: atMin(-60), input: 100, output: 0 },
        { start: atMin(0), input: 1, output: 0 },
        { start: atMin(239), input: 2, output: 0 },
        { start: atHour(4), input: 100, output: 0 },
        { start: atHour(9), input: 100, output: 0 },
      ] },
    ],
  };
  assertSameTotals('edges of a 4-hour window', hist, 4);
  assert.deepEqual(tokensByProviderFromTotals(serverTotalsFromSessions(hist, 4), 4).get('openai'),
    [1, 0, 0, 2]);
});

test('the totals size does not grow with the number of sessions', () => {
  const unSession = {
    start: atHour(0), step_min: 60,
    sessions: [{ id: 1, tool: 'claude-code', slices: [{ start: atHour(0), input: 600, output: 400 }] }],
  };
  const milleSessions = {
    start: atHour(0), step_min: 60,
    sessions: Array.from({ length: 1000 }, (_, k) => ({
      id: k + 1, tool: 'claude-code',
      slices: [{ start: atHour(0), input: 1, output: 0 }],
    })),
  };
  assert.deepEqual(serverTotalsFromSessions(milleSessions, 168), serverTotalsFromSessions(unSession, 168));
  assert.equal(JSON.stringify(serverTotalsFromSessions(milleSessions, 168)).length < 50_000, true);
});

test('a full heavy week of totals stays under 50 KB', () => {
  const tools = ['claude-code', 'codex', 'zcode', 'gemini', 'cursor-agent', 'opencode']
    .map((tool) => ({
      tool,
      points: Array.from({ length: 168 }, (_, h) => [h, 123_456_789 - h]),
    }));
  const body = JSON.stringify({ now: atHour(0), start: atHour(0), step_min: 60, tools });
  assert.equal(body.length < 50_000, true, `took ${body.length} bytes`);
  assert.equal(normalized(tokensByProviderFromTotals({ tools }, 168), 168).anthropic.length, 168);
});

test('malformed points are skipped, duplicates add up', () => {
  const totals = { tools: [{ tool: 'zcode', points: [
    [0, 10], [0, 5], [-1, 100], [1.5, 100], [2, Number.NaN], [3, 'x'], 'junk', null, [99, 100],
  ] }] };
  assert.deepEqual(tokensByProviderFromTotals(totals, 4).get('zai'), [15, 0, 0, 0]);
  assert.equal(tokensByProviderFromTotals({ tools: null }, 4).size, 0);
  assert.equal(tokensByProviderFromTotals(undefined, 4).size, 0);
  assert.equal(tokensByProviderFromTotals({ tools: [{ tool: 'zcode' }] }, 4).get('zai').length, 4);
});
