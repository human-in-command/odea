import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';

export function codeField(id: string): HTMLInputElement {
  return h('input', { id, type: 'password', autocomplete: 'current-password', autocapitalize: 'none',
    spellcheck: 'false', placeholder: tp('admin.your_code') });
}
