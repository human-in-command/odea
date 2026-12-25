// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewHuman} UiHuman */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewGuest} UiGuest */

/**
 * @typedef {{ h?: number, sessions?: UiSession[] | null, threads?: UiThread[] | null, humans?: UiHuman[] | null, guests?: UiGuest[] | null, counts?: { threads?: number }, reduit?: object }} LongWindow
 */
/**
 * @typedef {{ code: string, messages: number, recent: number, series: number[] | null, member?: boolean }} ThreadPar
 */
/**
 * @typedef {{ session_id: null, code: string, chain: string, role: string, name: string, agent_handle: string, agent_name: string, agent_type: string, repo: string, color_slot: number, color_hex: string | null, liaisons: never[], state: 'ended', presence: null, presence_note: null, metrics: null, model: null, warning_code: null, wake_mode: null, last_pulse_at: null, waiting_until: null, last_seen_at: null, messages: number, recent: number, threads: Array<{ thread_id: number, messages: number }>, handed_off: number, handoff_codes: string[], agrege: { n: number, codes: string[] } }} Ball
 */

/**
 * @param {{ h?: number }|null|undefined} w
 * @returns {boolean}
 */
export function longPeriod(w) {
  return !!w && (w.h === 0 || (w.h ?? 0) >= 168);
}

// Cap overlap push and disable above 8 repos or 7+ days to prevent simulation divergence.
export const REPOS_SEPARATION = { k: 2.5, ecart: 36, cap: 30, maxRepos: 8 };

/**
 * @param {number} repoCount
 * @param {number} h
 * @returns {boolean}
 */
export function separationOn(repoCount, h) {
  return repoCount <= REPOS_SEPARATION.maxRepos && !longPeriod({ h });
}

/**
 * Project overlap onto camera plane when view is given so depth-separated repos still unstack.
 * @param {Array<{ cx: number, cy: number, cz: number, r: number, nodes: Array<{ vx: number, vy: number, vz: number }> }>} groups
 * @param {number|undefined} alpha
 * @param {{ x: number, y: number, z: number }|null} [view]
 */
export function separateRepos(groups, alpha, view = null) {
  const S = REPOS_SEPARATION;
  // Preserve NaN propagation when alpha is undefined.
  const factor = /** @type {number} */ (alpha);
  /** @type {number[][]} */
  const dv = groups.map(() => [0, 0, 0]);
  for (let i = 0; i < groups.length; i++) {
    for (let j = i + 1; j < groups.length; j++) {
      const a = groups[i], b = groups[j];
      let dx = a.cx - b.cx, dy = a.cy - b.cy, dz = a.cz - b.cz;
      if (view) {
        const p = dx * view.x + dy * view.y + dz * view.z;
        dx -= p * view.x; dy -= p * view.y; dz -= p * view.z;
        if (Math.hypot(dx, dy, dz) < 1e-6) { dx = view.y || 1; dy = -view.x; dz = 0; }
      }
      const d = Math.hypot(dx, dy, dz) || 1;
      const rec = a.r + b.r + S.ecart - d;
      if (!(rec > 0)) continue;
      const f = Math.min(rec, S.cap) * S.k * factor / d;
      const notAvailable = a.nodes.length || 1, count = b.nodes.length || 1;
      const wa = (2 * count) / (notAvailable + count), wb = (2 * notAvailable) / (notAvailable + count);
      dv[i][0] += dx * f * wa; dv[i][1] += dy * f * wa; dv[i][2] += dz * f * wa;
      dv[j][0] -= dx * f * wb; dv[j][1] -= dy * f * wb; dv[j][2] -= dz * f * wb;
    }
  }
  const max = S.cap * S.k * factor;
  groups.forEach((g, i) => {
    let [x, y, z] = dv[i];
    const nrm = Math.hypot(x, y, z);
    if (!nrm) return;
    if (nrm > max) { x *= max / nrm; y *= max / nrm; z *= max / nrm; }
    for (const n of g.nodes) { n.vx += x; n.vy += y; n.vz += z; }
  });
}

export const AGGREGATION = { maxThreads: 40 };

/**
 * Collapse >=2 ended sessions per repo into one ball and cap threads on >=7d windows.
 * @param {LongWindow|null|undefined} w
 * @param {{ maxThreads?: number }} [options]
 * @returns {any}
 */
export function shrinkWindow(w, { maxThreads = AGGREGATION.maxThreads } = {}) {
  if (!w || !longPeriod(w)) return w;
  const sessions = w.sessions || [];
  const threadList = w.threads || [];
  const liveCodes = new Set(sessions.filter((s) => s.state !== 'ended' || isHibernatedSession(s)).map((s) => s.code));
  /** @type {Map<string, UiSession[]>} */
  const byRepo = new Map();
  for (const s of sessions) {
    if (s.state !== 'ended' || isHibernatedSession(s)) continue;
    const k = s.repo || '';
    const list = byRepo.get(k) ?? [];
    list.push(s);
    byRepo.set(k, list);
  }
  /** @type {Map<string, string>} */
  const toward = new Map();
  /** @type {Ball[]} */
  const balls = [];
  for (const [k, list] of byRepo) {
    if (list.length < 2) continue;
    const p = list[0];
    const brief = k ? (String(k).split('/').filter(Boolean).pop() || k) : '';
    const code = `terminees:${k || 'aucun'}`;
    const name = `${tp('net.agg_ended', { n: list.length })}${brief ? ` · ${brief}` : ''}`;
    /** @type {string[]} */
    const handoff = [];
    for (const s of list) { toward.set(s.code, code); handoff.push(s.code, ...(s.handoff_codes || [])); }
    balls.push({
      session_id: null, code, chain: code, role: name, name: name,
      agent_handle: `terminees@${k || 'aucun'}`, agent_name: tp('ss.filter_ended'), agent_type: p.agent_type,
      repo: p.repo, color_slot: p.color_slot, color_hex: p.color_hex ?? null, liaisons: [], state: 'ended',
      presence: null, presence_note: null, metrics: null, model: null, warning_code: null,
      wake_mode: null, last_pulse_at: null, waiting_until: null, last_seen_at: null,
      messages: list.reduce((a, s) => a + (s.messages || 0), 0),
      recent: list.reduce((a, s) => a + (s.recent || 0), 0),
      threads: [], handed_off: 0, handoff_codes: handoff,
      agrege: { n: list.length, codes: list.map((s) => s.code) },
    });
  }
  /** @type {Set<number>} */
  const guard = new Set(threadList.slice().sort((a, b) => (b.messages || 0) - (a.messages || 0))
    .slice(0, Math.max(0, maxThreads)).map((t) => t.id));
  for (const t of threadList) {
    if ((t.recent || 0) > 0 || (t.sessions || []).some((p) => liveCodes.has(p.code))) guard.add(t.id);
  }
  /** @type {Array<Omit<UiThread, 'sessions' | 'members'> & { sessions: ThreadPar[], members: string[] }>} */
  const threads = [];
  for (const t of threadList) {
    if (!guard.has(t.id)) continue;
    /** @type {Map<string, ThreadPar>} */
    const par = new Map();
    for (const p of t.sessions || []) {
      const c = toward.get(p.code);
      if (!c) { par.set(p.code, p); continue; }
      let q = par.get(c);
      if (!q) { q = { code: c, messages: 0, recent: 0, series: null }; par.set(c, q); }
      q.messages += p.messages || 0;
      q.recent += p.recent || 0;
      if (typeof p.member === 'boolean') {
        q.member = q.member === true || p.member;
      }
      if (Array.isArray(p.series)) {
        const acc = q.series || (q.series = new Array(p.series.length).fill(0));
        p.series.forEach((v, i) => { acc[i] = (acc[i] || 0) + (v || 0); });
      }
    }
    const members = [...new Set((t.members || []).map((c) => toward.get(c) || c))].filter((c) => !par.has(c));
    threads.push({ ...t, sessions: [...par.values()], members: members });
  }
  /** @type {Set<string>} */
  const linked = new Set();
  for (const t of threads) {
    for (const p of t.sessions) linked.add(p.code);
    for (const c of t.members) linked.add(c);
  }
  for (const b of balls) {
    b.threads = threads.flatMap((t) => {
      const p = t.sessions.find((x) => x.code === b.code);
      return p ? [{ thread_id: t.id, messages: p.messages }] : [];
    }).sort((x, y) => (y.messages - x.messages) || (x.thread_id - y.thread_id));
  }
  const keptOnes = sessions.filter((s) => s.state !== 'ended' || (!toward.has(s.code) && linked.has(s.code)));
  const aggregated = balls.filter((b) => linked.has(b.code));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guard.has(p.thread_id)) }));
  return {
    ...w, sessions: [...keptOnes, ...aggregated], threads: threads, humans: humans,
    guests: (w.guests || []).map((x) => ({ ...x,
      threads: (x.threads || []).filter((p) => guard.has(p.thread_id)) })),
    reduced: { threads: threads.length, threadsTotal: (w.counts && w.counts.threads) ?? threadList.length,
      sessions: keptOnes.length + aggregated.length, sessionsTotal: sessions.length, agregees: aggregated.length },
  };
}

/**
 * Exclude humans and aggregated balls so long-period outliers do not flatten session scale.
 * @param {{ sessions?: Array<{ messages?: number, agrege?: unknown }>, threads?: Array<{ messages?: number }> }} [root]
 * @returns {number}
 */
export function sizeScale({ sessions = [], threads: threadList = [] } = {}) {
  let m = 1;
  for (const s of sessions) if (!s.agrege) m = Math.max(m, s.messages || 0);
  for (const t of threadList) m = Math.max(m, t.messages || 0);
  return m;
}

/**
 * @param {number|null|undefined} v
 * @param {number} nmax
 * @param {boolean} log
 * @returns {number}
 */
export function relativeSize(v, nmax, log) {
  const m = nmax > 0 ? nmax : 1;
  const x = Math.max(0, v || 0);
  return Math.min(1, log ? Math.log1p(x) / Math.log1p(m) : Math.sqrt(x / m));
}
