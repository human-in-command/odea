/*
 * Odea v2 — sketch-palette.js:
 * the drawing settings of the sketch board (tool, color, stroke width, dashed) and their
 * buttons. `sketch.js` lays them out and owns what a tool change does to the board.
 */

import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { loc, toneColor, STROKE_WIDTHS, TONES } from './sketch-pure.js';

export const TOOLS = [
  { id: 'crayon', get label() { return tp('crq.tool_pen'); }, key: '1', get help() { return tp('crq.tool_pen_tip'); } },
  { id: 'boite', get label() { return tp('crq.tool_box'); }, key: '2', get help() { return tp('crq.tool_box_tip'); } },
  { id: 'ellipse', get label() { return loc('◯ Ellipse', '◯ Ellipse'); }, key: '6', get help() { return loc('Tracer un cercle ou une ellipse (double-clic pour écrire)', 'Draw a circle or ellipse (double-click inside to label)'); } },
  { id: 'ligne', get label() { return loc('╱ Ligne', '╱ Line'); }, key: '7', get help() { return loc('Tracer une ligne droite', 'Draw a straight line'); } },
  { id: 'fleche', get label() { return tp('crq.tool_arrow'); }, key: '3', get help() { return tp('crq.tool_arrow_tip'); } },
  { id: 'surligneur', get label() { return loc('🖍 Surligneur', '🖍 Highlighter'); }, key: '8', get help() { return loc('Surligner une zone à main levée', 'Highlight an area freehand'); } },
  { id: 'texte', get label() { return tp('crq.tool_text'); }, key: '4', get help() { return tp('crq.tool_text_tip'); } },
  { id: 'gomme', get label() { return tp('crq.tool_eraser'); }, key: '5', get help() { return tp('crq.tool_eraser_tip'); } },
];

/**
 * The color swatches and the free color picker, the chosen one marked.
 * @param {string} initial
 */
function toneControls(initial) {
  let tone = initial;
  /** @type {Map<string, HTMLElement>} */
  const buttons = new Map();
  const swatches = TONES.map((t) => {
    const b = h('button', {
      class: `sk-pill crq-ton-${t.id}` + (t.id === tone ? ' actif' : ''),
      type: 'button', 'aria-label': t.label, title: t.label,
      dataset: { tone: t.id },
      onclick: () => choose(t.id),
    });
    // Set the exact fixed hex color inline so swatches never shift across UI themes.
    b.style.backgroundColor = t.css;
    buttons.set(t.id, b);
    return b;
  });
  const customColor = h('input', {
    type: 'color',
    class: 'sk-color-input',
    value: toneColor(tone),
    'aria-label': loc('Couleur personnalisée', 'Custom color'),
    title: loc('Choisir une couleur libre', 'Pick a custom color'),
  });
  customColor.addEventListener('input', () => {
    choose(customColor.value);
  });
  /** @param {string} id a preset color, or a free hex color */
  function choose(id) {
    tone = id;
    const isPreset = buttons.has(id);
    for (const [k, b] of buttons) b.classList.toggle('actif', k === id);
    customColor.classList.toggle('actif', !isPreset);
    customColor.value = toneColor(id);
  }
  return { swatches, customColor, choose, current: () => tone };
}

/** The stroke width buttons and the "dashed" toggle. */
function strokeControls() {
  let width = 'm';
  let dashed = false;
  /** @type {Map<string, HTMLElement>} */
  const buttons = new Map();
  const widthButtons = STROKE_WIDTHS.map((w) => {
    const dot = h('span', { class: `sk-width-dot sk-width-${w.id}`, 'aria-hidden': 'true' });
    const b = h('button', {
      class: 'sk-tool sk-width-btn' + (w.id === width ? ' actif' : ''),
      type: 'button', 'aria-label': w.label, title: w.label,
      onclick: () => {
        width = w.id;
        for (const [k, other] of buttons) other.classList.toggle('actif', k === w.id);
      },
    }, dot);
    buttons.set(w.id, b);
    return b;
  });
  const dashButton = h('button', {
    class: 'sk-tool sk-dash-btn',
    type: 'button',
    text: '┄',
    'aria-pressed': 'false',
    'aria-label': loc('Trait en pointillés', 'Dashed stroke'),
    title: loc('Basculer trait continu / pointillés', 'Toggle solid / dashed stroke'),
    onclick: () => {
      dashed = !dashed;
      dashButton.classList.toggle('actif', dashed);
      dashButton.setAttribute('aria-pressed', String(dashed));
    },
  });
  return { widthButtons, dashButton, width: () => width, dashed: () => dashed };
}

/**
 * The tool, color and stroke of the next drawing. `onToolClick(id)`: a click on a tool
 * button; the caller then marks it with `markTool`.
 * @param {(id: string) => void} onToolClick
 */
export function sketchPalette(onToolClick) {
  let tool = 'crayon';
  /** @type {Map<string, HTMLElement>} */
  const toolButtons = new Map();
  const toolBar = TOOLS.map((o) => {
    const b = h('button', {
      class: 'sk-tool' + (o.id === tool ? ' actif' : ''),
      type: 'button', text: o.label, title: o.help,
      onclick: () => onToolClick(o.id),
    });
    toolButtons.set(o.id, b);
    return b;
  });
  const tones = toneControls('blanc');
  const stroke = strokeControls();
  /** @param {string} id */
  const markTool = (id) => {
    tool = id;
    for (const [k, b] of toolButtons) b.classList.toggle('actif', k === id);
  };
  /** @returns {import('./sketch-board-pure.js').PenSettings} */
  const pen = () => ({ tool, tone: tones.current(), strokeWidth: stroke.width(), dashed: stroke.dashed() });
  return {
    toolBar,
    swatches: tones.swatches,
    customColor: tones.customColor,
    widthButtons: stroke.widthButtons,
    dashButton: stroke.dashButton,
    pen,
    markTool,
    chooseTone: tones.choose,
  };
}
