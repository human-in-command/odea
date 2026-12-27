export const HOUR = 3600000;
export const MINUTE = 60000;
export const NOW = Date.parse('2026-03-10T15:04:00Z');
export const ago = (ms) => new Date(NOW - ms).toISOString();

let nextId = 0;
export const session = (code, over = {}) => ({ session_id: ++nextId, code, role: `role ${code}`, name: code, repo: 'alpha', color_slot: 0, color_hex: null,
  is_mine: true, started_at: ago(20 * HOUR), ended_at: null, hibernated: false, hibernated_at: null, launcher_code: null, handoff_codes: [], ...over });
export const message = (author, atMs, over = {}) => ({ id: ++nextId, atMs, thread: 1, author, human: author === null, readers: [], ...over });
export const work = (code, startMs, seconds) => ({ code, slices: [{ start: new Date(startMs).toISOString(), working_seconds: seconds }] });
export const life = (code, startMs, over = {}) => [code, { session_code: code, started_at: new Date(startMs).toISOString(), ended_at: null, successor_code: null,
  succession: null, hibernated_at: null, woken_at: null, efforts: [], ...over }];
export const factsOf = (over = {}) => ({ sessions: [], activity: [], activityStepMs: 10 * MINUTE, messages: [], lives: new Map(), coveredFromMs: 0, ...over });
