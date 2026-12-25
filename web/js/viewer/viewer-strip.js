// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { imageTitle, isVideo } from './viewer-pure.js';

/**
 * @typedef {import('./viewer.js').ViewerState} ViewerState
 */

/**
 * @param {ViewerState} V
 * @param {(index: number) => void} pick
 */
export function buildStrip(V, pick) {
  const A = V.A;
  if (!A) return;
  V.stripItems = V.list.map((item, idx) => {
    const thumbImg = h('img', { class: 'video-strip-img', alt: imageTitle(item), loading: 'lazy' });
    // Skip video thumbnails so videos are never downloaded whole; drawn items have none.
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

