import {
  boardPoint, dragObject, finishObject, hitIndex, labelTarget, penStyle, startObject,
} from './sketch-board-pure.ts';
import type { createBoard } from './sketch-board-pure.ts';
import type { SketchObject } from './sketch-pure.ts';
import type { sketchPalette } from './sketch-palette.ts';
import type { floatingTextField } from './sketch-text-field.ts';

type Board = ReturnType<typeof createBoard>;
type Palette = ReturnType<typeof sketchPalette>;
type TextField = ReturnType<typeof floatingTextField>;

function editLabel(board: Board, text: TextField, [x, y]: number[]): boolean {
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

export function wireGestures({ canvas, board, palette, text, paint }: {
  canvas: HTMLCanvasElement;
  board: Board;
  palette: Palette;
  text: TextField;
  paint: () => void;
}) {
  let inProgress: SketchObject | null = null;
  let hovered = -1;
  let erasePushed = false;
  let departure: number[] | null = null;

  const point = (ev: MouseEvent) => boardPoint(ev.clientX, ev.clientY, canvas.getBoundingClientRect());

  function rubOut([x, y]: number[], alreadyPushed: boolean) {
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
