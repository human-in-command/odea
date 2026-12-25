// @ts-check
/*
 * Odea v2 — network-tap-pure.js: the decisions of the Network scene taps (mouse, finger, stylus): does a press start a tap, does a release end one, do two taps make a double. They read nothing but numbers: the listeners stay in `network-init.js`.
 *
 * Pure logic: neither DOM nor network.
 */

/** The limits of a tap: its tolerance (px) per pointer kind, its longest press (ms), the double (ms, px). */
export const TAP = { mouseTol: 6, fingerTol: 14, maxPress: 700, doubleMs: 500, doubleDist: 40 };

/**
 * @typedef {{ x: number, y: number, t: number, id: number }} TapDown
 * @typedef {{ id: *, t: number, x: number, y: number }} TapLast
 * @typedef {{ pointerId: number, pointerType: string, button?: number, clientX: number, clientY: number, timeStamp: number, type?: string }} TapEvent
 */

/**
 * A press starts a tap only when it is the only pointer down and, for a mouse, the main button.
 * `activeCount` counts the pointers down, this one included.
 * @param {number} activeCount
 * @param {TapEvent} ev
 * @returns {TapDown | null}
 */
export function pressTap(activeCount, ev) {
  if (activeCount > 1) return null;   // pinching is not tapping
  if (ev.pointerType === 'mouse' && ev.button !== 0) return null;
  return { x: ev.clientX, y: ev.clientY, t: ev.timeStamp, id: ev.pointerId };
}

/**
 * A release ends a tap when it is the pointer that pressed, not cancelled, short and still
 * (a drag is not a tap).
 * @param {TapDown | null} down
 * @param {TapEvent} ev
 * @returns {boolean}
 */
export function releaseIsTap(down, ev) {
  if (!down || down.id !== ev.pointerId || ev.type === 'pointercancel') return false;
  const tol = ev.pointerType === 'mouse' ? TAP.mouseTol : TAP.fingerTol;
  const moves = Math.hypot(ev.clientX - down.x, ev.clientY - down.y);
  return !(moves > tol || ev.timeStamp - down.t > TAP.maxPress);
}

/**
 * Two taps on the same target within `TAP.doubleMs` and `TAP.doubleDist` make a double; the
 * memory of the last tap is then forgotten. Times are read from event timestamps.
 * @param {TapLast | null} last
 * @param {{ id: * } | null | undefined} target
 * @param {TapEvent} ev
 * @returns {{ double: boolean, last: TapLast | null }}
 */
export function nextTap(last, target, ev) {
  const now = ev.timeStamp;
  const double = !!(target && last && last.id === target.id && now - last.t < TAP.doubleMs &&
                    Math.hypot(ev.clientX - last.x, ev.clientY - last.y) < TAP.doubleDist);
  return { double, last: double ? null : { id: target ? target.id : null, t: now, x: ev.clientX, y: ev.clientY } };
}

/**
 * A hovered name opens into a card, which takes its place elsewhere: as long as the mouse stays
 * where the name was read, and no other name came there, it still points at that session.
 *
 * @template N
 * @template {{ node?: N }} H
 * @param {H | null | undefined} hit what lies under the pointer, or null
 * @param {{ node: N, left: number, right: number, top: number, bottom: number } | null | undefined} read the name read last, or null
 * @param {number} x @param {number} y
 * @param {{named: boolean, box: (node: N) => {left: number, right: number, top: number, bottom: number},
 *   there: (node: N) => boolean}} on `named`: the hit is a name
 * @returns {{hit: H | { node: N } | null | undefined, read: { node: N, left: number, right: number, top: number, bottom: number } | null}}
 */
export function keptName(hit, read, x, y, { named, box, there }) {
  if (named && hit && hit.node !== undefined) {
    if (read && read.node === hit.node) return { hit, read };
    const r = box(hit.node);
    return { hit, read: { node: hit.node, left: r.left - 2, right: r.right + 2, top: r.top - 2, bottom: r.bottom + 2 } };
  }
  if (read && there(read.node) && x >= read.left && x <= read.right && y >= read.top && y <= read.bottom) {
    return { hit: { node: read.node }, read };
  }
  return { hit, read: null };
}
