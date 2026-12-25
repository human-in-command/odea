// @ts-check

/**
 * @typedef {object} ThreadAccess
 * @property {string} [access]
 * @property {boolean} [access_editable]
 * @property {string|null} [access_reason]
 */

/**
 * @typedef {object} AccessAction
 * @property {string} target
 * @property {string} label
 * @property {string|null} confirmation
 */

import { tp } from '../i18n/i18n-pure.js';

const FREE = 'free';
const INVITATION = 'invitation';

/** @param {ThreadAccess|null|undefined} t @returns {string|null} */
export function accessLabel(t) {
  const a = t && t.access;
  if (a === FREE) return tp('acc.open');
  if (a === INVITATION) return tp('acc.invite_only');
  return null;
}

/** @param {ThreadAccess|null|undefined} t @returns {string|null} */
export function accessTooltip(t) {
  const a = t && t.access;
  if (a !== FREE && a !== INVITATION) return null;
  const base = a === FREE
    ? tp('acc.open_tip')
    : tp('acc.invite_tip');
  const reason = t?.access_editable === true ? '' : String(t?.access_reason || '').trim();
  return reason ? `${base} ${reason}` : base;
}

/** @param {ThreadAccess|null|undefined} t @returns {AccessAction|null} */
export function accessAction(t) {
  if (!t || t.access_editable !== true) return null;
  if (t.access === FREE) {
    return { target: INVITATION, label: tp('acc.to_invite'), confirmation: null };
  }
  if (t.access === INVITATION) {
    return { target: FREE, label: tp('acc.to_open'),
      confirmation: tp('acc.to_open_confirm') };
  }
  return null;
}

/** @param {string} target @returns {{access: string}} */
export function accessBody(target) {
  return { access: target === FREE ? FREE : INVITATION };
}
