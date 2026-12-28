import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.js';
import { formatDateTime, formatInteger, formatSize } from '../core/formats-pure.ts';

export type ServedWelcome = {
  session_id: number,
  tool: string,
  source: string,
  body: string,
  characters: number,
  bytes: number,
  max_characters: number,
  max_bytes: number,
  short: boolean,
  served_at: string
};

export type WelcomeOutcome = 'none'|'denied'|'signed_out'|'error';

// Render served welcome sheet verbatim as plain text, never Markdown or HTML.
export function welcomeText(w: ServedWelcome): string {
  return w.body;
}

export function welcomeView(w: ServedWelcome): {format: 'text', text: string} {
  return { format: 'text', text: welcomeText(w) };
}

export function welcomeFacts(w: ServedWelcome, languageCode: string|null = currentAppLanguage()): {when: string, size: string, characters: string, form: string} {
  const served = new Date(w.served_at);
  return {
    when: Number.isNaN(served.getTime())
      ? '' : tp('sw.served_at', { date: formatDateTime(served, languageCode) }),
    size: formatSize(w.bytes, languageCode),
    characters: tn('sw.characters', w.characters, { n: formatInteger(w.characters, languageCode) }),
    form: tp(w.short ? 'sw.form_short' : 'sw.form_full'),
  };
}

// Keep 404 welcome_not_served as a neutral notice rather than an error.
export function welcomeOutcome(e: {status?: number, body?: {error?: string}|null}|null|undefined): WelcomeOutcome {
  if (!e) return 'error';
  if (e.status === 401) return 'signed_out';
  if (e.status === 404 && e.body && e.body.error === 'welcome_not_served') return 'none';
  if (e.status === 403) return 'denied';
  return 'error';
}

export function welcomeNoticeText(outcome: WelcomeOutcome): string|null {
  if (outcome === 'none') return tp('sw.none');
  if (outcome === 'denied') return tp('sw.denied');
  return null;
}
