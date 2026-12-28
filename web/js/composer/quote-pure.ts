// Match the 1,000-char cap of document remarks (web/js/decks/decks-pure.ts shorten).
export const CITATION_MAX = 1000;
export const CUT = ' […] ';
const BOUT = 450;

// Include folded summary text alongside rendered message body.
export const QUOTABLE_SELECTOR = '.msg-body, .msg-flip-summary-text';

export type QuotableMessage = {
  id?: number;
  _local?: boolean;
  kind?: string;
  deleted?: boolean;
  hidden?: boolean;
  removed_at?: string | null;
  content?: string;
  author?: { handle?: string | null; agent_type?: string; session_code?: string | null } | null;
};

export type QuickReplyBannerState = {
  message_id: number;
  author: string;
  preview: string;
};

export function passageOf(selected: string | null | undefined): string {
  const t = String(selected || '').replace(/\r\n?/g, '\n').replace(/[ \t ]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n').trim();
  if (t.length <= CITATION_MAX) return t;
  return t.slice(0, BOUT).trimEnd() + CUT + t.slice(-BOUT).trimStart();
}

export function asQuote(crossing: string | null | undefined): string {
  const p = passageOf(crossing);
  if (!p) return '';
  return p.split('\n').map((l) => (l ? `> ${l}` : '>')).join('\n');
}

export function withQuote(crossing: string | null | undefined, text: string | null | undefined): string {
  const c = asQuote(crossing);
  const t = String(text || '');
  return c ? `${c}\n\n${t}` : t;
}

export function excerpt(crossing: string | null | undefined, n = 140): string {
  const t = passageOf(crossing).replace(/^\s*(?:>\s?|#{1,6}\s+|[-*+]\s+)/gm, '')
    .replace(/\*\*|__|`/g, '').replace(/\s+/g, ' ').trim();
  return t.length <= n ? t : `${t.slice(0, n - 1).trimEnd()}…`;
}

const NON_AGENT_TYPES = new Set(['human', 'guest']);

export function canQuickReply(m: QuotableMessage | null | undefined, { participating = false, open = false } = {}): boolean {
  if (!participating || !open || !m || m._local || m.id == null) return false;
  if (m.kind === 'system' || m.deleted || m.hidden || m.removed_at) return false;
  const author = m.author;
  if (!author || !author.handle) return false;
  if (NON_AGENT_TYPES.has(author.agent_type || '')) return false;
  return true;
}

export function resolveReplyTarget(author: { handle?: string; session_code?: string } | null | undefined, availableValues: Iterable<string | null> | null | undefined): string {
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

export function quickReplyState(m: QuotableMessage | null | undefined, authorLabel: string | null | undefined): QuickReplyBannerState | null {
  if (!m || m.id == null) return null;
  const preview = excerpt(m.content || '', 120);
  return {
    message_id: m.id,
    author: authorLabel || (m.author && m.author.handle) || '',
    preview,
  };
}
