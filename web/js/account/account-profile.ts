import { api, clear, errorBox, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { codeField } from './account-code-field.ts';
import { profileBody, profileChangeState } from './account-pure.ts';
import type { ProfileFields, ProfileForm } from './account-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export async function loadProfile(zone: HTMLElement, notice?: string) {
  let me;
  try {
    me = await (api('GET', '/api/v3/ui/me') as Promise<Reply<'GET /api/v3/ui/me'>>);
  } catch (e) {
    if (errorStatus(e) !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const initial: ProfileFields = { displayName: me.user.display_name, email: me.user.email };
  const nameInput = h('input', { id: 'cx-profil-nom', type: 'text', maxlength: '100', autocomplete: 'name', value: initial.displayName });
  const emailInput = h('input', { id: 'cx-profil-mail', type: 'email', maxlength: '254', autocomplete: 'email', autocapitalize: 'none', spellcheck: 'false', value: initial.email });
  const codeInput = codeField('cx-profil-code');
  const state = h('span', { class: 'faint', role: 'status' });
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const save = h('button', { class: 'btn small primary', type: 'submit', text: tp('admin.save_profile') });
  const read = (): ProfileForm => ({ displayName: nameInput.value, email: emailInput.value, currentCode: codeInput.value });
  const show = () => {
    const s = profileChangeState(initial, read());
    save.disabled = s !== 'ready';
    state.textContent = s === 'ready' ? '' : tp(`admin.profile_state_${s}`);
  };
  [nameInput, emailInput, codeInput].forEach((input) => input.addEventListener('input', show));
  const form = h('form', { class: 'pp-form' },
    h('div', { class: 'field pp-field' }, h('label', { for: nameInput.id, text: tp('admin.display_name') }), nameInput),
    h('div', { class: 'field pp-field' }, h('label', { for: emailInput.id, text: tp('admin.email_address') }), emailInput),
    h('div', { class: 'field pp-field' }, h('label', { for: codeInput.id, text: tp('admin.code_for_email') }), codeInput),
    h('p', { class: 'pp-full faint hint', text: tp('admin.profile_login_hint', { login: me.user.login }) }),
    save, state);
  form.addEventListener('submit', async (ev: Event) => {
    ev.preventDefault();
    if (profileChangeState(initial, read()) !== 'ready') return;
    const body = profileBody(initial, read());
    save.disabled = true;
    state.textContent = tp('admin.saving_profile');
    try {
      await (api('PATCH', '/api/v3/ui/account', body) as Promise<Reply<'PATCH /api/v3/ui/account'>>);
      loadProfile(zone, tp('admin.profile_saved'));
    } catch (e) {
      codeInput.value = '';
      show();
      if (errorStatus(e) !== 401) clear(msg).appendChild(errorBox(e));
    }
  });
  show();
  clear(zone).appendChild(h('div', { class: 'card cx-means-card' },
    h('div', { class: 'pp-title' }, tp('admin.profile_title')), form, msg));
}
