// @ts-check

const MIN_NAME = 2;
const BEFORE = '\\p{L}\\p{N}_\\-/\\\\@.~:';
const AFTER = '\\p{L}\\p{N}_\\-/\\\\@~';

/**
 * @typedef {{key: string, names: string[], capitalNames?: string[]}} MentionEntry
 * @typedef {{text: string, key: string | null}} MentionPiece
 */

/**
 * @param {string} s
 * @returns {string}
 */
function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/**
 * @param {Array<{color_key: string, display_name: string}>} items
 * @returns {MentionEntry[]}
 */
export function mentionEntries(items) {
  return items
    .filter((item) => item.color_key)
    .map((item) => {
      const display = item.display_name || '';
      if (!display.includes('/')) {
        return { key: item.color_key, names: [display, item.color_key], capitalNames: [] };
      }
      const short = display.split('/').pop() || '';
      return {
        key: item.color_key,
        names: [display, short, item.color_key],
        capitalNames: [short, item.color_key],
      };
    });
}

const SEPARATOR = /[-_]/;
const CAPITAL_FIRST = /^\p{Lu}/u;
const ANY = () => true;
const CAPITAL = (/** @type {string} */ surface) => CAPITAL_FIRST.test(surface);
const CAPITAL_WORDS = (/** @type {string} */ surface) => surface.split(' ').every((w) => CAPITAL_FIRST.test(w));

/**
 * @param {MentionEntry} entry
 * @param {string} raw
 * @returns {Array<{lower: string, accept: (surface: string) => boolean}>}
 */
function variantsOf(entry, raw) {
  const name = raw.trim();
  if (name.length < MIN_NAME) return [];
  const lower = name.toLowerCase();
  if (SEPARATOR.test(name)) {
    return [
      { lower, accept: ANY },
      { lower: name.replace(/[-_]+/g, ' ').toLowerCase(), accept: CAPITAL_WORDS },
    ];
  }
  const capital = (entry.capitalNames || []).includes(raw);
  return [{ lower, accept: capital ? CAPITAL : ANY }];
}

/**
 * @param {MentionEntry[]} entries
 * @returns {(text: string) => MentionPiece[]}
 */
export function buildProjectMentioner(entries) {
  /** @type {Map<string, Array<{key: string, accept: (surface: string) => boolean}>>} */
  const keyByName = new Map();
  for (const entry of entries) {
    for (const raw of entry.names) {
      for (const variant of variantsOf(entry, raw)) {
        const list = keyByName.get(variant.lower) || [];
        list.push({ key: entry.key, accept: variant.accept });
        keyByName.set(variant.lower, list);
      }
    }
  }
  if (keyByName.size === 0) return (text) => [{ text, key: null }];
  const alternatives = [...keyByName.keys()]
    .sort((a, b) => b.length - a.length)
    .map(escapeRegExp)
    .join('|');
  const pattern = new RegExp(
    `(?<![${BEFORE}])(?:${alternatives})(?![${AFTER}])(?!\\.[\\p{L}\\p{N}_/])(?!:\\d)`,
    'giu',
  );
  return (text) => {
    /** @type {MentionPiece[]} */
    const pieces = [];
    let last = 0;
    for (const match of text.matchAll(pattern)) {
      const hit = (keyByName.get(match[0].toLowerCase()) || []).find((c) => c.accept(match[0]));
      if (!hit) continue;
      const key = hit.key;
      const at = match.index ?? 0;
      if (at > last) pieces.push({ text: text.slice(last, at), key: null });
      pieces.push({ text: match[0], key });
      last = at + match[0].length;
    }
    if (last < text.length) pieces.push({ text: text.slice(last), key: null });
    return pieces.length > 0 ? pieces : [{ text, key: null }];
  };
}
