/*
 * Odea v2 — the user's interface, network-forest.js:
 * the stems of the forest of time, as copies of the column shape to draw in lots: where each
 * column of the city stands, the hours of its session one above the other, a branch from its
 * launcher's stem, a flat head where it ended, and the light on those at work.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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
import { FEED_MS, forestNewWanted } from './network-forest-rest-pure.js';
import { current } from '../shell/state.js';
import { darkSessionColor } from './network-view-colors-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';

/** The project colors of the stems, kept from one frame to the next. */
const tints = new Map();

/** The project color of a session, whatever its state. */
function tint(/** @type {any} */ v) {
  const name = String(v.sph.userData.col);
  let color = tints.get(name);
  if (!color) tints.set(name, color = v.colonne.material.color.clone().set(v.sph.userData.col));
  return color;
}

/** The period the screen holds. */
const period = () => /** @type {any} */ (graph).dernierOv?.window;

/** The instant at the top: the replayed one, else now, to the minute. */
function shownAt() {
  const minute = 60000, now = Math.floor(Date.now() / minute) * minute;
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(period(), replayCut(), now));
  return { now, at: slice ? Math.min(slice.finMs, now) : now };
}

/** Where the stem of a session stops at the instant shown (`forestEnd`). */
export function stemEnd(/** @type {any} */ sess) {
  const { now, at } = shownAt();
  return forestEnd(endOf(sess), at, forestSpan(sess.work_half_hours?.length || 0, now));
}

/** What the stems were last drawn from, and when they were last looked at. */
let drawn = '', looked = 0, seenAt = 0;

/**
 * The face view of the forest, over the stems. Set `odea_forest_old` in the browser's storage
 * to see the stems alone again.
 */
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

/** Set when the face view could not start or lost its context: the stems then stay. */
let broken = false;
const fail = (/** @type {unknown} */ error) => {
  broken = true;
  closeFace();
  console.warn('forest: the face view stopped', error);
};

/** Each frame: gives the face view what it shows. */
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
  const note = emptyNoteOf({ sessions: (window_.sessions || []).length, historyFailed: historyFailed() });
  const replaying = cut !== null;
  const { kinds, counts } = sieveCounts(replaying);
  g.filterBar?.update(counts, replaying);
  const keptSessions = matchingSessionCodes(
    networkFilter(),
    replaying,
    [...kinds].map(([n, list]) => [n.sess?.code || '', list]),
  );
  const model = { sessions: window_.sessions || [], works, fallback, tints, contexts, messages, threads, light: paletteScene().clair,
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
  feedForestNew();
  if (newOn()) feedT = setInterval(feedForestNew, FEED_MS);
}

bindForestNew({ wanted: forestNewWantedNow, sync: syncForestNew });
addEventListener('odea:network-filter', () => { if (forestNewWantedNow()) feedForestNew(); });

/**
 * The copies of the stems and the places of the lights, or null when they have not changed
 * since the last call.
 *
 * @param {any[]} columns the objects of the sessions, their columns placed and painted
 * @param {boolean} fresh no stem is on screen: give them whatever happened before
 */
export function forestCopies(columns, fresh) {
  // nothing on a stem changes faster than a fade: ten looks a second are enough, and at once
  // when the instant shown moves
  const { now, at } = shownAt(), look = Math.floor(performance.now() / 100);
  // a history never read is asked again, less and less often: the face view comes back with it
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
  // the nodes of ended sessions stand where their stems stop: the hours are read on the tallest
  const full = shown.reduce((most, s) => Math.max(most, s.top), 0);
  for (const s of shown) s.top = full;
  if (!fresh && key === drawn) return null;
  drawn = key;
  // a head stands out from its stem: toward white on a dark ground, toward black on a light one
  const ground = shown[0]?.color.clone().set(paletteScene().fond);
  const ink = shown[0]?.color.clone().setScalar(ground.r + ground.g + ground.b < 1.5 ? 1 : 0);
  return { ...forestLots(shown, now, at, ink, paletteScene().clair), full, at,
    span: forestSpan(shown[0]?.sess.work_half_hours?.length || 0, now) };
}
