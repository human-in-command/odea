import { tp } from '../i18n/i18n-pure.ts';
import { loginLine } from './logins-pure.ts';

export const JOURNAL_KINDS = [
  'sign_in',
  'account_created', 'account_suspended', 'account_reactivated',
  'administrator_given', 'administrator_withdrawn',
  'access_link_created', 'access_link_used', 'access_link_expired', 'access_link_revoked',
  'organization_created', 'organization_renamed', 'member_added', 'member_removed', 'role_changed',
  'team_created', 'team_removed', 'invitation_created', 'invitation_revoked',
  'machine_linked', 'machine_removed',
] as const;

export type JournalKind = typeof JOURNAL_KINDS[number];

export type JournalEntry = {
  id: number;
  kind: JournalKind;
  at: string;
  actor_login: string|null;
  actor_name: string|null;
  subject: string|null;
  team: string|null;
  organization: string|null;
  sign_in: {ok: boolean, ip: string, origin: string, browser: string, method: string, new_ip: boolean}|null;
};

export type JournalReply = { items: JournalEntry[]|null };

export type JournalLine = {
  label: string;
  tone: string;
  who: string;
  details: string[];
};

export function journalKind(value: string): JournalKind|'' {
  return (JOURNAL_KINDS as readonly string[]).includes(value) ? value as JournalKind : '';
}

export function journalPath(kind: JournalKind|''): string {
  return `/api/v3/admin/journal?limit=200${kind ? `&kind=${kind}` : ''}`;
}

export function journalLine(entry: JournalEntry): JournalLine {
  const signIn = entry.sign_in;
  if (signIn) {
    const line = loginLine({ ...signIn, login: entry.actor_login, display_name: entry.actor_name });
    return {
      label: line.status,
      tone: line.ko ? 'warn' : 'frais',
      who: line.who,
      details: [line.origin, line.ip, line.browser, signIn.method === 'passkey' ? 'passkey' : '',
        line.newAddress ? tp('admin.new_address') : ''].filter((x): x is string => !!x),
    };
  }
  return {
    label: tp('adm.journal_kind_' + entry.kind),
    tone: 'hors',
    who: entry.actor_name || entry.actor_login || tp('adm.journal_server'),
    details: [entry.subject, entry.team, entry.organization].filter((x, i, all): x is string => !!x && all.indexOf(x) === i),
  };
}
