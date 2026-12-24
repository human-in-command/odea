// @ts-check
/*
 * Odea v2 — the user's interface, viewer-media.js:
 * what the full-screen stage shows. An image is read by the viewer's `load`. A video is read
 * by the player the deck gives (streamed, never loaded whole): it never starts by itself,
 * and it stops when the viewer leaves it.
 *
 * Native ES module, no build tool.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { isVideo, neighbor } from './viewer-pure.js';

/**
 * @typedef {import('./viewer.js').ViewerState} ViewerState
 */

/**
 * Stops and removes the video on the stage, if any.
 * @param {ViewerState} V
 */
export function dropVideo(V) {
  if (!V.videoBox) return;
  const video = V.videoBox.querySelector('video');
  if (video) video.pause();
  V.videoBox.remove();
  V.videoBox = null;
}

/**
 * Shows the item at the current place, then prepares its neighbors. A video neighbor is not
 * prepared: it is streamed once shown.
 * @param {ViewerState} V
 * @param {import('./viewer-pure.js').ViewerImage} p
 * @param {() => void} measure fits the image once it is read
 */
export function showMedia(V, p, measure) {
  const video = isVideo(p);
  dropVideo(V);
  V.img.hidden = video;
  V.root.classList.toggle('video-item', video);
  if (video) showVideo(V, p);
  else loadImage(V, p, measure);
  for (const s of [1, -1]) {
    const k = neighbor(V.i, V.list.length, s);
    if (k !== null && !isVideo(V.list[k])) Promise.resolve(V.load(V.tid, V.list[k].id)).catch(() => {});
  }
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
