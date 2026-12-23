// @ts-check
/*
 * Odea — unread-pure.js: what a screen says about the parts of an answer the server could not
 * read (`unread` of the usage, session list and quota responses). Missing is not zero.
 */

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';

/** The words of each part, as translation keys. A part without words of its own is "other". */
const LABELS = Object.freeze(/** @type {Record<string, string>} */ ({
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
  successor_presence: 'unread.presence',
  auto_handoff_count: 'unread.auto_handoff',
}));

/**
 * The sentence naming what could not be read, or null when everything was.
 * @param {readonly string[]|null|undefined} parts
 * @param {string|null|undefined} [lang]
 * @returns {string|null}
 */
export function unreadSentence(parts, lang = undefined) {
  if (!parts || !parts.length) return null;
  const l = normalizeLanguage(lang || currentAppLanguage()) || 'en';
  const named = [...new Set(parts.map((p) => LABELS[p] || 'unread.other'))];
  return translate(l, 'unread.notice').replace('{parts}', named.map((k) => translate(l, k)).join(', '));
}
