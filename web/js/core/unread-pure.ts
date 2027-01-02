import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.ts';

const LABELS = Object.freeze({
  message_counts: 'unread.message_counts',
  session_launches: 'unread.origins',
  thread_subjects: 'unread.origins',
  session_lineage: 'unread.origins',
  session_threads: 'unread.session_details',
  last_messages: 'unread.session_details',
  session_actions: 'unread.session_details',
  takeovers: 'unread.session_details',
  installations: 'unread.session_details',
  repo_colors: 'unread.session_details',
  quota_history: 'unread.plans',
  subscriptions: 'unread.plans',
  cycle_volumes: 'unread.plans',
  account_usage: 'unread.plans',
  handoffs: 'unread.handoffs',
  measured_since: 'unread.history',
  project_index: 'unread.projects',
  session_projects: 'unread.projects',
  thread_projects: 'unread.projects',
  awaiting_human: 'unread.awaiting',
  human_wakeup: 'unread.wakeups',
  thread_sheet: 'unread.thread_sheet',
  structure_requests: 'unread.structure_requests',
  successor_presence: 'unread.presence',
  auto_handoff_count: 'unread.auto_handoff',
  structure_crews: 'unread.structure_crews',
} as Record<string, string>);

export function unreadSentence(parts: readonly string[] | null | undefined, lang: string | null | undefined = undefined): string | null {
  if (!parts || !parts.length) return null;
  const l = normalizeLanguage(lang) || currentAppLanguage();
  const named = [...new Set(parts.map((p) => LABELS[p] || 'unread.other'))];
  return translate(l, 'unread.notice').replace('{parts}', named.map((k) => translate(l, k)).join(', '));
}
