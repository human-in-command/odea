// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { barHourMarks, barPart, hourLabel, isPast, keyMinute, minuteOfPart, zoneOffsetMs } from './network-forest-data-pure.js';

/**
 * @typedef {{ first: number, goal: number, at: number, playing: boolean, lang: string, nowMs: number }} BarModel
 */

/**
 * @param {string} tag
 * @param {string} className
 * @returns {HTMLElement}
 */
function node(tag, className) {
  const el = document.createElement(tag);
  el.className = className;
  return el;
}

/**
 * @param {HTMLElement} el
 * @param {string} text
 */
function put(el, text) {
  if (el.textContent !== text) el.textContent = text;
}

/**
 * @param {{ seek: (minute: number) => void, play: () => void, now: () => void }} actions
 * @returns {{ el: HTMLElement, update: (model: BarModel) => void }}
 */
export function createBar(actions) {
  const el = node('div', 'forest-new-bar');
  const play = /** @type {HTMLButtonElement} */ (node('button', 'forest-new-play'));
  play.type = 'button';
  const rail = node('div', 'forest-new-rail');
  rail.setAttribute('role', 'slider');
  rail.tabIndex = 0;
  const fill = node('div', 'forest-new-fill');
  const thumb = node('div', 'forest-new-thumb');
  rail.append(node('div', 'forest-new-track'), fill, thumb);
  const scale = node('div', 'forest-new-scale');
  const hour = node('span', 'forest-new-hour-text');
  const now = /** @type {HTMLButtonElement} */ (node('button', 'forest-new-now'));
  now.type = 'button';
  el.append(play, rail, scale, hour, now);
  let scaleKey = '';

  /** @type {BarModel} */
  let model = { first: -840, goal: 0, at: 0, playing: false, lang: 'fr', nowMs: 0 };
  let held = false;

  /** @param {PointerEvent} ev */
  const seekAt = (ev) => {
    const r = rail.getBoundingClientRect();
    actions.seek(minuteOfPart((ev.clientX - r.left) / Math.max(1, r.width), model.first));
  };

  rail.addEventListener('pointerdown', (ev) => {
    ev.stopPropagation();
    held = true;
    rail.setPointerCapture(ev.pointerId);
    seekAt(ev);
  });
  rail.addEventListener('pointermove', (ev) => {
    ev.stopPropagation();
    if (held) seekAt(ev);
  });
  for (const type of ['pointerup', 'pointercancel']) {
    rail.addEventListener(type, (ev) => {
      ev.stopPropagation();
      held = false;
    });
  }
  rail.addEventListener('keydown', (ev) => {
    const minute = keyMinute(ev.key, ev.shiftKey, model.goal, model.first);
    if (minute === null) return;
    ev.preventDefault();
    actions.seek(minute);
  });
  play.addEventListener('click', () => actions.play());
  now.addEventListener('click', () => actions.now());

  /** @param {BarModel} next */
  const drawScale = (next) => {
    let labelled = 0;
    scale.replaceChildren(...barHourMarks(next.first, next.nowMs, zoneOffsetMs(next.nowMs)).map((mark) => {
      const tick = node('span', 'forest-new-tick');
      tick.style.left = `${mark.part * 100}%`;
      if (mark.label && mark.part <= 0.96) {
        const text = node('span', 'forest-new-tick-text');
        text.textContent = hourLabel(mark.minute, next.nowMs, next.lang);
        text.dataset.alt = String(labelled++ % 4);
        tick.append(text);
      }
      return tick;
    }));
  };

  /** @param {BarModel} next */
  const update = (next) => {
    model = next;
    const part = `${barPart(next.at, next.first) * 100}%`;
    thumb.style.left = part;
    fill.style.width = part;
    const key = `${next.first}|${next.nowMs}|${next.lang}`;
    if (key !== scaleKey) {
      scaleKey = key;
      drawScale(next);
    }
    rail.setAttribute('aria-label', tp('net.forest_time'));
    rail.setAttribute('aria-valuemin', String(Math.round(next.first)));
    rail.setAttribute('aria-valuemax', '0');
    rail.setAttribute('aria-valuenow', String(Math.round(next.at)));
    const text = hourLabel(next.at, next.nowMs, next.lang);
    rail.setAttribute('aria-valuetext', text);
    put(hour, text);
    const label = tp(next.playing ? 'net.forest_pause' : 'net.forest_play');
    put(play, next.playing ? '❚❚' : '▶');
    play.setAttribute('aria-label', label);
    play.title = label;
    play.classList.toggle('on', next.playing);
    put(now, tp('net.forest_now'));
    el.classList.toggle('past', isPast(next.at));
  };

  return { el, update };
}
