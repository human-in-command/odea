// The held paint of the thread cards of "For You" (#2427): the reason is in the test file.

export const HELD_PAINT_RETRY_MS = 250;

export type HeldPaintDeps = {
  active: () => boolean;
  busy: () => boolean;
  paint: () => void;
  retryMs?: number;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
};

export function createHeldPaint({ active, busy, paint, retryMs = HELD_PAINT_RETRY_MS,
  setTimer = (fn, ms) => setTimeout(fn, ms), clearTimer = (id) => clearTimeout((id as any)) }: HeldPaintDeps) {
  let held = false;
  let timer: unknown = null;

  function cancel() {
    held = false;
    if (timer !== null) {
      clearTimer(timer);
      timer = null;
    }
  }

  function request(): boolean {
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
