// @ts-check

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { motionMs, ZOOM_EASE_MS } from './network-view-gestures-pure.js';
import {
  approachInstant, bandMove, bandShift, DISTANCE, easeToFrame, eyeOf, FLY_EASE_MS, flyStep, HOME, hourCandidates, hourStep, hourTicks,
  INSTANT_EASE_MS, levelOf, playedTo, rayToPlane, skyTarget, clamp, UNIT, zoomAround, zoomStep,
} from './network-forest-camera-pure.js';
import { focusStep, viewShown } from './network-forest-look-pure.js';
import { frameOfChoice, pickAt, projectOf, screenOf } from './network-forest-picking.js';
import { cacheLifetimeMinutes } from './network-signs-pure.js';
import { hourLabel, zoneOffsetMs } from './network-forest-data-pure.js';
import { createBar } from './network-forest-bar.js';
import { bindCamera } from './network-forest-gestures.js';
import { REDUCED } from './network-palette.js';
import { buildColumnsMesh, chainsOf, columnStates, lifeAt, rgbOfHex } from './network-forest-columns-pure.js';
import { livesOf, periodStartOf } from './network-forest-model-pure.js';
import { placesOfText, placesStep, placesToText, placingOf } from './network-forest-kept-places-pure.js';
import { disposeColumns, makeColumns, setColumns, setInstant, setStates } from './network-forest-columns.js';
import { activity } from './network-forest-activity.js';
import { discussionModel, islandsOf, messagesStamp } from './network-forest-messages-pure.js';
import { disposeMessages, frameMessages, makeMessages, setChoice, setHalos, setMessages } from './network-forest-messages.js';
import { disposeHeads, frameHeads, makeHeads } from './network-forest-heads.js';
import { PLACE_EVERY_MS } from './network-forest-names-pure.js';
import { candidatesOf, followNames, layoutNames, makeNames } from './network-forest-names.js';
import { toolOf } from './network-identity-pure.js';
import { haloValues, headsAt, workingAt } from './network-forest-heads-pure.js';
import { linksOf } from './network-forest-choice-pure.js';
import { columnLit, filterDiscussion, filterSignature, keptColumnRoots, keptPick } from './network-forest-filter-pure.js';
import { lightNameColor } from './network-view-colors-pure.js';
export { NAME_RETURN_WAIT_MS } from './network-view-names-pure.js';
import { lives } from './network-forest-time.js';

/** @type {any} */
let view = null;

const PLACES_KEY = 'odea_forest_new_lineages';
const GAP = 90;
const RESIDE_MS = 500;
const MINUTE = 60000;
const BUILD_MS = 5 * MINUTE;

/** @returns {string} */
function groundColor() {
  return getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim() || 'black';
}


/**
 * @param {any} v
 */
function resize(v) {
  const w = v.root.clientWidth, h = v.root.clientHeight;
  if (w < 1 || h < 1 || `${w}x${h}` === v.size) return;
  v.size = `${w}x${h}`;
  v.width = w;
  v.height = h;
  v.renderer.setSize(w, h);
  v.camera.aspect = w / h;
  v.camera.updateProjectionMatrix();
}

/**
 * @param {any} v
 * @param {number} minute
 */
function setGoal(v, minute) {
  v.state.goal = clamp(minute, v.first, 0);
}

/**
 * @param {any} v
 * @param {boolean} on
 */
function play(v, on) {
  const s = v.state;
  if (on && s.at > -5) s.at = s.goal = v.first + 100;
  s.play = on;
}

/**
 * @param {any} v
 * @param {number} now
 * @param {number} focusY
 */
function drawHours(v, now, focusY) {
  const s = v.state;
  const lang = currentAppLanguage();
  const pixels = Math.abs(screenOf(v, s.x, s.y, s.z).y - screenOf(v, s.x, s.y + 100, s.z).y) / 100;
  const step = hourStep(pixels);
  const nowY = screenOf(v, s.x, focusY, s.z).y;
  const ticks = hourTicks(hourCandidates(v.first, s.at, step, now, zoneOffsetMs(now)), (m) => screenOf(v, s.x, levelOf(m), s.z).y, nowY, v.height);
  const kept = new Set();
  for (const tick of ticks) {
    let el = v.ticks.get(tick.minute);
    if (!el) {
      el = document.createElement('span');
      el.className = 'forest-new-hour';
      v.labels.append(el);
      v.ticks.set(tick.minute, el);
    }
    const text = hourLabel(tick.minute, now, lang);
    if (el.textContent !== text) el.textContent = text;
    el.style.top = `${tick.y}px`;
    kept.add(tick.minute);
  }
  for (const [minute, el] of v.ticks) {
    if (kept.has(minute)) continue;
    el.remove();
    v.ticks.delete(minute);
  }
  const text = `${hourLabel(Math.round(s.at), now, lang)} —`;
  if (v.instantEl.textContent !== text) v.instantEl.textContent = text;
  v.instantEl.style.top = `${nowY}px`;
}

/**
 * @param {any} v
 * @param {number} minute the present minute, in milliseconds
 */
function updateInstant(v, minute) {
  const s = v.state;
  setInstant(v.columnsView, levelOf(s.at), s.d, ((v.builtAt - minute) / MINUTE) * UNIT);
  const seconds = Math.round(s.at * 60);
  const key = `${seconds}|${minute}|${v.columnsEpoch}|${v.choiceKey}|${v.filterKey || ''}`;
  if (key === v.statesKey) return;
  v.statesKey = key;
  const links = linksAt(v, minute + seconds * 1000);
  const hasChoice = v.currentChoice !== null;
  setStates(v.columnsView, columnStates(v.columns, minute + seconds * 1000, minute, (code) => v.colour.get(code) ?? null,
    (root) => columnLit(root, links.people.get(root) ?? 0, v.keptColumns ?? null, hasChoice)));
}

/**
 * @param {any} v
 * @param {number} now
 */
function step(v, now) {
  const s = v.state;
  const dt = v.last ? now - v.last : 16;
  v.last = now;
  if (s.play) {
    s.goal = playedTo(s.goal, dt);
    if (s.goal === 0) s.play = false;
    s.at = s.goal;
  }
  s.goal = clamp(s.goal, v.first, 0);
  if (s.fly) {
    const next = flyStep(s, s.fly, dt, motionMs(REDUCED, FLY_EASE_MS));
    Object.assign(s, next.camera);
    if (next.arrived) s.fly = null;
  }
  if ((s.pick ?? null) !== v.focus) {
    v.focus = s.pick ?? null;
    s.frameTo = v.focus === null ? null : frameOfChoice(v, v.focus);
  }
  if (s.frameTo && easeToFrame(s, s.frameTo, dt, motionMs(REDUCED, FLY_EASE_MS))) s.frameTo = null;
  const focusY = levelOf(s.at);
  if (s.zoomLeft !== 0) {
    const z = zoomStep(s.d, s.zoomLeft, dt, motionMs(REDUCED, ZOOM_EASE_MS));
    Object.assign(s, zoomAround(s, s.zoomPivot || { x: s.x, y: focusY, z: s.z }, z.factor, focusY));
    s.d = z.distance;
    s.zoomLeft = z.left;
    if (!z.left) s.zoomPivot = null;
  }
  s.at = approachInstant(s.at, s.goal, dt, motionMs(REDUCED, INSTANT_EASE_MS));
  resize(v);
  placeCamera(v);
  const p = screenOf(v, s.x, levelOf(s.at), s.z).y / v.height;
  const shift = bandShift(p);
  if (shift !== 0) {
    const px = (screenOf(v, s.x, s.y, s.z).y - screenOf(v, s.x, s.y + 100, s.z).y) / 100;
    if (Math.abs(px) > 1e-6) {
      bandMove(s, s.frameTo, shift * v.height / px);
    }
  }
  placeCamera(v);
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE;
  if (v.model && now - v.built >= RESIDE_MS) {
    v.built = now;
    buildModel(v, Math.floor(Date.now() / BUILD_MS) * BUILD_MS);
  }
  updateInstant(v, minute);
  if (v.msg) frameMessages(v.msg, { atMs: minute + s.at * MINUTE, at: levelOf(s.at), dist: s.d, width: v.width, height: v.height,
    focus: v.fk, dt, reduced: REDUCED, works: worksByRepo(v, minute + s.at * MINUTE, minute), linked: linksAt(v, minute + s.at * MINUTE).threads });
  headsFrame(v, minute + s.at * MINUTE, levelOf(s.at), minute);
  focusFrame(v, dt, s.pick ?? null);
  namesFrame(v, minute + s.at * MINUTE, levelOf(s.at), s, minute);
  v.renderer.render(v.scene, v.camera);
  drawHours(v, minute, levelOf(s.at));
  v.bar.update({ first: v.first, goal: s.goal, at: s.at, playing: s.play, lang: currentAppLanguage(), nowMs: minute });
}

/**
 * @param {any} v
 */
function placeCamera(v) {
  const e = eyeOf(v.state);
  v.camera.position.set(e.x, e.y, e.z);
  v.camera.lookAt(v.state.x, v.state.y, v.state.z);
  v.camera.updateMatrixWorld(true);
}


/**
 * @param {any} v
 * @param {number} dt
 * @param {string | null} pick the chosen object
 */
function focusFrame(v, dt, pick) {
  const target = pick ? 1 : 0;
  v.fk = focusStep(v.fk, target, dt, REDUCED);
  const choice = pick === null ? null : pick.startsWith('thread:') ? { thread: Number(pick.slice(7)), root: null } : { thread: null, root: pick };
  const key = pick === null ? '' : pick;
  if (key !== v.choiceKey) {
    v.choiceKey = key;
    v.currentChoice = choice;
    if (v.msg) setChoice(v.msg, choice ?? { thread: null, root: null });
  }
  if (v.columnsView) v.columnsView.shared.uFocus.value = v.fk;
  if (v.heads) v.heads.uniforms.uFocus.value = v.fk;
}

/**
 * @param {any} v
 * @param {number} atMs the instant looked at
 * @returns {import('./network-forest-choice-pure.js').Links} the links of the choice at the instant
 */
function linksAt(v, atMs) {
  return linksOf(v.currentChoice || { thread: null, root: null }, v.msg ? v.msg.threads : [], atMs);
}

/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @returns {{ x: number, y: number, z: number } | null} the ground point under a pixel of the screen
 */
function pointAt(v, x, y) {
  const r = v.root.getBoundingClientRect();
  const ndc = new v.THREE.Vector3(((x - r.left) / r.width) * 2 - 1, -((y - r.top) / r.height) * 2 + 1, 0.5).unproject(v.camera);
  const origin = v.camera.position;
  const direction = ndc.sub(origin).normalize();
  return rayToPlane(origin, direction, levelOf(v.state.at));
}

/**
 * @param {any} THREE
 * @param {HTMLElement} host
 * @param {(error: unknown) => void} fail
 * @returns {any}
 */
function newView(THREE, host, fail) {
  const root = document.createElement('div');
  root.className = 'forest-new';
  const renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(Math.min(2, devicePixelRatio));
  renderer.setClearColor(new THREE.Color(groundColor()), 1);
  const labels = document.createElement('div');
  labels.className = 'forest-new-hours';
  const sky = document.createElement('button');
  sky.type = 'button';
  sky.className = 'forest-new-sky';
  sky.textContent = tp('net.forest_from_above');
  const note = document.createElement('p');
  note.className = 'forest-new-note';
  note.hidden = true;
  note.setAttribute('role', 'status');
  /** @type {any} */
  const v = {
    THREE, root, renderer, labels, sky, scene: new THREE.Scene(), camera: new THREE.PerspectiveCamera(36, 1, 8, 30000),
    state: { ...HOME, at: 0, goal: 0, play: false, fly: null, frameTo: null, zoomLeft: 0, zoomPivot: null, pick: null },
    first: -840, ticks: new Map(), frame: 0, last: 0, size: '', width: 1, height: 1, fail, unbind: () => {}, running: false, note,
  };
  v.bar = createBar({
    seek: (minute) => { play(v, false); setGoal(v, minute); },
    play: () => play(v, !v.state.play),
    now: () => { play(v, false); setGoal(v, 0); },
  });
  v.columnsView = makeColumns(THREE);
  v.scene.add(v.columnsView.group);
  v.columns = [];
  v.colour = new Map();
  v.builtAt = Math.floor(Date.now() / BUILD_MS) * BUILD_MS;
  v.focus = null;
  v.signature = '';
  v.columnsEpoch = 0;
  v.statesKey = '';
  v.instantEl = document.createElement('span');
  v.instantEl.className = 'forest-new-instant';
  labels.append(v.instantEl);
  v.model = null;
  v.built = -Infinity;
  v.places = placesOfText(localStorage.getItem(PLACES_KEY));
  v.savedPlaces = placesToText(v.places);
  v.names = makeNames(root);
  v.fk = 0;
  v.currentChoice = null;
  v.choiceKey = null;
  v.keptColumns = null;
  v.filterKey = '';
  v.modelFilterKey = '';
  v.heads = null;
  root.append(renderer.domElement, labels, sky, note, v.bar.el);
  v.unbind = bindCamera(root, v.state, {
    aim: (x, y) => pointAt(v, x, y),
    height: () => v.height,
    pick: (/** @type {number} */ x, /** @type {number} */ y) => pickAt(v, x, y),
    play: () => play(v, !v.state.play),
    pinch: (ratio, x, y) => {
      const s = v.state, focusY = levelOf(s.at);
      const d = clamp(s.d * ratio, DISTANCE.min, DISTANCE.max);
      Object.assign(s, zoomAround(s, pointAt(v, x, y) || { x: s.x, y: focusY, z: s.z }, d / s.d, focusY));
      s.d = d;
      s.fly = null;
      s.frameTo = null;
    },
    shown: () => viewShown(root),
  });
  sky.addEventListener('click', () => { v.state.fly = skyTarget(v.state, levelOf(v.state.at)); v.state.frameTo = null; });
  renderer.domElement.addEventListener('webglcontextlost', () => { if (view === v) fail(new Error('context lost')); });
  host.append(root);
  startLoop(v);
  return v;
}

/**
 * @param {any} v
 */
function startLoop(v) {
  v.running = true;
  v.frame = requestAnimationFrame((now) => tick(v, now));
}

/**
 * @param {any} v
 * @param {number} now
 */
function tick(v, now) {
  if (view !== v) return;
  if (!viewShown(v.root)) {
    v.running = false;
    v.last = 0;
    return;
  }
  v.frame = requestAnimationFrame((next) => tick(v, next));
  try {
    step(v, now);
  } catch (error) {
    v.fail(error);
  }
}

/** @param {[number, number, number] | null | undefined} rgb @param {boolean} light */
function nameRgbOf(rgb, light) {
  if (!light || !rgb) return rgb;
  const hex = `#${rgb.map((c) => Math.round(c * 255).toString(16).padStart(2, '0')).join('')}`;
  const lightHex = lightNameColor(hex);
  return (lightHex && rgbOfHex(lightHex)) || rgb;
}

/** @param {HTMLElement} el @param {string | null} key */
function setNote(el, key) {
  el.hidden = !key;
  el.classList.toggle('forest-new-note-centre', key === 'net.forest_empty_none');
  const text = key ? tp(key) : '';
  if (el.textContent !== text) el.textContent = text;
}

/** @param {HTMLElement} host @param {string | null} key */
export function setHostNote(host, key) {
  const el = /** @type {HTMLElement | null} */ (host.querySelector(':scope > .forest-new-note'));
  if (!key) {
    el?.remove();
    return;
  }
  const note = el || document.createElement('p');
  if (!el) {
    note.className = 'forest-new-note forest-new-note-host';
    note.setAttribute('role', 'status');
    host.append(note);
  }
  setNote(note, key);
}

/**
 * @param {{ THREE: any, host: HTMLElement, first: number, fail: (error: unknown) => void, model?: any }} input
 * @returns {boolean}
 */
export function frameForestNew(input) {
  if (view && view.root.parentNode !== input.host) closeForestNew();
  if (!view) {
    try {
      view = newView(input.THREE, input.host, input.fail);
    } catch (error) {
      input.fail(error);
      return false;
    }
    document.documentElement.classList.add('forest-new-on');
  }
  view.first = input.first;
  view.model = input.model || null;
  const nextModelFilter = filterSignature(input.model?.keptSessions ?? null);
  if (nextModelFilter !== view.modelFilterKey) {
    view.modelFilterKey = nextModelFilter;
    view.built = -Infinity;
    view.names.layAt = -Infinity;
  }
  const light = !!input.model?.light;
  if (view.clearLight !== light) {
    view.clearLight = light;
    view.renderer.setClearColor(new view.THREE.Color(groundColor()), 1);
  }
  setNote(view.note, input.model?.note ?? null);
  if (!view.running) startLoop(view);
  return true;
}

/**
 * @param {any} v
 * @param {number} nowMs the instant the geometry is built for: five-minute steps, see updateInstant
 */
function buildModel(v, nowMs) {
  v.builtAt = nowMs;
  const m = v.model;
  /** @type {Map<string, any>} */
  const sorted = new Map();
  const readers = {
    contextOf: (/** @type {string} */ code) => {
      if (!sorted.has(code)) sorted.set(code, [...(m.contexts.get(code) || new Map())].sort((a, b) => a[0] - b[0]));
      return sorted.get(code);
    },
    activityOf: (/** @type {number} */ id) => activity.get(id) || [],
    lifetimeOf: (/** @type {string} */ type) => cacheLifetimeMinutes(type),
    worksOf: (/** @type {string} */ code) => m.works.get(code) === true,
  };
  const chains = chainsOf(livesOf(m.sessions, lives, readers));
  const lineageOf = new Map();
  for (const chain of chains) for (const l of chain) lineageOf.set(l.code, chain[0].code);
  const newcomers = chains.map((chain) => ({ id: chain[0].code, launcherId: lineageOf.get(chain[0].sess.live_launcher_code) ?? null }));
  /** @type {Map<string, { x: number, z: number }>} */
  const fallback = new Map();
  for (const chain of chains) {
    const place = chain.map((l) => m.fallback.get(l.code)).find((p) => p);
    if (place) fallback.set(chain[0].code, place);
  }
  const placing = placingOf(m.crown, m.lives);
  const step = placesStep(v.places, placing, newcomers, fallback, GAP);
  v.places = step.kept;
  v.shownPlaces = step.shown;
  const text = placesToText(v.places);
  if (placing.save && text !== v.savedPlaces) {
    localStorage.setItem(PLACES_KEY, text);
    v.savedPlaces = text;
  }
  const columns = [];
  for (const chain of chains) {
    const place = step.shown.get(chain[0].code);
    if (place) columns.push({ chain, place });
  }
  /** @type {Map<string, [number, number, number] | null>} */
  const colour = new Map();
  for (const { chain } of columns) {
    for (const l of chain) {
      const hex = m.tints.get(l.sess.repo);
      if (hex) colour.set(l.code, rgbOfHex(hex));
    }
  }
  const from = periodStartOf(nowMs, v.first, BUILD_MS);
  v.colour = colour;
  if (v.columnsView.light !== !!m.light) {
    disposeColumns(v.columnsView);
    v.scene.remove(v.columnsView.group);
    v.columnsView = makeColumns(v.THREE, !!m.light);
    v.scene.add(v.columnsView.group);
    v.signature = '';
  }
  const signature = `${nowMs}|${from}|${m.light ? 1 : 0}|${columns.map(({ chain, place }) => `${chain[0].code}@${place.x},${place.z}:${chain.map((l) =>
    `${l.code},${l.startMs},${l.endMs},${l.hibernatedMs},${l.wokenMs},${l.successorCode},${l.efforts.length},${l.context.length},${l.activity.length},${colour.get(l.code)},${l.levelFrom},${l.sess?.level}`).join('/')}`).join(';')}`;
  if (signature !== v.signature) {
    v.signature = signature;
    const mesh = buildColumnsMesh(columns, { nowMs, from, rgbOf: (code) => colour.get(code) ?? null });
    setColumns(v.columnsView, mesh, columns.length);
    v.columnsEpoch += 1;
    v.statesKey = '';
  }
  v.columns = columns;
  v.keptColumns = keptColumnRoots(columns, m.keptSessions ?? null);
  v.filterKey = filterSignature(v.keptColumns);
  v.columnsView.shared.uFilter.value = v.keptColumns ? 1 : 0;
  if (v.heads) v.heads.uniforms.uFilter.value = v.keptColumns ? 1 : 0;
  buildMessagesOf(v, { chains, colour, placed: step.shown, minute: Math.floor(Date.now() / MINUTE) * MINUTE });
  if (v.state.pick) v.state.pick = keptPick(v.state.pick, v.keptColumns, v.msg ? v.msg.threads : []);
}

/**
 * @param {any} v
 * @param {{ chains: any[][], colour: Map<string, [number, number, number] | null>, placed: Map<string, { x: number, z: number }>, minute: number }} input
 */
function buildMessagesOf(v, input) {
  const m = v.model;
  const signature = `${input.minute}|${m.light ? 1 : 0}|${v.signature}|${v.filterKey}|${messagesStamp(m.messages.values())}`;
  if (signature === v.messagesSignature) return;
  v.messagesSignature = signature;
  if (!v.msg || v.msg.light !== !!m.light) {
    if (v.msg) disposeMessages(v.msg);
    v.msg = makeMessages(v.THREE, !!m.light, scenePalette());
    v.msg.choice = v.currentChoice || null;
    v.scene.add(v.msg.group);
  }
  const raw = discussionModel({ messages: m.messages.values(), chains: input.chains, nowMs: input.minute, placeOf: (/** @type {string} */ root) => input.placed.get(root) });
  const discussion = filterDiscussion(raw, v.keptColumns ?? null);
  v.births = discussion.births;
  /** @type {{ repo: string, x: number, z: number, R: number, rgb: [number, number, number] }[]} */
  const islands = [];
  const shapes = m.note === 'net.forest_history_failed' ? [] : islandsOf(v.columns.map((/** @type {any} */ c) => ({ repo: c.chain[0].sess.repo, x: c.place.x, z: c.place.z })));
  for (const isl of shapes) {
    const hex = m.tints.get(isl.repo);
    const rgb = hex ? rgbOfHex(hex) : null;
    if (rgb) islands.push({ ...isl, rgb });
  }
  setMessages(v.msg, { nowMs: input.minute, placeOf: (/** @type {string} */ root) => input.placed.get(root),
    rgbOf: (/** @type {string} */ root) => input.colour.get(root) ?? null, threads: discussion.threads, births: discussion.births,
    humans: discussion.humans, islands });
}

/**
 * @returns {{ wax: number[], gold: number[], mint: number[], dark: number[] }} the colours of the scene, read from its tokens
 */
function scenePalette() {
  const style = getComputedStyle(document.documentElement);
  const rgb = (/** @type {string} */ name) => rgbOfHex(style.getPropertyValue(name).trim()) ?? [0, 0, 0];
  return { wax: rgb('--view-scene-trace'), gold: rgb('--view-scene-gold'), mint: rgb('--view-scene-mint'), dark: rgb('--view-scene-dark') };
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} at the height of the instant
 * @param {number} nowMs the present
 */
function headsFrame(v, atMs, at, nowMs) {
  if (!v.heads || v.heads.light !== !!v.model.light) {
    if (v.heads) disposeHeads(v.heads);
    v.heads = makeHeads(v.THREE, !!v.model.light, scenePalette());
    v.scene.add(v.heads.group);
  }
  const kept = v.keptColumns ?? null;
  v.heads.uniforms.uFilter.value = kept ? 1 : 0;
  const rawLit = linksAt(v, atMs).people;
  const hasChoice = v.currentChoice !== null;
  const lit = new Map(v.columns.map((/** @type {any} */ c) => {
    const root = c.chain[0].code;
    return [root, columnLit(root, rawLit.get(root) ?? 0, kept, hasChoice)];
  }));
  const heads = headsAt(v.columns, { atMs, at, works: workingAt(v.columns, atMs, nowMs), lit,
    rgbOf: (/** @type {string} */ code) => v.colour.get(code) ?? null, toolOf });
  frameHeads(v.heads, heads, v.width, v.height);
  if (v.msg) setHalos(v.msg, haloValues(heads, Math.max(v.fk, kept ? 1 : 0)));
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} at
 * @param {any} s the state of the view
 * @param {number} nowMs the present
 */
function namesFrame(v, atMs, at, s, nowMs) {
  const project = (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ z) => projectOf(v, x, y, z);
  if (Date.now() - v.names.layAt >= PLACE_EVERY_MS) {
    const data = { atMs, at, camera: v.camera.position, distance: s.d, width: v.width, height: v.height, columns: v.columns,
      threads: v.msg ? v.msg.threads : [], subjects: v.model.threads, islands: v.msg ? v.msg.islands.map((/** @type {any} */ i) => ({ ...i, rgb: nameRgbOf(i.rgb, v.model.light) })) : [],
      works: workingAt(v.columns, atMs, nowMs), chosen: s.pick ?? null, links: linksAt(v, atMs), keptColumns: v.keptColumns ?? null, chrome: chromeBoxes(v) };
    const cand = candidatesOf(v.names, data, project);
    layoutNames(v.names, { inputs: cand.inputs, reserved: cand.reserved, width: v.width, height: v.height, distance: s.d,
      nowMs: Date.now() }, project);
  }
  followNames(v.names, project);
}

/**
 * @param {any} v
 * @returns {{ x: number, y: number, w: number, h: number }[]} the boxes of the buttons over the view, in its pixels, kept free of names
 */
function chromeBoxes(v) {
  const r = v.root.getBoundingClientRect();
  return [v.sky, ...document.querySelectorAll('#view-reseau .graph-tools')].map((el) => el.getBoundingClientRect())
    .filter((k) => k.width > 0).map((k) => ({ x: k.left - r.left, y: k.top - r.top, w: k.width, h: k.height }));
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} nowMs the present
 * @returns {Map<string, number>} the sessions at work in each project at the instant
 */
function worksByRepo(v, atMs, nowMs) {
  const works = workingAt(v.columns, atMs, nowMs);
  const out = new Map();
  for (const c of v.columns) {
    const life = lifeAt(c.chain, atMs);
    if (life && works.get(life.code) === true) out.set(c.chain[0].sess.repo, (out.get(c.chain[0].sess.repo) || 0) + 1);
  }
  return out;
}

export function closeForestNew() {
  const v = view;
  if (!v) return;
  view = null;
  cancelAnimationFrame(v.frame);
  v.unbind();
  disposeColumns(v.columnsView);
  if (v.msg) disposeMessages(v.msg);
  if (v.heads) disposeHeads(v.heads);
  v.names.layer.remove();
  v.renderer.dispose();
  v.renderer.forceContextLoss();
  v.root.remove();
  v.ticks.clear();
  document.documentElement.classList.remove('forest-new-on');
}
