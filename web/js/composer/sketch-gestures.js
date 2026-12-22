/*
 * Odea v2 — sketch-gestures.js:
 * the pointer interactions of the sketch board: drawing, erasing, and the double-click that
 * edits a label. What a gesture produces is computed in `sketch-board-pure.js`.
 */

import {
  boardPoint, dragObject, finishObject, hitIndex, labelTarget, penStyle, startObject,
} from './sketch-board-pure.js';

/** @typedef {import('./sketch-pure.js').SketchObject} SketchObject */
/** @typedef {ReturnType<typeof import('./sketch-board-pure.js').createBoard>} Board */
/** @typedef {ReturnType<typeof import('./sketch-palette.js').sketchPalette>} Palette */
/** @typedef {ReturnType<typeof import('./sketch-text-field.js').floatingTextField>} TextField */

/**
 * The double-click in a frame (or on an existing text) edits its label.
 * @param {Board} board
 * @param {TextField} text
 * @param {number[]} point
 * @returns {boolean} whether something was there to edit
 */
function editLabel(board, text, [x, y]) {
  const target = labelTarget(board.objects(), x, y);
  if (!target) return false;
  const { index, object: o } = target;
  if (o.t === 'texte') {
    text.open(o.x, o.y, o.texte || '', false, (txt) => {
      board.snapshot();
      if (!txt) board.remove(index);
      else o.texte = txt;
    });
  } else if (o.t === 'boite' || o.t === 'ellipse') {
    text.open(o.x + o.w / 2, o.y + o.h / 2, o.texte || '', true, (txt) => {
      if (txt === (o.texte || '')) return;
      board.snapshot();
      o.texte = txt || undefined;
    });
  }
  return true;
}

/**
 * Wires the gestures on `canvas`. Returns what the painting reads (`inProgress()`,
 * `hovered()`, the object the eraser is over) and `clearHover()`, `dropInProgress()`.
 * @param {{ canvas: HTMLCanvasElement, board: Board, palette: Palette, text: TextField,
 *   paint: () => void }} parts
 */
export function wireGestures({ canvas, board, palette, text, paint }) {
  /** @type {SketchObject | null} */
  let inProgress = null;
  let hovered = -1;
  let erasePushed = false;
  /** @type {number[] | null} where the pointer went down */
  let departure = null;

  /** @param {MouseEvent} ev */
  const point = (ev) => boardPoint(ev.clientX, ev.clientY, canvas.getBoundingClientRect());

  /** @param {number[]} at @param {boolean} alreadyPushed one undo step per eraser stroke */
  function rubOut([x, y], alreadyPushed) {
    const i = hitIndex(board.objects(), x, y);
    if (i < 0) return alreadyPushed;
    if (!alreadyPushed) board.snapshot();
    board.remove(i);
    hovered = -1;
    paint();
    return true;
  }

  canvas.addEventListener('pointerdown', (ev) => {
    if (ev.button !== 0) return;
    const at = point(ev);
    const [x, y] = at;
    const pen = palette.pen();
    if (pen.tool === 'texte') {
      ev.preventDefault();
      text.open(x, y, '', false, (txt) => {
        if (!txt) return;
        const now = palette.pen();
        board.add({ t: 'texte', ton: now.tone, x, y, texte: txt, ...penStyle(now) });
      });
      return;
    }
    text.validate(false);
    ev.preventDefault();
    try { canvas.setPointerCapture(ev.pointerId); } catch (e) { /* test/old browser */ }
    departure = at;
    if (pen.tool === 'gomme') {
      erasePushed = rubOut(at, false);
      return;
    }
    inProgress = startObject(palette.pen(), x, y);
    paint();
  });

  canvas.addEventListener('pointermove', (ev) => {
    const at = point(ev);
    const erasing = palette.pen().tool === 'gomme';
    if (erasing && !departure) {
      const idx = hitIndex(board.objects(), at[0], at[1]);
      if (idx !== hovered) { hovered = idx; paint(); }
      return;
    }
    if (!departure) return;
    if (erasing) {
      erasePushed = rubOut(at, erasePushed);
      return;
    }
    if (!inProgress) return;
    dragObject(inProgress, departure, at);
    paint();
  });

  const finishAction = () => {
    departure = null;
    erasePushed = false;
    if (!inProgress) return;
    const obj = finishObject(inProgress);
    inProgress = null;
    if (obj) board.add(obj);
    paint();
  };

  canvas.addEventListener('pointerup', finishAction);
  canvas.addEventListener('pointercancel', finishAction);
  canvas.addEventListener('pointerleave', () => {
    if (hovered !== -1) { hovered = -1; paint(); }
  });
  canvas.addEventListener('dblclick', (ev) => {
    if (editLabel(board, text, point(ev))) ev.preventDefault();
  });

  return {
    inProgress: () => inProgress,
    hovered: () => hovered,
    clearHover: () => { hovered = -1; },
    dropInProgress: () => { inProgress = null; },
  };
}
