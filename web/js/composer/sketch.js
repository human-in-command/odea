/*
 * Odea v2 — the user's interface, sketch.js:
 * Quick sketch board built into a thread's composer: the drawer, its actions (undo, redo,
 * clear, background, size) and two-layer PNG export with `iTXt odea:croquis` metadata.
 * Settings in `sketch-palette.js`, pointer gestures in `sketch-gestures.js`, the floating
 * text field in `sketch-text-field.js`, canvas primitives in `sketch-render.js`.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import {
  extractPngChunk, injectPngChunk, loc, sketchName, normalizeScene, DEFAULT_CANVAS,
} from './sketch-pure.js';
import { createBoard } from './sketch-board-pure.js';
import { drawBackgroundGrid, drawImageContain, drawObject, loadImageBlob } from './sketch-render.js';
import { sketchPalette, TOOLS } from './sketch-palette.js';
import { floatingTextField } from './sketch-text-field.js';
import { wireGestures } from './sketch-gestures.js';

/** @typedef {import('./sketch-render.js').BackgroundImage} BackgroundImage */
/** @typedef {import('../../../tests/front/types/api.js').PendingFile} PendingFile */

const WIDTH = DEFAULT_CANVAS[0];
const HEIGHT = DEFAULT_CANVAS[1];
const EXPORT_SCALE = 2;

// Keeps the background image of a pending sketch in memory while the tab lives.
/** @type {WeakMap<File, BackgroundImage>} */
const backgroundsByFile = new WeakMap();

/** The controls of the bar besides the palette, and the line under the board. */
function boardControls() {
  return {
    counter: h('span', { class: 'crq-compteur' }),
    undo: h('button', { class: 'sk-tool', type: 'button', text: tp('crq.undo'), title: tp('crq.undo_tip') }),
    redo: h('button', { class: 'sk-tool', type: 'button', text: loc('↷ Rétablir', '↷ Redo'), title: loc('Rétablir le geste annulé (Ctrl + Y)', 'Redo undone stroke (Ctrl + Y)') }),
    clear: h('button', { class: 'sk-tool', type: 'button', text: tp('crq.clear'), title: tp('crq.clear_tip') }),
    backgroundInput: h('input', { type: 'file', accept: 'image/*', hidden: true }),
    background: h('button', { class: 'sk-tool', type: 'button', text: tp('crq.bg'), title: tp('crq.bg_tip') }),
    size: h('button', { class: 'sk-tool crq-taille', type: 'button', text: tp('lect.enlarge'), title: tp('crq.size_tip') }),
    join: h('button', { class: 'btn primary sk-join', type: 'button', text: tp('crq.attach'), title: tp('crq.attach_tip') }),
    close: h('button', { class: 'sk-close', type: 'button', text: '×', 'aria-label': tp('crq.close_aria'), title: tp('visio.close_esc') }),
  };
}

/**
 * The drawer: the bar, the board and the footer.
 * @param {ReturnType<typeof boardControls>} controls
 * @param {ReturnType<typeof sketchPalette>} palette
 * @param {HTMLCanvasElement} canvas
 * @param {HTMLInputElement} textInput
 */
function drawerEl(controls, palette, canvas, textInput) {
  const canvasZone = h('div', { class: 'sk-zone-canvas' }, canvas, textInput);
  return h('div', { class: 'sk-drawer', role: 'region', 'aria-label': tp('crq.pad_aria') },
    h('div', { class: 'sk-bar' },
      h('div', { class: 'sk-group' }, ...palette.toolBar),
      h('span', { class: 'sk-sep', 'aria-hidden': 'true' }),
      h('div', { class: 'sk-tones' }, ...palette.swatches, palette.customColor),
      h('span', { class: 'sk-sep', 'aria-hidden': 'true' }),
      h('div', { class: 'sk-group sk-style-group' }, ...palette.widthButtons, palette.dashButton),
      h('span', { class: 'sk-sep', 'aria-hidden': 'true' }),
      controls.undo, controls.redo, controls.clear, controls.background,
      h('span', { class: 'pt-fill' }),
      controls.size, controls.join, controls.close),
    canvasZone,
    h('div', { class: 'sk-footer' },
      controls.counter,
      h('span', { class: 'sk-help-footer', text: tp('crq.footer_hint') })),
    controls.backgroundInput);
}

/**
 * The keyboard of the drawer: undo, redo, Escape and the digit of each tool.
 * @param {HTMLElement} drawer
 * @param {{ textInput: HTMLInputElement, undo: () => void, redo: () => void, escape: () => void,
 *   chooseTool: (id: string) => void }} actions
 */
function wireKeyboard(drawer, { textInput, undo, redo, escape, chooseTool }) {
  drawer.addEventListener('keydown', (ev) => {
    if (document.activeElement === textInput) return;
    if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'z' && !ev.shiftKey) {
      ev.preventDefault();
      undo();
      return;
    }
    if ((ev.ctrlKey || ev.metaKey) && (ev.key.toLowerCase() === 'y' || (ev.key.toLowerCase() === 'z' && ev.shiftKey))) {
      ev.preventDefault();
      redo();
      return;
    }
    if (ev.key === 'Escape') {
      ev.preventDefault();
      escape();
      return;
    }
    const o = TOOLS.find((it) => it.key === ev.key);
    if (o && !ev.ctrlKey && !ev.metaKey && !ev.altKey) {
      ev.preventDefault();
      chooseTool(o.id);
    }
  });
}

/**
 * The board as a PNG file that carries its scene.
 * @param {HTMLCanvasElement} canvas already painted
 * @param {import('./sketch-pure.js').SketchObject[]} objects
 * @param {boolean} withBackground
 * @param {string} [forceName]
 */
async function exportFile(canvas, objects, withBackground, forceName) {
  const rawBlob = /** @type {Blob | null} `toBlob` passes a blob or null */ (
    await new Promise((ok) => canvas.toBlob(ok, 'image/png')));
  if (!rawBlob) throw new Error(tp('crq.err_export'));
  const bytes = new Uint8Array(await rawBlob.arrayBuffer());
  const scene = normalizeScene(DEFAULT_CANVAS, objects, withBackground);
  const enriched = injectPngChunk(bytes, scene);
  const name = forceName || sketchName(new Date());
  return new File([/** @type {Uint8Array<ArrayBuffer>} the export is never shared memory */ (enriched)], name, { type: 'image/png' });
}

/**
 * The painted board: its canvas, the palette and gestures that draw on it, its background
 * image, and the undo, redo, clear and background controls of the bar.
 * @param {ReturnType<typeof boardControls>} controls
 */
function sketchSurface(controls) {
  /** @type {BackgroundImage | null} */
  let background = null;
  const board = createBoard();

  const canvas = h('canvas', {
    class: 'sk-canvas',
    width: String(WIDTH * EXPORT_SCALE),
    height: String(HEIGHT * EXPORT_SCALE),
    'aria-label': tp('crq.canvas_aria'),
  });
  const ctx = canvas.getContext('2d');
  const text = floatingTextField(canvas, () => paint());
  const palette = sketchPalette((id) => chooseTool(id));
  const gestures = wireGestures({ canvas, board, palette, text, paint: () => paint() });

  function updateStateBar() {
    const objects = board.objects();
    controls.undo.disabled = !board.canUndo();
    controls.redo.disabled = !board.canRedo();
    controls.clear.disabled = !objects.length && !background;
    controls.background.textContent = background ? tp('crq.bg_remove') : tp('crq.bg');
    const n = objects.length;
    controls.counter.textContent = n
      ? (background ? tn('crq.items_on_img', n) : tn('crq.items', n))
      : (background ? tp('crq.bg_ready') : tp('crq.empty_hint'));
  }

  function paint() {
    ctx.save();
    ctx.scale(EXPORT_SCALE, EXPORT_SCALE);
    drawBackgroundGrid(ctx, WIDTH, HEIGHT);
    if (background && background.img) {
      drawImageContain(ctx, background.img, WIDTH, HEIGHT);
    }
    const erasing = palette.pen().tool === 'gomme';
    board.objects().forEach((o, i) => drawObject(ctx, o, erasing && i === gestures.hovered()));
    const inProgress = gestures.inProgress();
    if (inProgress) drawObject(ctx, inProgress, false);
    ctx.restore();
    updateStateBar();
  }

  /** @param {string} id */
  function chooseTool(id) {
    text.validate(false);
    palette.markTool(id);
    gestures.clearHover();
    canvas.dataset.outil = id;
    paint();
  }

  /** @param {() => void} step an undo or a redo */
  function travel(step) {
    text.validate(true);
    step();
    paint();
  }
  const undo = () => travel(board.undo);
  const redo = () => travel(board.redo);
  controls.undo.addEventListener('click', undo);
  controls.redo.addEventListener('click', redo);

  controls.clear.addEventListener('click', () => {
    text.validate(true);
    if (!board.objects().length && !background) return;
    board.clear();
    background = null;
    paint();
  });

  controls.background.addEventListener('click', () => {
    if (background) { background = null; paint(); }
    else controls.backgroundInput.click();
  });

  controls.backgroundInput.addEventListener('change', async () => {
    const f = controls.backgroundInput.files && controls.backgroundInput.files[0];
    controls.backgroundInput.value = '';
    if (!f) return;
    try {
      background = await loadImageBlob(f);
      paint();
    } catch (e) { /* ignored */ }
  });

  return {
    canvas, board, palette, text, gestures, paint, chooseTool, undo, redo,
    background: () => background,
    /** @param {BackgroundImage | null} next */
    setBackground: (next) => { background = next; },
    isEmpty: () => !board.objects().length && !background,
  };
}

/**
 * The sketch zone of a composer: its button, its drawer, and what it does with the pending
 * files of `attachments`.
 * @param {{ attachments: { replaceOrAdd: (old: PendingFile | null, file: File, name?: string, isSketch?: boolean) => void },
 *   focusText?: () => void }} parts
 */
export function sketchZone({ attachments, focusText }) {
  /** @type {PendingFile | null} the pending file being retouched */
  let editionTarget = null;
  let enlarged = false;
  const controls = boardControls();
  const surface = sketchSurface(controls);
  const { canvas, board, palette, text, gestures, paint, chooseTool, undo, redo } = surface;

  /** @param {boolean} [on] */
  function toggleLarge(on) {
    enlarged = typeof on === 'boolean' ? on : !enlarged;
    envelope.classList.toggle('grand', enlarged);
    controls.size.textContent = enlarged ? tp('crq.shrink') : tp('lect.enlarge');
  }
  controls.size.addEventListener('click', () => toggleLarge());

  const button = h('button', {
    class: 'btn cmp-sketch',
    type: 'button',
    text: tr('threads.sketch'),
    title: tp('crq.open_tip'),
  });
  const drawer = drawerEl(controls, palette, canvas, text.input);
  const envelope = h('div', { class: 'sk-envelope', hidden: true },
    h('div', { class: 'sk-veil', onclick: () => close() }),
    drawer);

  function open() {
    envelope.hidden = false;
    button.classList.add('actif');
    button.setAttribute('aria-expanded', 'true');
    canvas.dataset.outil = palette.pen().tool;
    paint();
  }

  function close() {
    text.validate(false);
    envelope.hidden = true;
    toggleLarge(false);
    button.classList.remove('actif');
    button.setAttribute('aria-expanded', 'false');
    editionTarget = null;
  }

  function reset() {
    board.load();
    gestures.dropInProgress();
    surface.setBackground(null);
    editionTarget = null;
    chooseTool('crayon');
    paint();
  }

  button.addEventListener('click', () => {
    if (envelope.hidden) open();
    else close();
  });
  controls.close.addEventListener('click', () => close());
  wireKeyboard(drawer, {
    textInput: text.input, undo, redo, chooseTool,
    escape: () => { close(); if (focusText) focusText(); },
  });

  /** Puts the board in the pending files of the message. */
  async function attach() {
    text.validate(false);
    if (surface.isEmpty()) {
      close();
      return false;
    }
    const targetName = (editionTarget && /^croquis-/i.test(editionTarget.name))
      ? editionTarget.name
      : sketchName(new Date());
    gestures.clearHover();
    paint();
    const usedBackground = surface.background();
    const file = await exportFile(canvas, board.objects(), !!usedBackground, targetName);
    if (usedBackground) backgroundsByFile.set(file, usedBackground);
    attachments.replaceOrAdd(editionTarget, file, targetName, true);
    reset();
    close();
    if (focusText) focusText();
    return true;
  }
  controls.join.addEventListener('click', () => { attach(); });

  /** Reopens a pending file on the board: a sketch with its objects, an image as background. */
  async function editPending(/** @type {PendingFile | null} */ entry) {
    if (!entry || !entry.file) return;
    try {
      const buf = await entry.file.arrayBuffer();
      const scene = extractPngChunk(new Uint8Array(buf));
      editionTarget = entry;
      if (scene) {
        board.load(scene.objets);
        surface.setBackground(backgroundsByFile.get(entry.file) || null);
        chooseTool('crayon');
      } else {
        surface.setBackground(await loadImageBlob(entry.file));
        board.load();
        palette.chooseTone('corail');
        chooseTool('boite');
      }
      open();
    } catch (e) { /* ignored */ }
  }

  return {
    button,
    envelope,
    open,
    close,
    editPending,
    attach,
    hasUnsentContent: () => !envelope.hidden && !surface.isEmpty(),
  };
}
