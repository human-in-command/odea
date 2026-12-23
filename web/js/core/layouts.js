/*
 * Odea v2 — interface, layouts.js:
 * the loans of the Teams screen (the user's agents lent to a team, each with Edit and
 * Remove), the read of the availabilities for a view, and the "Add a participant" selector
 * of a team thread. The edit form and the withdrawal strip live here; the sentences, the
 * request bodies and the rules: layout-pure.js (tested). The actions themselves are the
 * server's (routes/availability.py): nothing here decides who may do what, the server
 * answers 404 out of scope.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./layout-pure.js').Availability} Availability */
/** @typedef {import('./layout-pure.js').AgentOption} AgentOption */
/** @typedef {ReturnType<typeof import('./layout-pure.js').lentAgentLines>[number]} LentAgentLine */
import { api, clear, errorBox, h } from './core.js';
import { tp } from '../i18n/i18n-pure.js';
import { unfilteredPath } from './context-filter-pure.js';
import { stopByDefault, liaisonStop, changeBody, directionLabel, withdrawalText,
  toLocalField, expiryLabel, teamAgentOptions, teamHumanOptions, machineLentSummary } from './layout-pure.js';

/**
 * The user's availabilities, read once for a view (the Machines screen, the Teams screen):
 * `{items}`, empty on a failure (old server, network): the loans simply do not show.
 * `opts`: the options of `api` (`{delayMs}`, the timeout of a poll).
 */
/** @param {{delayMs?: number}} [opts] */
export async function readDispositions(opts) {
  try {
    const availabilities = await api('GET', '/api/v3/ui/availabilities', undefined, opts);
    return { items: availabilities.items || [] };
  } catch (e) { return { items: [] }; }
}

/** @param {string} label @param {Element} el @param {string} id */
function field(label, el, id) {
  return h('div', { class: 'field' }, h('label', { for: id, text: label }), el);
}

/**
 * The edit form of a loan: direction and expiry only. `fini()` after a successful PATCH,
 * `annuler()` closes the form; the server's answer decides, the view redraws from it.
 */
/** @param {Availability} availability @param {() => void} fini @param {() => void} annuler */
function form(availability, fini, annuler) {
  const id = `dispo-${availability.id}`;
  const msg = h('div', { class: 'pp-msg', role: 'status' });
  const direction = h('select', { id: `${id}-sens` },
    ['listen', 'open', 'both'].map((s) => h('option', { value: s, text: directionLabel(s),
      selected: s === availability.direction })));
  const end = h('input', { id: `${id}-fin`, type: 'datetime-local', class: 'nf-in',
    value: toLocalField(availability.expires_at) });
  const validate = h('button', { class: 'btn small primary', type: 'button', text: tp('common.save') });
  validate.addEventListener('click', async () => {
    validate.disabled = true;
    clear(msg);
    try {
      const body = changeBody(availability, { direction: direction.value, expiration: end.value });
      if (Object.keys(body).length) await /** @type {Promise<Reply<'PATCH /api/v3/ui/availabilities/{availability_id}'>>} */ (api('PATCH', `/api/v3/ui/availabilities/${availability.id}`, body));
      fini();
    } catch (e) {
      validate.disabled = false;
      if (e.status !== 401) msg.appendChild(errorBox(e));
    }
  });
  return h('div', { class: 'availability-form confirm' },
    field(tp('disp.field_direction'), direction, `${id}-sens`),
    field(tp('disp.field_until'), end, `${id}-fin`),
    h('div', { class: 'actions' }, validate,
      h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: annuler })),
    msg);
}

/**
 * Withdrawal: a confirmation strip, "also stop the liaison" checked by default while it is
 * running. `fini()` redraws from the server's answer.
 */
/** @param {Availability} availability @param {() => void} fini @param {() => void} annuler */
function withdrawalStrip(availability, fini, annuler) {
  const msg = h('div', { class: 'pp-msg', role: 'status' });
  const stop = h('input', { type: 'checkbox', id: `dispo-stop-${availability.id}`, checked: stopByDefault(availability) });
  const go = h('button', { class: 'btn small danger', type: 'button', text: tp('disp.remove_btn') });
  go.addEventListener('click', async () => {
    go.disabled = true;
    clear(msg);
    try {
      const r = await /** @type {Promise<Reply<'DELETE /api/v3/ui/availabilities/{availability_id}'>>} */ (api('DELETE', `/api/v3/ui/availabilities/${availability.id}`));
      const filePath = liaisonStop(r.stop_liaison, stop.checked);
      if (filePath) {
        try { await api('POST', filePath, {}); } catch (e) {
          if (e.status !== 401) { fini(); return; }   // withdrawn: the refused stop is read on the
                                                      // Sessions view
        }
      }
      fini();
    } catch (e) {
      go.disabled = false;
      if (e.status !== 401) msg.appendChild(errorBox(e));
    }
  });
  return h('div', { class: 'availability-withdrawal confirm' },
    h('div', { text: withdrawalText(availability) }),
    availability.liaison && availability.liaison.open ? h('label', { class: 'availability-stop', for: stop.id }, stop,
      h('span', { text: tp('disp.stop_session') })) : null,
    h('div', { class: 'actions' }, go,
      h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: annuler })),
    msg);
}

/**
 * The user's loans to one team, for the Manage drawer of the Teams screen: one line per
 * agent — its name, its machine, the end date or none — each with Edit and Remove. Nothing
 * else: no creation, no one else's agents. `loans`: `lentAgentLines`; `fini()` after a
 * successful action redraws from the server's answer.
 */
/** @param {LentAgentLine[]|null|undefined} loans @param {() => void} fini */
export function lentAgentsBlock(loans, fini) {
  const lines = (loans || []).map((loan) => {
    const zone = h('div', { class: 'dispo-zone' });
    const close = () => clear(zone);
    return h('div', { class: 'team-agent-row mine' },
      h('div', { class: 'team-agent-main' },
        h('div', { class: 'team-agent-head' },
          h('b', { text: loan.name }),
          h('span', { class: 'faint', text: `${loan.machine} · ${expiryLabel(loan.expires_at)}` }))),
      h('div', { class: 'team-agent-actions' },
        h('button', { class: 'btn small', type: 'button', text: tp('disp.edit_btn'), onclick: () => {
          clear(zone).appendChild(form(loan.raw, fini, close)); } }),
        h('button', { class: 'btn small danger', type: 'button', text: tp('disp.remove_btn'), onclick: () => {
          clear(zone).appendChild(withdrawalStrip(loan.raw, fini, close)); } })),
      zone);
  });
  return h('div', { class: 'pp-team-loans' },
    h('div', { class: 'pp-title', text: tp('disp.my_lent_title') }),
    lines);
}

/**
 * Single discreet read-only summary line for a machine card on the Machines screen,
 * linking directly to the Teams view. Returns null when the machine has no shared agents.
 */
/** @param {string|null|undefined} machineName @param {Availability[]|null|undefined} availabilities */
export function machineLentSummaryLine(machineName, availabilities) {
  const summary = machineLentSummary(machineName, availabilities);
  if (!summary) return null;
  const teamsText = summary.teams.join(', ');
  const label = summary.count === 1
    ? tp('disp.machine_lent_one', { n: summary.count, equipes: teamsText })
    : tp('disp.machine_lent_many', { n: summary.count, equipes: teamsText });
  return h('div', { class: 'mc-lent-summary' },
    h('span', { class: 'mc-lent-pill', text: `↗ ${label}` }),
    h('span', { class: 'faint', text: ' — ' }),
    h('a', { class: 'link', href: '/people', text: tp('disp.manage_in_teams') }));
}

/**
 * The "Add a participant" selector of a team thread: the team's humans first (by their
 * address `login@odea`), then its agents (`dispo:<n>`), never a machine. `alreadyNames`:
 * the humans already in the thread. Without the People screen (refused), agents only.
 */
/** @param {number} teamId @param {Iterable<string>} [alreadyNames] @param {(string|AgentOption)[]|null} [alreadyAgents] */
export async function teamCandidates(teamId, alreadyNames, alreadyAgents) {
  const [r, people] = await Promise.all([
    /** @type {Promise<Reply<'GET /api/v3/ui/teams/{team_id}/agents'>>} */ (api('GET', `/api/v3/ui/teams/${teamId}/agents`)),
    /** @type {Promise<Reply<'GET /api/v3/ui/people'> | null>} */ (api('GET', unfilteredPath('/api/v3/ui/people')).catch(() => null))]);
  return [...teamHumanOptions(people, teamId, alreadyNames), ...teamAgentOptions(r.items, alreadyAgents)];
}
