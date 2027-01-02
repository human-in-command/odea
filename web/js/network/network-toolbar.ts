
import { $, appendAll, h } from '../core/core.ts';
import { OFFERED_RENDERS, RENDERS, rendered, renderedName } from './network-renders.ts';
import { createFilterBar } from './network-filter.ts';
import { besideTools } from './network-filter-pure.ts';
import { reframeTitle } from './network-frame.ts';
import { reorderScene } from './network-g5.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { themeGroup } from '../shell/theme.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import { updateCaption } from './network-caption.ts';
import { namesButton } from './network-names-hidden.ts';
import { structureLayerControl } from './network-structure-sign.ts';
import type { TagElement } from './network-tags.ts';

let renderedSelEl: HTMLSelectElement | null = null;

export function showRenderedInMenu() {
  if (renderedSelEl) renderedSelEl.value = renderedName();
}

interface ToolbarGraph {
  labels: Map<string, TagElement>;
  labelLayer: HTMLElement;
  bCadrer: HTMLButtonElement;
  styleEl: HTMLElement;
  filterBar: ReturnType<typeof createFilterBar>;
  legendRepos: HTMLElement;
  legendEl: HTMLElement;
}

const graph = sharedGraph as unknown as ToolbarGraph;

export function ensureToolbar(applyRendered: (name: string) => void) {
  if (!graph.labelLayer || !$('#graph-wrap').contains(graph.labelLayer)) buildToolbar(applyRendered);
}

function buildToolbar(applyRendered: (name: string) => void) {
  // Overlay layer stays pointer-transparent so hover and clicks reach the canvas.
  graph.labels = new Map();
  graph.labelLayer = h('div', { class: 'glabels', 'aria-hidden': 'true' }) as HTMLElement;
  $('#graph-wrap').insertBefore(graph.labelLayer, $('#graph-wrap').firstChild);

  const circuitLine = h('div', { class: 'lg-l' }, h('span', { text: tp('net.lg_circuit') }));
  const refreshCircuitLine = () => {
    circuitLine.hidden = !!rendered().partition;
  };
  refreshCircuitLine();
  const tools = h('div', { class: 'graph-tools' });
  const frameViewB = h('button', { class: 'gtool', type: 'button', text: tr('net.reframe'),
    title: reframeTitle() }) as HTMLButtonElement;
  graph.bCadrer = frameViewB;
  frameViewB.addEventListener('click', reorderScene);
  const renderedSel = h('select', { class: 'gtool gtool-view', title: tp('net.render_tip'),
    'aria-label': tp('net.render_aria') },
    OFFERED_RENDERS.map((k) => h('option', { value: k, text: tp('net.render_opt', { nom: RENDERS[k as keyof typeof RENDERS].nom }) }))) as HTMLSelectElement;
  renderedSel.value = renderedName();
  renderedSelEl = renderedSel;
  renderedSel.addEventListener('change', () => {
    applyRendered(renderedSel.value);
    refreshCircuitLine();
  });
  const bStyle = h('button', {
    class: 'gtool gtool-style',
    type: 'button',
    text: tp('net.style_btn'),
    title: tp('net.style_tip'),
    'aria-label': tp('net.style_aria'),
    'aria-pressed': 'false',
  });
  graph.styleEl = h('div', { class: 'gstyle-pop', hidden: true }, themeGroup(), structureLayerControl()) as HTMLElement;
  bStyle.addEventListener('click', (ev: Event) => {
    ev.stopPropagation();
    const open = graph.styleEl.hidden;
    graph.styleEl.hidden = !open;
    bStyle.classList.toggle('on', open);
    bStyle.setAttribute('aria-pressed', open ? 'true' : 'false');
  });
  document.addEventListener('click', (ev) => {
    if (!graph.styleEl || graph.styleEl.hidden) return;
    const target = ev.target as Node;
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
  appendAll(tools, [OFFERED_RENDERS.length > 1 ? renderedSel : null, frameViewB, bStyle, namesButton(), captionB].filter(Boolean));
  $('#graph-wrap').appendChild(tools);
  $('#graph-wrap').appendChild(graph.filterBar.el);
  $('#graph-wrap').appendChild(graph.styleEl);
  keepFiltersClear($('#graph-wrap'), tools, graph.filterBar.el);

  buildLegend();
  graph.legendEl.appendChild(circuitLine);
  updateCaption();
}

function keepFiltersClear(wrap: HTMLElement, tools: HTMLElement, filters: HTMLElement) {
  if (typeof ResizeObserver === 'undefined') return;
  const watcher = new ResizeObserver(() => {
    const wide = matchMedia('(min-width: 900px)').matches && tools.offsetWidth > 0;
    const left = wide ? besideTools(tools.offsetLeft + tools.offsetWidth, filters.offsetWidth, wrap.clientWidth) : null;
    filters.style.left = left === null ? '' : `${left}px`;
    filters.style.transform = left === null ? '' : 'none';
  });
  for (const part of [wrap, tools, filters]) watcher.observe(part);
}

function buildLegend() {
  graph.legendRepos = h('span', { class: 'lg-repos' });
  graph.legendEl = h('div', { class: 'glegend', role: 'group', 'aria-label': tp('net.legend_group_aria') },
    h('div', { class: 'lg-l' },
      h('span', { text: tp('net.lg_repo') }), ' ', graph.legendRepos));
  graph.legendEl = $('#graph-wrap').appendChild(graph.legendEl);
}
