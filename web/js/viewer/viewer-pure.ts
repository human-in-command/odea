// Coordinates relative to view center except isInImage (top-left); ImageState is { z, x, y } from view center.

import { tp } from '../i18n/i18n-pure.ts';

export type ViewerImage = {
  id: number | string;
  type?: string;
  created_at?: string;
  name?: string;
  titre?: string;
  auteur?: unknown;
  bloc?: string | null;
  panelId?: number | null;
  block?: { caption?: unknown } | null;
  message_id?: number | null;
  render?: () => unknown;
  rank?: number | null;
  total?: number;
  [key: string]: unknown;
};

export type ImageSize = { w: number; h: number; max: number };
export type ImageState = { z: number; x: number; y: number };
export type ViewerChoice = { cle?: string; key?: string };

export const ZOOM_MAX = 6;
export const ZOOM_DOUBLE = 2.5;
// Relative to fitted (1.0): lets small enlarged images zoom back down to real size or 0.25x.
export const ZOOM_MIN = 0.25;
const ENLARGED_MAX = 2;
const IMAGE = /^image\/(png|jpeg|gif|webp)$/;

function order(a: ViewerImage, b: ViewerImage): number {
  return (Date.parse(a.created_at || '') || 0) - (Date.parse(b.created_at || '') || 0) || Number(a.id) - Number(b.id);
}

export function mergeImages(olderOnes: Array<Partial<ViewerImage>> | null | undefined, newEntries: Array<Partial<ViewerImage>> | null | undefined): ViewerImage[] {
  const par: Map<number | string, ViewerImage> = new Map();
  for (const p of [...(olderOnes || []), ...(newEntries || [])]) {
    if (!p || !IMAGE.test(p.type || '')) continue;
    const id = p.id as number | string;
    const seen = par.get(id) || ({ id } as ViewerImage);
    const x: ViewerImage = { ...seen };
    for (const [k, v] of Object.entries(p)) if (v !== undefined && v !== null) x[k] = v;
    par.set(id, x);
  }
  return [...par.values()].sort(order);
}

export function indexById(list: ViewerImage[] | null | undefined, id: number | string): number {
  return (list || []).findIndex((p) => p.id === id);
}

export function neighbor(i: number, n: number, direction: number): number | null {
  const j = i + direction;
  return i >= 0 && j >= 0 && j < n ? j : null;
}

export function isVideo(p: { type?: string | null } | null | undefined): boolean {
  return /^video\//.test((p && p.type) || '');
}

const onVideo = (target: { closest?: (selector: string) => unknown } | null | undefined) => !!(target && target.closest && target.closest('video, audio'));

export function pressIsForTheControl(target: { closest?: (selector: string) => unknown } | null | undefined): boolean {
  return !!(target && target.closest && target.closest('button, video, .video-doc'));
}

export function videoKeepsKey(target: { closest?: (selector: string) => unknown } | null | undefined, key: string): boolean {
  return (key === 'ArrowLeft' || key === 'ArrowRight') && onVideo(target);
}

export function counter(i: number, n: number): string {
  return i >= 0 && n > 1 ? `${i + 1} / ${n}` : '';
}

export function deckCounter(i: number, n: number, following: ViewerImage | null | undefined): string {
  if (!(i >= 0) || !(n > 1)) return '';
  const t = tp('visio.deck_counter', { i: i + 1, n });
  const s = following ? imageTitle(following).trim() : '';
  return s ? tp('visio.deck_next', { t, s }) : t;
}

export function caption(p: { name?: string } | null | undefined, author: string | null | undefined, whenAt: string | null | undefined): string {
  return [p && p.name, author, whenAt].filter(Boolean).join(' · ');
}

export function imageTitle(p: { titre?: string; name?: string } | null | undefined): string {
  return (p && (p.titre || p.name)) || '';
}

export function answerPossible(p: { message_id?: number | null } | null | undefined): boolean {
  return !!(p && p.message_id);
}

/** At least 2x real size so large boards on phone screens remain readable. */
export function zoomMax(size: { w: number } | null | undefined, nw: number): number {
  if (!size || !(size.w > 0) || !(nw > 0)) return ZOOM_MAX;
  return Math.max(ZOOM_MAX, (2 * nw) / size.w);
}

export function clamp(z: number, max = ZOOM_MAX): number {
  if (!(z >= ZOOM_MIN)) return ZOOM_MIN;
  return z > max ? max : z;
}

export function toggleZoom(z: number, max = ZOOM_MAX): number {
  return Math.abs(z - 1) <= 0.05 ? Math.min(ZOOM_DOUBLE, max) : 1;
}

export function wheelZoom(z: number, deltaY: number, mode: number, max = ZOOM_MAX): number {
  const k = mode === 1 ? 0.05 : mode === 2 ? 0.5 : 0.0015;
  return clamp(z * Math.exp(-deltaY * k), max);
}

export function fittedSize(nw: number, nh: number, vw: number, vh: number): ImageSize {
  if (!(nw > 0) || !(nh > 0)) return { w: vw, h: vh, max: ZOOM_MAX };
  const k = Math.min(vw / nw, vh / nh, ENLARGED_MAX);
  const t = { w: nw * k, h: nh * k };
  return { ...t, max: zoomMax(t, nw) };
}

function bound(v: number, max: number): number {
  return v > max ? max : v < -max ? -max : v;
}

export function limitTo(e: ImageState, size: ImageSize, view: { w: number; h: number }): ImageState {
  const z = clamp(e.z, size.max);
  const mx = Math.max(0, (size.w * z - view.w) / 2);
  const my = Math.max(0, (size.h * z - view.h) / 2);
  return { z, x: bound(e.x, mx) + 0, y: bound(e.y, my) + 0 };
}

export function zoomAround(e: ImageState, z1: number, focusPoint: { x: number; y: number }, size: ImageSize, view: { w: number; h: number }): ImageState {
  const z = clamp(z1, size.max);
  const r = z / e.z;
  return limitTo({ z, x: focusPoint.x - (focusPoint.x - e.x) * r, y: focusPoint.y - (focusPoint.y - e.y) * r },
    size, view);
}

export function distance(a: { x: number; y: number }, b: { x: number; y: number }): number { return Math.hypot(a.x - b.x, a.y - b.y); }
export function middle(a: { x: number; y: number }, b: { x: number; y: number }): { x: number; y: number } { return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; }

export function pinch(dep: ImageState & { d: number; m: { x: number; y: number } }, d1: number, m1: { x: number; y: number }, size: ImageSize, view: { w: number; h: number }): ImageState {
  const z = clamp(dep.z * (dep.d > 0 ? d1 / dep.d : 1), size.max);
  const r = z / dep.z;
  return limitTo({ z, x: m1.x - (dep.m.x - dep.x) * r, y: m1.y - (dep.m.y - dep.y) * r },
    size, view);
}

export function doubleTap(before: { t: number; x: number; y: number } | null | undefined, after: { t: number; x: number; y: number }, ms = 350, px = 30): boolean {
  return !!before && after.t - before.t <= ms && Math.hypot(after.x - before.x, after.y - before.y) <= px;
}

export function decision(dx: number, dy: number, view: { w: number; h: number }): string {
  const sx = Math.max(60, view.w * 0.18);
  const sy = Math.max(80, view.h * 0.12);
  if (dy > sy && dy > Math.abs(dx) * 1.2) return 'fermer';
  if (Math.abs(dx) > sx && Math.abs(dx) > Math.abs(dy) * 1.2) return dx < 0 ? 'suivant' : 'precedent';
  return 'rien';
}

export function isInImage(p: { x: number; y: number }, e: ImageState, size: { w: number; h: number }, view: { w: number; h: number }): boolean {
  const halfWidth = (size.w * e.z) / 2;
  const halfH = (size.h * e.z) / 2;
  const cx = view.w / 2 + e.x;
  const cy = view.h / 2 + e.y;
  return Math.abs(p.x - cx) <= halfWidth && Math.abs(p.y - cy) <= halfH;
}

/** Leave margin around fitted image so Odea screenshots stay distinct from the app, plus arrow room on desktop. */
export function margins(mouse: boolean): { x: number; y: number } {
  return mouse ? { x: 76, y: 20 } : { x: 12, y: 12 };
}

export function sizeWithMargins(nw: number, nh: number, vw: number, vh: number, m: { x: number; y: number }): ImageSize {
  return fittedSize(nw, nh, Math.max(1, vw - 2 * m.x), Math.max(1, vh - 2 * m.y));
}

export type DeckBlock = {
  id?: number | string;
  type?: string;
  archived?: boolean;
  panel?: number | string | null;
  heading?: unknown;
  description?: unknown;
  version?: number;
  author?: string | null;
  modified_at?: string;
  created_at?: string;
};

export type DeckRemark = {
  block?: number | string;
  body?: unknown;
  author?: string | null;
  created_at?: string;
  id?: number;
};

export function blockContext(blocks: DeckBlock[] | null | undefined, remarks: DeckRemark[] | null | undefined, blockId: number | string): { section: { titre: string; texte: string } | null; remarks: DeckRemark[] } {
  let section: DeckBlock | null = null;
  let panelId: number | string | null = null;
  for (const b of blocks || []) {
    if (!b) continue;
    if (b.type === 'section' && !b.archived) section = b;
    if (b.id === blockId) {
      panelId = b.panel != null ? b.panel : null;
      break;
    }
  }
  const s = section ? {
    titre: (typeof section.heading === 'string' ? section.heading : '').trim(),
    texte: (typeof section.description === 'string' ? section.description : '').trim(),
  } : null;
  const rs = (remarks || []).filter((r) => r && (r.block === blockId || (panelId !== null && r.block === panelId)) && String(r.body || '').trim())
    .sort((a, b) => (Date.parse(a.created_at || '') || 0) - (Date.parse(b.created_at || '') || 0) || Number(a.id || 0) - Number(b.id || 0));
  return { section: s && (s.titre || s.texte) ? s : null, remarks: rs };
}

const DEFAULT_VIEWER_LETTERS: Record<string, string> = { kept: 'G', to_redo: 'R', discarded: 'E' };

export function isDefaultChoiceSet(choices: ViewerChoice[] | null | undefined): boolean {
  if (!Array.isArray(choices) || choices.length !== 3) return false;
  const keys = new Set(choices.map((c) => c && (c.cle || c.key)));
  return keys.size === 3 && keys.has('kept') && keys.has('to_redo') && keys.has('discarded');
}

export function viewerChoiceShortcut(choice: ViewerChoice | null | undefined, index: number, allChoices: ViewerChoice[] | null | undefined): string {
  const key = (choice && (choice.cle || choice.key)) || '';
  if (isDefaultChoiceSet(allChoices) && DEFAULT_VIEWER_LETTERS[key]) {
    return DEFAULT_VIEWER_LETTERS[key];
  }
  return String(index + 1);
}

/** Letters map only to the default 3 choices; custom choices use digits 1-4. */
export function viewerKeyStroke(key: string | null | undefined, choices: ViewerChoice[] | null | undefined): { status: string | undefined } | null {
  if (!Array.isArray(choices) || !choices.length) return null;
  const k = key && key.length === 1 ? key.toLowerCase() : '';
  if (/^[1-4]$/.test(k)) {
    const c = choices[Number(k) - 1];
    return c ? { status: c.cle || c.key } : null;
  }
  if (isDefaultChoiceSet(choices)) {
    if (k === 'g') return { status: 'kept' };
    if (k === 'r') return { status: 'to_redo' };
    if (k === 'e') return { status: 'discarded' };
  }
  return null;
}
