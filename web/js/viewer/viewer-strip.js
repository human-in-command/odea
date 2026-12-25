// @ts-check
/*
 * Odea v2 — the user's interface, viewer-strip.js:
 * the strip of thumbnails under the full-screen image: one thumbnail per image of the list,
 * the current one marked, and the verdict dots of a deck (the blocks of a document).
 *
 * Native ES module, no build tool.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { imageTitle, isVideo } from './viewer-pure.js';

/**
 * @typedef {import('./viewer.js').ViewerState} ViewerState
 */

/**
 * Builds the strip of thumbnails of the list; a click on a thumbnail calls `pick(index)`.
 * @param {ViewerState} V
 * @param {(index: number) => void} pick
 */
export function buildStrip(V, pick) {
  const A = V.A;
  if (!A) return;
  V.stripItems = V.list.map((item, idx) => {
    const thumbImg = h('img', { class: 'video-strip-img', alt: imageTitle(item), loading: 'lazy' });
    // without thumbnails, a video is not read whole to draw one; a drawn content has none
    const loadThumb = item.render ? null : typeof A.miniature === 'function' ? A.miniature(item.id)
      : isVideo(item) ? null : V.load(V.tid, item.id);
    Promise.resolve(loadThumb).then((url) => { if (url) thumbImg.src = /** @type {string} */ (url); }).catch(() => {});
    const dot = h('span', { class: 'video-strip-dot', 'aria-hidden': 'true', hidden: true });
    const btn = h('button', {
      class: `video-strip-item${idx === V.i ? ' on' : ''}${isVideo(item) ? ' is-video' : ''}`,
      type: 'button',
      title: imageTitle(item),
      'aria-label': imageTitle(item),
    }, item.render ? h('span', { class: 'video-strip-t', 'aria-hidden': 'true', text: imageTitle(item) }) : thumbImg, dot);
    btn.addEventListener('click', (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      if (idx === V.i) return;
      pick(idx);
    });
    return { btn, dot, item };
  });
  V.stripEl = h('div', { class: 'video-strip', role: 'list', 'aria-label': tp('visio.thumb_strip_aria') },
    ...V.stripItems.map((x) => x.btn));
}

/**
 * Marks the thumbnail of the shown image and paints the verdict dots.
 * @param {ViewerState} V
 */
export function updateStrip(V) {
  const A = V.A;
  if (!V.stripItems.length) return;
  V.stripItems.forEach(({ btn, dot, item }, idx) => {
    btn.classList.toggle('on', idx === V.i);
    btn.setAttribute('aria-current', idx === V.i ? 'true' : 'false');
    if (dot && A && typeof A.lire === 'function' && item.bloc != null) {
      const st = (A.lire(item.bloc) || {}).status || 'to_review';
      const stCls = typeof A.classeDe === 'function' ? A.classeDe(st) : st;
      dot.className = `video-strip-dot st-${stCls || 'to_review'}`;
      dot.hidden = !st || st === 'to_review';
    }
  });
}

