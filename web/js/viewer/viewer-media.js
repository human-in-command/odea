// @ts-check
/*
 * Odea v2 — the user's interface, viewer-media.js:
 * what the full-screen stage shows. An image is read by the viewer's `load`. A video is read
 * by the player the caller gives (streamed, never loaded whole). Anything else draws itself
 * (`render`) in a box that scrolls. Nothing starts by itself, and what plays stops when the
 * viewer leaves it.
 *
 * Native ES module, no build tool.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { isVideo, neighbor } from './viewer-pure.js';

/**
 * @typedef {import('./viewer.js').ViewerState} ViewerState
 */

/** @param {import('./viewer-pure.js').ViewerImage} p whether it is a still image, zoomable */
const isStill = (p) => !p.render && !isVideo(p);

/**
 * Stops and removes the video or the drawn content on the stage, if any.
 * @param {ViewerState} V
 */
export function dropVideo(V) {
  if (!V.videoBox) return;
  for (const player of V.videoBox.querySelectorAll('video, audio')) /** @type {HTMLMediaElement} */ (player).pause();
  V.videoBox.remove();
  V.videoBox = null;
}

/**
 * Shows the item at the current place, then reads the next image in advance.
 * @param {ViewerState} V
 * @param {import('./viewer-pure.js').ViewerImage} p
 * @param {() => void} measure fits the image once it is read
 */
export function showMedia(V, p, measure) {
  const still = isStill(p);
  dropVideo(V);
  V.img.hidden = !still;
  V.root.classList.toggle('video-item', !still);
  if (p.render) showDrawn(V, p.render);
  else if (isVideo(p)) showVideo(V, p);
  else loadImage(V, p, measure);
  const k = neighbor(V.i, V.list.length, 1);
  if (k !== null && isStill(V.list[k])) Promise.resolve(V.load(V.tid, V.list[k].id)).catch(() => {});
}

/**
 * @param {ViewerState} V
 * @param {() => unknown} render
 */
function showDrawn(V, render) {
  V.pendingWait.hidden = true;
  const box = h('div', { class: 'video-doc', tabindex: '0' }, h('div', { class: 'video-doc-in' }, /** @type {Node} */ (render())));
  V.videoBox = box;
  V.scene.insertBefore(box, V.previousEntry);
  // up and down scroll it without a click first; a remark being written keeps the focus. After
  // the dialog has placed its own, at the opening.
  setTimeout(() => {
    if (V.videoBox === box && !document.activeElement?.matches('input, textarea')) box.focus({ preventScroll: true });
  }, 0);
}

/**
 * @param {ViewerState} V
 * @param {import('./viewer-pure.js').ViewerImage} p
 * @param {() => void} measure
 */
function loadImage(V, p, measure) {
  const { img, pendingWait, currentItem: token } = V;
  Promise.resolve(V.load(V.tid, p.id)).then((url) => {
    if (token !== V.currentItem) return;
    img.alt = p.name || '';
    img.onload = () => {
      if (token !== V.currentItem) return;
      pendingWait.hidden = true;
      measure();
      img.classList.add('pret');
    };
    img.src = url;
  }, () => {
    if (token !== V.currentItem) return;
    pendingWait.textContent = tp('visio.load_error');
    pendingWait.classList.add('erreur');
  });
}

/**
 * The thumbnail is the first picture of the video until it is read.
 * @param {ViewerState} V
 * @param {import('./viewer-pure.js').ViewerImage} p
 */
function showVideo(V, p) {
  V.pendingWait.hidden = true;
  const { player, miniature } = V.opts;
  if (typeof player !== 'function') return;
  const box = h('div', { class: 'video-video' }, player(p));
  V.videoBox = box;
  V.scene.insertBefore(box, V.previousEntry);
  const video = box.querySelector('video');
  if (video && typeof miniature === 'function') {
    Promise.resolve(miniature(p.id)).then((url) => { if (url) video.poster = String(url); }).catch(() => {});
  }
}
