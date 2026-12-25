// @ts-check

import { h } from '../core/core.js';
import { sceneTint } from '../core/tints-pure.js';
import { outlinePaths, shapeLayout, stackedLayout } from './for-you-shape-pure.js';
import { FRIEZE_QUERY } from './for-you-frieze-pure.js';
/** @typedef {import('./for-you-shape-pure.js').ShapeLayout} ShapeLayout */

const SVG = 'http://www.w3.org/2000/svg';

function el(/** @type {string} */ name, /** @type {Record<string, string | number>} */ attrs, /** @type {Element[]} */ ...children) {
  const node = /** @type {SVGElement} */ (document.createElementNS(SVG, name));
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, String(v));
  node.append(...children);
  return node;
}

// Colours go through the CSSOM: CSP `style-src 'self'` ignores a style attribute set by setAttribute (#2484).
const stop = (/** @type {number} */ offset, /** @type {string} */ color, opacity = 1) => {
  const node = el('stop', { offset });
  node.style.setProperty('stop-color', color);
  node.style.setProperty('stop-opacity', String(opacity));
  return node;
};

/**
 * The height left between the top of the view and what covers its bottom: the bar of the
 * screens, or the on-screen keyboard.
 * @param {HTMLElement | null} view
 */
function room(view) {
  const page = view?.closest?.('main');
  const top = view?.getBoundingClientRect ? view.getBoundingClientRect().top + (page?.scrollTop || 0) : 0;
  const seen = window.visualViewport ? window.visualViewport.height + window.visualViewport.offsetTop : window.innerHeight;
  const bar = /** @type {HTMLElement | null} */ (document.querySelector('.top .nav'));
  const rect = bar && window.getComputedStyle?.(bar).position === 'fixed' ? bar.getBoundingClientRect() : null;
  const covered = rect && rect.top > window.innerHeight / 2 ? rect.top : window.innerHeight;
  return Math.min(covered, seen) - top;
}

/** @param {HTMLElement | null} view */
export function measureShape(view) {
  const width = document.documentElement.clientWidth;
  return window.matchMedia(FRIEZE_QUERY).matches ? shapeLayout(width, window.innerHeight)
    : stackedLayout(view?.clientWidth || width, room(view));
}

export const tint = (/** @type {string | null | undefined} */ color) => (color
  ? `--tint-dark:${color};--tint-light:${sceneTint(color, true) || color}` : '');

export function shapeNode() {
  return h('div', { class: 'pt-os', 'aria-hidden': 'true' });
}

/**
 * Draws the outline, the halo of the project and the gold lower edge.
 * @param {HTMLElement} layer
 * @param {ShapeLayout} layout
 * @param {number} height of the card
 * @param {string | null} color of the project
 */
export function drawShape(layer, layout, height, color) {
  const key = `${layout.cardWidth}|${layout.zone}|${layout.cardLeft}|${layout.tab}|${height}|${color}`;
  if (layer.dataset.key === key) return;
  layer.dataset.key = key;
  layer.dataset.height = String(height);
  layer.style.cssText = tint(color);
  const { fill, gold, goldFrom, goldTo, goldStops } = outlinePaths(layout, height);
  // under the frieze the halo sits on the tab, above the text
  const axis = layout.stacked ? layout.bottom - height + layout.tab / 2 : layout.axis;
  const text = layout.stacked ? layout.cardLeft + layout.cardWidth : layout.cardLeft + layout.textMargin - 6;
  const from = layout.stacked ? layout.cardLeft + layout.tabWidth * 0.4 : layout.listLeft + layout.listWidth + layout.gap * 0.3;
  const halo = color ? 'var(--project)' : 'transparent';
  const all = { x: 0, y: 0, width: layout.cardLeft + layout.cardWidth, height: layout.zone + 40 };
  const svg = el('svg', { width: all.width, height: all.height },
    el('defs', {},
      el('clipPath', { id: 'pt-os-clip' }, el('path', { d: fill })),
      el('radialGradient', { id: 'pt-os-halo', gradientUnits: 'userSpaceOnUse', cx: from, cy: axis, r: layout.stacked ? 300 : 520,
        gradientTransform: `translate(0 ${axis}) scale(1 .48) translate(0 ${-axis})` },
      stop(0, halo), stop(0.4, halo, 0.6), stop(0.74, halo, 0.18), stop(1, halo, 0)),
      el('linearGradient', { id: 'pt-os-fade', gradientUnits: 'userSpaceOnUse', x1: from, x2: text, y1: 0, y2: 0 },
        stop(0, 'white'), stop(1, 'black')),
      el('mask', { id: 'pt-os-mask', maskUnits: 'userSpaceOnUse', ...all }, el('rect', { ...all, fill: 'url(#pt-os-fade)' })),
      el('linearGradient', { id: 'pt-os-gold', gradientUnits: 'userSpaceOnUse', x1: goldFrom, x2: goldTo, y1: 0, y2: 0 },
        ...goldStops.map(([at, tone]) => stop(at, `var(--${tone === 'line' ? 'line' : `gold-${tone}`})`))),
      el('radialGradient', { id: 'pt-os-light', gradientUnits: 'userSpaceOnUse', cx: from, cy: axis, r: 640,
        gradientTransform: `translate(0 ${axis}) scale(1 .42) translate(0 ${-axis})` },
      ...[[0, 100], [0.25, 82], [0.5, 46], [0.76, 14], [1, 0]].map(([at, share]) => stop(at, `color-mix(in srgb, var(--lu) ${share}%, var(--ba))`)))),
    el('rect', { class: 'pt-os-cast', x: layout.cardLeft + 48, y: layout.stacked ? layout.bottom - height / 2 : axis, width: layout.cardWidth - 60, height: height / 2, rx: 12 }),
    el('path', { d: fill, class: 'pt-os-face', fill: 'url(#pt-os-light)' }),
    el('g', { 'clip-path': 'url(#pt-os-clip)' },
      el('rect', { ...all, class: 'pt-os-halo', fill: 'url(#pt-os-halo)', mask: 'url(#pt-os-mask)' })),
    el('path', { d: gold, class: 'pt-os-gold', stroke: 'url(#pt-os-gold)' }));
  layer.replaceChildren(svg);
}

/** Slides the upper and lower edges of the drawn outline to another height. */
export function morphShape(/** @type {HTMLElement} */ layer, /** @type {ShapeLayout} */ layout, /** @type {number} */ height) {
  const { fill, gold } = outlinePaths(layout, height);
  layer.dataset.height = String(height);
  layer.querySelector('clipPath path')?.setAttribute('d', fill);
  layer.querySelector('.pt-os-face')?.setAttribute('d', fill);
  layer.querySelector('.pt-os-gold')?.setAttribute('d', gold);
  layer.querySelector('.pt-os-cast')?.setAttribute('height', String(height / 2));
  if (layout.stacked) layer.querySelector('.pt-os-cast')?.setAttribute('y', String(layout.bottom - height / 2));
}

/** @returns {Map<string, SVGElement>} one halo per colour, added to the drawn shape */
export function haloLayers(/** @type {HTMLElement} */ layer, /** @type {Iterable<string>} */ colors) {
  const gradient = layer.querySelector('#pt-os-halo');
  const rect = layer.querySelector('.pt-os-halo');
  /** @type {Map<string, SVGElement>} */
  const layers = new Map();
  if (!gradient || !rect) return layers;
  let k = 0;
  for (const color of colors) {
    const own = /** @type {SVGElement} */ (gradient.cloneNode(true));
    own.id = `pt-os-halo-${k++}`;
    own.setAttribute('class', 'pt-os-tint');
    own.style.cssText = tint(color);
    for (const child of own.children) {
      const stopNode = /** @type {SVGElement} */ (child);
      if (stopNode.style.getPropertyValue('stop-color') === 'transparent') stopNode.style.setProperty('stop-color', 'var(--project)');
    }
    const face = /** @type {SVGElement} */ (rect.cloneNode(true));
    face.setAttribute('fill', `url(#${own.id})`);
    const group = el('g', {}, own, face);
    rect.parentElement?.appendChild(group);
    layers.set(color, group);
  }
  return layers;
}
