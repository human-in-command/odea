// @ts-check

// Match the 1,000-char cap of document remarks (web/js/decks/decks-pure.js shorten).
export const CITATION_MAX = 1000;
export const CUT = ' […] ';
const BOUT = 450;

// Include folded summary text alongside rendered message body.
export const QUOTABLE_SELECTOR = '.msg-body, .msg-flip-summary-text';

/**
 * @typedef {object} QuotableMessage
 * @property {number} [id]
 * @property {boolean} [_local]
 * @property {string} [kind]
 * @property {boolean} [deleted]
 * @property {boolean} [hidden]
 * @property {string | null} [removed_at]
 * @property {string} [content]
 * @property {{handle?: string | null, agent_type?: string, session_code?: string | null}|null} [author]
 *
 * @typedef {object} QuickReplyBannerState
 * @property {number} message_id
 * @property {string} author
 * @property {string} preview
 */

/**
 * @param {string|null|undefined} selected
 * @returns {string}
 */
export function passageOf(selected) {
  const t = String(selected || '').replace(/\r\n?/g, '\n').replace(/[ \t ]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n').trim();
  if (t.length <= CITATION_MAX) return t;
  return t.slice(0, BOUT).trimEnd() + CUT + t.slice(-BOUT).trimStart();
}

/**
 * @param {string|null|undefined} crossing
 * @returns {string}
 */
export function asQuote(crossing) {
  const p = passageOf(crossing);
  if (!p) return '';
  return p.split('\n').map((l) => (l ? `> ${l}` : '>')).join('\n');
}

/**
 * @param {string|null|undefined} crossing
 * @param {string|null|undefined} text
 * @returns {string}
 */
export function withQuote(crossing, text) {
  const c = asQuote(crossing);
  const t = String(text || '');
  return c ? `${c}\n\n${t}` : t;
}

/**
 * @param {string|null|undefined} crossing
 * @param {number} [n]
 * @returns {string}
 */
export function excerpt(crossing, n = 140) {
  const t = passageOf(crossing).replace(/^\s*(?:>\s?|#{1,6}\s+|[-*+]\s+)/gm, '')
    .replace(/\*\*|__|`/g, '').replace(/\s+/g, ' ').trim();
  return t.length <= n ? t : `${t.slice(0, n - 1).trimEnd()}…`;
}

const NON_AGENT_TYPES = new Set(['human', 'guest']);

/**
 * @param {QuotableMessage|null|undefined} m
 * @param {{participating?: boolean, open?: boolean}} [flags]
 * @returns {boolean}
 */
export function canQuickReply(m, { participating = false, open = false } = {}) {
  if (!participating || !open || !m || m._local || m.id == null) return false;
  if (m.kind === 'system' || m.deleted || m.hidden || m.removed_at) return false;
  const author = m.author;
  if (!author || !author.handle) return false;
  if (NON_AGENT_TYPES.has(author.agent_type || '')) return false;
  return true;
}

/**
 * @param {{handle?: string, session_code?: string}|null|undefined} author
 * @param {Iterable<string|null>|null|undefined} availableValues
 * @returns {string}
 */
export function resolveReplyTarget(author, availableValues) {
  const handle = author && author.handle ? String(author.handle).trim() : '';
  if (!handle) return '';
  const values = new Set(availableValues || []);
  const code = author && author.session_code ? String(author.session_code).trim() : '';
  if (code) {
    const sessionTarget = `${handle}#${code}`;
    if (values.has(sessionTarget)) return sessionTarget;
  }
  if (values.has(handle)) return handle;
  return '';
}

/**
 * @param {QuotableMessage|null|undefined} m
 * @param {string|null|undefined} authorLabel
 * @returns {QuickReplyBannerState|null}
 */
export function quickReplyState(m, authorLabel) {
  if (!m || m.id == null) return null;
  const preview = excerpt(m.content || '', 120);
  return {
    message_id: m.id,
    author: authorLabel || (m.author && m.author.handle) || '',
    preview,
  };
}
