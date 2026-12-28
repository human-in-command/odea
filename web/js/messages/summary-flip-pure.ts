export const SUMMARY_FLIP_THRESHOLD = 1500;
// Wide screens show more inline before folding (GH #406); matches odea.css 900px breakpoint.
export const SUMMARY_FLIP_DESKTOP_THRESHOLD = 2500;
export const SUMMARY_FLIP_DESKTOP_MIN_WIDTH = 900;
export const SUMMARY_FLIP_STORAGE_KEY = 'odea.summaryFlipExpanded';
export const SUMMARY_FLIP_MAX_STORED = 500;

export type FlipRecipient = {
  agent_type?: string;
  user_id?: (string|number);
  id?: (string|number);
  login?: string;
  handle?: string;
  recipient?: string;
  address?: string;
};
export type FlipMessage = {
  kind?: string;
  deleted?: boolean;
  hidden?: boolean;
  secret?: unknown;
  _local?: boolean;
  for_human?: boolean;
  removed_at?: string | null;
  author?: ({agent_type?: string}|null);
  request?: unknown;
  options?: unknown[];
  recipients?: (Array<string|FlipRecipient>|null);
  to?: (Array<string|FlipRecipient>|null);
  summary?: string | null;
  content?: string;
};
export type FlipViewer = {
  id?: (string|number|null);
  login?: string|null;
};
export type FlipEligibilityOpts = {
  viewer?: (FlipViewer|null);
  threshold?: number;
  width?: number;
  bodyText?: string;
};
export type FlipStorage = {
  getItem: ((k: string) => (string|null));
  setItem: ((k: string, v: string) => void);
};
export type SummaryFlipStore = {
  isExpanded: ((id: unknown) => boolean);
  setExpanded: ((id: unknown, value: boolean) => boolean);
  toggle: ((id: unknown) => boolean);
  clear: (() => void);
  size: (() => number);
};

export function charLength(text: unknown): number {
  if (typeof text !== 'string' || !text) return 0;
  return Array.from(text).length;
}

// Messages addressed to the viewer are never collapsed.
export function isAddressedToViewer(msg: FlipMessage | null | undefined, viewer: FlipViewer | null | undefined): boolean {
  if (!msg || typeof msg !== 'object') return false;
  if (msg.for_human === true) return true;
  const list = Array.isArray(msg.recipients)
    ? msg.recipients
    : (Array.isArray(msg.to) ? msg.to : null);
  if (!list || !list.length) return false;
  const vId = viewer && viewer.id != null ? String(viewer.id) : null;
  const vLogin = viewer && typeof viewer.login === 'string' && viewer.login.trim()
    ? viewer.login.trim().toLowerCase()
    : null;
  for (const entry of list) {
    if (!entry) continue;
    if (typeof entry === 'string') {
      const s = entry.trim().toLowerCase();
      if (vLogin && (s === vLogin || s.startsWith(vLogin + '@'))) return true;
      continue;
    }
    if (typeof entry === 'object') {
      if (entry.agent_type === 'human') return true;
      if (vId != null) {
        const eid = entry.user_id != null ? String(entry.user_id)
          : (entry.id != null ? String(entry.id) : null);
        if (eid != null && eid === vId) return true;
      }
      if (vLogin) {
        for (const field of [entry.login, entry.handle, entry.recipient, entry.address]) {
          if (typeof field !== 'string') continue;
          const s = field.trim().toLowerCase();
          if (s === vLogin || s.startsWith(vLogin + '@')) return true;
        }
      }
    }
  }
  return false;
}

export function summaryFlipThreshold(width: number | undefined): number {
  return typeof width === 'number' && width >= SUMMARY_FLIP_DESKTOP_MIN_WIDTH
    ? SUMMARY_FLIP_DESKTOP_THRESHOLD
    : SUMMARY_FLIP_THRESHOLD;
}

export function isSummaryFlipEligible(msg: FlipMessage | null | undefined, opts: FlipEligibilityOpts = {}): boolean {
  if (!msg || typeof msg !== 'object') return false;
  if (msg.kind !== 'message') return false;
  if (msg.deleted || msg.hidden || msg.removed_at || msg.secret || msg._local) return false;
  if (!msg.author || !msg.author.agent_type || msg.author.agent_type === 'human') return false;
  if (msg.request) return false;
  if (Array.isArray(msg.options) && msg.options.length > 0) return false;
  if (isAddressedToViewer(msg, opts.viewer || null)) return false;
  if (typeof msg.summary !== 'string' || !msg.summary.trim()) return false;
  const threshold = typeof opts.threshold === 'number'
    ? opts.threshold
    : summaryFlipThreshold(opts.width);
  const text = opts.bodyText != null ? opts.bodyText : msg.content;
  return charLength(text) > threshold;
}

export function shouldFlipOnKey(key: unknown): boolean {
  return key === 'Enter' || key === ' ';
}

export function shouldCollapseRestoreScroll(cardTop: unknown, containerTop: unknown): boolean {
  return typeof cardTop === 'number' && typeof containerTop === 'number'
    && Number.isFinite(cardTop) && Number.isFinite(containerTop)
    && cardTop < containerTop - 4;
}

export function createSummaryFlipStore(storage: FlipStorage | null = null, key: string = SUMMARY_FLIP_STORAGE_KEY): SummaryFlipStore {
  const expanded = new Set();

  function load() {
    if (!storage || typeof storage.getItem !== 'function') return;
    try {
      const raw = storage.getItem(key);
      if (!raw) return;
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) {
        for (const item of parsed) {
          if (item != null && item !== '') expanded.add(String(item));
        }
      }
    } catch {
    }
  }

  function save() {
    if (!storage || typeof storage.setItem !== 'function') return;
    try {
      const list = Array.from(expanded);
      const bounded = list.length > SUMMARY_FLIP_MAX_STORED
        ? list.slice(list.length - SUMMARY_FLIP_MAX_STORED)
        : list;
      storage.setItem(key, JSON.stringify(bounded));
    } catch {
    }
  }

  load();

  function normId(id: unknown): string | null {
    return id == null ? null : String(id);
  }

  return {
    isExpanded(id) {
      const k = normId(id);
      return k != null && expanded.has(k);
    },
    setExpanded(id, value) {
      const k = normId(id);
      if (k == null) return false;
      const next = !!value;
      if (next) {
        expanded.delete(k); // Refresh insertion order for LRU bounding.
        expanded.add(k);
      } else {
        expanded.delete(k);
      }
      save();
      return next;
    },
    toggle(id) {
      const k = normId(id);
      if (k == null) return false;
      return this.setExpanded(k, !expanded.has(k));
    },
    clear() {
      expanded.clear();
      save();
    },
    size() {
      return expanded.size;
    },
  };
}
