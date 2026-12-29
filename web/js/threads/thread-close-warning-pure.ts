import { tp } from '../i18n/i18n-pure.ts';

export type PendingRecipientDetail = {
  handle?: string | null;
  display_name?: string | null;
  role?: string | null;
  state?: 'pending' | 'in_progress' | string | null;
};

export type PendingRequest = {
  request_id: number;
  recipients?: string[] | null;
  recipient_details?: PendingRecipientDetail[] | null;
  excerpt?: string | null;
  created_at?: string | null;
};

export type FormattedPendingRequest = {
  recipients: string;
  excerpt: string;
  age: string;
};

function formatState(state: string | null | undefined): string {
  const s = (state || '').trim();
  if (s === 'in_progress') return tp('fil.pending_state_in_progress');
  if (s === 'pending') return tp('fil.pending_state_pending');
  return s;
}

function formatDetail(detail: PendingRecipientDetail): string {
  const name = (detail.display_name || '').trim()
    || (detail.role || '').trim()
    || (detail.handle || '').trim();
  if (!name) return '';
  const state = formatState(detail.state);
  return state ? `${name} (${state})` : name;
}

export function formatPendingRequest(
  req: PendingRequest,
  formatAge?: (iso: string) => string,
): FormattedPendingRequest {
  const details = (req.recipient_details || [])
    .map(formatDetail)
    .filter(Boolean);
  const fallbackRecipients = (req.recipients || [])
    .map((r) => (r || '').trim())
    .filter(Boolean);
  const recipients = details.length > 0
    ? details.join(', ')
    : (fallbackRecipients.length > 0
      ? fallbackRecipients.join(', ')
      : tp('fil.request_fallback', { n: req.request_id }));
  const excerpt = (req.excerpt || '').trim();
  const createdAt = (req.created_at || '').trim();
  const age = createdAt && formatAge ? formatAge(createdAt) : '';
  return { recipients, excerpt, age };
}
