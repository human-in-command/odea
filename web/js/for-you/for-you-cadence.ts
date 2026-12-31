import { $, clear, h } from '../core/core.ts';
import { formatHourMinute } from '../core/formats-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { doIcon } from './for-you-shared.ts';
import { countdownText, decay, ribbonShown, type Level } from './for-you-cadence-pure.ts';

export function drawRibbon(bar: HTMLElement, counts: { level: Level, count: number }[], chosen: Level | null, choose: (level: Level | null) => void) {
  const shown = ribbonShown(counts, chosen);
  const sig = JSON.stringify([shown, counts, chosen, currentAppLanguage()]);
  if (bar.dataset.sig === sig) return;
  bar.dataset.sig = sig;
  bar.hidden = !shown;
  bar.setAttribute('aria-label', tp('cad.ribbon_aria'));
  clear(bar).append(...(shown ? counts.map(({ level, count }) => h('button', {
    class: `pt-fr-level level-${level}`, type: 'button', 'aria-pressed': String(chosen === level),
    onclick: () => choose(chosen === level ? null : level) },
  levelIcon(level), tp(`cad.${level}`), h('em', { text: String(count) }))) : []));
}

const levelIcon = (level: Level) => (level === 'timed' ? doIcon('sablier') : level === 'blocking' ? doIcon('bloque') : null);

export function levelBadge(level: Level | undefined) {
  if (level !== 'timed' && level !== 'blocking') return null;
  return h('span', { class: `pt-level level-${level}` }, levelIcon(level), tp(`cad.${level}`));
}

export function countdown(askedAt: string, expiresAt: string, className: string) {
  const node = h('span', { class: className, dataset: { askedAt, expiresAt } },
    h('b', { class: 'pt-count' }), h('i', { class: 'pt-decay', 'aria-hidden': 'true' }));
  paint(node, Date.now());
  tick();
  return node;
}

export function timedBanner(askedAt: string, expiresAt: string) {
  return h('div', { class: 'pt-timed', role: 'timer' },
    levelBadge('timed'),
    h('span', { class: 'pt-timed-at', text: tp('cad.expires_at', { time: formatHourMinute(new Date(expiresAt), currentAppLanguage()) }) }),
    countdown(askedAt, expiresAt, 'pt-timer'));
}

function paint(node: HTMLElement, now: number) {
  const { left, fraction, urgent } = decay(node.dataset.askedAt || '', node.dataset.expiresAt || '', now);
  const count = $('.pt-count', node);
  if (count) count.textContent = countdownText(left);
  $('.pt-decay', node)?.style.setProperty('--left', `${Math.round(fraction * 1000) / 10}%`);
  node.classList.toggle('is-urgent', urgent);
}

let clock: ReturnType<typeof setInterval> | null = null;

export function stopCountdowns() {
  if (clock) clearInterval(clock);
  clock = null;
}

function tick() {
  if (clock || typeof document === 'undefined') return;
  clock = setInterval(() => {
    const nodes = [...document.querySelectorAll('#view-pourtoi [data-expires-at]')] as HTMLElement[];
    if (!nodes.length) { stopCountdowns(); return; }
    for (const node of nodes) paint(node, Date.now());
  }, 1000);
  (clock as { unref?: () => void }).unref?.();
}
