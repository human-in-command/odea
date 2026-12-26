// @ts-check

import { GROUND_Y, UNIT } from './network-forest-camera-pure.js';
import { lifeAt } from './network-forest-columns-pure.js';
import { MINUTE_MS, bezierCurve } from './network-forest-messages-pure.js';
import { FOREST_STYLE, isHumanThread, isThreadOpenAt, parseThreadsMode } from './network-forest-neural-pure.js';

/** @typedef {import('./network-forest-neural-pure.js').ThreadsDisplayMode} ThreadsDisplayMode */
/** @typedef {import('./network-forest-neural-pure.js').Place} Place */
/** @typedef {import('./network-forest-neural-pure.js').NeuralColumn} NeuralColumn */
/** @typedef {import('./network-forest-neural-pure.js').LineageNode} LineageNode */
/** @typedef {import('./network-forest-neural-pure.js').ThreadMeta} ThreadMeta */
/** @typedef {import('./network-forest-neural-pure.js').BirthArc} BirthArc */
/** @typedef {{ a: number[], b: number[], c: number[], o: number, w: number, yRef: number, kind: number, yOpen: number, yClose: number, gold: number, fadeA: number, fadeB: number }} OverlaySegment */

const EXCHANGE_DEDUP_MS = 6 * MINUTE_MS;
const OPEN_INF = 1e9;
const HUMAN_ORB_LIFT = 12;

/** @param {number[]} p0 @param {number[]} p1 @param {number} lift @param {number} [segments] @returns {number[][]} */
export function canopyCordPoints(p0, p1, lift, segments = 12) {
  const mx = (p0[0] + p1[0]) * 0.5;
  const mz = (p0[2] + p1[2]) * 0.5;
  const my = Math.max(p0[1], p1[1]) + lift;
  return bezierCurve(
    p0,
    [p0[0] + (mx - p0[0]) * 0.5, my, p0[2] + (mz - p0[2]) * 0.5],
    [p1[0] + (mx - p1[0]) * 0.5, my, p1[2] + (mz - p1[2]) * 0.5],
    p1,
    segments,
  );
}

/** @param {number[]} a @param {number[]} b @param {number} t @returns {number[]} */
function mixRgb(a, b, t) {
  return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t];
}

/** @param {any[]} curves @param {number} atMs @returns {any[]} */
export function dedupExchangeCurves(curves, atMs) {
  /** @type {any[]} */
  const out = [];
  for (const c of curves) {
    if (c.atMs > atMs || !c.people || c.people.length === 0) continue;
    const prev = out[out.length - 1];
    if (prev && c.atMs - prev.atMs < EXCHANGE_DEDUP_MS) {
      if (c.human && !prev.human) prev.human = true;
      if (c.people.length > prev.people.length) prev.people = [...c.people];
      continue;
    }
    out.push({ ...c, people: [...c.people] });
  }
  return out;
}

/** @param {number} threadId @param {any} t @param {Map<number, ThreadMeta> | null | undefined} metaMap @param {Map<number, { opened: number, closed: number }> | null | undefined} openedMap @param {(ms: number) => number} Y @returns {{ y0: number, y1: number }} */
function threadOpenWindowY(threadId, t, metaMap, openedMap, Y) {
  const span = openedMap?.get(threadId);
  if (span && Number.isFinite(span.opened)) {
    const y0 = Y(span.opened - MINUTE_MS);
    const y1 = Number.isFinite(span.closed) ? Y(span.closed) : OPEN_INF;
    return { y0, y1 };
  }
  const meta = metaMap?.get(threadId);
  if (meta) {
    const firstMs = t.curves?.[0]?.atMs;
    const y0 = meta.openedAtMs !== null ? Y(meta.openedAtMs - MINUTE_MS) : (Number.isFinite(firstMs) ? Y(firstMs) : -OPEN_INF);
    const y1 = meta.closedAtMs !== null ? Y(meta.closedAtMs) : (meta.open ? OPEN_INF : y0);
    return { y0, y1 };
  }
  return { y0: OPEN_INF, y1: -OPEN_INF };
}

/** @param {OverlaySegment[]} segments @param {number[][]} pts @param {{ c: number[], o: number, w: number, yRef: number, kind: number, yOpen?: number, yClose?: number, gold?: number, dashed?: boolean }} style */
function pushFilament(segments, pts, style) {
  if (style.o < 0.02 || pts.length < 2) return;
  const step = style.dashed ? 2 : 1;
  const yOpen = style.yOpen ?? -OPEN_INF;
  const yClose = style.yClose ?? OPEN_INF;
  const gold = style.gold ?? 0;
  for (let i = 0; i + 1 < pts.length; i += step) {
    segments.push({ a: pts[i], b: pts[i + 1], c: style.c, o: style.o, w: style.w, yRef: style.yRef, kind: style.kind, yOpen, yClose, gold, fadeA: 1, fadeB: 1 });
  }
}

/** @param {OverlaySegment[]} segments @param {Place[]} places @param {number} y @param {number} lift @param {{ c: number[], o: number, w: number, yRef: number, kind: number, yOpen?: number, yClose?: number, gold?: number }} style */
function appendChainArcs(segments, places, y, lift, style) {
  if (places.length < 2) return;
  for (let i = 0; i + 1 < places.length; i++) {
    const p0 = places[i], p1 = places[i + 1];
    pushFilament(segments, canopyCordPoints([p0.x, y, p0.z], [p1.x, y, p1.z], lift, 12), style);
  }
}

/** @param {OverlaySegment[]} segments @param {Place} humanPlace @param {number} humanY @param {Place[]} places @param {number} targetY @param {number} lift @param {{ c: number[], o: number, w: number, yRef: number, kind: number, yOpen?: number, yClose?: number, gold?: number }} style */
function appendHumanSpokes(segments, humanPlace, humanY, places, targetY, lift, style) {
  for (const p of places) {
    pushFilament(segments, canopyCordPoints([humanPlace.x, humanY, humanPlace.z], [p.x, targetY, p.z], lift, 14), style);
  }
}

/** @param {OverlaySegment[]} segments @param {any} t @param {{ placeOf: (root: string) => Place | undefined, rgbOf?: (root: string) => [number, number, number] | null, humanPlace?: Place | null, maxMs: number, atY: number, fullHistory: boolean, Y: (ms: number) => number, light: boolean, palette: { mint: number[], gold: number[], silver: number[] }, hasHuman: boolean, isOpen: boolean, focused: boolean }} cfg */
function appendThreadExchanges(segments, t, cfg) {
  const curves = dedupExchangeCurves(t.curves || [], cfg.maxMs);
  if (curves.length === 0) return;
  const firstRoot = curves[0]?.people?.[0];
  const projRgb = (firstRoot && cfg.rgbOf?.(firstRoot)) || cfg.palette.mint;
  const agentCol = mixRgb(projRgb, cfg.palette.silver, cfg.light ? 0.14 : 0.42);
  const kind = cfg.focused ? 2 : 0;
  for (const c of curves) {
    const y = cfg.Y(c.atMs);
    if (!cfg.fullHistory && y > cfg.atY + 4) continue;
    const places = /** @type {Place[]} */ (c.people.map((/** @type {string} */ r) => cfg.placeOf(r)).filter(Boolean));
    if (places.length === 0) continue;
    const human = cfg.hasHuman || !!c.human;
    const directHuman = !!c.human;
    const col = human ? cfg.palette.gold : agentCol;
    const lift = human ? (cfg.focused ? 36 : 30) : (cfg.focused ? 22 : 18);
    const w = cfg.focused
      ? (human ? 3.5 : 2.3)
      : (human ? (directHuman ? 3.0 : 2.5) : 1.35);
    let alpha = cfg.focused ? (human ? 0.94 : 0.86) : (human ? (cfg.light ? 0.78 : 0.66) : (cfg.light ? 0.30 : 0.24));
    if (!cfg.focused && directHuman) alpha = Math.min(0.88, alpha + 0.08);
    if (!cfg.focused && !cfg.isOpen) alpha *= human ? 0.88 : 0.82;
    if (!cfg.focused && !cfg.fullHistory) {
      const ageFade = (human ? 0.62 : 0.48) + (human ? 0.38 : 0.52) * Math.exp(-Math.max(0, cfg.atY - y) * (human ? 0.00042 : 0.00058));
      alpha *= ageFade;
    }
    const style = { c: col, o: alpha, w, yRef: y, kind, gold: human ? 1 : 0 };
    if (human && cfg.humanPlace) {
      if (directHuman || places.length === 1) {
        appendHumanSpokes(segments, cfg.humanPlace, y, places, y, lift, style);
      } else {
        const authorPlace = (c.author && cfg.placeOf(c.author)) || places[0];
        appendHumanSpokes(segments, cfg.humanPlace, y, [authorPlace], y, lift, style);
        appendChainArcs(segments, places, y, Math.max(16, lift - 8), { ...style, o: alpha * 0.78, w: Math.max(1.8, w - 0.5) });
      }
    } else if (places.length >= 2) {
      appendChainArcs(segments, places, y, lift, style);
    }
  }
}

/** @param {OverlaySegment[]} segments @param {any} t @param {{ placeOf: (root: string) => Place | undefined, rgbOf?: (root: string) => [number, number, number] | null, humanPlace?: Place | null, threadMeta?: Map<number, ThreadMeta>, openedMap?: Map<number, { opened: number, closed: number }>, atMs: number, atY: number, fullHistory: boolean, nowMs: number, Y: (ms: number) => number, light: boolean, palette: { mint: number[], gold: number[], silver: number[] }, hasHuman: boolean, focused: boolean, openIdx: number }} cfg @returns {boolean} */
function appendOpenCanopy(segments, t, cfg) {
  const win = threadOpenWindowY(t.thread, t, cfg.threadMeta, cfg.openedMap, cfg.Y);
  if (!cfg.fullHistory && !isThreadOpenAt(t.thread, cfg.threadMeta, cfg.openedMap, cfg.atMs, cfg.nowMs)) return false;
  if (win.y1 <= win.y0) return false;
  const gold = cfg.hasHuman ? 1 : 0;
  const baseY = cfg.fullHistory ? 6 : cfg.atY + 6;
  const humanY = cfg.fullHistory ? HUMAN_ORB_LIFT : cfg.atY + HUMAN_ORB_LIFT;
  const kind = cfg.fullHistory ? 1 : 2;
  const lift = (cfg.hasHuman ? 44 : 28) + (cfg.openIdx % 4) * 20;
  const alpha = cfg.focused ? (cfg.hasHuman ? 0.95 : 0.88) : (cfg.hasHuman ? (cfg.light ? 0.88 : 0.86) : (cfg.light ? 0.56 : 0.62));
  const w = cfg.focused ? (cfg.hasHuman ? 3.8 : 2.6) : (cfg.hasHuman ? 3.2 : 2.1);

  if (cfg.hasHuman && cfg.humanPlace) {
    const webs = t.webs || [];
    if (webs.length > 0) {
      const chosen = cfg.fullHistory ? webs : [webs.find((/** @type {any} */ wb) => cfg.atMs >= wb.y0Ms && cfg.atMs < wb.y1Ms) || webs[webs.length - 1]];
      let emitted = false;
      for (let wi = 0; wi < chosen.length; wi++) {
        const web = chosen[wi];
        if (!web) continue;
        const places = /** @type {Place[]} */ (web.people.map((/** @type {string} */ r) => cfg.placeOf(r)).filter(Boolean));
        if (places.length === 0) continue;
        const y0 = Math.max(win.y0, cfg.Y(web.y0Ms));
        const y1 = wi === chosen.length - 1 ? win.y1 : Math.min(win.y1, cfg.Y(web.y1Ms));
        if (y1 <= y0) continue;
        appendHumanSpokes(segments, cfg.humanPlace, humanY, places, baseY, lift, { c: cfg.palette.gold, o: alpha, w, yRef: 0, kind, yOpen: y0, yClose: y1, gold: 1 });
        emitted = true;
      }
      if (emitted) return true;
    }
    const roots = [...new Set((t.curves || []).flatMap((/** @type {any} */ c) => c.people || []))];
    const places = /** @type {Place[]} */ (roots.map((/** @type {string} */ r) => cfg.placeOf(r)).filter(Boolean));
    if (places.length > 0) {
      appendHumanSpokes(segments, cfg.humanPlace, humanY, places, baseY, lift, { c: cfg.palette.gold, o: alpha, w, yRef: 0, kind, yOpen: win.y0, yClose: win.y1, gold: 1 });
      return true;
    }
    return false;
  }

  const webs = t.webs || [];
  if (webs.length === 0) return false;
  const chosen = cfg.fullHistory ? webs : [webs.find((/** @type {any} */ wb) => cfg.atMs >= wb.y0Ms && cfg.atMs < wb.y1Ms) || webs[webs.length - 1]];
  let emitted = false;
  for (let wi = 0; wi < chosen.length; wi++) {
    const web = chosen[wi];
    if (!web) continue;
    const places = /** @type {Place[]} */ (web.people.map((/** @type {string} */ r) => cfg.placeOf(r)).filter(Boolean));
    if (places.length < 2) continue;
    const firstRoot = web.people[0];
    const projRgb = (firstRoot && cfg.rgbOf?.(firstRoot)) || cfg.palette.mint;
    const col = cfg.hasHuman ? cfg.palette.gold : (cfg.focused ? mixRgb(projRgb, cfg.palette.silver, cfg.light ? 0.14 : 0.42) : mixRgb(cfg.palette.mint, cfg.palette.silver, 0.25));
    const y0 = Math.max(win.y0, cfg.Y(web.y0Ms));
    const y1 = wi === chosen.length - 1 ? win.y1 : Math.min(win.y1, cfg.Y(web.y1Ms));
    if (y1 <= y0) continue;
    appendChainArcs(segments, places, baseY, lift, { c: col, o: alpha, w, yRef: 0, kind, yOpen: y0, yClose: y1, gold });
    emitted = true;
  }
  return emitted;
}

/** @param {{ threadsMode: ThreadsDisplayMode, birthArcs: BirthArc[], threads: any[], threadMeta?: Map<number, ThreadMeta>, openedMap?: Map<number, { opened: number, closed: number }>, placeOf: (root: string) => Place | undefined, rgbOf?: (root: string) => [number, number, number] | null, humanPlace?: Place | null, atMs: number, atY: number, yOff: number, nowMs: number, focus: number, fullHistory?: boolean, light?: boolean, linkedThreads: Set<number>, linkedPeople: Map<string, number>, linkedForks: Set<string>, palette: { mint: number[], gold: number[], cyan: number[], trace: number[], silver: number[] } }} input @returns {{ segments: OverlaySegment[] }} */
export function buildForestOverlays(input) {
  const mode = parseThreadsMode(input.threadsMode);
  const fullHistory = !!input.fullHistory;
  const maxMs = fullHistory ? Infinity : input.atMs;
  /** @type {OverlaySegment[]} */
  const segments = [];
  const Y = (/** @type {number} */ ms) => ((ms - input.nowMs) / MINUTE_MS) * UNIT + GROUND_Y;
  const silver = input.palette.silver || input.palette.trace;
  const pal = { mint: input.palette.mint, gold: input.palette.gold, silver };

  for (const arc of input.birthArcs || []) {
    const wy = fullHistory ? arc.y : arc.y + input.yOff;
    if (!fullHistory && wy > input.atY + 4) continue;
    const key = `${arc.parentRoot}->${arc.childRoot}`;
    const isLit = input.linkedForks.has(key);
    if (input.focus > 0 && !isLit) continue;
    const col = isLit ? mixRgb(arc.rgb, silver, input.light ? 0.08 : 0.36) : mixRgb(arc.rgb, silver, 0.32);
    const alpha = input.focus > 0 ? 0.92 : (input.light ? 0.18 : 0.14);
    const w = input.focus > 0 ? 2.2 : 1.25;
    const pts = canopyCordPoints([arc.parentPlace.x, wy, arc.parentPlace.z], [arc.childPlace.x, wy, arc.childPlace.z], 14, 14);
    pushFilament(segments, pts, { c: col, o: alpha, w, yRef: wy, kind: 2, gold: 0, dashed: true });
  }

  let openIdx = 0;
  for (const t of input.threads || []) {
    const isOpen = isThreadOpenAt(t.thread, input.threadMeta, input.openedMap, input.atMs, input.nowMs);
    const hasHuman = isHumanThread(t, input.threadMeta);
    const lit = input.linkedThreads.has(t.thread);

    if (input.focus > 0) {
      if (!lit) continue;
      appendThreadExchanges(segments, t, {
        placeOf: input.placeOf, rgbOf: input.rgbOf, humanPlace: input.humanPlace, maxMs, atY: input.atY, fullHistory, Y,
        light: !!input.light, palette: pal, hasHuman, isOpen, focused: true,
      });
      if (appendOpenCanopy(segments, t, {
        placeOf: input.placeOf, rgbOf: input.rgbOf, humanPlace: input.humanPlace, threadMeta: input.threadMeta, openedMap: input.openedMap,
        atMs: input.atMs, atY: input.atY, fullHistory, nowMs: input.nowMs, Y, light: !!input.light, palette: pal,
        hasHuman, focused: true, openIdx,
      })) openIdx += 1;
      continue;
    }

    if (mode === 'exchanges') {
      appendThreadExchanges(segments, t, {
        placeOf: input.placeOf, rgbOf: input.rgbOf, humanPlace: input.humanPlace, maxMs, atY: input.atY, fullHistory, Y,
        light: !!input.light, palette: pal, hasHuman, isOpen, focused: false,
      });
      continue;
    }

    if (mode !== 'open') continue;
    if (appendOpenCanopy(segments, t, {
      placeOf: input.placeOf, rgbOf: input.rgbOf, humanPlace: input.humanPlace, threadMeta: input.threadMeta, openedMap: input.openedMap,
      atMs: input.atMs, atY: input.atY, fullHistory, nowMs: input.nowMs, Y, light: !!input.light, palette: pal,
      hasHuman, focused: false, openIdx,
    })) openIdx += 1;
  }

  return { segments };
}

/** @param {{ threads: any[], threadsMode: ThreadsDisplayMode, threadMeta?: Map<number, ThreadMeta>, openedMap?: Map<number, { opened: number, closed: number }>, atMs: number, nowMs: number, activePick: string | null, linkedThreads: Set<number> }} input @returns {any[]} */
export function visibleForestLabelThreads(input) {
  const mode = parseThreadsMode(input.threadsMode);
  if (input.activePick !== null) {
    return (input.threads || []).filter((t) => input.linkedThreads.has(t.thread));
  }
  if (mode !== 'open') return [];
  return (input.threads || []).filter((t) => isThreadOpenAt(t.thread, input.threadMeta, input.openedMap, input.atMs, input.nowMs));
}

/** @param {string | null} pick @param {{ columns: NeuralColumn[], genealogy: { byRoot: Map<string, LineageNode> }, threads: any[], threadMeta?: Map<number, ThreadMeta>, openedMap?: Map<number, { opened: number, closed: number }>, subjects: Map<string, string>, nameOf: (sess: any) => string, atMs: number, nowMs: number }} data @returns {any} */
export function hoverSummaryOf(pick, data) {
  if (!pick) return null;
  const colByRoot = new Map(data.columns.map((c) => [c.chain[0].code, c]));
  const nameOfRoot = (/** @type {string} */ r) => {
    const c = colByRoot.get(r);
    return c ? data.nameOf(c.chain[c.chain.length - 1].sess) : r;
  };
  if (pick.startsWith('relay:')) {
    const [root, msRaw] = pick.slice(6).split('@');
    return { kind: 'relay', root, title: nameOfRoot(root), atMs: Number(msRaw) || null };
  }
  if (pick.startsWith('thread:')) {
    const id = Number(pick.slice(7));
    const t = data.threads.find((item) => item.thread === id);
    if (!t) return null;
    const isOpen = isThreadOpenAt(id, data.threadMeta, data.openedMap, data.atMs, data.nowMs);
    const hasHuman = isHumanThread(t, data.threadMeta);
    const memberRoots = [...new Set(t.curves.filter((/** @type {any} */ c) => c.atMs <= data.atMs).flatMap((/** @type {any} */ c) => c.people))];
    const messages = t.curves.reduce((/** @type {number} */ sum, /** @type {any} */ c) => sum + (c.atMs <= data.atMs ? c.n : 0), 0);
    return { kind: 'thread', id, title: data.subjects.get(String(id)) || `#${id}`, isOpen, hasHuman, members: memberRoots.map(nameOfRoot), messages };
  }
  const col = colByRoot.get(pick);
  if (!col) return null;
  const gNode = data.genealogy.byRoot.get(pick);
  const life = lifeAt(col.chain, data.atMs) || col.chain[col.chain.length - 1];
  /** @type {{ id: number, subject: string, isOpen: boolean, hasHuman: boolean }[]} */
  const matchedThreads = [];
  for (const t of data.threads) {
    const participated = t.curves.some((/** @type {any} */ c) => c.atMs <= data.atMs && c.people.includes(pick))
      || t.webs.some((/** @type {any} */ w) => data.atMs >= w.y0Ms && data.atMs < w.y1Ms && w.people.includes(pick));
    if (!participated) continue;
    const isOpen = isThreadOpenAt(t.thread, data.threadMeta, data.openedMap, data.atMs, data.nowMs);
    const hasHuman = isHumanThread(t, data.threadMeta);
    matchedThreads.push({ id: t.thread, subject: data.subjects.get(String(t.thread)) || `#${t.thread}`, isOpen, hasHuman });
  }
  matchedThreads.sort((a, b) => (Number(b.isOpen) - Number(a.isOpen)) || (Number(b.hasHuman) - Number(a.hasHuman)));
  const openThreads = matchedThreads.filter((t) => t.isOpen).length;
  const humanThreads = matchedThreads.filter((t) => t.hasHuman).length;
  return {
    kind: 'session',
    root: pick,
    title: data.nameOf(life.sess),
    repo: life.sess?.repo || '',
    parentName: gNode?.parentRoot ? nameOfRoot(gNode.parentRoot) : null,
    spawnMs: gNode?.spawnMs ?? null,
    childNames: (gNode?.children || []).map((c) => nameOfRoot(c.childRoot)),
    handoffCount: gNode?.handoffs.length || 0,
    openThreads,
    humanThreads,
    threads: matchedThreads.slice(0, 3),
    totalThreads: matchedThreads.length,
    hoverDim: FOREST_STYLE.hoverDim,
  };
}
