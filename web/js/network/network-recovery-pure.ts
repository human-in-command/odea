export const RECOVERY_STATES = ([
  'shown', 'loading', 'waiting', 'late', 'failed', 'lost', 'stuck', 'refused',
] as const);

export type RecoveryState = (typeof RECOVERY_STATES)[number];
export type RecoveryEvent = 'load'|'grace'|'deadline'|'ready'|'fail'|'lose'|'restore'|'refuse'|'retry';

export const LOADING_GRACE_MS = 1000;
export const LOADING_DEADLINE_MS = 15000;
export const LOST_DEADLINE_MS = 6000;

const NEXT: Record<RecoveryEvent, Partial<Record<RecoveryState, RecoveryState>>> = {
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

export function nextState(state: RecoveryState, event: RecoveryEvent): RecoveryState {
  return NEXT[event][state] ?? state;
}

export type Notice = { title: string | null, lines: string[], retry: boolean };

const NOTICES: Readonly<Record<RecoveryState, Notice | null>> = {
  shown: null,
  loading: null,
  waiting: { title: null, lines: ['net.view_loading'], retry: false },
  late: { title: null, lines: ['net.view_late'], retry: true },
  failed: { title: null, lines: ['net.view_failed'], retry: true },
  lost: { title: null, lines: ['net.view_lost'], retry: false },
  stuck: { title: null, lines: ['net.view_lost'], retry: true },
  refused: { title: 'net.webgl_title', lines: ['net.webgl_missing', 'net.webgl_fallback'], retry: true },
};

export const noticeOf = (state: RecoveryState) => NOTICES[state];

export function timersOf(state: RecoveryState): { event: 'grace'|'deadline', ms: number }[] {
  if (state === 'loading') {
    return [{ event: 'grace', ms: LOADING_GRACE_MS }, { event: 'deadline', ms: LOADING_DEADLINE_MS }];
  }
  if (state === 'lost') return [{ event: 'deadline', ms: LOST_DEADLINE_MS }];
  return [];
}

export function createRecovery({ setTimeout, clearTimeout, onChange }: { setTimeout: (fn: () => void, ms: number) => unknown, clearTimeout: (id: unknown) => void, onChange: (state: RecoveryState) => void, }) {
    let state: RecoveryState = 'shown';
    const timers: Map<string, unknown> = new Map();

  const disarm = () => {
    for (const id of timers.values()) clearTimeout(id);
    timers.clear();
  };

    function send(event: RecoveryEvent) {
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
