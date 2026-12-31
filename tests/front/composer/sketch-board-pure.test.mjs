import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  penStyle, startObject, dragObject, finishObject, hitIndex, labelTarget,
  boardPoint, floatingFieldPosition, cloneObjects, createBoard,
} from '../../../web/js/composer/sketch-board-pure.ts';

const pen = (overrides = {}) => ({
  tool: 'crayon', tone: 'violet', strokeWidth: 'm', dashed: false, ...overrides,
});

describe('sketch-board-pure', () => {
  it('penStyle includes non-medium widths and the dashed flag', () => {
    assert.deepEqual(penStyle(pen()), {});
    assert.deepEqual(penStyle(pen({ strokeWidth: 'f' })), { ep: 'f' });
    assert.deepEqual(penStyle(pen({ strokeWidth: 'e', dashed: true })), {
      ep: 'e', pointille: true,
    });
  });

  it('startObject creates strokes, shapes and lines and rejects other tools', () => {
    assert.deepEqual(startObject(pen(), 1, 2), {
      t: 'trait', ton: 'violet', pts: [[1, 2]],
    });
    assert.deepEqual(startObject(pen({ tool: 'crayon', strokeWidth: 'e', dashed: true }), 3, 4), {
      t: 'trait', ton: 'violet', pts: [[3, 4]], ep: 'e', pointille: true,
    });
    assert.deepEqual(startObject(pen({ tool: 'surligneur', strokeWidth: 'e', dashed: true }), 5, 6), {
      t: 'surligneur', ton: 'violet', pts: [[5, 6]], ep: 'e',
    });
    assert.deepEqual(startObject(pen({ tool: 'boite' }), 7, 8), {
      t: 'boite', ton: 'violet', x: 7, y: 8, w: 0, h: 0,
    });
    assert.deepEqual(startObject(pen({ tool: 'ellipse', strokeWidth: 'f' }), 9, 10), {
      t: 'ellipse', ton: 'violet', x: 9, y: 10, w: 0, h: 0, ep: 'f',
    });
    assert.deepEqual(startObject(pen({ tool: 'ligne' }), 11, 12), {
      t: 'ligne', ton: 'violet', x1: 11, y1: 12, x2: 11, y2: 12,
    });
    assert.deepEqual(startObject(pen({ tool: 'fleche', dashed: true }), 13, 14), {
      t: 'fleche', ton: 'violet', x1: 13, y1: 14, x2: 13, y2: 14, pointille: true,
    });
    for (const tool of ['texte', 'gomme', 'unknown']) {
      assert.equal(startObject(pen({ tool }), 0, 0), null);
    }
  });

  it('dragObject updates each object type from the departure point', () => {
    const trait = { t: 'trait', ton: 'blanc', pts: [[0, 0]] };
    dragObject(trait, [0, 0], [10, 20]);
    assert.deepEqual(trait.pts, [[0, 0], [10, 20]]);

    const highlight = { t: 'surligneur', ton: 'jaune', pts: [[1, 1]] };
    dragObject(highlight, [1, 1], [4, 5]);
    assert.deepEqual(highlight.pts, [[1, 1], [4, 5]]);

    const box = { t: 'boite', ton: 'blanc', x: 0, y: 0, w: 0, h: 0 };
    dragObject(box, [100, 80], [60, 120]);
    assert.deepEqual(box, { t: 'boite', ton: 'blanc', x: 60, y: 80, w: 40, h: 40 });
    dragObject(box, [50, 50], [20, 90]);
    assert.deepEqual(box, { t: 'boite', ton: 'blanc', x: 20, y: 50, w: 30, h: 40 });

    const ellipse = { t: 'ellipse', ton: 'vert', x: 0, y: 0, w: 0, h: 0 };
    dragObject(ellipse, [10, 10], [10, 10]);
    assert.deepEqual(ellipse, { t: 'ellipse', ton: 'vert', x: 10, y: 10, w: 0, h: 0 });

    const line = { t: 'ligne', ton: 'blanc', x1: 1, y1: 2, x2: 1, y2: 2 };
    dragObject(line, [1, 2], [9, 10]);
    assert.deepEqual(line, { t: 'ligne', ton: 'blanc', x1: 1, y1: 2, x2: 9, y2: 10 });

    const arrow = { t: 'fleche', ton: 'corail', x1: 2, y1: 3, x2: 2, y2: 3 };
    dragObject(arrow, [2, 3], [8, 11]);
    assert.deepEqual(arrow, { t: 'fleche', ton: 'corail', x1: 2, y1: 3, x2: 8, y2: 11 });
  });

  it('finishObject smooths strokes and rejects shapes or lines below 8 px', () => {
    const stroke = {
      t: 'trait', ton: 'blanc', pts: [[0, 0], [0.5, 0.5], [10, 10], [10, 10], [10.1, 10.2]],
    };
    assert.equal(finishObject(stroke), stroke);
    assert.deepEqual(stroke.pts, [[0, 0], [10, 10], [10.1, 10.2]]);

    const highlight = { t: 'surligneur', ton: 'jaune', pts: [[5, 5], [5.2, 5.1], [20, 20]] };
    assert.equal(finishObject(highlight), highlight);
    assert.deepEqual(highlight.pts, [[5, 5], [20, 20]]);

    for (const t of ['boite', 'ellipse']) {
      const accepted = { t, ton: 'blanc', x: 0, y: 0, w: 8, h: 8 };
      assert.equal(finishObject(accepted), accepted);
      assert.equal(finishObject({ ...accepted, w: 7.99 }), null);
      assert.equal(finishObject({ ...accepted, h: 7.99 }), null);
    }

    for (const t of ['ligne', 'fleche']) {
      const accepted = { t, ton: 'blanc', x1: 0, y1: 0, x2: 8, y2: 0 };
      assert.equal(finishObject(accepted), accepted);
      assert.equal(finishObject({ ...accepted, x2: 7.99 }), null);
    }

    assert.equal(finishObject({ t: 'texte', ton: 'blanc', x: 0, y: 0, texte: 'Hi' }), null);
  });

  it('hitIndex prefers the topmost object and uses the wider highlighter tolerance', () => {
    const trait = { t: 'trait', ton: 'blanc', pts: [[0, 0], [100, 0]] };
    const highlight = { t: 'surligneur', ton: 'jaune', pts: [[0, 50], [100, 50]] };
    const backBox = { t: 'boite', ton: 'blanc', x: 0, y: 100, w: 100, h: 50 };
    const frontBox = { t: 'boite', ton: 'blanc', x: 20, y: 110, w: 100, h: 50 };
    const objects = [trait, highlight, backBox, frontBox];

    assert.equal(hitIndex(objects, 50, 0), 0);
    assert.equal(hitIndex(objects, 50, 16), -1);
    assert.equal(hitIndex(objects, 50, 66), 1);
    assert.equal(hitIndex(objects, 50, 68), -1);
    assert.equal(hitIndex(objects, 10, 100), 2);
    assert.equal(hitIndex(objects, 50, 110), 3);
    assert.equal(hitIndex(objects, 10, 88), -1);
    assert.equal(hitIndex([], 50, 50), -1);
  });

  it('labelTarget picks contained shapes and nearby text topmost-first', () => {
    const backBox = { t: 'boite', ton: 'blanc', x: 10, y: 10, w: 120, h: 100 };
    const frontBox = { t: 'boite', ton: 'violet', x: 20, y: 20, w: 80, h: 60, texte: 'Front' };
    const ellipse = { t: 'ellipse', ton: 'vert', x: 150, y: 10, w: 40, h: 40 };
    const text = { t: 'texte', ton: 'corail', x: 250, y: 50, texte: 'Label' };
    const objects = [backBox, frontBox, ellipse, text];

    assert.deepEqual(labelTarget(objects, 50, 50), { index: 1, object: frontBox });
    assert.deepEqual(labelTarget(objects, 170, 30), { index: 2, object: ellipse });
    assert.deepEqual(labelTarget(objects, 270, 45), { index: 3, object: text });
    assert.equal(labelTarget(objects, 310, 50), null);
    assert.equal(labelTarget(objects, 5, 5), null);
    assert.equal(labelTarget([], 0, 0), null);
  });

  it('boardPoint scales the client position into the canvas and clamps edges', () => {
    const rect = { left: 100, top: 50, width: 540, height: 190 };
    assert.deepEqual(boardPoint(370, 145, rect), [540, 190]);
    assert.deepEqual(boardPoint(-100, -100, rect), [0, 0]);
    assert.deepEqual(boardPoint(1000, 1000, rect), [1080, 380]);
    assert.deepEqual(boardPoint(150, 70, { left: 100, top: 50, width: 0, height: 0 }), [50, 20]);
  });

  it('floatingFieldPosition maps coordinates and clamps to the available rect', () => {
    const rect = { width: 540, height: 190 };
    assert.deepEqual(floatingFieldPosition(540, 190, rect, false), { left: 270, top: 80 });
    assert.deepEqual(floatingFieldPosition(540, 190, rect, true), { left: 190, top: 80 });
    assert.deepEqual(floatingFieldPosition(1080, 380, { width: 1080, height: 380 }, false), {
      left: 930, top: 346,
    });
    assert.deepEqual(floatingFieldPosition(0, 0, rect, false), { left: 8, top: 8 });
    assert.deepEqual(floatingFieldPosition(100, 50, { width: 0, height: 0 }, false), {
      left: 100, top: 35,
    });
    assert.deepEqual(floatingFieldPosition(100, 50, { width: 0, height: 0 }, true), {
      left: 20, top: 35,
    });
  });

  it('cloneObjects returns an isolated deep copy and handles nullish input', () => {
    assert.deepEqual(cloneObjects(null), []);
    assert.deepEqual(cloneObjects(undefined), []);
    assert.deepEqual(cloneObjects([]), []);

    const stroke = { t: 'trait', ton: 'blanc', pts: [[1, 2], [3, 4]], ep: 'e' };
    const highlight = { t: 'surligneur', ton: 'jaune', pts: [[5, 6]] };
    const box = { t: 'boite', ton: 'violet', x: 1, y: 2, w: 3, h: 4, texte: 'Note' };
    const text = { t: 'texte', ton: 'corail', x: 5, y: 6, texte: 'Hi' };
    const original = [stroke, highlight, box, text];
    const copy = cloneObjects(original);

    assert.deepEqual(copy, original);
    assert.notEqual(copy, original);
    assert.notEqual(copy[0], stroke);
    assert.notEqual(copy[0].pts, stroke.pts);
    assert.notEqual(copy[0].pts[0], stroke.pts[0]);
    assert.notEqual(copy[2], box);
    copy[0].pts[0][0] = 99;
    copy[2].texte = 'Changed';
    assert.deepEqual(stroke.pts[0], [1, 2]);
    assert.equal(box.texte, 'Note');
  });

  it('createBoard supports add, undo, redo, clear and clears redo on a new edit', () => {
    const board = createBoard();
    const first = { t: 'boite', ton: 'violet', x: 1, y: 2, w: 8, h: 8 };
    const second = { t: 'texte', ton: 'blanc', x: 3, y: 4, texte: 'Hi' };

    assert.deepEqual(board.objects(), []);
    assert.equal(board.canUndo(), false);
    assert.equal(board.canRedo(), false);

    board.add(first);
    board.add(second);
    assert.deepEqual(board.objects(), [first, second]);

    board.undo();
    assert.deepEqual(board.objects(), [first]);
    assert.equal(board.canRedo(), true);
    board.undo();
    assert.deepEqual(board.objects(), []);
    assert.equal(board.canUndo(), false);

    board.redo();
    assert.deepEqual(board.objects(), [first]);
    board.add(second);
    assert.equal(board.canRedo(), false);
    assert.deepEqual(board.objects(), [first, second]);

    board.clear();
    assert.deepEqual(board.objects(), []);
    assert.equal(board.canUndo(), true);
    board.undo();
    assert.deepEqual(board.objects(), [first, second]);
  });

  it('createBoard snapshots manual mutations without sharing point arrays', () => {
    const board = createBoard();
    const stroke = { t: 'trait', ton: 'blanc', pts: [[0, 0], [10, 0]] };
    board.add(stroke);
    board.snapshot();
    stroke.pts.push([20, 0]);
    board.remove(0);
    assert.deepEqual(board.objects(), []);
    board.undo();
    assert.deepEqual(board.objects()[0].pts, [[0, 0], [10, 0]]);
    assert.notEqual(board.objects()[0], stroke);
  });

  it('createBoard load resets history and clones loaded objects', () => {
    const board = createBoard();
    board.add({ t: 'texte', ton: 'blanc', x: 0, y: 0, texte: 'Before' });
    const source = [{ t: 'trait', ton: 'blanc', pts: [[1, 1], [9, 9]] }];
    board.load(source);
    assert.deepEqual(board.objects(), source);
    assert.equal(board.canUndo(), false);
    assert.equal(board.canRedo(), false);
    source[0].pts[0][0] = 99;
    assert.deepEqual(board.objects()[0].pts, [[1, 1], [9, 9]]);
    board.load();
    assert.deepEqual(board.objects(), []);
  });

  it('createBoard caps undo and redo history at 40 entries', () => {
    const board = createBoard();
    for (let i = 0; i < 41; i += 1) {
      board.add({ t: 'texte', ton: 'blanc', x: i, y: 0, texte: String(i) });
    }
    let undos = 0;
    while (board.canUndo()) {
      board.undo();
      undos += 1;
    }
    assert.equal(undos, 40);
    assert.equal(board.objects().length, 1);
    assert.equal(board.objects()[0].texte, '0');
    let redos = 0;
    while (board.canRedo()) {
      board.redo();
      redos += 1;
    }
    assert.equal(redos, 40);
    assert.equal(board.objects().length, 41);
  });
});
