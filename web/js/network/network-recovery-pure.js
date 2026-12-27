// @ts-check

export const RECOVERY_STATES = /** @type {const} */ ([
  'shown', 'loading', 'waiting', 'late', 'failed', 'lost', 'stuck', 'refused',
]);

/** @typedef {(typeof RECOVERY_STATES)[number]} RecoveryState */
/** @typedef {'load'|'grace'|'deadline'|'ready'|'fail'|'lose'|'restore'|'refuse'|'retry'} RecoveryEvent */

export const LOADING_GRACE_MS = 1000;
export const LOADING_DEADLINE_MS = 15000;
export const LOST_DEADLINE_MS = 6000;

/** @type {Record<RecoveryEvent, Partial<Record<RecoveryState, RecoveryState>>>} */
const NEXT = {
  load: { shown: 'loading', refused: 'loading', failed: 'loading' },
  grace: { loading: 'waiting' },
  deadline: { loading: 'late', waiting: 'late', lost: 'stuck' },
  ready: { loading: 'shown', waiting: 'shown', late: 'shown', failed: 'shown' },
  fail: { loading: 'failed', waiting: 'failed', late: 'failed' },
  lose: { shown: 'lost' },
  restore: { lost: 'shown', stuck: 'shown' },
  refuse: { shown: 'refused', loading: 'refused', waiting: 'refused', late: 'refused', lost: 'refused', stuck: 'refused' },
  retry: { late: 'waiting', failed: 'waiting', stuck: 'shown', refused: 'shown' },
};

/**
 * @param {RecoveryState} state
 * @param {RecoveryEvent} event
 * @returns {RecoveryState}
 */
export function nextState(state, event) {
  return NEXT[event][state] ?? state;
}

/** @typedef {{ title: string | null, lines: string[], retry: boolean }} Notice */

/** @type {Readonly<Record<RecoveryState, Notice | null>>} */
const NOTICES = {
  shown: null,
  loading: null,
  waiting: { title: null, lines: ['net.view_loading'], retry: false },
  late: { title: null, lines: ['net.view_late'], retry: true },
  failed: { title: null, lines: ['net.view_failed'], retry: true },
  lost: { title: null, lines: ['net.view_lost'], retry: false },
  stuck: { title: null, lines: ['net.view_lost'], retry: true },
  refused: { title: 'net.webgl_title', lines: ['net.webgl_missing', 'net.webgl_fallback'], retry: true },
};

/** @param {RecoveryState} state */
export const noticeOf = (state) => NOTICES[state];

/**
 * @param {RecoveryState} state
 * @returns {{ event: 'grace'|'deadline', ms: number }[]}
 */
export function timersOf(state) {
  if (state === 'loading') {
    return [{ event: 'grace', ms: LOADING_GRACE_MS }, { event: 'deadline', ms: LOADING_DEADLINE_MS }];
  }
  if (state === 'lost') return [{ event: 'deadline', ms: LOST_DEADLINE_MS }];
  return [];
}

/**
 * @param {{
 *   setTimeout: (fn: () => void, ms: number) => unknown,
 *   clearTimeout: (id: unknown) => void,
 *   onChange: (state: RecoveryState) => void,
 * }} deps
 */
export function createRecovery({ setTimeout, clearTimeout, onChange }) {
  /** @type {RecoveryState} */
  let state = 'shown';
  /** @type {Map<string, unknown>} */
  const timers = new Map();

  const disarm = () => {
    for (const id of timers.values()) clearTimeout(id);
    timers.clear();
  };

  /** @param {RecoveryEvent} event */
  function send(event) {
    const next = nextState(state, event);
    if (next === state) return;
    state = next;
    if (event !== 'grace') {
      disarm();
      const armed = next === 'waiting' ? timersOf('loading').filter((t) => t.event === 'deadline') : timersOf(next);
      for (const t of armed) timers.set(t.event, setTimeout(() => send(t.event), t.ms));
    }
    onChange(state);
  }

  return { send, state: () => state };
}
