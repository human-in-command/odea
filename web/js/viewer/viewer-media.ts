import { tp } from '../i18n/i18n-pure.ts';
import { h } from '../core/core.ts';
import { isVideo, neighbor } from './viewer-pure.ts';
import type { ViewerImage } from './viewer-pure.ts';
import type { ViewerState } from './viewer.ts';

const isStill = (p: ViewerImage) => !p.render && !isVideo(p);

export function dropVideo(V: ViewerState): void {
  if (!V.videoBox) return;
  for (const player of V.videoBox.querySelectorAll('video, audio')) (player as HTMLMediaElement).pause();
  V.videoBox.remove();
  V.videoBox = null;
}

export function showMedia(V: ViewerState, p: ViewerImage, measure: () => void): void {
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

function showDrawn(V: ViewerState, render: () => unknown): void {
  V.pendingWait.hidden = true;
  const box = h('div', { class: 'video-doc', tabindex: '0' }, h('div', { class: 'video-doc-in' }, render() as Node));
  V.videoBox = box;
  V.scene.insertBefore(box, V.previousEntry);
  // Focus scrollable doc for arrow-key scroll after dialog focus settles, unless writing a remark.
  setTimeout(() => {
    if (V.videoBox === box && !document.activeElement?.matches('input, textarea')) box.focus({ preventScroll: true });
  }, 0);
}

function loadImage(V: ViewerState, p: ViewerImage, measure: () => void): void {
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

function showVideo(V: ViewerState, p: ViewerImage): void {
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
