/*
 * Odea v2 — the user's interface, viewer.js:
 * Full-screen viewer of images (and of the videos of a deck): zoom, pan, pinch, swipe, thumbnail strip, keyboard navigation,
 * history back interception, and optional review-deck workshop panel (`viewer-deck-pane.js`) or
 * reply field (`viewer-reply.js`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js. Depends on neither
 * attachments.js nor messages.js (they call it): the image is read by the `load` function
 * given to it.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h, when } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { ZOOM_MAX, toggleZoom, counter, deckCounter, decision, distance, doubleTap, isInImage,
  indexById, caption, limitTo, margins, middle, pinch, sizeWithMargins,
  imageTitle, neighbor, wheelZoom, zoomAround, viewerKeyStroke, pressIsForTheControl,
  videoKeepsKey } from './viewer-pure.js';
import { dropVideo, showMedia } from './viewer-media.js';
import { createDeckPane, foldedPane } from './viewer-deck-pane.js';
import { button, ICONS } from './viewer-icons.js';
import { createReply } from './viewer-reply.js';
import { imageAuthor, knownImages, recordImages } from './viewer-register.js';
import { buildStrip, updateStrip } from './viewer-strip.js';

export { recordImages } from './viewer-register.js';

/**
 * @typedef {import('./viewer-pure.js').ViewerImage} ViewerImage
 * @typedef {import('./viewer-pure.js').ImageSize} ImageSize
 * @typedef {import('./viewer-pure.js').ImageState} ImageState
 * @typedef {import('./viewer-deck-pane.js').DeckAssembly} DeckAssembly
 */

/**
 * Loads the image `id` of thread `tid`: a URL, or a promise of one.
 * @typedef {(tid: number | string, id: number | string) => string | Promise<string>} LoadImage
 */

/**
 * The options of `openImage`: `liste` the images to browse (else the thread's known ones),
 * `index` the one shown first, `answerable` whether "Reply" is offered, `assemblage` the
 * document assembly behind a deck, `telecharger` the download of the shown image, `player`
 * and `miniature` what shows a video, with or without the right to write.
 * @typedef {{
 *   liste?: ViewerImage[], index?: number, answerable?: boolean, assemblage?: DeckAssembly | null,
 *   telecharger?: (item: ViewerImage) => void,
 *   player?: (item: ViewerImage) => HTMLElement, miniature?: (id: number | string) => unknown
 * }} OpenOptions
 */

/**
 * A pointer that is down on the image: where it went down, its state then, and whether it
 * moved enough to count as a drag.
 * @typedef {{
 *   x: number, y: number, e: ImageState, t: number, bouge: boolean, vue: { x: number, y: number } | null
 * }} Departure
 */

/**
 * The state of one open viewer: its list and place, its DOM, its gestures and its panel.
 * @typedef {{
 *   tid: number | string, list: ViewerImage[], i: number, own: boolean, answerValue: boolean,
 *   before: HTMLElement | null, load: LoadImage, opts: OpenOptions, A: DeckAssembly | null,
 *   view: { w: number, h: number }, size: ImageSize, state: ImageState, currentItem: number,
 *   img: HTMLImageElement, pendingWait: HTMLElement, scene: HTMLElement, name: HTMLElement,
 *   meta: HTMLElement, account: HTMLElement, paneButton: HTMLElement, previousEntry: HTMLElement,
 *   nextOne: HTMLElement, tier: HTMLElement, root: HTMLElement,
 *   stripItems: { btn: HTMLElement, dot: HTMLElement, item: ViewerImage }[],
 *   stripEl: HTMLElement | null, workshop: ReturnType<typeof createDeckPane> | null, reply: ReturnType<typeof createReply> | null,
 *   fingers: Map<number, { x: number, y: number }>, departure: Departure | null,
 *   pinchValue: (ImageState & { d: number, m: { x: number, y: number } }) | null,
 *   pressLast: { t: number, x: number, y: number } | null, entry: boolean, videoBox: HTMLElement | null,
 *   dlg: ReturnType<typeof openDialog> | null, resize: () => void, onBack: (ev: Event) => void
 * }} ViewerState
 */

const mouse = () => typeof matchMedia === 'function' && matchMedia('(pointer: fine) and (min-width: 641px)').matches;

/** @type {import('./viewer-reply.js').SendReply | null} */
let responder = null;
/**
 * thread-quote.js sets here how a reply to an image is posted. Without it, "Reply on this
 * image" is not offered.
 * @param {import('./viewer-reply.js').SendReply} f
 */
export function onAnswer(f) { responder = f; }

/** @type {HTMLElement | null} */
let open = null;

// -- open -------------------------------------------------------------------------------

/**
 * Opens `attachment` (an image of thread `tid`) full screen.
 * @param {number | string} tid
 * @param {ViewerImage} attachment
 * @param {LoadImage} load
 * @param {OpenOptions} [opts]
 */
export function openImage(tid, attachment, load, opts = {}) {
  if (open) return;
  const V = createViewerState(tid, attachment, load, opts);
  buildViewer(V);
  wireGestures(V);
  openDialogFor(V);
  V.view = { w: V.scene.clientWidth || 1, h: V.scene.clientHeight || 1 };
  show(V);
}

/**
 * The state before the DOM exists: the list browsed and the image shown first.
 * @param {number | string} tid
 * @param {ViewerImage} attachment
 * @param {LoadImage} load
 * @param {OpenOptions} opts
 * @returns {ViewerState}
 */
function createViewerState(tid, attachment, load, opts) {
  const own = Array.isArray(opts.liste) && opts.liste.length ? opts.liste : null;
  if (!own) recordImages(tid, [attachment]);
  const list = own || knownImages(tid) || [];
  const i = own ? Math.min(Math.max(0, opts.index || 0), list.length - 1) : Math.max(0, indexById(list, attachment.id));
  return {
    tid, list, i, own: !!own, answerValue: opts.answerable !== false && !own,
    before: /** @type {HTMLElement|null} */ (document.activeElement), load, opts,
    A: opts.assemblage || null,
    view: { w: 1, h: 1 }, size: { w: 1, h: 1, max: ZOOM_MAX }, state: { z: 1, x: 0, y: 0 }, currentItem: 0,
    img: /** @type {HTMLImageElement} */ (h('img', { class: 'video-img', alt: '', draggable: 'false' })),
    pendingWait: h('div', { class: 'video-waiting', role: 'status', text: tp('visio.loading') }),
    scene: h('div', { class: 'video-scene' }),
    name: h('span', { class: 'video-name' }),
    meta: h('span', { class: 'video-meta' }),
    account: h('span', { class: 'video-account', 'aria-live': 'polite' }),
    paneButton: h('button', { class: 'video-b video-vo-open', type: 'button', hidden: true,
      title: tp('visio.show_panel_tip') }),
    previousEntry: h('button'),
    nextOne: h('button'),
    tier: h('span', { class: 'video-niveau', 'aria-hidden': 'true' }),
    root: h('div'),
    stripItems: [],
    stripEl: null,
    workshop: null, reply: null,
    fingers: new Map(),
    departure: null,
    pinchValue: null,
    pressLast: null,
    entry: false,
    videoBox: null,
    dlg: null,
    resize: () => {},
    onBack: () => {},
  };
}

/**
 * Creates the chrome, the strip and the workshop panel, and the root of the viewer.
 * @param {ViewerState} V
 */
function buildViewer(V) {
  const { img, pendingWait, scene, name, meta, account, paneButton, tier, tid, list } = V;
  const navHint = h('span', { class: 'video-nav-hint', 'aria-hidden': 'true', text: tp('visio.nav_hint') });
  const top = h('div', { class: 'video-top' },
    h('div', { class: 'video-info' }, name, meta), account, navHint, paneButton,
    button('video-x', 'fermer', tp('visio.close_esc'), () => closeViewer(V), tp('visio.close')));
  V.previousEntry = button('video-nav video-prev', 'prec', tp('visio.prev_img'), () => go(V, -1));
  V.nextOne = button('video-nav video-next', 'suiv', tp('visio.next_img'), () => go(V, 1));
  scene.append(img, pendingWait, V.previousEntry, V.nextOne);
  const zoom = h('div', { class: 'video-zoom' },
    button('visio-zm', 'moins', tp('lect.zoom_out'), () => zoomer(V, -0.5)),
    tier,
    button('visio-zp', 'plus', tp('lect.zoom_in'), () => zoomer(V, 0.5)),
    button('visio-za', 'ajuster', tp('visio.fit_screen_key'), () => adjust(V), tp('visio.fit_screen')));
  if (V.A) {
    V.workshop = createDeckPane({
      tid,
      A: V.A,
      getItem: () => list[V.i] || {},
      paneButton,
      getRoot: () => V.root,
      measure: () => measure(V),
      updateStrip: () => updateStrip(V),
      icons: ICONS,
    });
  }
  if (!V.workshop && V.answerValue && responder) {
    V.reply = createReply({ tid, send: responder, getItem: () => list[V.i], getRoot: () => V.root, measure: () => measure(V) });
  }
  // Thumbnail strip with verdict dots when viewing a multi-image document
  if (V.workshop && list.length > 1) buildStrip(V, (idx) => { V.i = idx; show(V); });
  const download = V.opts.telecharger;
  const bottom = h('div', { class: 'video-bottom' }, zoom,
    !V.workshop && typeof download === 'function'
      ? button('video-dl', 'telecharger', tp('de.download'), () => download(list[V.i]), tp('de.download')) : null,
    V.reply && V.reply.open);
  // on a phone the deck strip (question, choices, comment) sits under the image, above the thumbnails
  const column = h('div', { class: 'video-col' }, top, scene, V.workshop ? V.workshop.strip : null, V.stripEl, bottom);
  V.root = h('div', { class: `video-view${V.workshop ? ' workshop' : ''}`, role: 'dialog', 'aria-modal': 'true',
    'aria-label': V.workshop ? tp('visio.deck_img_aria') : tp('visio.img_aria') },
  column, V.workshop && V.workshop.el, V.reply && V.reply.el);
}

/**
 * Wires the window listeners and the dialog, then marks the viewer as open.
 * @param {ViewerState} V
 */
function openDialogFor(V) {
  const { root } = V;
  V.resize = () => {
    measure(V);
    if (V.workshop) V.workshop.hauteurSaisie();
  };
  V.onBack = (/** @type {Event} */ ev) => {
    ev.stopImmediatePropagation();
    V.entry = false;
    closeViewer(V);
  };
  open = root;
  try {
    history.pushState({ ...(history.state || {}), visio: true }, '', location.href);
    V.entry = true;
    window.addEventListener('popstate', V.onBack, true);
  } catch (e) { /* without history: Escape and "Close" are enough */ }
  window.addEventListener('resize', V.resize);
  window.addEventListener('orientationchange', V.resize);
  V.dlg = openDialog({
    role: 'dialog',
    modal: true,
    label: V.workshop ? tp('visio.deck_img_aria') : tp('visio.img_aria'),
    panelEl: root,
    rootClass: 'video-open',
    returnFocus: V.before,
    initialFocus: () => root.querySelector('.video-x'),
    closeOnBackdrop: false,
    onKeyDown: (ev) => keyStroke(V, ev),
    onClose: () => cleanupViewer(V),
  });
  if (V.workshop && matchMedia('(max-width: 899px)').matches) V.workshop.plier(true, false);
  else if (V.workshop && foldedPane()) V.workshop.plier(true);
}

// -- rendering of the state -------------------------------------------------------------

/**
 * Applies the state to the image: transform, zoom label and the zoomed class.
 * @param {ViewerState} V
 * @param {boolean} [animated]
 */
function putDown(V, animated) {
  const { img, state } = V;
  img.classList.toggle('animated', !!animated);
  img.style.transform = `translate(${state.x}px, ${state.y}px) scale(${state.z})`;
  img.style.setProperty('--video-z', String(state.z));
  V.tier.textContent = `${Math.round(state.z * 100)} %`;
  V.root.classList.toggle('zoomed', state.z > 1.01);
}

/**
 * @param {ViewerState} V
 */
function bars(V) {
  const top = /** @type {HTMLElement | null} */ (V.root.querySelector('.video-top'));
  const bottom = /** @type {HTMLElement | null} */ (V.root.querySelector('.video-bottom'));
  if (top) V.root.style.setProperty('--video-top-h', `${top.offsetHeight}px`);
  if (bottom) V.root.style.setProperty('--video-bottom-h', `${bottom.offsetHeight}px`);
}

/**
 * Fits the image to the scene (its natural size, bounded by the margins) and reapplies the state.
 * @param {ViewerState} V
 */
function measure(V) {
  bars(V);
  V.view = { w: V.scene.clientWidth || 1, h: V.scene.clientHeight || 1 };
  V.size = sizeWithMargins(V.img.naturalWidth, V.img.naturalHeight, V.view.w, V.view.h, margins(mouse()));
  V.img.style.width = `${V.size.w}px`;
  V.img.style.height = `${V.size.h}px`;
  V.state = limitTo(V.state, V.size, V.view);
  putDown(V, false);
}

/**
 * @param {ViewerState} V
 * @param {number} opacity
 */
function background(V, opacity) { V.root.style.setProperty('--video-veil', String(opacity)); }

/**
 * Shows the image at the current place: its title, counter, navigation, panel and load.
 * @param {ViewerState} V
 */
function show(V) {
  const { list, img, pendingWait, name, meta, account, root, previousEntry, nextOne, A } = V;
  const p = list[V.i];
  const token = ++V.currentItem;
  name.textContent = imageTitle(p);
  name.title = imageTitle(p);
  meta.textContent = [p.titre ? p.name : '', imageAuthor(p), p.created_at ? when(p.created_at) : '']
    .filter(Boolean).join(' · ');
  root.setAttribute('aria-label', caption({ name: imageTitle(p) }, imageAuthor(p),
    p.created_at ? when(p.created_at) : ''));
  const j = neighbor(V.i, list.length, 1);
  // slides of a deck are counted by panel, as its page counts them
  const next = j === null ? null : list[j];
  account.textContent = p.total ? (p.rank ? deckCounter(p.rank - 1, p.total, next) : '')
    : A ? deckCounter(V.i, list.length, next) : counter(V.i, list.length);
  if (V.workshop) V.workshop.maj();
  previousEntry.hidden = neighbor(V.i, list.length, -1) === null;
  nextOne.hidden = neighbor(V.i, list.length, 1) === null;
  if (V.reply) V.reply.update();
  V.state = { z: 1, x: 0, y: 0 };
  img.classList.remove('pret');
  pendingWait.hidden = false;
  pendingWait.textContent = tp('visio.loading');
  pendingWait.classList.remove('erreur');
  putDown(V, false);
  showMedia(V, p, () => measure(V));
  bars(V);
}

/**
 * Goes to the next (1) or previous (-1) image, or recenters at the edge of the list.
 * @param {ViewerState} V
 * @param {number} direction
 */
function go(V, direction) {
  const j = neighbor(V.i, V.list.length, direction);
  if (j === null) { recenter(V); putDown(V, true); return; }
  V.i = j;
  show(V);
}

/**
 * @param {ViewerState} V
 */
function adjust(V) { V.state = { z: 1, x: 0, y: 0 }; putDown(V, true); }

/**
 * @param {ViewerState} V
 * @param {number} delta
 */
function zoomer(V, delta) {
  if (V.videoBox) return;
  V.state = zoomAround(V.state, V.state.z + delta * V.state.z, { x: 0, y: 0 }, V.size, V.view);
  putDown(V, true);
}

/**
 * Recenters the image when it is not zoomed beyond its fitted size.
 * @param {ViewerState} V
 */
function recenter(V) { V.state = { z: V.state.z > 1.01 ? 1 : V.state.z, x: 0, y: 0 }; }

// -- gestures: one finger moves / swipes, two fingers pinch, the wheel zooms ------------

/**
 * @param {ViewerState} V
 * @param {PointerEvent | WheelEvent} ev
 * @returns {{ x: number, y: number }} the point, relative to the center of the scene
 */
function center(V, ev) {
  const r = V.scene.getBoundingClientRect();
  return { x: ev.clientX - r.left - r.width / 2, y: ev.clientY - r.top - r.height / 2 };
}

/**
 * @param {ViewerState} V
 * @param {PointerEvent} ev
 * @returns {{ x: number, y: number }} the point, relative to the top-left corner of the scene
 */
function inView(V, ev) {
  const r = V.scene.getBoundingClientRect();
  return { x: ev.clientX - r.left, y: ev.clientY - r.top };
}

/**
 * @param {ViewerState} V
 * @returns {{ d: number, m: { x: number, y: number } }} the distance and midpoint of two fingers
 */
function fingersTwo(V) {
  const [a, b] = [...V.fingers.values()];
  return { d: distance(a, b), m: middle(a, b) };
}

/**
 * @param {ViewerState} V
 * @param {PointerEvent} ev
 */
function pointerDown(V, ev) {
  if (ev.pointerType === 'mouse' && ev.button !== 0) return;
  const target = /** @type {Element | null} */ (ev.target);
  if (pressIsForTheControl(target)) return;
  // a video is neither zoomed nor pinched: a second finger is ignored
  if (V.videoBox && V.fingers.size) return;
  V.scene.setPointerCapture(ev.pointerId);
  V.fingers.set(ev.pointerId, center(V, ev));
  V.img.classList.remove('animated');
  if (V.fingers.size === 1) {
    V.departure = { ...center(V, ev), e: { ...V.state }, t: Date.now(), bouge: false, vue: inView(V, ev) };
  } else if (V.fingers.size === 2) {
    V.departure = null;
    V.pinchValue = { ...V.state, ...fingersTwo(V) };
  }
}

/**
 * @param {ViewerState} V
 * @param {PointerEvent} ev
 */
function pointerMove(V, ev) {
  if (!V.fingers.has(ev.pointerId)) return;
  V.fingers.set(ev.pointerId, center(V, ev));
  if (V.fingers.size >= 2 && V.pinchValue) {
    const { d, m } = fingersTwo(V);
    V.state = pinch(V.pinchValue, d, m, V.size, V.view);
    putDown(V, false);
    return;
  }
  const departure = V.departure;
  if (!departure) return;
  const c = center(V, ev);
  const dx = c.x - departure.x;
  const dy = c.y - departure.y;
  if (Math.hypot(dx, dy) > 8) departure.bouge = true;
  if (!departure.bouge) return;
  if (departure.e.z > 1.01) {
    V.state = limitTo({ z: departure.e.z, x: departure.e.x + dx, y: departure.e.y + dy }, V.size, V.view);
  } else {
    V.state = { z: departure.e.z, x: dx, y: dy };
    background(V, Math.max(0.35, 1 - Math.max(0, dy) / V.view.h));
  }
  putDown(V, false);
}

/**
 * A finger lifted: ends a pinch, or decides the swipe, the tap or the close.
 * @param {ViewerState} V
 * @param {PointerEvent} ev
 */
function lift(V, ev) {
  if (!V.fingers.has(ev.pointerId)) return;
  V.fingers.delete(ev.pointerId);
  if (V.pinchValue) {
    if (V.fingers.size < 2) {
      V.pinchValue = null;
      const remainder = [...V.fingers.values()][0];
      V.departure = remainder ? { ...remainder, e: { ...V.state }, t: Date.now(), bouge: true, vue: null } : null;
      V.state = limitTo(V.state, V.size, V.view);
      putDown(V, true);
    }
    return;
  }
  if (V.fingers.size > 0 || !V.departure) return;
  const d = V.departure;
  V.departure = null;
  background(V, 1);
  if (ev.type === 'pointercancel') { V.state = limitTo({ ...d.e }, V.size, V.view); putDown(V, true); return; }
  const c = center(V, ev);
  const dx = c.x - d.x;
  const dy = c.y - d.y;
  if (!d.bouge) { press(V, ev, d); return; }
  if (d.e.z > 1.01) { V.state = limitTo(V.state, V.size, V.view); putDown(V, true); return; }
  const what = decision(dx, dy, V.view);
  if (what === 'fermer') closeViewer(V);
  else if (what === 'suivant') go(V, 1);
  else if (what === 'precedent') go(V, -1);
  else recenter(V);
}

/**
 * A tap: a double tap zooms around its point; a tap outside the image closes.
 * @param {ViewerState} V
 * @param {PointerEvent} ev
 * @param {Departure} d
 */
function press(V, ev, d) {
  const now = { t: Date.now(), x: ev.clientX, y: ev.clientY };
  const double = doubleTap(V.pressLast, now);
  V.pressLast = double ? null : now;
  const p = inView(V, ev);
  if (V.videoBox) {
    closeViewer(V);
    return;
  }
  if (double) {
    V.state = zoomAround(V.state, toggleZoom(V.state.z, V.size.max), { x: d.x, y: d.y }, V.size, V.view);
    putDown(V, true);
    return;
  }
  if (V.img.classList.contains('pret') && !isInImage(p, V.state, V.size, V.view)) closeViewer(V);
}

/**
 * Connects the pointer gestures and the wheel to the scene.
 * @param {ViewerState} V
 */
function wireGestures(V) {
  const { scene } = V;
  scene.addEventListener('pointerdown', (ev) => pointerDown(V, ev));
  scene.addEventListener('pointermove', (ev) => pointerMove(V, ev));
  scene.addEventListener('pointerup', (ev) => lift(V, ev));
  scene.addEventListener('pointercancel', (ev) => lift(V, ev));
  scene.addEventListener('wheel', (ev) => {
    // a drawn content scrolls by itself
    if (/** @type {Element} */ (ev.target).closest('.video-doc')) return;
    ev.preventDefault();
    if (V.videoBox) return;
    const c = center(V, ev);
    V.state = zoomAround(V.state, wheelZoom(V.state.z, ev.deltaY, ev.deltaMode, V.size.max), c, V.size, V.view);
    putDown(V, false);
  }, { passive: false });
}

// -- keyboard -----------------------------------------------------------------------------

/**
 * The keys of the viewer: arrows, zoom, fit, and the verdicts and the composer of a deck.
 * @param {ViewerState} V
 * @param {KeyboardEvent} ev
 */
function keyStroke(V, ev) {
  const target = /** @type {Element | null} */ (ev.target);
  const field = target && target.closest ? target.closest('input, textarea, select') : null;
  if (field || videoKeepsKey(target, ev.key)) return;
  if (ev.key === 'ArrowLeft') { ev.preventDefault(); go(V, -1); return; }
  if (ev.key === 'ArrowRight') { ev.preventDefault(); go(V, 1); return; }
  if (ev.key === '+' || ev.key === '=') { ev.preventDefault(); zoomer(V, 0.5); return; }
  if (ev.key === '-') { ev.preventDefault(); zoomer(V, -0.5); return; }
  if (ev.key === '0') { ev.preventDefault(); adjust(V); return; }
  const workshop = V.workshop;
  if (workshop && V.A) {
    if (ev.key === 'c' || ev.key === 'C') {
      ev.preventDefault();
      if (workshop.replie()) workshop.plier(false);
      workshop.saisie.focus();
      return;
    }
    const bid = (V.list[V.i] || {}).bloc ?? null;
    const A = V.A;
    const g = bid === null ? null : viewerKeyStroke(ev.key, A.choix(bid)) || (A.touche ? A.touche(ev.key, bid) : null);
    if (g && g.statut) { ev.preventDefault(); workshop.decider(g.statut); }
  }
}

// -- close --------------------------------------------------------------------------------

/**
 * Removes the viewer from the page: the listeners, the history entry and the open flag.
 * @param {ViewerState} V
 * @param {(() => void) | undefined} [after]
 */
function cleanupViewer(V, after) {
  if (open !== V.root) return;
  open = null;
  if (V.A && V.A.leave) V.A.leave();
  V.currentItem += 1;
  dropVideo(V);
  window.removeEventListener('popstate', V.onBack, true);
  if (V.entry) {
    V.entry = false;
    const swallow = (/** @type {Event} */ ev) => {
      ev.stopImmediatePropagation();
      window.removeEventListener('popstate', swallow, true);
      if (after) after();
    };
    window.addEventListener('popstate', swallow, true);
    history.back();
  } else if (after) after();
  window.removeEventListener('resize', V.resize);
  window.removeEventListener('orientationchange', V.resize);
}

/**
 * Closes the viewer (then runs `after`, once the history is back).
 * @param {ViewerState} V
 * @param {(() => void) | undefined} [after]
 */
function closeViewer(V, after) {
  if (open !== V.root) return;
  cleanupViewer(V, after);
  if (V.dlg) V.dlg.close({ restoreFocus: true });
}
