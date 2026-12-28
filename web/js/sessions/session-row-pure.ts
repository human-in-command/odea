import type {
  SessionUiSessionItem,
  Apiv3SessionMetricsView,
  SessionUiSessionHandoff,
  SessionUiSessionTakeoverOf,
} from '../../../tests/front/types/api.generated.js';

export type SessionItem = SessionUiSessionItem;
export type MetricsView = Apiv3SessionMetricsView;

// Extra fields beyond generated API types (e.g. value_stale, stale, successor) are absent
// on the wire today; kept so screen behavior does not change.
export type SessionMetrics = MetricsView & {in_turn?: boolean|null, value_stale?: boolean, stale?: boolean};

export type SessionHandoff = SessionUiSessionHandoff & {
  successor?: {name?: string, ended_at?: string|null}|null, triggered_context?: number|null, triggered_threshold?: number|null};

export type SessionTakeover = SessionUiSessionTakeoverOf & {trigger?: string};

export type SessionLine = Omit<SessionItem, 'waiting' | 'origin' | 'metrics' | 'handoff' | 'takeover_of'> & {
  waiting: boolean | string | null,
  origin: {agora: boolean, action_id?: number|null, requester?: string} | null,
  metrics: SessionMetrics | null,
  handoff: SessionHandoff | null,
  takeover_of: SessionTakeover | null,
  state?: string,
  display_name?: string|null,
  agent_type?: string,
  last_activity?: {source?: string, at?: string|null}|null,
  no_open_thread?: boolean,
  relais?: unknown
};

export {};
