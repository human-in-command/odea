import { lineKey, memberKeys, refKey, sessionKeys } from '../sessions/session-relays-pure.ts';
import type {
  UiOverviewSession as UiSession,
  UiOverviewThread as UiThread,
  UiOverviewHuman as UiHuman,
  UiOverviewGuest as UiGuest,
} from '../../../tests/front/types/api.generated.js';
import { tp } from '../i18n/i18n-pure.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';

export type LongWindow = { h?: number; sessions?: UiSession[] | null; threads?: UiThread[] | null; humans?: UiHuman[] | null; guests?: UiGuest[] | null; counts?: { threads?: number }; reduit?: object };
export type ThreadPar = { code: string; messages: number; recent: number; series: number[] | null; member?: boolean };
export type Ball = { session_id: null; code: string; chain: string; role: string; name: string; agent_handle: string; agent_name: string; agent_type: string; repo: string; color_slot: number; color_hex: string | null; liaisons: never[]; state: 'ended'; presence: null; presence_note: null; metrics: null; model: null; warning_code: null; wake_mode: null; last_pulse_at: null; waiting_until: null; last_seen_at: null; messages: number; recent: number; threads: Array<{ thread_id: number; messages: number }>; handed_off: number; handoff_codes: string[]; agrege: { n: number; codes: string[] } };



export function longPeriod(w: { h?: number }|null|undefined): boolean {
  return !!w && (w.h === 0 || (w.h ?? 0) >= 168);
}

// Cap overlap push and disable above 8 repos or 7+ days to prevent simulation divergence.
export const REPOS_SEPARATION = { k: 2.5, ecart: 36, cap: 30, maxRepos: 8 };

export function separationOn(repoCount: number, h: number): boolean {
  return repoCount <= REPOS_SEPARATION.maxRepos && !longPeriod({ h });
}

export function separateRepos(groups: Array<{ cx: number, cy: number, cz: number, r: number, nodes: Array<{ vx: number, vy: number, vz: number }> }>, alpha: number|undefined, view: { x: number, y: number, z: number }|null = null) {
  const S = REPOS_SEPARATION;
  // Preserve NaN propagation when alpha is undefined.
  const factor = (alpha as number);
    const dv: number[][] = groups.map(() => [0, 0, 0]);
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

export function shrinkWindow<W extends LongWindow>(w: W | null | undefined, { maxThreads = AGGREGATION.maxThreads }: { maxThreads?: number } = {}): W | null | undefined {
  if (!w || !longPeriod(w)) return w;
  const sessions = w.sessions || [];
  const threadList = w.threads || [];
  const liveCodes = new Set(sessions.filter((s) => s.state !== 'ended' || isHibernatedSession(s)).flatMap(sessionKeys));
    const byRepo: Map<string, UiSession[]> = new Map();
  for (const s of sessions) {
    if (s.state !== 'ended' || isHibernatedSession(s)) continue;
    const k = s.repo || '';
    const list = byRepo.get(k) ?? [];
    list.push(s);
    byRepo.set(k, list);
  }
    const toward: Map<string, string> = new Map();
    const balls: Ball[] = [];
  for (const [k, list] of byRepo) {
    if (list.length < 2) continue;
    const p = list[0];
    const brief = k ? (String(k).split('/').filter(Boolean).pop() || k) : '';
    const code = `terminees:${k || 'aucun'}`;
    const name = `${tp('net.agg_ended', { n: list.length })}${brief ? ` · ${brief}` : ''}`;
        const handoff: string[] = [];
    for (const s of list) {
      for (const key of sessionKeys(s)) toward.set(key, code);
      handoff.push(s.code, ...(s.handoff_codes || []));
    }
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
    const guard: Set<number> = new Set(threadList.slice().sort((a, b) => (b.messages || 0) - (a.messages || 0))
    .slice(0, Math.max(0, maxThreads)).map((t) => t.id));
  for (const t of threadList) {
    if ((t.recent || 0) > 0 || (t.sessions || []).some((p) => liveCodes.has(lineKey(p)))) guard.add(t.id);
  }
    const threads: Array<Omit<UiThread, 'sessions' | 'members'> & { sessions: ThreadPar[], members: string[] }> = [];
  for (const t of threadList) {
    if (!guard.has(t.id)) continue;
        const par: Map<string, ThreadPar> = new Map();
    for (const p of t.sessions || []) {
      const c = toward.get(lineKey(p));
      if (!c) { par.set(lineKey(p), p); continue; }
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
    const seated: Map<string, { code: string, number: number }> = new Map();
    for (const [rank, key] of memberKeys(t).entries()) {
      const ball = toward.get(key);
      const member = ball ? { code: ball, number: 0 } : { code: (t.members || [])[rank], number: t.member_session_ids?.[rank] || 0 };
      const kept = refKey(member.number, member.code);
      if (!par.has(kept)) seated.set(kept, member);
    }
    const members = [...seated.values()].map((m) => m.code);
    const numbered = t.member_session_ids ? { member_session_ids: [...seated.values()].map((m) => m.number) } : {};
    threads.push({ ...t, sessions: [...par.values()], members, ...numbered });
  }
    const linked: Set<string> = new Set();
  for (const t of threads) {
    for (const p of t.sessions) linked.add(lineKey(p));
    for (const key of memberKeys(t)) linked.add(key);
  }
  for (const b of balls) {
    b.threads = threads.flatMap((t) => {
      const p = t.sessions.find((x) => x.code === b.code);
      return p ? [{ thread_id: t.id, messages: p.messages }] : [];
    }).sort((x, y) => (y.messages - x.messages) || (x.thread_id - y.thread_id));
  }
  const keptOnes = sessions.filter((s) => s.state !== 'ended' || (!toward.has(lineKey(s)) && sessionKeys(s).some((key) => linked.has(key))));
  const aggregated = balls.filter((b) => linked.has(b.code));
  const humans = (w.humans || []).map((x) => ({ ...x,
    threads: (x.threads || []).filter((p) => guard.has(p.thread_id)) }));
  return {
    ...w, sessions: [...keptOnes, ...aggregated], threads: threads, humans: humans,
    guests: (w.guests || []).map((x) => ({ ...x,
      threads: (x.threads || []).filter((p) => guard.has(p.thread_id)) })),
    reduced: { threads: threads.length, threadsTotal: (w.counts && w.counts.threads) ?? threadList.length,
      sessions: keptOnes.length + aggregated.length, sessionsTotal: sessions.length, agregees: aggregated.length },
  } as unknown as W;
}

export function sizeScale({ sessions = [], threads: threadList = [] }: { sessions?: Array<{ messages?: number, agrege?: unknown }>, threads?: Array<{ messages?: number }> } = {}): number {
  let m = 1;
  for (const s of sessions) if (!s.agrege) m = Math.max(m, s.messages || 0);
  for (const t of threadList) m = Math.max(m, t.messages || 0);
  return m;
}

export function relativeSize(v: number|null|undefined, nmax: number, log: boolean): number {
  const m = nmax > 0 ? nmax : 1;
  const x = Math.max(0, v || 0);
  return Math.min(1, log ? Math.log1p(x) / Math.log1p(m) : Math.sqrt(x / m));
}
