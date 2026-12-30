import { BROAD_SCOPE, createSseClient, DEFAULT_SSE_URL, parseChangeScope, pushedValues } from './sse-pure.ts';
import type { PushedSession, SseClient, SseEventSourceLike, SseScope } from './sse-pure.ts';

export const SSE_TAB_ROLES = Object.freeze(['stopped', 'standalone', 'electing', 'holder', 'follower'] as const);
export type SseTabRole = typeof SSE_TAB_ROLES[number];

export const SSE_MESSAGE_KINDS = Object.freeze([
  'hello', 'holder', 'heartbeat', 'change', 'connected', 'catchup', 'resign', 'signout',
] as const);
export type SseChannelMessageKind = typeof SSE_MESSAGE_KINDS[number];

export const CHANNEL_PREFIX = 'odea:sse:v1:';
export const DEFAULT_DISCOVERY_MS = 150;
export const DEFAULT_HEARTBEAT_INTERVAL_MS = 2000;
export const DEFAULT_HEARTBEAT_TIMEOUT_MS = 6000;
export const DEFAULT_RECOVERY_DELAY_MS = 500;

interface SseChannelBase { senderId: string; accountKey: string; epoch: number; }

export type SseChannelMessage =
  | (SseChannelBase & { kind: 'hello' | 'catchup' | 'resign' | 'signout' })
  | (SseChannelBase & { kind: 'holder' | 'connected'; connected: boolean; catchUp: boolean })
  | (SseChannelBase & { kind: 'heartbeat'; connected: boolean })
  | (SseChannelBase & { kind: 'change'; rawData: string });

export interface SseBroadcastChannelLike {
  postMessage: (message: unknown) => void;
  addEventListener: (type: 'message', listener: (ev: { data: unknown }) => void) => void;
  removeEventListener?: (type: 'message', listener: (ev: { data: unknown }) => void) => void;
  close: () => void;
}

export interface SseLockOptions { ifAvailable?: boolean; signal?: { aborted: boolean }; }
export interface SseLockManagerLike {
  request: (name: string, options: SseLockOptions, callback: (lock: unknown | null) => Promise<void> | void) => Promise<void>;
}
export interface SseAbortHandle { signal: { aborted: boolean }; abort: () => void; }
export interface SseAccountUser { id?: number | null; user_id?: number | null; login?: string | null; email?: string | null; }

export interface SharedSseDeps {
  tabId?: string;
  url?: string;
  createEventSource?: (url: string) => SseEventSourceLike | null;
  createBroadcastChannel?: (name: string) => SseBroadcastChannelLike | null;
  locks?: SseLockManagerLike | null;
  createAbortHandle?: () => SseAbortHandle;
  setSseConnected?: (connected: boolean) => void;
  dispatchChange?: (scope: SseScope) => void;
  dispatchValues?: (sessions: PushedSession[]) => void;
  onRemoteSignOut?: () => void;
  now?: () => number;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
  discoveryMs?: number;
  heartbeatIntervalMs?: number;
  heartbeatTimeoutMs?: number;
  recoveryDelayMs?: number;
}

export interface SharedSseState {
  tabId: string;
  accountKey: string | null;
  started: boolean;
  role: SseTabRole;
  epoch: number;
  holderId: string | null;
  connected: boolean;
  sharedUnavailable: boolean;
  activeStream: boolean;
}

export interface SharedSseClient {
  start: () => boolean;
  stop: () => void;
  signOut: () => void;
  setAccount: (accountKey: string | null) => void;
  state: () => SharedSseState;
}

const MESSAGE_KIND_SET: ReadonlySet<string> = new Set(SSE_MESSAGE_KINDS);
type TimerKey = 'discovery' | 'heartbeat' | 'liveness' | 'recovery';
const TIMER_KEYS: readonly TimerKey[] = ['discovery', 'heartbeat', 'liveness', 'recovery'];

export function normalizeAccountKey(raw: string | null | undefined): string | null {
  const trimmed = typeof raw === 'string' ? raw.trim().toLowerCase() : '';
  return trimmed.length > 0 ? trimmed : null;
}

export function accountKeyOfUser(user: SseAccountUser | null | undefined): string | null {
  if (!user || typeof user !== 'object') return null;
  const login = normalizeAccountKey(user.login);
  if (login) return `login:${login}`;
  if (typeof user.id === 'number' && Number.isInteger(user.id) && user.id > 0) return `id:${user.id}`;
  if (typeof user.user_id === 'number' && Number.isInteger(user.user_id) && user.user_id > 0) return `id:${user.user_id}`;
  const email = normalizeAccountKey(user.email);
  return email ? `email:${email}` : null;
}

export const channelNameForAccount = (accountKey: string): string => `${CHANNEL_PREFIX}${encodeURIComponent(accountKey)}`;
export const lockNameForEpoch = (accountKey: string, epoch: number): string => `${CHANNEL_PREFIX}${encodeURIComponent(accountKey)}:e${epoch}`;

export function parseChannelMessage(data: unknown, expectedAccount: string): SseChannelMessage | null {
  if (!data || typeof data !== 'object') return null;
  const raw = data as Record<string, unknown>;
  if (typeof raw.kind !== 'string' || !MESSAGE_KIND_SET.has(raw.kind)) return null;
  if (typeof raw.senderId !== 'string' || !raw.senderId || raw.accountKey !== expectedAccount) return null;
  if (typeof raw.epoch !== 'number' || !Number.isInteger(raw.epoch) || raw.epoch < 0) return null;
  const base = { senderId: raw.senderId, accountKey: expectedAccount, epoch: raw.epoch };
  if (raw.kind === 'hello' || raw.kind === 'catchup' || raw.kind === 'resign' || raw.kind === 'signout') {
    return { ...base, kind: raw.kind };
  }
  if (raw.kind === 'holder' || raw.kind === 'connected') {
    return typeof raw.connected === 'boolean' && typeof raw.catchUp === 'boolean'
      ? { ...base, kind: raw.kind, connected: raw.connected, catchUp: raw.catchUp } : null;
  }
  if (raw.kind === 'heartbeat') {
    return typeof raw.connected === 'boolean' ? { ...base, kind: 'heartbeat', connected: raw.connected } : null;
  }
  return typeof raw.rawData === 'string' ? { ...base, kind: 'change', rawData: raw.rawData } : null;
}

function isAbortError(err: unknown): boolean {
  return Boolean(err && typeof err === 'object' && (err as { name?: unknown }).name === 'AbortError');
}

function defaultAbortHandle(): SseAbortHandle {
  const signal = { aborted: false };
  return { signal, abort: () => { signal.aborted = true; } };
}

interface ResolvedConfig {
  tabId: string; url: string;
  createEventSource: ((url: string) => SseEventSourceLike | null) | null;
  createBroadcastChannel: ((name: string) => SseBroadcastChannelLike | null) | null;
  locks: SseLockManagerLike | null;
  createAbortHandle: () => SseAbortHandle;
  setSseConnected: (connected: boolean) => void;
  dispatchChange: (scope: SseScope) => void;
  dispatchValues: (sessions: PushedSession[]) => void;
  onRemoteSignOut: () => void;
  now: () => number;
  setTimer: (fn: () => void, ms: number) => unknown;
  clearTimer: (id: unknown) => void;
  discoveryMs: number; heartbeatIntervalMs: number; heartbeatTimeoutMs: number; recoveryDelayMs: number;
}

interface SharedCtx {
  cfg: ResolvedConfig;
  accountKey: string | null; started: boolean; role: SseTabRole; epoch: number;
  holderId: string | null; connected: boolean; sharedUnavailable: boolean; sessionGen: number;
  pendingTakeoverCatchUp: boolean; lastHeartbeatAt: number | null; lastBeatSentAt: number | null;
  directClient: SseClient | null;
  channel: SseBroadcastChannelLike | null;
  channelListener: ((ev: { data: unknown }) => void) | null;
  releaseHeldLock: (() => void) | null;
  lockWatchAbort: SseAbortHandle | null;
  timers: Record<TimerKey, unknown>;
}

function resolveConfig(deps: SharedSseDeps): ResolvedConfig {
  const pos = (v: number | undefined, fb: number) => (v && v > 0 ? v : fb);
  return {
    tabId: deps.tabId && deps.tabId.trim() ? deps.tabId.trim() : `tab-${Math.random().toString(36).slice(2, 10)}`,
    url: deps.url || DEFAULT_SSE_URL,
    createEventSource: typeof deps.createEventSource === 'function' ? deps.createEventSource : null,
    createBroadcastChannel: typeof deps.createBroadcastChannel === 'function' ? deps.createBroadcastChannel : null,
    locks: deps.locks && typeof deps.locks.request === 'function' ? deps.locks : null,
    createAbortHandle: typeof deps.createAbortHandle === 'function' ? deps.createAbortHandle : defaultAbortHandle,
    setSseConnected: typeof deps.setSseConnected === 'function' ? deps.setSseConnected : () => {},
    dispatchChange: typeof deps.dispatchChange === 'function' ? deps.dispatchChange : () => {},
    dispatchValues: typeof deps.dispatchValues === 'function' ? deps.dispatchValues : () => {},
    onRemoteSignOut: typeof deps.onRemoteSignOut === 'function' ? deps.onRemoteSignOut : () => {},
    now: typeof deps.now === 'function' ? deps.now : () => Date.now(),
    setTimer: typeof deps.setTimer === 'function' ? deps.setTimer : (fn, ms) => setTimeout(fn, ms),
    clearTimer: typeof deps.clearTimer === 'function' ? deps.clearTimer : (id) => clearTimeout(id as number),
    discoveryMs: pos(deps.discoveryMs, DEFAULT_DISCOVERY_MS),
    heartbeatIntervalMs: pos(deps.heartbeatIntervalMs, DEFAULT_HEARTBEAT_INTERVAL_MS),
    heartbeatTimeoutMs: pos(deps.heartbeatTimeoutMs, DEFAULT_HEARTBEAT_TIMEOUT_MS),
    recoveryDelayMs: pos(deps.recoveryDelayMs, DEFAULT_RECOVERY_DELAY_MS),
  };
}

function clearTimerKey(ctx: SharedCtx, key: TimerKey): void {
  if (ctx.timers[key] !== null) { ctx.cfg.clearTimer(ctx.timers[key]); ctx.timers[key] = null; }
}

function clearAllTimers(ctx: SharedCtx): void {
  for (const key of TIMER_KEYS) clearTimerKey(ctx, key);
}

function updateConnected(ctx: SharedCtx, next: boolean): void {
  const val = Boolean(next);
  if (ctx.connected === val) return;
  ctx.connected = val;
  ctx.cfg.setSseConnected(val);
}

function postMessage(ctx: SharedCtx, msg: SseChannelMessage): void {
  if (!ctx.channel) return;
  try { ctx.channel.postMessage(msg); } catch { fallbackToStandalone(ctx); }
}

function postHolder(ctx: SharedCtx, epoch: number, connected: boolean): void {
  if (!ctx.accountKey) return;
  postMessage(ctx, { kind: 'holder', senderId: ctx.cfg.tabId, accountKey: ctx.accountKey, epoch, connected, catchUp: false });
}

function closeChannel(ctx: SharedCtx): void {
  if (!ctx.channel) return;
  if (ctx.channelListener && typeof ctx.channel.removeEventListener === 'function') {
    try { ctx.channel.removeEventListener('message', ctx.channelListener); } catch {}
  }
  try { ctx.channel.close(); } catch {}
  ctx.channel = null;
  ctx.channelListener = null;
}

function abortLockWatch(ctx: SharedCtx): void {
  if (!ctx.lockWatchAbort) return;
  const handle = ctx.lockWatchAbort;
  ctx.lockWatchAbort = null;
  try { handle.abort(); } catch {}
}

function releaseHolderResources(ctx: SharedCtx): void {
  clearTimerKey(ctx, 'heartbeat');
  ctx.lastBeatSentAt = null;
  if (ctx.directClient) { const dc = ctx.directClient; ctx.directClient = null; dc.stop(); }
  if (ctx.releaseHeldLock) { const rel = ctx.releaseHeldLock; ctx.releaseHeldLock = null; rel(); }
}

function teardownLiveSession(ctx: SharedCtx, closeCh: boolean): void {
  ctx.sessionGen += 1;
  clearAllTimers(ctx);
  abortLockWatch(ctx);
  releaseHolderResources(ctx);
  if (closeCh) closeChannel(ctx);
}

function consumeCatchUp(ctx: SharedCtx): void {
  if (!ctx.pendingTakeoverCatchUp) return;
  ctx.pendingTakeoverCatchUp = false;
  ctx.cfg.dispatchChange({ ...BROAD_SCOPE });
}

function isSelfFrozen(ctx: SharedCtx): boolean {
  return ctx.lastBeatSentAt !== null && ctx.cfg.now() - ctx.lastBeatSentAt >= ctx.cfg.heartbeatTimeoutMs;
}

function requestLock(
  ctx: SharedCtx,
  name: string,
  options: SseLockOptions,
  gen: number,
  callback: (lock: unknown | null) => Promise<void> | void,
): void {
  if (!ctx.cfg.locks) return;
  const onError = (err: unknown) => {
    if (!isAbortError(err) && gen === ctx.sessionGen && ctx.started) fallbackToStandalone(ctx);
  };
  let req: Promise<void>;
  try { req = ctx.cfg.locks.request(name, options, callback); } catch (err) { onError(err); return; }
  req.catch(onError);
}

function startStandalone(ctx: SharedCtx): boolean {
  ctx.role = 'standalone';
  ctx.holderId = ctx.cfg.tabId;
  ctx.epoch = 0;
  ctx.directClient = createSseClient({
    url: ctx.cfg.url,
    createEventSource: ctx.cfg.createEventSource || undefined,
    setSseConnected: (connected) => updateConnected(ctx, connected),
    dispatchChange: ctx.cfg.dispatchChange,
    dispatchValues: ctx.cfg.dispatchValues,
  });
  return ctx.directClient.start();
}

function fallbackToStandalone(ctx: SharedCtx): void {
  ctx.sharedUnavailable = true;
  if (!ctx.started || ctx.role === 'standalone') return;
  teardownLiveSession(ctx, true);
  startStandalone(ctx);
}

function probeHolderBeforeTakeover(ctx: SharedCtx): void {
  if (!ctx.started || ctx.role !== 'follower' || !ctx.accountKey || ctx.timers.discovery !== null) return;
  const expectedEpoch = ctx.epoch;
  clearTimerKey(ctx, 'liveness');
  postMessage(ctx, { kind: 'hello', senderId: ctx.cfg.tabId, accountKey: ctx.accountKey, epoch: expectedEpoch });
  if (!ctx.started || ctx.role !== 'follower' || ctx.epoch !== expectedEpoch || ctx.timers.liveness !== null) return;
  ctx.timers.discovery = ctx.cfg.setTimer(() => {
    ctx.timers.discovery = null;
    if (!ctx.started || ctx.role !== 'follower' || ctx.epoch !== expectedEpoch) return;
    ctx.pendingTakeoverCatchUp = true;
    claimEpoch(ctx, expectedEpoch + 1, true);
  }, ctx.cfg.discoveryMs);
}

function armLiveness(ctx: SharedCtx): void {
  clearTimerKey(ctx, 'discovery');
  clearTimerKey(ctx, 'liveness');
  ctx.lastHeartbeatAt = ctx.cfg.now();
  const expectedEpoch = ctx.epoch;
  ctx.timers.liveness = ctx.cfg.setTimer(() => {
    ctx.timers.liveness = null;
    if (ctx.started && ctx.role === 'follower' && ctx.epoch === expectedEpoch) probeHolderBeforeTakeover(ctx);
  }, ctx.cfg.heartbeatTimeoutMs);
}

function watchHolderLock(ctx: SharedCtx, targetEpoch: number): void {
  if (!ctx.accountKey || !ctx.cfg.locks) return;
  abortLockWatch(ctx);
  const gen = ctx.sessionGen;
  const abort = ctx.cfg.createAbortHandle();
  ctx.lockWatchAbort = abort;
  requestLock(ctx, lockNameForEpoch(ctx.accountKey, targetEpoch), { signal: abort.signal }, gen, () => {
    if (gen !== ctx.sessionGen || !ctx.started || ctx.role !== 'follower' || ctx.epoch !== targetEpoch || abort.signal.aborted) {
      return;
    }
    return new Promise<void>((resolve) => { enterHolder(ctx, targetEpoch, true, resolve); });
  });
}

function enterFollower(ctx: SharedCtx, targetEpoch: number, knownHolderId: string | null): void {
  clearTimerKey(ctx, 'discovery');
  clearTimerKey(ctx, 'recovery');
  releaseHolderResources(ctx);
  ctx.role = 'follower';
  ctx.epoch = targetEpoch;
  ctx.holderId = knownHolderId;
  armLiveness(ctx);
  watchHolderLock(ctx, targetEpoch);
}

function reenterElecting(ctx: SharedCtx, nextEpoch: number, delayMs: number, timerKey: 'discovery' | 'recovery', announce: 'hello' | 'resign'): void {
  if (!ctx.accountKey) return;
  const prevEpoch = ctx.epoch;
  const accountKey = ctx.accountKey;
  teardownLiveSession(ctx, false);
  updateConnected(ctx, false);
  ctx.role = 'electing';
  ctx.holderId = null;
  ctx.pendingTakeoverCatchUp = true;
  postMessage(ctx, { kind: announce, senderId: ctx.cfg.tabId, accountKey, epoch: prevEpoch });
  if (!ctx.started || ctx.role !== 'electing') return;
  ctx.timers[timerKey] = ctx.cfg.setTimer(() => {
    ctx.timers[timerKey] = null;
    if (ctx.started && ctx.role === 'electing') claimEpoch(ctx, nextEpoch, true);
  }, delayMs);
}

function scheduleHeartbeat(ctx: SharedCtx): void {
  clearTimerKey(ctx, 'heartbeat');
  ctx.timers.heartbeat = ctx.cfg.setTimer(() => {
    ctx.timers.heartbeat = null;
    if (!ctx.started || ctx.role !== 'holder' || !ctx.accountKey) return;
    if (isSelfFrozen(ctx)) { reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.discoveryMs, 'discovery', 'hello'); return; }
    ctx.lastBeatSentAt = ctx.cfg.now();
    postMessage(ctx, { kind: 'heartbeat', senderId: ctx.cfg.tabId, accountKey: ctx.accountKey, epoch: ctx.epoch, connected: ctx.connected });
    if (ctx.started && ctx.role === 'holder') scheduleHeartbeat(ctx);
  }, ctx.cfg.heartbeatIntervalMs);
}

function enterHolder(ctx: SharedCtx, targetEpoch: number, isTakeover: boolean, releaseHeldLock: () => void): void {
  if (!ctx.accountKey) { releaseHeldLock(); return; }
  clearAllTimers(ctx);
  abortLockWatch(ctx);
  ctx.role = 'holder';
  ctx.epoch = targetEpoch;
  ctx.holderId = ctx.cfg.tabId;
  ctx.releaseHeldLock = releaseHeldLock;
  ctx.lastBeatSentAt = ctx.cfg.now();
  ctx.pendingTakeoverCatchUp = ctx.pendingTakeoverCatchUp || isTakeover;

  const holderAccount = ctx.accountKey;
  postHolder(ctx, targetEpoch, false);
  if (!ctx.started || ctx.role !== 'holder') return;

  scheduleHeartbeat(ctx);
  const holderClient = createSseClient({
    url: ctx.cfg.url,
    createEventSource: ctx.cfg.createEventSource || undefined,
    setSseConnected: (isConnected) => {
      if (ctx.directClient !== holderClient || ctx.role !== 'holder' || ctx.epoch !== targetEpoch) return;
      if (isConnected && isSelfFrozen(ctx)) { reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.discoveryMs, 'discovery', 'hello'); return; }
      updateConnected(ctx, isConnected);
      const sendCatchUp = isConnected && ctx.pendingTakeoverCatchUp;
      if (sendCatchUp) consumeCatchUp(ctx);
      postMessage(ctx, { kind: 'connected', senderId: ctx.cfg.tabId, accountKey: holderAccount, epoch: targetEpoch, connected: isConnected, catchUp: sendCatchUp });
    },
    dispatchChange: ctx.cfg.dispatchChange,
    dispatchValues: ctx.cfg.dispatchValues,
    onRawChange: (rawData) => {
      if (ctx.directClient !== holderClient || ctx.role !== 'holder' || ctx.epoch !== targetEpoch) return;
      if (isSelfFrozen(ctx)) { reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.discoveryMs, 'discovery', 'hello'); return; }
      postMessage(ctx, { kind: 'change', senderId: ctx.cfg.tabId, accountKey: holderAccount, epoch: targetEpoch, rawData });
    },
    onCatchUp: () => {
      if (ctx.directClient === holderClient && ctx.role === 'holder' && ctx.epoch === targetEpoch) {
        postMessage(ctx, { kind: 'catchup', senderId: ctx.cfg.tabId, accountKey: holderAccount, epoch: targetEpoch });
      }
    },
    onStreamClosed: () => {
      if (ctx.directClient === holderClient && ctx.started && ctx.role === 'holder') {
        reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.recoveryDelayMs, 'recovery', 'resign');
      }
    },
  });
  ctx.directClient = holderClient;
  holderClient.start();
}

function claimEpoch(ctx: SharedCtx, targetEpoch: number, isTakeover: boolean): void {
  if (!ctx.started || ctx.role === 'standalone' || !ctx.accountKey || !ctx.cfg.locks) return;
  clearAllTimers(ctx);
  abortLockWatch(ctx);
  const gen = ctx.sessionGen;
  requestLock(ctx, lockNameForEpoch(ctx.accountKey, targetEpoch), { ifAvailable: true }, gen, (lock) => {
    if (gen !== ctx.sessionGen || !ctx.started || ctx.role === 'standalone' || !ctx.accountKey) return;
    if (!lock) {
      if ((ctx.role === 'follower' || ctx.role === 'holder') && ctx.epoch >= targetEpoch) return;
      enterFollower(ctx, targetEpoch, null);
      return;
    }
    if (targetEpoch < ctx.epoch) return;
    return new Promise<void>((resolve) => { enterHolder(ctx, targetEpoch, isTakeover, resolve); });
  });
}

function adoptFollowerEpoch(ctx: SharedCtx, epoch: number, senderId: string): void {
  if (ctx.role === 'follower' && ctx.epoch === epoch) { ctx.holderId = senderId; armLiveness(ctx); return; }
  enterFollower(ctx, epoch, senderId);
}

function reconcileHolderAuthority(ctx: SharedCtx, msg: SseChannelMessage): boolean {
  if (ctx.role !== 'holder' || !ctx.accountKey) return true;
  if (msg.epoch > ctx.epoch || (msg.epoch === ctx.epoch && msg.senderId < ctx.cfg.tabId)) {
    if (msg.epoch > ctx.epoch) ctx.pendingTakeoverCatchUp = true;
    enterFollower(ctx, msg.epoch, msg.senderId);
    return true;
  }
  postHolder(ctx, ctx.epoch, ctx.connected);
  return false;
}

function handleChannelMessage(ctx: SharedCtx, raw: unknown): void {
  if (!ctx.started || ctx.role === 'standalone' || !ctx.accountKey) return;
  const msg = parseChannelMessage(raw, ctx.accountKey);
  if (!msg || msg.senderId === ctx.cfg.tabId) return;
  if (msg.kind === 'signout') { ctx.accountKey = null; stopInternal(ctx, false); ctx.cfg.onRemoteSignOut(); return; }
  if (msg.kind === 'hello') {
    if (ctx.role !== 'holder') return;
    if (isSelfFrozen(ctx)) { reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.discoveryMs, 'discovery', 'hello'); return; }
    postHolder(ctx, ctx.epoch, ctx.connected);
    return;
  }
  if (msg.kind === 'resign') {
    if (ctx.role === 'electing' && msg.epoch >= ctx.epoch) { ctx.pendingTakeoverCatchUp = true; claimEpoch(ctx, Math.max(1, msg.epoch), true); }
    else if (ctx.role === 'follower' && msg.epoch === ctx.epoch) updateConnected(ctx, false);
    return;
  }
  if (!reconcileHolderAuthority(ctx, msg) || msg.epoch < ctx.epoch) return;
  adoptFollowerEpoch(ctx, msg.epoch, msg.senderId);
  if (msg.kind === 'holder' || msg.kind === 'heartbeat' || msg.kind === 'connected') {
    updateConnected(ctx, msg.connected);
    if ((msg.kind === 'holder' || msg.kind === 'connected') && msg.catchUp) { ctx.pendingTakeoverCatchUp = false; ctx.cfg.dispatchChange({ ...BROAD_SCOPE }); }
    else if (msg.connected) consumeCatchUp(ctx);
    return;
  }
  if (msg.kind === 'catchup') { ctx.pendingTakeoverCatchUp = false; ctx.cfg.dispatchChange({ ...BROAD_SCOPE }); return; }
  if (msg.kind !== 'change') return;
  updateConnected(ctx, true);
  consumeCatchUp(ctx);
  const values = pushedValues(msg.rawData);
  if (values && values.length) ctx.cfg.dispatchValues(values);
  ctx.cfg.dispatchChange(parseChangeScope(msg.rawData));
}

function startShared(ctx: SharedCtx): boolean {
  if (!ctx.accountKey || !ctx.cfg.createBroadcastChannel || !ctx.cfg.locks) return startStandalone(ctx);
  let ch: SseBroadcastChannelLike | null = null;
  try { ch = ctx.cfg.createBroadcastChannel(channelNameForAccount(ctx.accountKey)); } catch { ch = null; }
  if (!ch) { ctx.sharedUnavailable = true; return startStandalone(ctx); }
  ctx.channel = ch;
  ctx.channelListener = (ev: { data: unknown }) => handleChannelMessage(ctx, ev.data);
  ch.addEventListener('message', ctx.channelListener);
  ctx.role = 'electing';
  ctx.epoch = 0;
  ctx.holderId = null;
  postMessage(ctx, { kind: 'hello', senderId: ctx.cfg.tabId, accountKey: ctx.accountKey, epoch: 0 });
  if (!ctx.started || ctx.role !== 'electing') return true;
  ctx.timers.discovery = ctx.cfg.setTimer(() => {
    ctx.timers.discovery = null;
    if (ctx.started && ctx.role === 'electing') claimEpoch(ctx, Math.max(1, ctx.epoch), ctx.pendingTakeoverCatchUp);
  }, ctx.cfg.discoveryMs);
  return true;
}

function stopInternal(ctx: SharedCtx, sendResign: boolean): void {
  const resignAccount = sendResign && ctx.role === 'holder' && ctx.channel ? ctx.accountKey : null;
  const resignEpoch = ctx.epoch;
  teardownLiveSession(ctx, false);
  if (resignAccount && ctx.channel) {
    try { ctx.channel.postMessage({ kind: 'resign', senderId: ctx.cfg.tabId, accountKey: resignAccount, epoch: resignEpoch }); } catch {}
  }
  closeChannel(ctx);
  ctx.started = false;
  ctx.role = 'stopped';
  ctx.holderId = null;
  ctx.epoch = 0;
  ctx.lastHeartbeatAt = null;
  ctx.pendingTakeoverCatchUp = false;
  updateConnected(ctx, false);
}

function broadcastSignOut(ctx: SharedCtx, prevAccount: string): void {
  const payload: SseChannelMessage = { kind: 'signout', senderId: ctx.cfg.tabId, accountKey: prevAccount, epoch: ctx.epoch };
  if (ctx.channel) { try { ctx.channel.postMessage(payload); } catch {} return; }
  if (!ctx.sharedUnavailable && ctx.cfg.createBroadcastChannel) {
    try {
      const temp = ctx.cfg.createBroadcastChannel(channelNameForAccount(prevAccount));
      if (temp) { temp.postMessage(payload); temp.close(); }
    } catch {}
  }
}

export function createSharedSseClient(deps: SharedSseDeps = {}): SharedSseClient {
  const ctx: SharedCtx = {
    cfg: resolveConfig(deps), accountKey: null, started: false, role: 'stopped', epoch: 0,
    holderId: null, connected: false, sharedUnavailable: false, sessionGen: 0,
    pendingTakeoverCatchUp: false, lastHeartbeatAt: null, lastBeatSentAt: null,
    directClient: null, channel: null, channelListener: null, releaseHeldLock: null, lockWatchAbort: null,
    timers: { discovery: null, heartbeat: null, liveness: null, recovery: null },
  };

  function start(): boolean {
    if (ctx.started) {
      if (ctx.role === 'standalone') return ctx.directClient ? ctx.directClient.start() : false;
      if (ctx.role === 'holder') {
        if (isSelfFrozen(ctx)) { reenterElecting(ctx, ctx.epoch + 1, ctx.cfg.discoveryMs, 'discovery', 'hello'); return true; }
        return ctx.directClient ? ctx.directClient.start() : false;
      }
      if (ctx.role === 'follower' && ctx.accountKey) {
        if (ctx.lastHeartbeatAt !== null && ctx.cfg.now() - ctx.lastHeartbeatAt >= ctx.cfg.heartbeatTimeoutMs) {
          probeHolderBeforeTakeover(ctx);
          return false;
        }
        postMessage(ctx, { kind: 'hello', senderId: ctx.cfg.tabId, accountKey: ctx.accountKey, epoch: ctx.epoch });
      }
      return false;
    }
    ctx.started = true;
    const canShare = !ctx.sharedUnavailable && ctx.accountKey !== null
      && ctx.cfg.createBroadcastChannel !== null && ctx.cfg.locks !== null;
    return canShare ? startShared(ctx) : startStandalone(ctx);
  }

  function stop(): void { stopInternal(ctx, true); }

  function signOut(): void {
    const prevAccount = ctx.accountKey;
    if (prevAccount !== null) broadcastSignOut(ctx, prevAccount);
    ctx.accountKey = null;
    stopInternal(ctx, false);
  }

  function setAccount(nextAccount: string | null): void {
    const normalized = normalizeAccountKey(nextAccount);
    if (normalized === ctx.accountKey) return;
    const wasStarted = ctx.started;
    if (wasStarted) stopInternal(ctx, true);
    ctx.accountKey = normalized;
    if (wasStarted) start();
  }

  function state(): SharedSseState {
    return {
      tabId: ctx.cfg.tabId, accountKey: ctx.accountKey, started: ctx.started, role: ctx.role,
      epoch: ctx.epoch, holderId: ctx.holderId, connected: ctx.connected,
      sharedUnavailable: ctx.sharedUnavailable, activeStream: ctx.directClient !== null && ctx.directClient.state().active,
    };
  }

  return { start, stop, signOut, setAccount, state };
}
