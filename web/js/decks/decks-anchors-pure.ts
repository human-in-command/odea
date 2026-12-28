
import { tn, tp } from '../i18n/i18n-pure.js';

export type Anchor = { quote: string, before: string, after: string };

export type TextSegment = { t?: string, jump?: boolean };

export type RenderedText = { text: string, starts: number[], jumps: number[] };

export type Squeezed = { t: string, map: number[] };

export type Passage = { start: number, end: number };

export type Sentence = { start: number, end: number, t: string };

export type Comparison = { marks: { start: number, end: number, kind: string }[], withdrawals: { pos: number, n: number, texts: string[] }[], gaps: Gap[], A: Sentence[], B: Sentence[] };

export type Gap = { a0: number, a1: number, b0: number, b1: number };

export type SelectionNode = { start: number, length: number, touched: boolean, from?: number | null, to?: number | null };

export type PassageMark = { start: number, end: number, ids: (number | string)[] };

export type KeyedPassage = { start: number, end: number, key: string | null };

export const CITATION_MAX = 1000;


export const CONTEXT = 60;


const MARKER_MIN = 6;


export function segmentsText(segmentList: TextSegment[] | null | undefined): RenderedText {
  let text = '';
  const starts: number[] = [];
  const jumps: number[] = [];
  for (const s of segmentList || []) {
    const t = s.t || '';
    if (s.jump && text && !/\s$/.test(text) && t && !/^\s/.test(t)) text += ' ';
    if (s.jump && jumps[jumps.length - 1] !== text.length) jumps.push(text.length);
    starts.push(text.length);
    text += t;
  }
  return { text, starts, jumps };
}


// Spaces ignored to match server anchor comparison.
export function squeeze(text: string | null | undefined): Squeezed {
  const s = String(text || '');
  const t: string[] = [];
  const map: number[] = [];
  for (let i = 0; i < s.length; i++) {
    if (/\s/.test(s[i])) continue;
    t.push(s[i]);
    map.push(i);
  }
  return { t: t.join(''), map };
}


export const tighten = (s: string): string => s.replace(/\s+/g, ' ');


// Keep both ends of oversized selections so situate and server/internal/domain/anchors.go can still match them.
export const CUT = ' […] ';


const BOUT = 450;


export function shorten(c: string): string {
  if (c.length <= CITATION_MAX) return c;
  return c.slice(0, BOUT).trimEnd() + CUT + c.slice(-BOUT).trimStart();
}


export function anchorOf(text: string, start: number, end: number, n: number = CONTEXT): Anchor | null {
  const quote = shorten(tighten(text.slice(start, end)).trim());
  if (!quote) return null;
  const k = Math.min(n, 120);
  const before = tighten(text.slice(Math.max(0, start - k * 4), start)).slice(-k);
  const after = tighten(text.slice(end, end + k * 4)).slice(0, k);
  return { quote, before, after };
}


function commonSuffix(t: string, end: number, s: string): number {
  let n = 0;
  while (n < s.length && end - n - 1 >= 0 && t[end - n - 1] === s[s.length - n - 1]) n++;
  return n;
}


function commonPrefix(t: string, start: number, s: string): number {
  let n = 0;
  while (n < s.length && start + n < t.length && t[start + n] === s[n]) n++;
  return n;
}


export function situate(text: string, anchor: Partial<Anchor> | null | undefined, tight: Squeezed | null = null): Passage | null {
  if (!anchor || !anchor.quote) return null;
  if (anchor.quote.includes(CUT)) {
    const [a, b] = anchor.quote.split(CUT);
    const s = tight || squeeze(text);
    const p = situate(text, { quote: a, before: anchor.before, after: '' }, s);
    if (!p) return null;
    const cb = squeeze(b).t;
    const since = s.map.findIndex((x) => x >= p.end);
    const j = since < 0 ? -1 : s.t.indexOf(cb, since);
    if (!cb || j < 0) return null;
    return { start: p.start, end: s.map[j + cb.length - 1] + 1 };
  }
  const c = squeeze(anchor.quote).t;
  if (!c) return null;
  const s = tight || squeeze(text);
  const av = squeeze(anchor.before).t;
  const ap = squeeze(anchor.after).t;
  let best = -1;
  let score = -1;
  for (let i = s.t.indexOf(c); i >= 0; i = s.t.indexOf(c, i + 1)) {
    const x = commonSuffix(s.t, i, av) + commonPrefix(s.t, i + c.length, ap);
    if (x > score) { score = x; best = i; }
    if (x === av.length + ap.length) break;
  }
  if (best < 0) return null;
  return { start: s.map[best], end: s.map[best + c.length - 1] + 1 };
}


export function passageMarks(text: string | null | undefined, remarks: { id: number | string, resolved_at?: string | null, anchor?: Partial<Anchor> | null }[] | null | undefined): PassageMark[] {
  const t = String(text || '');
  const tight = squeeze(t);
  const found: PassageMark[] = [];
  for (const r of remarks || []) {
    if (!r || r.resolved_at || !r.anchor || !r.anchor.quote) continue;
    const p = situate(t, r.anchor, tight);
    if (p && p.end > p.start) found.push({ start: p.start, end: p.end, ids: [r.id] });
  }
  found.sort((a, b) => (a.start - b.start) || (a.end - b.end));
  const out: PassageMark[] = [];
  for (const p of found) {
    const last = out[out.length - 1];
    if (last && p.start < last.end) {
      last.end = Math.max(last.end, p.end);
      last.ids.push(...p.ids);
    } else out.push({ start: p.start, end: p.end, ids: [...p.ids] });
  }
  return out;
}


export function nodeSlice(start: number, length: number, from: number, to: number): { from: number, to: number } | null {
  const a = Math.max(from, start);
  const b = Math.min(to, start + length);
  return b > a ? { from: a - start, to: b - start } : null;
}


export function selectionOffsets(nodes: SelectionNode[] | null | undefined): Passage | null {
  let start: number | null = null;
  let end = null;
  for (const n of nodes || []) {
    if (!n || !n.touched) continue;
    if (start === null) start = n.start + (n.from != null ? n.from : 0);
    end = n.start + (n.to != null ? n.to : n.length);
  }
  return start === null || !(end !== null && end > start) ? null : { start, end };
}


export function locate(text: string, anchor: Partial<Anchor> | null | undefined, tight: Squeezed | null = null): number | null {
  if (!anchor) return null;
  const s = tight || squeeze(text);
  const av = squeeze(anchor.before).t;
  if (av.length >= MARKER_MIN) {
    const i = s.t.indexOf(av);
    if (i >= 0) return i + av.length < s.map.length ? s.map[i + av.length] : text.length;
  }
  const ap = squeeze(anchor.after).t;
  if (ap.length >= MARKER_MIN) {
    const i = s.t.indexOf(ap);
    if (i >= 0) return s.map[i];
  }
  return null;
}


export function referenceVersion(b: { id: number, type?: string, version?: number, content?: string | null } | null | undefined, remarks: { block?: number, anchor?: unknown, resolved_at?: string | null, anchor_version?: unknown }[] | null | undefined, versions: { version: number, content?: string | null }[] | null = null): number | 'precedente' | null {
  if (!b || b.type === 'attachment' || !(b.version !== undefined && b.version > 1)) return null;
  const current = (b.version as number);
  const versus = (remarks || []).filter((r) => r && r.block === b.id && r.anchor && !r.resolved_at && Number.isInteger(r.anchor_version))
    .map((r) => (r.anchor_version as number));
  if (versus.length) {
    const v = Math.min(...versus);
    return v < current ? v : null;
  }
  if (!versions) return 'precedente';
  const before = (versions || []).filter((v) => v.version < current && typeof v.content === 'string' && v.content !== b.content)
    .sort((x, y) => y.version - x.version)[0];
  return before ? before.version : null;
}


const SENTENCE_END = /[.!?…]+(?:[ \u00a0\u202f]?[»”])?[)"'’\]]*(?=\s)/g;


export function sentences(text: string | null | undefined, jumps: number[] = []): Sentence[] {
  const s = String(text || '');
  const cuts = new Set([0, s.length, ...(jumps || []).filter((x) => x > 0 && x < s.length)]);
  for (const m of s.matchAll(SENTENCE_END)) cuts.add((m.index ?? 0) + m[0].length);
  const bounds = [...cuts].sort((a, b) => a - b);
  const out: Sentence[] = [];
  for (let k = 0; k + 1 < bounds.length; k++) {
    let d = bounds[k];
    let f = bounds[k + 1];
    while (d < f && /\s/.test(s[d])) d++;
    while (f > d && /\s/.test(s[f - 1])) f--;
    if (f > d && /[\p{L}\p{N}]/u.test(s.slice(d, f))) out.push({ start: d, end: f, t: s.slice(d, f).replace(/\s+/g, '') });
  }
  return out;
}


function gaps(A: Sentence[], B: Sentence[]): Gap[] {
  const n = A.length;
  const m = B.length;
  const L = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) L[i][j] = A[i].t === B[j].t ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
  const out: Gap[] = [];
  let i = 0;
  let j = 0;
  let cur: Gap | null = null;
  const close = () => { if (cur) { cur.a1 = i; cur.b1 = j; out.push(cur); cur = null; } };
  while (i < n || j < m) {
    if (i < n && j < m && A[i].t === B[j].t) { close(); i++; j++; continue; }
    if (!cur) cur = { a0: i, a1: i, b0: j, b1: j };
    if (j < m && (i >= n || L[i][j + 1] >= L[i + 1][j])) j++; else i++;
  }
  close();
  return out;
}


export function compare(previous: RenderedText, next: RenderedText): Comparison {
  const A = sentences(previous.text, previous.jumps);
  const B = sentences(next.text, next.jumps);
  const marks: Comparison['marks'] = [];
  const withdrawals: Comparison['withdrawals'] = [];
  const es = gaps(A, B);
  for (const e of es) {
    const d = e.a1 - e.a0;
    const n = e.b1 - e.b0;
    for (let j = e.b0; j < e.b1; j++) marks.push({ start: B[j].start, end: B[j].end, kind: d ? 'change' : 'add' });
    if (d > n) {
      const pos = n ? B[e.b1 - 1].end : (e.b0 > 0 ? B[e.b0 - 1].end : (B[0] ? B[0].start : 0));
      withdrawals.push({ pos, n: d - n, texts: A.slice(e.a0 + n, e.a1).map((p) => previous.text.slice(p.start, p.end)) });
    }
  }
  return { marks, withdrawals, gaps: es, A, B };
}


export function carry(cmp: Comparison, start: number, end: number): { start: number | null, end: number | null, before: number[], sentences: number[] } | null {
  const { A, B, gaps: es } = cmp;
  const inside: number[] = [];
  for (let i = 0; i < A.length; i++) if (A[i].end > start && A[i].start < end) inside.push(i);
  if (!inside.length) return null;
  const first = inside[0];
  const latest = inside[inside.length - 1];
  const versB: Map<number, [number, number] | null> = new Map();
  const touched: Set<number> = new Set();
  let i = 0;
  let j = 0;
  for (const e of [...es, { a0: A.length, a1: A.length, b0: B.length, b1: B.length }]) {
    for (; i < e.a0; i++, j++) versB.set(i, [j, j]);
    for (let k = e.a0; k < e.a1; k++) { versB.set(k, e.b1 > e.b0 ? [e.b0, e.b1 - 1] : null); touched.add(k); }
    i = e.a1;
    j = e.b1;
  }
  let d: number | null = null;
  let f: number | null = null;
  for (let k = first; k <= latest; k++) {
    const x = versB.get(k);
    if (!x) continue;
    if (d === null || x[0] < d) d = x[0];
    if (f === null || x[1] > f) f = x[1];
  }
  const before = inside.filter((k) => touched.has(k));
  return { start: d === null ? null : B[d].start, end: f === null ? null : B[f].end, before, sentences: inside };
}


// New selection wins over yellow sentence marks so the active selection stays highlighted.
export function splitYellow(passes: KeyedPassage[], marks: { start: number, end: number }[]): { yellows: KeyedPassage[], pieces: number[][][] } {
  const freshOne = passes.find((o) => o.key === 'new');
  const yellows: KeyedPassage[] = [];
  for (const x of marks) {
    const ends = freshOne && freshOne.start < x.end && freshOne.end > x.start
      ? [[x.start, freshOne.start], [Math.max(x.start, freshOne.start), Math.min(x.end, freshOne.end)], [freshOne.end, x.end]].filter(([a, z]) => z > a)
      : [[x.start, x.end]];
    for (const [d, f] of ends) {
      const above = freshOne && d >= freshOne.start && f <= freshOne.end ? freshOne
        : passes.find((o) => o !== freshOne && o.start < f && o.end > d);
      yellows.push({ start: d, end: f, key: above ? above.key : null });
    }
  }
  const chunkList = passes.map((o) => {
    let m = [[o.start, o.end]];
    for (const x of marks) m = m.flatMap(([d, f]) => (x.end <= d || x.start >= f ? [[d, f]] : [[d, x.start], [x.end, f]].filter(([a, z]) => z > a)));
    return m;
  });
  return { yellows, pieces: chunkList };
}


export const modifiedInLabel = (v: number | unknown): string => (Number.isInteger(v) ? tp('trv.passage_mod_v', { v }) : tp('trv.passage_mod'));


export const withdrawalLabel = (n: number): string => tn('trv.sentences_removed', n);
