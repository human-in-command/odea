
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
 * @typedef {{labels: Map<string, import('./network-tags.js').TagElement>, labelLayer: HTMLElement,
 *   bCadrer: HTMLButtonElement, styleEl: HTMLElement, filterBar: ReturnType<typeof createFilterBar>,
 *   legendAct: HTMLElement, legendPause: HTMLElement, legendRepos: HTMLElement,
 *   legendEl: HTMLElement, legendTeam: HTMLElement,
 *   legendForest: HTMLElement}} ToolbarGraph
 */

const graph = /** @type {ToolbarGraph} */ (/** @type {unknown} */ (sharedGraph));

export function ensureToolbar(/** @type {(name: string) => void} */ applyRendered) {
  if (!graph.labelLayer || !$('#graph-wrap').contains(graph.labelLayer)) buildToolbar(applyRendered);
}

function buildToolbar(/** @type {(name: string) => void} */ applyRendered) {
  // Overlay layer stays pointer-transparent so hover and clicks reach the canvas.
  graph.labels = new Map();
  graph.labelLayer = h('div', { class: 'glabels', 'aria-hidden': 'true' });
  $('#graph-wrap').insertBefore(graph.labelLayer, $('#graph-wrap').firstChild);

  const columnCaption = h('span');
  const threadsCaption = h('span');
  const threadsLine = h('div', { class: 'lg-l' }, threadsCaption);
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
  const tools = h('div', { class: 'graph-tools' });
  const frameViewB = h('button', { class: 'gtool', type: 'button', text: tr('net.reframe'),
    title: reframeTitle() });
  graph.bCadrer = frameViewB;
  frameViewB.addEventListener('click', () => reframeClick(!!rendered().forest, reframeForest, () => frameView(true)));
  const renderedSel = h('select', { class: 'gtool gtool-view', title: tp('net.render_tip'),
    'aria-label': tp('net.render_aria') },
    OFFERED_RENDERS.map((k) => h('option', { value: k, text: tp('net.render_opt', { nom: RENDERS[/** @type {keyof typeof RENDERS} */ (k)].nom }) })));
  renderedSel.value = renderedName();
  renderedSelEl = renderedSel;
  renderedSel.addEventListener('change', () => {
    applyRendered(renderedSel.value);
    refreshLegendTexts();
  });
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
    const target = /** @type {Node} */ (ev.target);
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
 * @param {HTMLElement} explained
 * @param {HTMLElement} columnCaption
 * @param {HTMLElement} threadsLine
 */
function buildLegend(explained, columnCaption, threadsLine) {
  graph.legendAct = h('span');
  graph.legendPause = h('span');
  graph.legendRepos = h('span', { class: 'lg-repos' });
  graph.legendForest = h('div', { class: 'lg-l lg-forest', hidden: true },
    h('span', { text: tp('net.lg_forest_signs') }));
  graph.legendEl = h('div', { class: 'glegend', role: 'group', 'aria-label': tp('net.legend_group_aria') },
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_repo') }), ' ', graph.legendRepos),
    explained,
    graph.legendForest);
  appendAll(explained, [
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_icon') })),
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_work') })),
    h('div', { class: 'lg-l' },
      h('span', { class: 'lg s', text: '●' }),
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
    threadsLine,
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_heat_cold') }),
      h('span', { class: 'lg-chaleur', 'aria-hidden': 'true' }),
      h('span', { text: tp('net.lg_heat_hot') })),
    graph.legendTeam = h('div', { class: 'lg-l', hidden: true },
      h('span', { text: tp('net.lg_team') })),
  ]);
  graph.legendEl = $('#graph-wrap').appendChild(graph.legendEl);
}
