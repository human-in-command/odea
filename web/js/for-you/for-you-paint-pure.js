// @ts-check
// The held paint of the thread cards of "For You" (#2427): the reason is in the test file.

export const HELD_PAINT_RETRY_MS = 250;

/**
 * @typedef {object} HeldPaintDeps
 * @property {() => boolean} active
 * @property {() => boolean} busy
 * @property {() => void} paint
 * @property {number} [retryMs]
 * @property {(fn: () => void, ms: number) => unknown} [setTimer]
 * @property {(id: unknown) => void} [clearTimer]
 */

/**
 * @param {HeldPaintDeps} deps
 */
export function createHeldPaint({ active, busy, paint, retryMs = HELD_PAINT_RETRY_MS,
  setTimer = (fn, ms) => setTimeout(fn, ms), clearTimer = (id) => clearTimeout(/** @type {any} */ (id)) }) {
  let held = false;
  /** @type {unknown} */
  let timer = null;

  function cancel() {
    held = false;
    if (timer !== null) {
      clearTimer(timer);
      timer = null;
    }
  }

  /** @returns {boolean} */
  function request() {
    if (!active()) {
      cancel();
      return false;
    }
    if (busy()) {
      held = true;
      if (timer === null) {
        timer = setTimer(() => {
          timer = null;
          if (held) request();
        }, retryMs);
      }
      return false;
    }
    cancel();
    paint();
    return true;
  }

  return { request, cancel, pending: () => held };
}
