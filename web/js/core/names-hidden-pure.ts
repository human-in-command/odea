import { createNameBook } from './names-hidden-book-pure.ts';
import type { KnownPlaces } from './names-hidden-book-pure.ts';
import { CLOSED_VALUES } from './names-hidden-closed-pure.ts';
import { namingRules } from './names-hidden-rules-pure.ts';
import type { Dict, Named, PublicNames } from './names-hidden-rules-pure.ts';
import { inventedText } from './names-hidden-texts-pure.ts';
import type { Say } from './names-hidden-texts-pure.ts';
import type { NameKind } from './names-hidden-words-pure.ts';

export interface NameMask {
  masked: (reply: unknown) => unknown;
  text: (field: string, real: string) => string;
  key: (real: string) => string;
  original: (shown: string) => string | null;
  places: () => KnownPlaces;
}

const DATE = /^\d{4}-\d\d-\d\d(T\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?)?$/;
const COLOR = /^#[0-9a-f]{6}$/i;
const NUMBER = /^\d+$/;

const STRUCTURES = new Set(`
  activity agents answer auto_handoff background_job_agents cache_lifetime children closed compaction_requested
  context context_half_hours context_projects context_tags counts crew deliveries delivery_blocked disconnection effort
  efforts end external guests handoff handoff_codes handoff_session_ids human_members human_participants humans items last3 last_activity
  last_hour launch_thread liaisons lifetime lives machines member_session_ids members messages metrics next_wakeup open organizations
  origin presence proposed reader_codes reader_session_ids recent recent_series requested requested_effort requested_end resume roots
  scheduled_wakeups series sessions sessions_by_type shades shared_threads sharing slices slots spaces structure_seat takeover_of
  takeovers team teams threads thresholds tokens tools trees unread usage user wakeup why_not window work_half_hours
  working_agents working_threads zcode`.trim().split(/\s+/));

const KEYED_BY_CODE = ['shades', 'takeovers'];
const KEYED_BY_NUMBER = ['working_threads'];

const KEY = /^(?:(s:)(.*)|(h:)(.*?)(\|clos)?)$/;

function through(key: string, change: (field: string, part: string) => string | null): string | null {
  const [, session, place, human, who, end] = KEY.exec(key) || [];
  const part = session ? change('place_key', place) : human ? change('person', who) : null;
  return part === null ? null : `${session || human}${part}${end || ''}`;
}

export function createNameMask(publicNames: PublicNames, say: Say, known?: KnownPlaces): NameMask {
  const book = createNameBook(known);
  const rules = namingRules(publicNames, say);
  const originals = new Map([...book.pairs('project'), ...book.pairs('code'), ...book.pairs('place')].map(([real, out]) => [out, real]));
  const replies = new WeakMap<object, unknown>();

  function shownText(field: string, parent: string, text: string, among: Dict, named: Named): string {
    if (!text) return text;
    const closed = Object.hasOwn(CLOSED_VALUES, field) ? CLOSED_VALUES[field] : null;
    if (closed && Object.hasOwn(closed, text)) return text;
    if (closed) return named('label', text);
    const from = `${parent}.${field}`;
    if (Object.hasOwn(rules, from)) return rules[from](text, among, named);
    if (Object.hasOwn(rules, field)) return rules[field](text, among, named);
    return DATE.test(text) || (field.startsWith('color') && COLOR.test(text)) ? text : inventedText('message', text, say);
  }

  const shown: Named = (kind, real) => book.shown(kind, real);

  function remember(real: string, out: string) {
    originals.set(out, real);
    if (!originals.has(out.toLowerCase())) originals.set(out.toLowerCase(), real.toLowerCase());
  }

  function walk(value: unknown, field: string, parent: string, among: Dict, named: Named): unknown {
    if (typeof value === 'string') {
      const out = shownText(field, parent, value, among, named);
      if (named === shown) remember(value, out);
      return out;
    }
    if (Array.isArray(value)) return value.map((item) => walk(item, field, parent, among, named));
    if (!value || typeof value !== 'object') return value;
    const out: Dict = {}, dict = value as Dict;
    if (typeof dict.agent_handle === 'string') {
      out.place_key = walk(`${dict.agent_handle}#${dict.chain || dict.code || dict.session_id}`, 'place_key', field, dict, named);
    }
    for (const [key, held] of Object.entries(dict)) {
      if (KEYED_BY_CODE.includes(field)) out[named('code', key)] = walk(held, 'session', field, dict, named);
      else if (KEYED_BY_NUMBER.includes(field)) { if (NUMBER.test(key)) out[key] = walk(held, 'thread', field, dict, named); }
      else if (!held || typeof held !== 'object' || STRUCTURES.has(key)) out[key] = walk(held, key, field, dict, named);
    }
    return out;
  }

  function learn(visit: (named: Named) => unknown) {
    const met = new Map<NameKind, Set<string>>();
    visit((kind, real) => {
      let names = met.get(kind);
      if (!names) met.set(kind, names = new Set());
      names.add(real);
      return real;
    });
    for (const [kind, names] of met) book.learn(kind, names);
  }

  function text(field: string, real: string): string {
    const visit = (named: Named) => shownText(field, '', real, {}, named);
    learn(visit);
    const out = visit(shown);
    remember(real, out);
    return out;
  }

  return {
    masked(reply) {
      if (!reply || typeof reply !== 'object') return reply;
      if (!replies.has(reply)) {
        learn((named) => walk(reply, '', '', {}, named));
        replies.set(reply, walk(reply, '', '', {}, shown));
      }
      return replies.get(reply);
    },
    text,
    key: (real) => (KEY.test(real) ? through(real, text) ?? real : text('code', real)),
    original: (value) => (KEY.test(value) ? through(value, (_field, part) => originals.get(part) ?? null) : originals.get(value) ?? null),
    places: book.places,
  };
}
