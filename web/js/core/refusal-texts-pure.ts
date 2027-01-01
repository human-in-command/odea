import { tp } from '../i18n/i18n-pure.ts';

export type RefusalBody = { error?: string; why?: string; what_to_do?: string };

export const REFUSAL_CODES = ['service_unavailable', 'missing_token', 'not_operator', 'not_platform_admin',
  'interface_header_missing', 'access_denied', 'passkey_rejected', 'browse_refused', 'attachment_withdrawn',
  'thumbnail_unavailable', 'unknown_token', 'invalid_fields', 'internal_error', 'http_error'];

const SETTING_CHANGED = { why: 'This setting changed since the request.', todo: 'Nothing changed. Reload For You.' };

export function translatedRefusal(code: string | undefined, why: string, todo: string): { why: string; whatToDo: string } | null {
  if (why === SETTING_CHANGED.why && todo === SETTING_CHANGED.todo) {
    return { why: tp('refusal.setting_changed'), whatToDo: tp('refusal.setting_changed.todo') };
  }
  if (!code || !REFUSAL_CODES.includes(code)) return null;
  return { why: tp(`refusal.${code}`), whatToDo: todo ? tp(`refusal.${code}.todo`) : '' };
}

export function refusalLine(body: RefusalBody, fallback: string | undefined): string {
  if (!body.why) return fallback ?? '';
  const translated = translatedRefusal(body.error, body.why, body.what_to_do || '');
  return translated ? `${translated.why} ${translated.whatToDo}`.trim() : `${body.why} ${body.what_to_do || ''}`;
}
