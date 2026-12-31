import { tp } from '../i18n/i18n-pure.ts';
import { formatShortDay } from '../core/formats-pure.ts';
import { browserSummary, codeMatches, normalizedCode } from '../admin/logins-pure.ts';

export type CodeChangeState = 'no_current'|'no_new'|'length'|'same'|'no_confirm'|'differ'|'ready';

export function codeChangeState(current: string, next: string, confirm: string): CodeChangeState {
  if (!current) return 'no_current';
  if (!next) return 'no_new';
  if (!codeMatches(next)) return 'length';
  if (normalizedCode(next) === normalizedCode(current)) return 'same';
  if (!confirm) return 'no_confirm';
  return confirm === next ? 'ready' : 'differ';
}

export type ProfileFields = { displayName: string; email: string };
export type ProfileForm = ProfileFields & { currentCode: string };
export type ProfileState = 'unchanged'|'no_name'|'name_length'|'bad_email'|'no_current'|'ready';
export type ProfileBody = { display_name?: string; email?: string; current_code?: string };

const NAME_MAX = 100;
const EMAIL_MAX = 254;

function emailMatches(email: string): boolean {
  const at = email.indexOf('@');
  if (at < 1 || email.length > EMAIL_MAX || /\s/.test(email) || email.includes('@', at + 1)) return false;
  const labels = email.slice(at + 1).split('.');
  return labels.length >= 2 && labels.every((label) => label !== '');
}

function profileDiff(initial: ProfileFields, form: ProfileForm) {
  const name = form.displayName.trim();
  const email = form.email.trim().toLowerCase();
  return {
    name,
    email,
    nameChanged: name !== initial.displayName.trim(),
    emailChanged: email !== initial.email.trim().toLowerCase(),
  };
}

export function profileChangeState(initial: ProfileFields, form: ProfileForm): ProfileState {
  const diff = profileDiff(initial, form);
  if (!diff.nameChanged && !diff.emailChanged) return 'unchanged';
  if (diff.nameChanged && !diff.name) return 'no_name';
  if (diff.nameChanged && [...diff.name].length > NAME_MAX) return 'name_length';
  if (diff.emailChanged && !emailMatches(diff.email)) return 'bad_email';
  if (diff.emailChanged && !form.currentCode) return 'no_current';
  return 'ready';
}

export function profileBody(initial: ProfileFields, form: ProfileForm): ProfileBody {
  const diff = profileDiff(initial, form);
  const body: ProfileBody = {};
  if (diff.nameChanged) body.display_name = diff.name;
  if (diff.emailChanged) {
    body.email = diff.email;
    body.current_code = form.currentCode;
  }
  return body;
}

export type BrowserRow = { id: number; browser: string; ip: string; last_used_on: string|null; current: boolean };
export type BrowserLine = { id: number; name: string; detail: string; userAgent: string; current: boolean };

export function browserLines(rows: BrowserRow[]): BrowserLine[] {
  return [...rows]
    .sort((left, right) => Number(right.current) - Number(left.current))
    .map((row) => {
      const used = row.last_used_on
        ? tp('admin.browser_last_used', { day: formatShortDay(new Date(`${row.last_used_on}T12:00:00Z`)) })
        : tp('admin.browser_use_unknown');
      return {
        id: row.id,
        name: browserSummary(row.browser),
        detail: row.ip ? `${row.ip} · ${used}` : used,
        userAgent: row.browser,
        current: row.current,
      };
    });
}
