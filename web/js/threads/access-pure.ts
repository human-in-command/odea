type ThreadAccess = {
  access?: string;
  access_editable?: boolean;
  access_reason?: string|null;
  structure_link?: object|null;
};

type AccessAction = {
  target: string;
  label: string;
  confirmation: string|null;
};

import { tp } from '../i18n/i18n-pure.ts';

const FREE = 'free';
const INVITATION = 'invitation';

export function accessLabel(t: ThreadAccess|null|undefined): string|null {
  const a = t && t.access;
  if (a === FREE) return tp('acc.open');
  if (a === INVITATION) return tp('acc.invite_only');
  return null;
}

export function accessTooltip(t: ThreadAccess|null|undefined): string|null {
  const a = t && t.access;
  if (a !== FREE && a !== INVITATION) return null;
  const base = a === FREE
    ? tp('acc.open_tip')
    : tp('acc.invite_tip');
  const reason = t?.access_editable === true ? '' : String(t?.access_reason || '').trim();
  return reason ? `${base} ${reason}` : base;
}

export function accessAction(t: ThreadAccess|null|undefined): AccessAction|null {
  if (!t || t.access_editable !== true) return null;
  if (t.access === FREE) {
    return { target: INVITATION, label: tp('acc.to_invite'), confirmation: null };
  }
  if (t.access === INVITATION && !t.structure_link) {
    return { target: FREE, label: tp('acc.to_open'),
      confirmation: tp('acc.to_open_confirm') };
  }
  return null;
}

export function accessBody(target: string): {access: string} {
  return { access: target === FREE ? FREE : INVITATION };
}
