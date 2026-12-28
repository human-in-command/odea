
import { tn, tp } from '../i18n/i18n-pure.js';
import { instanceDayKey, instanceParts } from '../core/formats-pure.ts';
import { CITATION_MAX, squeeze, tighten } from './decks-anchors-pure.ts';

export type BlockRemark = import('./decks-blocks-pure.ts').BlockRemark;
export type Anchor = import('./decks-anchors-pure.ts').Anchor;

export type DeckRemark = { id: number, block?: number | null, body?: string, anchor?: Partial<Anchor> | null, anchor_version?: number | null, anchor_state?: string | null, resolved_at?: string | null, resolved_by?: unknown, author?: unknown, created_at?: string | null, silent?: boolean };

export type ResolutionResult = { resolvable: boolean, resolved: boolean, resolved_by: unknown, resolved_at: string | null };

export type RemarkThread = ResolutionResult & { key: string, kind: string, block: number | null, anchor: Partial<Anchor> | null, state: string | null, version: number | null, remarks: DeckRemark[] };

export type MarginItem = { y: number, h: number, global?: boolean, active?: boolean };

export function remarkThreads(remarks: DeckRemark[] | null | undefined): RemarkThread[] {
  const threads: RemarkThread[] = [];
  const byKey: Map<string, RemarkThread> = new Map();
  for (const r of remarks || []) {
    if (!r) continue;
    if (r.block == null) { threads.push(newThread(`g${r.id}`, 'global', null, null, null, [r])); continue; }
    const c = r.anchor ? squeeze(r.anchor.quote).t : '';
    if (!c) { threads.push(newThread(`b${r.id}`, 'bloc', r.block, null, null, [r])); continue; }
    const key = `p${r.block}|${c}`;
    let f = byKey.get(key);
    if (!f) {
      f = newThread(key, 'passage', r.block, r.anchor || null, r.anchor_version ?? null, []);
      byKey.set(key, f);
      threads.push(f);
    }
    f.remarks.push(r);
  }
  for (const f of byKey.values()) {
    const alive = f.remarks.find((r) => r.anchor_state !== 'modified');
    f.state = alive ? (alive.anchor_state || 'intact') : 'modified';
  }
  for (const f of threads) Object.assign(f, resolutionResult(f.remarks));
  return threads;
}


function newThread(key: string, kind: string, block: number | null, anchor: Partial<Anchor> | null, version: number | null, remarks: DeckRemark[]): RemarkThread {
  return {
    key, kind, block, anchor, state: null, version, remarks,
    resolvable: false, resolved: false, resolved_by: null, resolved_at: null,
  };
}


export function resolutionResult(remarks: DeckRemark[] | null | undefined): ResolutionResult {
  const rs = remarks || [];
  const resolvable = rs.length > 0 && rs.every((r) => r && 'resolved_at' in r);
  const resolved = resolvable && rs.every((r) => !!r.resolved_at);
  let latest: DeckRemark | null = null;
  if (resolved) for (const r of rs) if (!latest || String(r.resolved_at) > String(latest.resolved_at)) latest = r;
  return {
    resolvable,
    resolved,
    resolved_by: latest ? latest.resolved_by : null,
    resolved_at: latest ? latest.resolved_at ?? null : null,
  };
}


export function toResolve(remarks: DeckRemark[] | null | undefined, action: string): number[] {
  return (remarks || []).filter((r) => r && 'resolved_at' in r && (action === 'resolve' ? !r.resolved_at : !!r.resolved_at)).map((r) => r.id);
}


export const resolutionPath = (tid: string | number, rid: string | number, action: string): string => `/api/v3/ui/threads/${tid}/remarks/${rid}/${action === 'reopen' ? 'reopen' : 'resolve'}`;


export const resolvedLabel = (by: string | null | undefined, whenAt: string | null | undefined): string => (by ? tp('trv.resolved_by', { par: by }) : tp('trv.resolved')) + (whenAt ? ` · ${whenAt}` : '');


export function remarkBody(text: unknown, anchor: Partial<Anchor> | null | undefined, opts: { silent?: boolean, auto_resume?: boolean } | null = null): { body: string, anchor?: Anchor, silent?: boolean, auto_resume?: boolean } {
  const body: { body: string, anchor?: Anchor, silent?: boolean, auto_resume?: boolean } = { body: String(text || '').trim() };
  if (anchor && anchor.quote) body.anchor = { quote: anchor.quote, before: anchor.before || '', after: anchor.after || '' };
  if (opts && opts.silent) body.silent = true;
  if (opts && opts.auto_resume) body.auto_resume = true;
  return body;
}

export function remarkFromFullScreen(send: (id: number, anchor: null, text: string) => Promise<any>, draw: () => void): (id: number, text: string) => Promise<any> {
  return (id, text) => send(id, null, text).then((r) => { draw(); return r; });
}


export const quoteTooLong = (anchor: Partial<Anchor> | null | undefined): boolean => !!anchor && String(anchor.quote || '').length > CITATION_MAX;


export const tooLongLabel = (): string => tp('trv.passage_too_long');


export const modifiedLabel = (v: number | null | undefined): string => (v == null ? '' : tp('trv.since_version', { v }));


export const messagesLabel = (n: number): string => tn('fl.msgs', n);


// Keep active card fixed when keep=true so an open input does not jump under the cursor.
export function placeMargin(items: MarginItem[], floorValue: number, gap: number = 10, keep: boolean = false): number[] {
  const order = items.map((x, i) => ({ ...x, i, y: x.global ? floorValue : Math.max(x.y, floorValue) }))
    .sort((a, b) => (!!a.global !== !!b.global ? (a.global ? -1 : 1) : (a.y - b.y) || (a.i - b.i)));
  const tops = order.map((x) => x.y);
  const goDown = (from: number) => {
    for (let k = Math.max(1, from); k < order.length; k++) tops[k] = Math.max(order[k].y, tops[k - 1] + order[k - 1].h + gap);
  };
  const iAt = order.findIndex((x) => x.active);
  if (iAt > 0) {
    goDown(iAt + 1);
    for (let k = iAt - 1; k >= 0; k--) tops[k] = Math.min(order[k].y, tops[k + 1] - order[k].h - gap);
    if (keep) { for (let k = 0; k < iAt && tops[k] < floorValue; k++) tops[k] = floorValue; } else if (tops[0] < floorValue) { tops[0] = floorValue; goDown(1); }
  } else goDown(1);
  const out: number[] = new Array(items.length);
  order.forEach((x, k) => { out[x.i] = tops[k]; });
  return out;
}


export function remarksByTitle(titles: number[], positioned: { pos: number, n: number }[] | null | undefined): number[] {
  const n = titles.map(() => 0);
  if (!titles.length) return n;
  for (const p of positioned || []) {
    let k = 0;
    while (k + 1 < titles.length && titles[k + 1] <= p.pos) k++;
    n[k] += p.n;
  }
  return n;
}


export function agentView(r: DeckRemark & { author?: { session_role?: string, session_code?: string, handle?: string, name?: string } | null }, now: Date = new Date()): string[] {
  const a = r.author || {};
  const name = a.session_role || a.session_code;
  const who = `${a.handle || a.name || '?'}${name ? ` « ${name} »` : ''}`;
  const d = r.created_at ? new Date(r.created_at) : null;
  let hm = '?';
  if (d && !Number.isNaN(d.getTime())) {
    const p = instanceParts(d);
    hm = `${p.hour}:${p.minute}`;
    if (instanceDayKey(d) !== instanceDayKey(now)) hm = `${p.day}/${p.month} ${hm}`;
  }
  const lines = [`── remarque #${r.id} · ${who} · ${hm}${r.resolved_at ? ' (résolue)' : ''}`];
  if (r.anchor && r.anchor.quote) lines.push(`sur « ${tighten(r.anchor.quote)} »${r.anchor_state === 'modified' ? ' · passage modifié' : ''}`);
  lines.push(r.body || '');
  return lines;
}
