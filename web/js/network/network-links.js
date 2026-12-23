/*
 * Odea v2 — the user's interface, network-links.js:
 * the lines of the Network view: material, color, temperature, width of a session–thread
 * line. Owner of the link materials.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { DA } from './network-style.js';
import { getNetworkLayers, threadLiveliness } from './network-view-state.js';
import { colorsHuman, colorsThread, paletteScene } from './network-palette.js';
import { g5LinkOpacity, g5LinkWidth, livelinessState, strokeTint, threadLineKind } from './network-pure.js';
import { rendered } from './network-renders.js';
import { graph } from './network-graph.js';
import { hasActiveSharing } from '../threads/share-pure.js';
import { humanThread } from './network-forces.js';
import { colorTemp } from './network-render-kit.js';
import { sessionWorks } from './network-session-state.js';

const da = /** @type {{ piste: string, trait: number, aura?: { k?: number, op?: number, jumeau?: number, coeur?: string } }} */ (DA);

/** Active Network layer toggles when sharing is active; null for solo users (no sharing UI). */
export function activeLayers(ov) {
  return hasActiveSharing(ov) ? getNetworkLayers() : null;
}

/** The color of an agent line: the heat of its thread, or at rest that of the thread itself. */
function restedColor(l, state) {
  return state === 'actif' ? colorTemp(linkTemp(l)) : colorsThread(state).aretes;
}

/** Kept for the frame loop, which still calls it: no arc or halo doubles a line. */
export function updateGlows() {}

/**
 * The session -> thread link: colored by the liveliness of its thread, dimmed if the
 * thread is off, dashed for a member without message (no more mute). A thin link (width 0)
 * renders as a `Line`: the only rendering carrying dashes. Materials are cached by (opacity,
 * state, hover): the library reassigns them at each update (`rhabiller`).
 */
export function linkMaterial(l) {
  const T = linkTemp(l);
  // the active thread bright, the rest set back; from the human to their threads, a thin
  // line in its color
  const state = livelinessState(livelinessOf(l.target && l.target.fil));
  let col;
  if (humanThread(l)) {
    const H = l.source && l.source.humain ? l.source : l.target;
    col = colorsHuman(H).a;
  } else col = restedColor(l, state);
  let op = g5LinkOpacity(/** @type {{ kind: string, state: string, member: boolean, dark: boolean }} */ ({ kind: threadLineKind(l.source, l.target), state, member: !!l.membre }));
  if (l.__absent) { op *= 0.15; col = paletteScene().hors; }  // not spoken yet
  else if (graph.hlNode) {
    const linked = graph.hlLinks ? graph.hlLinks.has(l) : false;
    if (!linked) { op *= 0.15; col = paletteScene().hors; }
    else { op = Math.min(1, op * 1.6); col = paletteScene().voisin; }
  }
  // in the city a guest's line runs across the scene to nothing readable: faint until a hover
  else if (rendered().city && !rendered().forest && (l.source?.invite || l.target?.invite)) op *= 0.2;
  if (l.__fondu !== undefined) op *= l.__fondu;   // a new line fades in
  if (l.__shown !== undefined) op *= l.__shown;   // the quick filter
  // the color and opacity of the line, read by the lines on the ground (`drawCityThreads`);
  // in dark, the material itself may whiten (Forge style J)
  l.__mat = { col, op };
  if (!l.membre && linkWidth(l) > 0 && paletteScene().additif
      && da.aura && da.aura.coeur && !graph.hlNode && !l.__absent) {
    col = da.aura.coeur;
  }
  const dashes = l.membre;
  const key = `${dashes ? 'd' : 'p'}${op.toFixed(3)}${col}`;
  let m = graph.linkMats && graph.linkMats.get(key);
  if (!m) {
    if (!graph.linkMats) graph.linkMats = new Map();
    m = dashes
      ? new graph.V.THREE.LineDashedMaterial({ color: col, transparent: true, opacity: op,
                                               dashSize: 1.6, gapSize: 1.1 })
      : new graph.V.THREE.MeshBasicMaterial({ color: col, transparent: true, opacity: op });
    m.userData.base = op;
    m.userData.chaud = !graph.hlNode && T >= 0.3;
    graph.linkMats.set(key, m);
  }
  return m;
}

export function linkColor(l) {
  if (l.__absent) return paletteScene().hors;
  if (graph.hlNode) {
    const linked = graph.hlLinks ? graph.hlLinks.has(l) : false;
    if (!linked) return paletteScene().hors; // outside the neighborhood: nearly off
    return paletteScene().voisin;
  }
  return colorTemp(linkTemp(l));
}

/**
 * The color of a line: the liveliness of its thread; in replay, if it carries its series,
 * its own heat capped by it.
 */
export function linkTemp(l) {
  return strokeTint(livelinessOf(l.target && l.target.fil), l.__temp);
}

/**
 * The liveliness of a scene thread, computed at each update (`updateGraph`): the diamond,
 * its lines and the legend read the same.
 */
export function livelinessOf(t) {
  if (!t) return 0;
  return t.__viv !== undefined ? t.__viv : threadLiveliness(t);
}

/**
 * Line width (`g5LinkWidth`); the hovered line thickens a little. A member line renders as a
 * dashed `Line`: its width stays the thin line one.
 */
export function linkWidth(l) {
  if (l.membre) return 0;
  // legible from afar: an active thread is followed by a thick line (more still from a
  // working session); the rest steps back; from the human to their threads, a thin line.
  // A guest's line follows the agents' rule (`threadLineKind`, `g5LinkWidth`).
  return g5LinkWidth({
    kind: threadLineKind(l.source, l.target),
    active: livelinessState(livelinessOf(l.target && l.target.fil)) === 'actif',
    working: !!(l.source && l.source.sess && sessionWorks(l.source.sess)),
    hovered: l === graph.hoverLink,
  }) * da.trait;   // width of the 3D style, same ratios
}
