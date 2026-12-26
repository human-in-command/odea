// @ts-check

import { doSessionName } from '../core/core.js';
import { GROUND_Y, UNIT } from './network-forest-camera-pure.js';
import { columnStates, heightOf, lifeAt } from './network-forest-columns-pure.js';
import { columnLit } from './network-forest-filter-pure.js';
import { workingAt } from './network-forest-heads-pure.js';
import { MINUTE_MS } from './network-forest-messages-pure.js';
import { buildForestOverlays, hoverSummaryOf } from './network-forest-neural-canopy-pure.js';
import {
  THREADS_MODE_KEY, buildGenealogy, buildNeuralTrunksMesh, humanPlaceOf, isHumanThread, neuralFocusLinks, parseThreadsMode,
} from './network-forest-neural-pure.js';
import {
  disposeNeuralForest, frameNeuralForest, makeNeuralForest, setNeuralClearings, setNeuralHuman, setNeuralOverlays,
  setNeuralStates, setNeuralTrunks, updateNeuralCrowns,
} from './network-forest-neural.js';

/** @typedef {import('./network-forest-neural-pure.js').ThreadsDisplayMode} ThreadsDisplayMode */

/** @returns {ThreadsDisplayMode} */
export function readStoredThreadsMode() {
  try { return parseThreadsMode(localStorage.getItem(THREADS_MODE_KEY)); } catch { return parseThreadsMode(null); }
}

/** @param {ThreadsDisplayMode} mode */
export function saveThreadsMode(mode) {
  try { localStorage.setItem(THREADS_MODE_KEY, mode); } catch {}
}

/** @param {any} v @param {{ nowMs: number, from: number, chains: any[][], placed: Map<string, { x: number, z: number }> }} input */
export function rebuildNeuralModel(v, input) {
  const light = !!v.model?.light;
  if (!v.neural || v.neural.light !== light) {
    if (v.neural) {
      v.scene.remove(v.neural.group);
      disposeNeuralForest(v.neural);
    }
    v.neural = makeNeuralForest(v.THREE, light);
    v.scene.add(v.neural.group);
    v.neuralSignature = '';
    v.neuralClearingsKey = '';
  }
  if (v.columnsView) v.columnsView.group.visible = false;
  if (v.msg) v.msg.group.visible = false;

  v.genealogy = buildGenealogy(input.chains, v.births || []);
  const sig = `${v.signature}|${input.nowMs}`;
  if (sig !== v.neuralSignature) {
    v.neuralSignature = sig;
    v.neuralBuiltAt = input.nowMs;
    const meshData = buildNeuralTrunksMesh(v.columns, v.genealogy, {
      nowMs: input.nowMs,
      from: input.from,
      rgbOf: (code) => v.colour.get(code) ?? null,
      placeOf: (root) => input.placed.get(root),
    });
    setNeuralTrunks(v.neural, meshData, v.columns.length);
    v.neuralOverlayKey = '';
    v.neuralCrownKey = '';
  }
  const islands = v.msg ? v.msg.islands : [];
  v.humanPlace = humanPlaceOf(islands);
  const threads = v.msg ? v.msg.threads : [];
  let hasHuman = false;
  let minHumanMs = Infinity;
  for (const t of threads) {
    if (!isHumanThread(t, v.model?.threadMeta)) continue;
    hasHuman = true;
    for (const c of t.curves || []) if (c.atMs < minHumanMs) minHumanMs = c.atMs;
  }
  const spineBotY = Number.isFinite(minHumanMs) ? heightOf(Math.max(minHumanMs, input.from), input.nowMs) : GROUND_Y;
  setNeuralHuman(v.neural, { place: v.humanPlace, visible: hasHuman, spineBotY });
  const clearKey = `${light ? 1 : 0}|${islands.map((/** @type {any} */ i) => `${i.repo}:${Math.round(i.x)},${Math.round(i.z)},${Math.round(i.R)}`).join(';')}`;
  if (clearKey !== v.neuralClearingsKey) {
    v.neuralClearingsKey = clearKey;
    setNeuralClearings(v.neural, islands, v.state ? v.state.at * UNIT : 0);
  }
}

/** @param {any} v @param {number} atMs @returns {{ people: Map<string, number>, threads: Set<number>, forks: Set<string> }} */
export function neuralLinksAt(v, atMs) {
  const rawPick = v.state.pick || v.hoverPick || null;
  let choice = { thread: /** @type {number | null} */ (null), root: /** @type {string | null} */ (null) };
  if (rawPick) {
    if (rawPick.startsWith('thread:')) choice = { thread: Number(rawPick.slice(7)), root: null };
    else if (rawPick.startsWith('relay:')) choice = { thread: null, root: rawPick.slice(6).split('@')[0] || null };
    else choice = { thread: null, root: rawPick };
  }
  return neuralFocusLinks(choice, v.msg ? v.msg.threads : [], v.genealogy?.byRoot || new Map(), atMs);
}

/** @param {any} v @param {number} atMs @param {number} atY @param {number} minute @param {number} nowPerf */
export function frameNeuralLayer(v, atMs, atY, minute, nowPerf) {
  if (!v.neural) return;
  const builtAt = v.neuralBuiltAt ?? v.builtAt;
  const yOff = ((builtAt - minute) / MINUTE_MS) * UNIT;
  const activePick = v.state.pick || v.hoverPick || null;
  const hasChoice = activePick !== null;

  let humanDim = 1.0;
  if (hasChoice && v.fk > 0) {
    const pickLinks = neuralLinksAt(v, Infinity);
    const linksHuman = (v.msg ? v.msg.threads : []).some((/** @type {any} */ t) => pickLinks.threads.has(t.thread) && isHumanThread(t, v.model?.threadMeta));
    humanDim = linksHuman ? 1.0 : (1.0 - 0.78 * v.fk);
  }

  frameNeuralForest(v.neural, {
    atY,
    yOff,
    focus: v.fk,
    filter: v.keptColumns ? 1 : 0,
    timeSec: (nowPerf || 0) * 0.001 + 1.4,
    width: v.width,
    height: v.height,
    humanDim,
  });

  const seconds = Math.round(v.state.at * 60);
  const stateKey = `${seconds}|${minute}|${v.columnsEpoch}|${activePick || ''}|${v.filterKey || ''}`;
  /** @type {{ people: Map<string, number>, threads: Set<number>, forks: Set<string> } | null} */
  let links = null;
  if (stateKey !== v.neuralStateKey) {
    v.neuralStateKey = stateKey;
    const curLinks = neuralLinksAt(v, atMs);
    links = curLinks;
    const n = Math.max(1, v.columns.length);
    if (!v.neuralStateBuf || v.neuralStateBuf.length !== n * 8) v.neuralStateBuf = new Float32Array(n * 8);
    const states = columnStates(v.columns, atMs, minute, (code) => v.colour.get(code) ?? null,
      (root) => columnLit(root, curLinks.people.get(root) ?? 0, v.keptColumns ?? null, hasChoice), v.neuralStateBuf);
    setNeuralStates(v.neural, states);
  }

  const overlayKey = `${v.neuralSignature}|${v.messagesSignature || ''}|${v.threadsMode}|${activePick || ''}|${v.filterKey || ''}`;
  if (overlayKey !== v.neuralOverlayKey) {
    v.neuralOverlayKey = overlayKey;
    const overlayLinks = hasChoice ? neuralLinksAt(v, Infinity) : { people: new Map(), threads: new Set(), forks: new Set() };
    const placeOf = (/** @type {string} */ root) => (v.shownPlaces ?? v.places).get(root);
    const overlays = buildForestOverlays({
      threadsMode: v.threadsMode,
      birthArcs: v.neural.birthArcs || [],
      threads: v.msg ? v.msg.threads : [],
      threadMeta: v.model?.threadMeta,
      openedMap: v.model?.opened,
      placeOf,
      rgbOf: (root) => v.colour.get(root) ?? null,
      humanPlace: v.humanPlace ?? null,
      atMs,
      atY,
      yOff: 0,
      nowMs: builtAt,
      focus: hasChoice ? 1 : 0,
      fullHistory: true,
      light: !!v.neural.light,
      linkedThreads: overlayLinks.threads,
      linkedPeople: overlayLinks.people,
      linkedForks: overlayLinks.forks,
      palette: v.neural.palette,
    });
    setNeuralOverlays(v.neural, overlays);
  }

  const crownKey = `${seconds}|${minute}|${v.columnsEpoch}|${activePick || ''}|${v.fk.toFixed(2)}|${v.filterKey || ''}`;
  if (crownKey !== v.neuralCrownKey) {
    v.neuralCrownKey = crownKey;
    const crownLinks = links ?? neuralLinksAt(v, atMs);
    const works = workingAt(v.columns, atMs, minute);
    if (!v.neuralTipsBuf) v.neuralTipsBuf = [];
    const buf = v.neuralTipsBuf;
    let count = 0;
    for (let i = 0; i < v.columns.length; i++) {
      const col = v.columns[i];
      const life = lifeAt(col.chain, atMs);
      if (!life || !works.get(life.code)) continue;
      const rgb = v.colour.get(life.code);
      if (!rgb) continue;
      const root = col.chain[0].code;
      const lit = columnLit(root, crownLinks.people.get(root) ?? 0, v.keptColumns ?? null, hasChoice);
      let tip = buf[count];
      if (!tip) { tip = { x: 0, y: 0, z: 0, r: 0, g: 0, b: 0, lit: 0 }; buf[count] = tip; }
      tip.x = col.place.x; tip.y = atY; tip.z = col.place.z;
      tip.r = rgb[0]; tip.g = rgb[1]; tip.b = rgb[2]; tip.lit = lit;
      count += 1;
    }
    updateNeuralCrowns(v.neural, buf, count, v.fk);
  }
}

/** @param {any} v @param {HTMLButtonElement} skyBtn @param {() => void} askDraw @param {(v: any, x: number, y: number) => string | null} pickAt @param {(input: { root: HTMLElement, skyBtn: HTMLButtonElement, threadsMode: ThreadsDisplayMode, onThreadsMode: (m: ThreadsDisplayMode) => void }) => any} makeHud */
export function initNeuralState(v, skyBtn, askDraw, pickAt, makeHud) {
  v.neural = null;
  v.threadsMode = readStoredThreadsMode();
  v.genealogy = { byRoot: new Map(), births: [] };
  v.hoverPick = null;
  v.hoverAt = 0;
  v.neuralSignature = '';
  v.neuralStateKey = '';
  v.neuralOverlayKey = '';
  v.neuralCrownKey = '';
  v.neuralStateBuf = null;
  v.neuralTipsBuf = [];
  v.hud = makeHud({
    root: v.root,
    skyBtn,
    threadsMode: v.threadsMode,
    onThreadsMode: (/** @type {ThreadsDisplayMode} */ nextMode) => applyThreadsMode(v, nextMode, askDraw),
  });
  return {
    pick: (/** @type {number} */ x, /** @type {number} */ y) => {
      const hit = pickAt(v, x, y);
      if (hit?.startsWith('relay:')) return hit.slice(6).split('@')[0] || null;
      return hit;
    },
    hover: (/** @type {number} */ x, /** @type {number} */ y) => {
      const nowH = performance.now();
      if (nowH - v.hoverAt < 28) return;
      v.hoverAt = nowH;
      const r = v.root.getBoundingClientRect();
      const hit = pickAt(v, x, y);
      updateNeuralHoverTip(v, hit, x - r.left, y - r.top);
      if (hit !== v.hoverPick) {
        v.hoverPick = hit;
        v.names.layAt = -Infinity;
        v.needsDraw = true;
        askDraw();
      }
    },
    leave: () => {
      updateNeuralHoverTip(v, null, 0, 0);
      if (v.hoverPick !== null) {
        v.hoverPick = null;
        v.names.layAt = -Infinity;
        v.needsDraw = true;
        askDraw();
      }
    },
  };
}

/** @param {any} v */
export function renderNeuralBackdrop(v) {
  if (v.neural && typeof v.renderer.clear === 'function' && typeof v.renderer.clearDepth === 'function') {
    v.renderer.autoClear = false;
    v.renderer.clear();
    v.renderer.render(v.neural.backdrop.scene, v.neural.backdrop.camera);
    v.renderer.clearDepth();
  }
}

/** @param {any} v @param {string} nextMode @param {() => void} askDraw */
export function applyThreadsMode(v, nextMode, askDraw) {
  const parsed = parseThreadsMode(nextMode);
  saveThreadsMode(parsed);
  if (!v) return;
  v.threadsMode = parsed;
  v.hud?.syncThreadsMode(parsed);
  v.neuralOverlayKey = '';
  v.names.layAt = -Infinity;
  v.needsDraw = true;
  askDraw();
}

/** @param {any} v @param {{ threadsMode?: string, legendOpen?: boolean, hover?: string | null, hoverPos?: { x: number, y: number }, camera?: Record<string, number>, at?: number }} opts @param {() => void} placeCamera @param {() => void} askDraw @returns {boolean} */
export function applyForestConfigure(v, opts, placeCamera, askDraw) {
  if (!v) return false;
  if (opts.threadsMode) applyThreadsMode(v, opts.threadsMode, askDraw);
  if (typeof opts.legendOpen === 'boolean') v.hud?.setLegendOpen(opts.legendOpen);
  if (typeof opts.at === 'number' && Number.isFinite(opts.at)) {
    v.state.at = opts.at;
    v.state.goal = opts.at;
  }
  if (opts.camera) {
    Object.assign(v.state, opts.camera);
    v.state.fly = null;
    v.state.frameTo = null;
    v.cameraMoved = true;
    placeCamera();
  }
  if ('hover' in opts) {
    let pick = opts.hover ?? null;
    if (pick && !pick.includes(':')) {
      const col = (v.columns || []).find((/** @type {any} */ c) => c.chain.some((/** @type {any} */ l) => l.code === pick));
      if (col) pick = col.chain[0].code;
    }
    v.hoverPick = pick;
    v.fk = v.hoverPick ? 1 : 0;
    const pos = opts.hoverPos || { x: Math.round(v.width * 0.52), y: Math.round(v.height * 0.42) };
    updateNeuralHoverTip(v, v.hoverPick, pos.x, pos.y);
  }
  v.neuralOverlayKey = '';
  v.neuralStateKey = '';
  v.neuralCrownKey = '';
  v.names.layAt = -Infinity;
  v.needsDraw = true;
  askDraw();
  return true;
}

/** @param {any} v @param {string | null} pick @param {number} x @param {number} y */
export function updateNeuralHoverTip(v, pick, x, y) {
  if (!v.hud) return;
  if (!pick || !v.model) {
    v.hud.showTip(null, x, y);
    return;
  }
  const minute = Math.floor(Date.now() / MINUTE_MS) * MINUTE_MS;
  const atMs = minute + v.state.at * MINUTE_MS;
  const summary = hoverSummaryOf(pick, {
    columns: v.columns || [],
    genealogy: v.genealogy || { byRoot: new Map() },
    threads: v.msg ? v.msg.threads : [],
    threadMeta: v.model.threadMeta,
    openedMap: v.model.opened,
    subjects: v.model.threads || new Map(),
    nameOf: doSessionName,
    atMs,
    nowMs: minute,
  });
  v.hud.showTip(summary, x, y);
}
