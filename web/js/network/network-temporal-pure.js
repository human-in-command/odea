// @ts-check

const HOUR_MS = 3600000;
const MINUTE_MS = 60000;

export const WINDOW_HOURS = Object.freeze([6, 24, 168]);
const STEP_MINUTES = /** @type {Record<number, number>} */ ({ 6: 5, 24: 10, 168: 60 });
export const MESSAGE_SECONDS = 30;
export const ALONE_MS = 3 * HOUR_MS;
const IDLE_SHARE = 0.01;
const LATELY_MS = HOUR_MS;

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} OverviewSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiHistoryLife} HistoryLife */
/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityHistorySessionJSON} ActivitySession */

/**
 * @typedef {{ startMs: number, endMs: number, nowMs: number, stepMs: number, count: number }} Axis endMs closes the step that holds now
 * @typedef {{ id: number, atMs: number, thread: number, author: string | null, human: boolean, readers: string[] }} Message
 * @typedef {object} Facts
 * @property {OverviewSession[]} sessions
 * @property {ActivitySession[]} activity
 * @property {number} activityStepMs
 * @property {Message[]} messages in time order
 * @property {Map<string, HistoryLife>} lives by session code
 * @property {number} coveredFromMs the messages are known from this instant on, Infinity while none is
 * @typedef {{ atMs: number, code: string }} Handoff
 * @typedef {object} Project
 * @property {string} key the repository, empty for the sessions without one
 * @property {number} slot
 * @property {string | null} hex
 * @property {Float64Array} value the mean number of sessions at work in each step, messages included
 * @property {number} total
 * @property {number} messages
 * @property {number} sessions
 * @property {number[]} humanSteps the steps where a human wrote to it
 * @property {Handoff[]} handoffs
 * @property {boolean} active
 * @typedef {{ step: number, atMs: number, count: number, projects: string[] }} Pulse the human messages of a step
 * @typedef {{ thread: number, from: string, to: string, atMs: number, count: number }} Bridge
 * @typedef {{ startMs: number, endMs: number, messages: number }} Alone
 * @typedef {{ messages: number, human: number, handoffs: number, threads: number, unplaced: number }} Totals
 * @typedef {{ axis: Axis, projects: Project[], pulses: Pulse[], bridges: Bridge[], alone: Alone[], totals: Totals }} Score
 * @typedef {{ startMs: number, endMs: number }} Span
 * @typedef {object} Lineage a session and those it took over from
 * @property {string} id the code of the last session of the lineage
 * @property {number} sessionId
 * @property {string} label
 * @property {string | null} parent the lineage that launched it, when it is drawn
 * @property {number} depth
 * @property {Span[]} spans when one of its sessions was running, up to now for a live one
 * @property {Float64Array} value
 * @property {number[]} humanAt
 * @property {Handoff[]} handoffs
 * @typedef {{ thread: number, from: string, to: string, count: number }} Exchange
 */

/**
 * @param {number} hours one of WINDOW_HOURS
 * @param {number} nowMs
 * @returns {Axis}
 */
export function axisOf(hours, nowMs) {
  const stepMs = (STEP_MINUTES[hours] || 10) * MINUTE_MS;
  const count = Math.round((hours * HOUR_MS) / stepMs);
  const endMs = Math.ceil((nowMs + 1) / stepMs) * stepMs;
  return { startMs: endMs - count * stepMs, endMs, nowMs, stepMs, count };
}

/**
 * @param {Axis} axis
 * @param {number} atMs
 * @returns {number} the step that holds the instant, -1 outside the period
 */
export function stepAt(axis, atMs) {
  if (!(atMs >= axis.startMs && atMs < axis.endMs)) return -1;
  return Math.floor((atMs - axis.startMs) / axis.stepMs);
}

/**
 * @param {string | null | undefined} text
 * @returns {number | null}
 */
function timeOf(text) {
  const t = text ? Date.parse(text) : NaN;
  return Number.isFinite(t) ? t : null;
}

/**
 * @param {OverviewSession[]} sessions
 * @returns {{ heads: Map<string, OverviewSession>, headOf: Map<string, string> }} the last sessions, and that of every known code
 */
export function lineageIndex(sessions) {
  /** @type {Map<string, OverviewSession>} */
  const heads = new Map();
  /** @type {Map<string, string>} */
  const headOf = new Map();
  const mine = sessions.filter((s) => s.is_mine !== false);
  for (const s of mine) {
    for (const code of s.handoff_codes || []) if (!headOf.has(code)) headOf.set(code, s.code);
  }
  for (const s of mine) {
    if (headOf.has(s.code) || heads.has(s.code)) continue;
    heads.set(s.code, s);
  }
  for (const code of heads.keys()) headOf.set(code, code);
  for (const code of headOf.keys()) {
    let head = headOf.get(code) || '';
    for (let hops = 0; !heads.has(head) && headOf.has(head) && hops < mine.length; hops += 1) head = headOf.get(head) || '';
    headOf.set(code, head);
  }
  return { heads, headOf };
}

/**
 * @param {Float64Array} into
 * @param {Axis} axis
 * @param {ActivitySession} session
 * @param {number} sliceMs
 */
function addWork(into, axis, session, sliceMs) {
  for (const slice of session.slices || []) {
    const start = timeOf(slice.start);
    if (start === null || !(slice.working_seconds > 0)) continue;
    const end = Math.max(start + 1, Math.min(start + sliceMs, axis.nowMs));
    const first = Math.max(0, Math.floor((start - axis.startMs) / axis.stepMs));
    for (let i = first; i < axis.count; i += 1) {
      const from = axis.startMs + i * axis.stepMs;
      if (from >= end) break;
      const shared = Math.min(end, from + axis.stepMs) - Math.max(start, from);
      if (shared > 0) into[i] += slice.working_seconds * (shared / (end - start));
    }
  }
}

/**
 * @param {Float64Array} seconds turned in place into a mean number of sessions; the running step counts its elapsed part
 * @param {Axis} axis
 */
function toMean(seconds, axis) {
  const step = axis.stepMs / 1000, last = axis.count - 1;
  const elapsed = (axis.nowMs - (axis.startMs + last * axis.stepMs)) / 1000;
  for (let i = 0; i <= last; i += 1) seconds[i] /= i === last ? Math.max(step / 3, Math.min(step, elapsed)) : step;
}

/**
 * @param {Map<string, HistoryLife>} lives
 * @param {Axis} axis
 * @returns {Handoff[]} the handoffs of the period, by time, each at the start of the successor
 */
function handoffsOf(lives, axis) {
  /** @type {Handoff[]} */
  const out = [];
  for (const life of lives.values()) {
    if (!life.successor_code || life.succession !== 'handoff') continue;
    const at = timeOf(lives.get(life.successor_code)?.started_at) ?? timeOf(life.ended_at);
    if (at !== null && stepAt(axis, at) >= 0) out.push({ atMs: at, code: life.session_code });
  }
  return out.sort((a, b) => a.atMs - b.atMs);
}

/**
 * @param {Facts} facts
 * @param {Axis} axis
 * @returns {Score} the period as every temporal view reads it: instants and values, no place on screen
 */
export function scoreOf(facts, axis) {
  const { heads, headOf } = lineageIndex(facts.sessions);
  /** @type {Map<string, Project>} */
  const projects = new Map();
  for (const s of heads.values()) {
    const key = s.repo || '';
    let p = projects.get(key);
    if (!p) {
      p = { key, slot: s.color_slot, hex: s.color_hex, value: new Float64Array(axis.count), total: 0, messages: 0,
        sessions: 0, humanSteps: [], handoffs: [], active: false };
      projects.set(key, p);
    }
  }
  /** @param {string | null | undefined} code */
  const projectOf = (code) => {
    const head = code ? heads.get(headOf.get(code) || '') : undefined;
    return head ? projects.get(head.repo || '') : undefined;
  };

  const present = new Set();
  let unplaced = 0;
  for (const s of facts.activity) {
    const p = projectOf(s.code);
    const worked = (s.slices || []).some((x) => x.working_seconds > 0 && (timeOf(x.start) ?? 0) + facts.activityStepMs > axis.startMs);
    if (!worked) continue;
    if (!p) { unplaced += 1; continue; }
    present.add(headOf.get(s.code));
    addWork(p.value, axis, s, facts.activityStepMs);
  }

  const messages = facts.messages.filter((m) => stepAt(axis, m.atMs) >= 0);
  for (const m of messages) {
    const p = m.human ? undefined : projectOf(m.author);
    if (!p) continue;
    p.messages += 1;
    p.value[stepAt(axis, m.atMs)] += MESSAGE_SECONDS;
    present.add(headOf.get(m.author || ''));
  }
  for (const h of handoffsOf(facts.lives, axis)) {
    const p = projectOf(h.code);
    if (p) { p.handoffs.push(h); present.add(headOf.get(h.code)); }
  }
  for (const code of present) {
    const p = projectOf(code);
    if (p) p.sessions += 1;
  }

  const pulses = pulsesOf(messages, axis, (code) => projectOf(code)?.key);
  for (const pulse of pulses) for (const key of pulse.projects) projects.get(key)?.humanSteps.push(pulse.step);
  const list = [...projects.values()];
  for (const p of list) { toMean(p.value, axis); p.total = p.value.reduce((a, b) => a + b, 0); }
  markActive(list, axis);
  list.sort((a, b) => b.total - a.total || a.key.localeCompare(b.key));
  const bridges = bridgesOf(messages, (code) => projectOf(code)?.key);
  return { axis, projects: list, pulses, bridges, alone: aloneOf(messages, facts.coveredFromMs, axis),
    totals: { messages: messages.length, human: messages.filter((m) => m.human).length,
      handoffs: list.reduce((n, p) => n + p.handoffs.length, 0), threads: new Set(bridges.map((b) => b.thread)).size, unplaced } };
}

/**
 * @param {Project[]} projects active with a visible share of the period, or work in the last hour
 * @param {Axis} axis
 */
function markActive(projects, axis) {
  const sum = projects.reduce((n, p) => n + p.total, 0);
  const lately = Math.max(1, Math.round(LATELY_MS / axis.stepMs));
  for (const p of projects) {
    p.active = p.total > 0 && (p.total >= sum * IDLE_SHARE || p.value.subarray(-lately).some((v) => v > 0));
  }
}

/**
 * @param {Message[]} messages
 * @param {Axis} axis
 * @param {(code: string) => string | undefined} projectOf
 * @returns {Pulse[]}
 */
function pulsesOf(messages, axis, projectOf) {
  /** @type {Map<number, { count: number, projects: Set<string> }>} */
  const byStep = new Map();
  for (const m of messages) {
    if (!m.human) continue;
    const step = stepAt(axis, m.atMs);
    const pulse = byStep.get(step) || { count: 0, projects: new Set() };
    pulse.count += 1;
    for (const code of m.readers) {
      const key = projectOf(code);
      if (key !== undefined) pulse.projects.add(key);
    }
    byStep.set(step, pulse);
  }
  return [...byStep].sort((a, b) => a[0] - b[0]).map(([step, p]) => ({ step, count: p.count, projects: [...p.projects],
    atMs: axis.startMs + (step + 0.5) * axis.stepMs }));
}

/**
 * @param {Message[]} messages
 * @param {(code: string) => string | undefined} projectOf
 * @returns {Bridge[]} the threads between two projects, the busiest first, each at its last crossing
 */
function bridgesOf(messages, projectOf) {
  /** @type {Map<string, Bridge>} */
  const out = new Map();
  for (const m of messages) {
    const from = m.human || !m.author ? undefined : projectOf(m.author);
    if (from === undefined) continue;
    const reached = new Set(m.readers.map(projectOf));
    for (const to of reached) {
      if (to === undefined || to === from) continue;
      const id = JSON.stringify([m.thread, ...[from, to].sort()]);
      out.set(id, { thread: m.thread, from, to, atMs: m.atMs, count: (out.get(id)?.count || 0) + 1 });
    }
  }
  return [...out.values()].sort((a, b) => b.count - a.count || b.atMs - a.atMs);
}

/**
 * @param {Message[]} messages the messages of the period, in time order
 * @param {number} coveredFromMs
 * @param {Axis} axis
 * @returns {Alone[]} the stretches where agents wrote and no human did; nothing is said of what was not read
 */
function aloneOf(messages, coveredFromMs, axis) {
  /** @type {Alone[]} */
  const out = [];
  let from = Math.max(axis.startMs, coveredFromMs), count = 0;
  /** @param {number} to */
  const close = (to) => {
    if (count > 0 && to - from >= ALONE_MS) out.push({ startMs: from, endMs: to, messages: count });
  };
  for (const m of messages) {
    if (m.atMs < from) continue;
    if (!m.human) { count += 1; continue; }
    close(m.atMs);
    from = m.atMs;
    count = 0;
  }
  close(axis.nowMs);
  return out;
}

/**
 * @param {OverviewSession} head
 * @param {Map<string, HistoryLife>} lives
 * @param {Axis} axis
 * @returns {Span[]} when the sessions of the lineage were running, in the period
 */
function spansOf(head, lives, axis) {
  /** @type {Span[]} */
  const out = [];
  for (const code of [...(head.handoff_codes || []), head.code]) {
    const life = lives.get(code), own = code === head.code;
    const start = timeOf(life ? life.started_at : own ? head.started_at : null);
    if (start === null) continue;
    const end = timeOf(life?.ended_at) ?? (own ? timeOf(head.ended_at) ?? (head.hibernated ? timeOf(head.hibernated_at) : null) : null);
    const span = { startMs: Math.max(start, axis.startMs), endMs: Math.min(end ?? axis.nowMs, axis.nowMs) };
    if (span.endMs > span.startMs) out.push(span);
  }
  return out.sort((a, b) => a.startMs - b.startMs);
}

/**
 * @param {Facts} facts
 * @param {Axis} axis
 * @param {string} project the repository looked at
 * @returns {{ rows: Lineage[], still: number }} its lineages, a launched one under its launcher, and the count of those without activity
 */
export function lineagesOf(facts, axis, project) {
  const { heads, headOf } = lineageIndex(facts.sessions);
  /** @type {Map<string, Lineage>} */
  const rows = new Map();
  for (const s of heads.values()) {
    if ((s.repo || '') !== project) continue;
    rows.set(s.code, { id: s.code, sessionId: s.session_id, label: s.role || s.name || s.code, parent: null, depth: 0,
      spans: spansOf(s, facts.lives, axis), value: new Float64Array(axis.count), humanAt: [], handoffs: [] });
  }
  /** @param {string | null} code */
  const rowOf = (code) => (code ? rows.get(headOf.get(code) || '') : undefined);
  const moved = new Set();
  for (const s of facts.activity) {
    const row = rowOf(s.code);
    if (!row) continue;
    addWork(row.value, axis, s, facts.activityStepMs);
    if (row.value.some((v) => v > 0)) moved.add(row.id);
  }
  for (const m of facts.messages) {
    const step = stepAt(axis, m.atMs);
    if (step < 0) continue;
    if (m.human) {
      for (const id of new Set(m.readers.map((c) => rowOf(c)?.id))) {
        if (id === undefined) continue;
        rows.get(id)?.humanAt.push(m.atMs);
        moved.add(id);
      }
      continue;
    }
    const row = rowOf(m.author);
    if (row) { row.value[step] += MESSAGE_SECONDS; moved.add(row.id); }
  }
  for (const h of handoffsOf(facts.lives, axis)) {
    const row = rowOf(h.code);
    if (row) { row.handoffs.push(h); moved.add(row.id); }
  }
  for (const row of rows.values()) toMean(row.value, axis);
  const launcherOf = (/** @type {Lineage} */ row) => {
    const parent = rowOf(heads.get(row.id)?.launcher_code || null);
    return parent && parent !== row ? parent : null;
  };
  return { rows: treeOf([...rows.values()].filter((r) => moved.has(r.id)), launcherOf), still: rows.size - moved.size };
}

/**
 * @param {Lineage[]} shown
 * @param {(row: Lineage) => Lineage | null} launcherOf
 * @returns {Lineage[]} the lineages from launcher to launched, the oldest first at each level
 */
function treeOf(shown, launcherOf) {
  const drawn = new Set(shown);
  /** @type {Map<Lineage | null, Lineage[]>} */
  const children = new Map();
  for (const row of shown) {
    const seen = new Set([row]);
    let parent = launcherOf(row);
    while (parent && !drawn.has(parent) && !seen.has(parent)) { seen.add(parent); parent = launcherOf(parent); }
    const kept = parent && drawn.has(parent) ? parent : null;
    row.parent = kept ? kept.id : null;
    children.set(kept, [...(children.get(kept) || []), row]);
  }
  /** @type {Lineage[]} */
  const out = [];
  const placed = new Set();
  const byStart = (/** @type {Lineage} */ a, /** @type {Lineage} */ b) =>
    (a.spans[0]?.startMs ?? Infinity) - (b.spans[0]?.startMs ?? Infinity) || a.label.localeCompare(b.label);
  /** @param {Lineage} row @param {number} depth */
  const place = (row, depth) => {
    if (placed.has(row)) return;
    placed.add(row);
    row.depth = depth;
    out.push(row);
    for (const child of (children.get(row) || []).sort(byStart)) place(child, depth + 1);
  };
  for (const row of (children.get(null) || []).sort(byStart)) place(row, 0);
  for (const row of shown) if (!placed.has(row)) { row.parent = null; place(row, 0); }
  return out;
}

/**
 * @param {Message[]} messages in time order
 * @param {number} atMs
 * @returns {number} the place of the first message at or after the instant
 */
export function firstFrom(messages, atMs) {
  let lo = 0, hi = messages.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (messages[mid].atMs < atMs) lo = mid + 1; else hi = mid;
  }
  return lo;
}

/**
 * @param {Message[]} messages in time order
 * @param {Axis} axis
 * @param {number} atMs
 * @param {Map<string, string>} headOf the last session of the lineage of a code
 * @param {Set<string>} shown the lineages drawn
 * @returns {Exchange[]} who wrote to whom in the step of the instant, the busiest first
 */
export function exchangesAt(messages, axis, atMs, headOf, shown) {
  const step = stepAt(axis, atMs);
  if (step < 0) return [];
  const from = axis.startMs + step * axis.stepMs;
  /** @type {Map<string, Exchange>} */
  const out = new Map();
  for (let i = firstFrom(messages, from); i < messages.length && messages[i].atMs < from + axis.stepMs; i += 1) {
    const m = messages[i], author = m.author ? headOf.get(m.author) : undefined;
    if (m.human || !author || !shown.has(author)) continue;
    for (const reader of new Set(m.readers.map((c) => headOf.get(c)))) {
      if (!reader || reader === author || !shown.has(reader)) continue;
      const id = JSON.stringify([m.thread, ...[author, reader].sort()]);
      const known = out.get(id);
      if (known) known.count += 1;
      else out.set(id, { thread: m.thread, from: author, to: reader, count: 1 });
    }
  }
  return [...out.values()].sort((a, b) => b.count - a.count);
}
