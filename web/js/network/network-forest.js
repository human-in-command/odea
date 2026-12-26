
import { closeFace, drawFace } from './network-face.js';
import { bindTime, followBar, historyFailed, contexts, livesAnswer, lookedAt, messages, opened, readHistory } from './network-forest-time.js';
import { readActivity } from './network-forest-activity.js';
import { sessionSceneWorks } from './network-session-state.js';
import { forestEnd, forestSpan } from './network-forest-pure.js';
import { endOf, forestLots } from './network-forest-lots-pure.js';
import { shownOf } from './network-sieve.js';
import { replayCut } from './network-timeline.js';
import { replaySlice, sinceWindow } from './network-pure.js';
import { paletteScene } from './network-palette.js';
import { graph } from './network-graph.js';
import { rendered } from './network-renders.js';
import { closeForestNew, frameForestNew, setHostNote } from './network-forest-scene.js';
import { emptyNoteOf } from './network-forest-empty-pure.js';
import { sieveCounts } from './network-filter-counts.js';
import { networkFilter } from './network-filter.js';
import { matchingSessionCodes } from './network-forest-filter-pure.js';
import { barFirst } from './network-forest-data-pure.js';
import { resumeScene, restScene, bindForestNew } from './network-bundle.js';
import { hideTip } from './network-tips.js';
import { FEED_MS, forestNewWanted } from './network-forest-rest-pure.js';
import { current } from '../shell/state.js';
import { darkSessionColor } from './network-view-colors-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { humanNodeLabel } from './network-view-names-pure.js';

const tints = new Map();

function tint(/** @type {any} */ v) {
  const name = String(v.sph.userData.col);
  let color = tints.get(name);
  if (!color) tints.set(name, color = v.colonne.material.color.clone().set(v.sph.userData.col));
  return color;
}

const period = () => /** @type {any} */ (graph).dernierOv?.window;

function shownAt() {
  const minute = 60000, now = Math.floor(Date.now() / minute) * minute;
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(period(), replayCut(), now));
  return { now, at: slice ? Math.min(slice.finMs, now) : now };
}

export function stemEnd(/** @type {any} */ sess) {
  const { now, at } = shownAt();
  return forestEnd(endOf(sess), at, forestSpan(sess.work_half_hours?.length || 0, now));
}

let drawn = '', looked = 0, seenAt = 0;

// odea_forest_old=1 falls back to stem-only forest.
export const faceOn = () => newOn() || (!broken && !historyFailed() && localStorage.getItem('odea_forest_old') !== '1');

let newBroken = false;

export const newOn = () => localStorage.getItem('odea_forest_new') !== '0' && !newBroken;

const webglHere = () => {
  try {
    const c = document.createElement('canvas');
    return !!(c.getContext('webgl2') || c.getContext('webgl'));
  } catch {
    return false;
  }
};

/** @type {(() => void) | null} */
let lostFallback = null;

/** @param {() => void} fn */
export function setForestLostFallback(fn) {
  lostFallback = fn;
}

const failNew = (/** @type {unknown} */ error) => {
  newBroken = true;
  closeForestNew();
  resumeScene();
  console.warn('forest: the new view stopped', error);
  setTimeout(() => {
    lostFallback?.();
    if (webglHere()) setHostNote(/** @type {any} */ (graph).host, 'net.forest_context_lost');
  }, 0);
};

// Fallback to stems when face view fails or loses its WebGL context.
let broken = false;
const fail = (/** @type {unknown} */ error) => {
  broken = true;
  closeFace();
  console.warn('forest: the face view stopped', error);
};

export function faceFrame(/** @type {any[]} */ columns) {
  if (newOn()) return;
  const g = /** @type {any} */ (graph), window_ = period();
  if (!window_ || !g.host) return;
  const now = Date.now(), cut = replayCut();
  const slice = /** @type {any} */ (cut === null ? null : replaySlice(window_, cut, now));
  const at = lookedAt(now, cut, slice ? slice.finMs : null, sinceWindow(window_, now));
  bindTime(() => !!rendered().forest && faceOn());
  readHistory(at);
  followBar(now, at);
  const tints = new Map();
  for (const v of columns) if (v.n.sess?.repo) tints.set(v.n.sess.repo, `#${tint(v).getHexString()}`);
  const human = [...(g.hviz?.values() || [])].map((v) => v.n).find((n) => !n.invite && !n.teammate);
  try {
    drawFace({ fail, THREE: g.V.THREE, host: g.host, at, now, sessions: window_.sessions || [], threads: g.sceneThreads || [],
    messages, opened, contexts, tints, human: human?.label || '',
    stamp: `${window_.sessions?.length}|${tints.size}` });
  } catch (error) {
    fail(error);
  }
}

function forestNewWantedNow() {
  return forestNewWanted({
    onNetwork: current === 'reseau', hidden: document.hidden,
    phone: window.matchMedia('(max-width: 899px)').matches,
    forestRendering: !!rendered().forest, enabled: newOn(),
  });
}

export function feedForestNew() {
  if (!forestNewWantedNow()) { stopFeed(); return; }
  restScene();
  const g = /** @type {any} */ (graph), window_ = period();
  if (!window_ || !g.host || !g.V || !g.aviz) return;
  const now = Date.now(), cut = replayCut();
  const slice = /** @type {any} */ (cut === null ? null : replaySlice(window_, cut, now));
  const at = lookedAt(now, cut, slice ? slice.finMs : null, sinceWindow(window_, now));
  bindTime(() => !!rendered().forest && faceOn());
  readHistory(at);
  followBar(now, at);
  readActivity(now);
  const columns = [...g.aviz.values()].filter((v) => v.sph && v.n);
  const minute = Math.floor(now / 60000) * 60000;
  const works = new Map(columns.filter((v) => v.n.sess?.code).map((v) => [v.n.sess.code, sessionSceneWorks(v.n, now) === true]));
  const placed = (/** @type {any} */ n) => (n.__g5 && Number.isFinite(n.__g5.x) ? n.__g5 : n);
  const fallback = new Map(columns.filter((v) => v.n.sess?.code && Number.isFinite(placed(v.n).x)).map((v) => [v.n.sess.code, { x: placed(v.n).x, z: placed(v.n).z }]));
  const tints = new Map();
  const scene = paletteScene(), slots = !scene.clair ? null : scene.editorial ? EDITORIAL_DARK_SLOTS : SLOT_COLORS;
  const projectHex = (/** @type {any} */ v) => (slots && darkSessionColor(v.n.sess, slots)) || `#${new g.V.THREE.Color().set(String(v.sph.userData.col)).getHexString()}`;
  for (const v of columns) if (v.n.sess?.repo) tints.set(v.n.sess.repo, projectHex(v));
  const threads = new Map((g.sceneThreads || []).map((/** @type {any} */ t) => [String(t.thread_id ?? t.id), t.subject]));
  /** @type {Map<number, import('./network-forest-neural-pure.js').ThreadMeta>} */
  const threadMeta = new Map();
  for (const t of g.sceneThreads || []) {
    const id = Number(t.thread_id ?? t.id);
    if (!Number.isFinite(id)) continue;
    const span = opened.get(id);
    const hasHuman = Boolean((t.humans && t.humans.length > 0)
      || (t.human_members && t.human_members.length > 0)
      || (t.human_participants && t.human_participants.length > 0));
    threadMeta.set(id, {
      subject: t.subject || '',
      open: t.state !== 'closed' && (!span || span.closed === Infinity),
      hasHuman,
      openedAtMs: span && Number.isFinite(span.opened) ? span.opened : null,
      closedAtMs: span && Number.isFinite(span.closed) ? span.closed : null,
    });
  }
  const humanNode = [...(g.hviz?.values() || [])].map((v) => v.n).find((n) => !n.invite && !n.teammate);
  const note = emptyNoteOf({ sessions: (window_.sessions || []).length, historyFailed: historyFailed() });
  const replaying = cut !== null;
  const { kinds, counts } = sieveCounts(replaying);
  g.filterBar?.update(counts, replaying);
  const keptSessions = matchingSessionCodes(
    networkFilter(),
    replaying,
    [...kinds].map(([n, list]) => [n.sess?.code || '', list]),
  );
  const model = { sessions: window_.sessions || [], works, fallback, tints, contexts, messages, threads, threadMeta, opened,
    humanLabel: humanNodeLabel(humanNode, window_.humans), light: paletteScene().clair,
    crown: fallback.size > 0, lives: livesAnswer(), note, keptSessions, atMs: at };
  const drawn = frameForestNew({ THREE: g.V.THREE, host: g.host, first: barFirst(sinceWindow(window_, minute), minute), fail: failNew, model });
  if (drawn) setHostNote(g.host, null);
}

let feedT = 0;

function stopFeed() {
  if (feedT) { clearInterval(feedT); feedT = 0; }
}

/** @param {boolean} on */
export function syncForestNew(on) {
  stopFeed();
  if (!on) {
    if (!rendered().forest) closeForestNew();
    return;
  }
  hideTip();
  feedForestNew();
  if (newOn()) feedT = setInterval(feedForestNew, FEED_MS);
}

bindForestNew({ wanted: forestNewWantedNow, sync: syncForestNew });
addEventListener('odea:network-filter', () => { if (forestNewWantedNow()) feedForestNew(); });

/**
 * @param {any[]} columns
 * @param {boolean} fresh
 */
export function forestCopies(columns, fresh) {
  // Rate-limit stem rebuilds to 10 Hz unless the viewed instant changed.
  const { now, at } = shownAt(), look = Math.floor(performance.now() / 100);
  // Retry failed history reads at backoff cadence so face view can recover.
  if (historyFailed()) readHistory(at);
  if (!fresh && look === looked && at === seenAt) return null;
  looked = look; seenAt = at;
  let key = `${now}|${at}`;
  const shown = [];
  for (const v of columns) {
    const sess = v.n.sess;
    if (!sess || v.veiled || !Number.isFinite(v.n.x)) continue;
    const top = (v.n.y || 0) + v.colonne.position.y, color = tint(v), works = !!v.travaille;
    const fade = shownOf(v.n.id) * (v.dim ? 0.25 : 1);
    const rank = v.n.__rank || 0;
    key += `;${v.n.id},${v.n.x.toFixed(1)},${v.n.z.toFixed(1)},${top.toFixed(1)},${color.getHex()},${fade.toFixed(2)},${rank},${works},${sess.ended_at},${sess.work_half_hours}`;
    shown.push({ id: v.n.id, sess, x: v.n.x, z: v.n.z, rank, top, color, fade, works });
  }
  // Normalize stem top to tallest node so hour scale matches all stems.
  const full = shown.reduce((most, s) => Math.max(most, s.top), 0);
  for (const s of shown) s.top = full;
  if (!fresh && key === drawn) return null;
  drawn = key;
  // Contrast head cap toward white on dark ground, black on light ground.
  const ground = shown[0]?.color.clone().set(paletteScene().fond);
  const ink = shown[0]?.color.clone().setScalar(ground.r + ground.g + ground.b < 1.5 ? 1 : 0);
  return { ...forestLots(shown, now, at, ink, paletteScene().clair), full, at,
    span: forestSpan(shown[0]?.sess.work_half_hours?.length || 0, now) };
}
