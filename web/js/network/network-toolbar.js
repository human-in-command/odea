/*
 * Odea v2 — the user's interface, network-toolbar.js:
 * the controls laid over the Network scene: the label layer, the buttons (Reframe, rendering
 * selector when several are offered, Style, legend), the filter bar and the legend. Owner of
 * these elements (`graph.labelLayer`, `graph.bCadrer`, `graph.styleEl`, `graph.filterBar`,
 * `graph.legend*`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, appendAll, h } from '../core/core.js';
import { OFFERED_RENDERS, RENDERS, rendered, renderedName } from './network-renders.js';
import { createFilterBar } from './network-filter.js';
import { frameView, reframeTitle } from './network-frame.js';
import { reframeForest } from './network-forest-scene.js';
import { graph as sharedGraph } from './network-graph.js';
import { themeGroup } from '../shell/theme.js';
import { tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { updateCaption } from './network-caption.js';
import { columnLegendKey, threadsLegendKey } from './network-legend-pure.js';

/** @type {HTMLSelectElement | null} */
let renderedSelEl = null;

/**
 * @param {boolean} forestShown
 * @param {() => boolean} reframeForest
 * @param {() => void} reframeGraph
 */
export function reframeClick(forestShown, reframeForest, reframeGraph) {
  if (!forestShown || !reframeForest()) reframeGraph();
}

export function showRenderedInMenu() {
  if (renderedSelEl) renderedSelEl.value = renderedName();
}

/**
 * The elements this module owns in `graph`.
 * @typedef {{labels: Map<string, import('./network-tags.js').TagElement>, labelLayer: HTMLElement,
 *   bCadrer: HTMLButtonElement, styleEl: HTMLElement, filterBar: ReturnType<typeof createFilterBar>,
 *   legendAct: HTMLElement, legendPause: HTMLElement, legendDepots: HTMLElement,
 *   legendEl: HTMLElement, legendEquipe: HTMLElement,
 *   legendForest: HTMLElement}} ToolbarGraph
 */

// `network-graph.js` does not declare these elements
const graph = /** @type {ToolbarGraph} */ (/** @type {unknown} */ (sharedGraph));

/** Build the controls over the scene; `applyRendered(name)` switches the rendering. */
export function buildToolbar(/** @type {(name: string) => void} */ applyRendered) {
  // The name layer, on hover only: an element per entity, placed on the panel above the
  // canvas, positioned each frame on the node projection. It does not capture the mouse:
  // hover and clicks go to the graph.
  graph.labels = new Map();
  graph.labelLayer = h('div', { class: 'glabels', 'aria-hidden': 'true' });
  $('#graph-wrap').insertBefore(graph.labelLayer, $('#graph-wrap').firstChild);

  // The two legend lines that depend on the rendering: set here and at each switch of it, so
  // that the legend reads the rendering in use (the legend is built once).
  const columnCaption = h('span');
  const threadsCaption = h('span');
  const threadsLine = h('div', { class: 'lg-l' }, threadsCaption);
  // what explains the drawing, hidden where the drawing speaks for itself
  const explained = h('div', { class: 'lg-explained' });
  const circuitLine = h('div', { class: 'lg-l' }, h('span', { text: tp('net.lg_circuit') }));
  const refreshLegendTexts = () => {
    const columnKey = columnLegendKey(rendered());
    explained.hidden = !columnKey;
    columnCaption.textContent = columnKey ? tp(columnKey) : '';
    const textKey = threadsLegendKey(rendered());
    threadsCaption.textContent = textKey ? tp(textKey) : '';
    threadsLine.hidden = !textKey;
    circuitLine.hidden = !rendered().circuit;
  };
  refreshLegendTexts();
  // The buttons, small and sober, in the corner of the panel.
  const tools = h('div', { class: 'graph-tools' });
  const frameViewB = h('button', { class: 'gtool', type: 'button', text: tr('net.reframe'),
    title: reframeTitle() });
  graph.bCadrer = frameViewB;
  frameViewB.addEventListener('click', () => reframeClick(!!rendered().forest, reframeForest, () => frameView(true)));
  // the scene rendering, to compare live.
  const renderedSel = h('select', { class: 'gtool', title: tp('net.render_tip'),
    'aria-label': tp('net.render_aria') },
    OFFERED_RENDERS.map((k) => h('option', { value: k, text: tp('net.render_opt', { nom: RENDERS[/** @type {keyof typeof RENDERS} */ (k)].nom }) })));
  renderedSel.value = renderedName();
  renderedSelEl = renderedSel;
  renderedSel.addEventListener('change', () => {
    applyRendered(renderedSel.value);
    refreshLegendTexts();
  });
  // the graph alone: the full legend folds behind this button, a "?" icon (the heat ramp is
  // only in it); odea.css masks both below 900 px, where shapes read on hover.
  const bStyle = h('button', {
    class: 'gtool gtool-style',
    type: 'button',
    text: tp('net.style_btn'),
    title: tp('net.style_tip'),
    'aria-label': tp('net.style_aria'),
    'aria-pressed': 'false',
  });
  graph.styleEl = h('div', { class: 'gstyle-pop', hidden: true }, themeGroup());
  bStyle.addEventListener('click', (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    const open = graph.styleEl.hidden;
    graph.styleEl.hidden = !open;
    bStyle.classList.toggle('on', open);
    bStyle.setAttribute('aria-pressed', open ? 'true' : 'false');
  });
  document.addEventListener('click', (ev) => {
    if (!graph.styleEl || graph.styleEl.hidden) return;
    const target = /** @type {Node} */ (ev.target);   // a click always lands on a node
    if (graph.styleEl.contains(target) || bStyle.contains(target)) return;
    graph.styleEl.hidden = true;
    bStyle.classList.remove('on');
    bStyle.setAttribute('aria-pressed', 'false');
  });
  const captionB = h('button', { class: 'gtool gtool-caption', type: 'button', text: '?',
    title: tp('net.legend_tip'), 'aria-label': tp('net.legend_aria'),
    'aria-pressed': 'false' });
  captionB.addEventListener('click', () => {
    const open = graph.legendEl.classList.toggle('ouverte');
    captionB.classList.toggle('on', open);
    captionB.setAttribute('aria-pressed', open ? 'true' : 'false');
  });
  graph.filterBar = createFilterBar('graph-tools graph-filter');
  appendAll(tools, [OFFERED_RENDERS.length > 1 ? renderedSel : null, frameViewB, bStyle, captionB].filter(Boolean));
  $('#graph-wrap').appendChild(tools);
  $('#graph-wrap').appendChild(graph.filterBar.el);
  $('#graph-wrap').appendChild(graph.styleEl);

  buildLegend(explained, columnCaption, threadsLine);
  graph.legendEl.appendChild(circuitLine);
  updateCaption();
}

/**
 * The legend box, opened by the "?" button. `columnCaption` and `threadsLine` change with the
 * rendering.
 * @param {HTMLElement} explained holds the lines that explain the drawing
 * @param {HTMLElement} columnCaption the column line text
 * @param {HTMLElement} threadsLine the thread line
 */
function buildLegend(explained, columnCaption, threadsLine) {
  // The legend: sober, short lines, opened by the "Legend" button. Two encodings say
  // everything: color = repository (the dots of present repositories, followed at each
  // refresh by updateCaption; a click opens the choice of its color, as on its plate), shape = session state (the language of
  // peindreSession, above). Displayed thresholds follow window.thresholds.
  graph.legendAct = h('span');
  graph.legendPause = h('span');
  graph.legendDepots = h('span', { class: 'lg-repos' });
  graph.legendForest = h('div', { class: 'lg-l lg-forest', hidden: true },
    h('span', { text: tp('net.lg_forest_signs') }));
  graph.legendEl = h('div', { class: 'glegend', role: 'group', 'aria-label': tp('net.legend_group_aria') },
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_repo') }), ' ', graph.legendDepots),
    explained,
    graph.legendForest);
  appendAll(explained, [
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_icon') })),
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_work') })),
    h('div', { class: 'lg-l' },
      h('span', { class: 'lg s', text: '●' }),
      // what the column says, the island saying the repository
      columnCaption, '  ',
      h('span', { class: 'lg h', text: '⊙' }), h('span', { text: tp('net.human_one') }), '  ',
      h('span', { class: 'lg inv', text: '⊙' }), h('span', { text: tp('net.lg_guest') }), '  ',
      h('span', { class: 'lg f', text: '◇' }), h('span', { text: tp('net.thread_one') }), '  ',
      h('span', { class: 'lg a', text: '◆' }), h('span', null, `${tp('net.th_active')} `, graph.legendAct), '  ',
      h('span', { class: 'lg p', text: '◆' }), h('span', null, `${tp('ss.paused')} `, graph.legendPause), '  ',
      h('span', { class: 'lg e', text: '◆' }), h('span', { text: tp('net.th_idle') })),
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_liveliness') })),
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_dashed') })),
    // the threads: their text follows the rendering (`refreshLegendTexts`)
    threadsLine,
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_heat_cold') }),
      h('span', { class: 'lg-chaleur', 'aria-hidden': 'true' }),
      h('span', { text: tp('net.lg_heat_hot') })),
    // only when something is shared in the scene.
    graph.legendEquipe = h('div', { class: 'lg-l', hidden: true },
      h('span', { text: tp('net.lg_team') })),
  ]);
  graph.legendEl = $('#graph-wrap').appendChild(graph.legendEl);
}
