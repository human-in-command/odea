
import { tn, tp } from '../i18n/i18n-pure.js';
import { getInstanceTimeZone } from '../core/formats-pure.js';
import { h } from '../core/core.js';
import { dateTime, dateOrTime, shareBanner, wakeupTip } from './wakeups-display-pure.js';

// Same SVG strokes as the Wake-ups card clock (thread.js) so icons stay consistent.
const CLOCK_STROKES = ['M12 6a7 7 0 1 1 0 14 7 7 0 0 1 0-14Z',
  'M12 9.5V13l2.5 2M5 4 2.5 6.5M19 4l2.5 2.5'];

/** @returns {SVGElement} */
export function clockIcon() {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 24 24'], ['width', '14'], ['height', '14'],
    ['aria-hidden', 'true'], ['class', 'ic ic-clock']]) svg.setAttribute(k, v);
  for (const d of CLOCK_STROKES) {
    const p = document.createElementNS(NS, 'path');
    for (const [k, v] of [['d', d], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', '1.7'], ['stroke-linecap', 'round'], ['stroke-linejoin', 'round']]) p.setAttribute(k, v);
    svg.appendChild(p);
  }
  return svg;
}

/**
 * @param {import('./wakeups-display-pure.js').WakeupRow[]|null|undefined} wakeups
 * @param {EventListener} onDetail
 * @param {Date|null} [now]
 * @returns {HTMLElement|null}
 */
export function wakeupsBanner(wakeups, onDetail, now) {
  const p = shareBanner(wakeups);
  if (!p) return null;
  const whenAt = dateTime(p.proche.next_at, now);
  const others = (wakeups || []).filter((r) => r && r.next_at && r !== p.proche);
  const othersTitle = others.length
    ? others.map((r) => `${r.body || tp('rev.wakeup_word')} — ${dateTime(r.next_at, now) || '?'}`)
      .join('\n')
    : null;
  const b = h('div', { class: 'wakeup-banner', role: 'note',
    title: tp('rev.banner_tip', { fuseau: getInstanceTimeZone() }) },
  clockIcon(),
  h('span', { class: 'wakeup-b-body' },
    h('span', { class: 'wakeup-b-tag', text: tp('rev.active') }),
    h('span', { class: 'wakeup-b-text', text: p.proche.body || '' }),
    p.others ? h('span', { class: 'wakeup-b-more', title: othersTitle,
      text: tp('rev.plus_others', { n: p.others, autres: tn('rev.n_others', p.others) }) }) : null,
    whenAt ? h('span', { class: 'wakeup-b-when', text: tp('rev.next_x', { quand: whenAt }) }) : null),
  h('button', { class: 'link wakeup-b-detail', type: 'button',
    title: tp('rev.see_all_tip'),
    onclick: onDetail }, tp('rev.details')));
  return b;
}

/**
 * Hidden above mobile via CSS where `wakeupsBanner` is shown.
 * @param {import('./wakeups-display-pure.js').WakeupRow[]|null|undefined} wakeups
 * @param {EventListener} onDetail
 * @param {Date|null} [now]
 * @returns {HTMLElement|null}
 */
export function threadPill(wakeups, onDetail, now) {
  const p = shareBanner(wakeups);
  if (!p) return null;
  const whenAt = dateOrTime(p.proche.next_at, now);
  const full = dateTime(p.proche.next_at, now);
  const title = tp('rev.wakeups_next', { suite: p.others ? `s (${p.others + 1})` : '', quand: full || '?', fuseau: getInstanceTimeZone() });
  return h('button', { class: 'th-wakeup', type: 'button', title: title, 'aria-label': title, onclick: onDetail },
    h('span', { class: 'th-wakeup-p' }, clockIcon(), whenAt ? h('span', { text: whenAt }) : null));
}

/** @param {import('./wakeups-display-pure.js').WakeupTipRow|null|undefined} pr @param {Date|null} [now] @returns {HTMLElement|null} */
export function listClock(pr, now) {
  const at = pr && (pr.at || pr.a);
  if (!at) return null;
  const d = dateOrTime(at, now);
  if (!d) return null;
  const body = pr.body || pr.texte;
  return h('span', { class: 't-wakeup',
    title: tp('rev.wakeups_next', { suite: body ? ` : ${body}` : '', quand: d, fuseau: getInstanceTimeZone() }) },
  clockIcon(), d);
}

/** @param {import('./wakeups-display-pure.js').WakeupTipRow|null|undefined} pr @param {Date|null} [now] @returns {HTMLElement|null} */
export function networkWakeupPictogram(pr, now) {
  const title = wakeupTip(pr, now);
  if (!title) return null;
  return h('span', { class: 'ov-wakeup', title: title, role: 'img', 'aria-label': title },
    clockIcon());
}

/** @param {import('./wakeups-display-pure.js').WakeupTipRow|null|undefined} pr @param {Date|null} [now] @returns {HTMLElement|null} */
export function forYouPill(pr, now) {
  if (!pr || !pr.at) return null;
  const d = dateTime(pr.at, now);
  if (!d) return null;
  return h('span', { class: 'pt-frev',
    title: tp('rev.wakeups_next', { suite: pr.body ? ` : ${pr.body}` : '', quand: d, fuseau: getInstanceTimeZone() }) },
  clockIcon(), tp('rev.wakeup_lower', { quand: d }));
}
