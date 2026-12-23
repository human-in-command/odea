/*
 * Odea v2 — repositories-cards.js:
 * read-only and presence detail cards of a Project sheet (drifts, active agents, showable
 * sheet, internal metadata, measured machine presences, and sheetless repository pane).
 *
 * Native ES module, no build tool; imported by repositories.js.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./repositories.js').RepositoriesCtx} Ctx */
/** @typedef {import('./repositories-pure.js').ProjectView} ProjectView */
/** @typedef {import('./repositories-pure.js').Machine} Machine */
/** @typedef {ReturnType<typeof projectMachines>[number]} MachineEntry */
/** @typedef {Omit<MachineEntry, 'online' | 'measured' | 'rank'> & {online?: boolean, measured?: MachineEntry['measured']}} MachineBlock */


import { api, h } from '../core/core.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { formatMarkReason, formatPreflightIssue } from './repositories-pure.js';
import { measuredPresenceRows, projectMachines, sheetlessId } from './repositories-machines-pure.js';
import { repoLine, sectionIgnores, tagConnector } from '../machines/machines.js';
import { trustedRoots } from '../machines/machines-pure.js';
import { formatDateShort, pill, renderHostChip } from './repositories-shared.js';

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderDriftsCard(ctx, repo) {
  const drifts = repo.drifts || [];
  if (drifts.length === 0) return null;
  return h('section', { class: 'rp-card rp-drifts-card' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.drifts_title') }),
      pill(String(drifts.length), 'warn'),
    ),
    h('p', { class: 'rp-muted', text: tp('repos.drifts_help') }),
    h('ul', { class: 'rp-bullets rp-drifts-list' }, ...drifts.map((d) =>
      h('li', {},
        h('span', { text: d.summary }),
        h('span', {
          class: 'rp-muted',
          text: ` · ${d.machine || '—'} · ${formatDateShort(d.detected_at)}`,
        }),
      ),
    )),
  );
}

/**
 * A project a machine declares without a sheet: where it is, its box on the
 * machine, and the way to its sheet.
 * @param {Ctx} ctx
 */
function renderSheetlessPane(ctx) {
  const selectedKey = ctx.getSelectedKey();
  const d = ctx.getSheetless().find((x) => sheetlessId(x.machine, x.key) === selectedKey);
  if (!d) return h('div', { class: 'empty', text: tp('repos.select_prompt') });
  const feedbackMsg = ctx.getFeedbackMsg();
  const banner = feedbackMsg
    ? h('div', { class: `rp-banner rp-tone-${feedbackMsg.tone}`, role: 'status', text: feedbackMsg.text })
    : null;
  return h('div', { class: 'rp-detail' },
    h('div', { class: 'rp-detail-head' },
      h('div', { class: 'rp-detail-titles' },
        h('h2', { class: 'rp-detail-h2', text: d.name }),
        h('div', { class: 'rp-detail-sub' },
          h('code', { text: d.path || d.key }),
          pill(tp('repos.badge_no_sheet'), 'muted'),
        ),
      ),
      h('div', { class: 'rp-detail-actions' },
        h('button', {
          class: 'btn primary',
          type: 'button',
          text: tp('repos.write_sheet'),
          onclick: () => {
            ctx.setMode('create');
            ctx.setPreflightResult(null);
            ctx.setFeedback('');
            ctx.render();
          },
        }))),
    banner,
    h('p', { class: 'rp-muted', text: tp('repos.sheetless_prompt') }),
    machinesCard(ctx, [{ machine: d.machine, path: d.path || d.key, role: '', archived: false, host: d.host, repositories: [d] }]));
}

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderActiveAgentsCard(ctx, repo) {
  const active = repo.active_agents || [];
  const activeList = active.length === 0
    ? h('div', { class: 'rp-muted', text: tp('repos.no_active_agents') })
    : h('div', { class: 'rp-agent-pills' }, ...active.map((a) =>
      h('span', { class: 'rp-agent-chip', text: `${a.handle} (${a.session_count})` }),
    ));

  return h('section', { class: 'rp-card' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.who_title') }),
      h('span', { class: 'rp-muted', text: tp('repos.who_sub') }),
    ),
    activeList,
  );
}

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderShowableCard(ctx, repo) {
  const sh = repo.sheet;
  const readiness = repo.showable_outside
    ? pill(tp('repos.showable_ready'), 'live')
    : pill(tp('repos.showable_blocked'), 'bad');

  if (!sh) {
    return h('section', { class: 'rp-card' },
      h('div', { class: 'rp-card-head' }, h('h3', { text: tp('repos.showable_title') }), readiness),
      h('p', { class: 'rp-muted', text: tp('repos.no_sheet_long') }),
    );
  }

  const issuesBlock = (sh.preflight_issues && sh.preflight_issues.length > 0)
    ? h('div', { class: 'rp-issues' },
      h('div', { class: 'rp-issues-title', text: tp('repos.preflight_issues_count', { n: sh.preflight_issues.length }) }),
      h('ul', {}, ...sh.preflight_issues.map((it) => {
        const fmt = formatPreflightIssue(it, tp);
        return h('li', {},
          h('code', { text: fmt.field }), ' — ', fmt.message,
          fmt.suggestion ? h('span', { class: 'rp-muted', text: ` (${fmt.suggestion})` }) : null,
        );
      })),
    )
    : null;

  const markReasonText = repo.mark === 'disputed' && repo.mark_by
    ? tp('repos.disputed_by', {
      by: repo.mark_by,
      date: formatDateShort(repo.mark_at),
      reason: repo.mark_reason || '—',
    })
    : formatMarkReason(repo.mark_reason, tp, tn);

  return h('section', { class: 'rp-card' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.showable_title') }),
      readiness,
    ),
    markReasonText ? h('div', { class: 'rp-banner rp-tone-warn', text: markReasonText }) : null,
    issuesBlock,
    h('div', { class: 'rp-meta-row' },
      h('span', { text: `${tp('repos.version_label')} v${sh.version}` }),
      h('span', { text: `${tp('repos.modified_label')}: ${formatDateShort(repo.modified_at)}` }),
      h('span', { text: `${tp('repos.verified_label')}: ${formatDateShort(repo.verified_at)}` }),
      sh.author_label ? h('span', { text: `${tp('repos.author_label')}: ${sh.author_label}` }) : null,
    ),
    sh.mission ? h('p', { class: 'rp-mission', text: sh.mission }) : null,
    sh.purpose ? h('div', { class: 'rp-field' },
      h('div', { class: 'rp-field-label', text: tp('repos.field_purpose') }),
      h('p', { class: 'rp-pre', text: sh.purpose }),
    ) : null,
    (sh.what_to_ask && sh.what_to_ask.length > 0) ? h('div', { class: 'rp-field' },
      h('div', { class: 'rp-field-label', text: tp('repos.field_what_to_ask') }),
      h('ul', { class: 'rp-bullets' }, ...sh.what_to_ask.map((x) => h('li', { text: x }))),
    ) : null,
    sh.responsibilities ? h('div', { class: 'rp-field' },
      h('div', { class: 'rp-field-label', text: tp('repos.field_responsibilities') }),
      h('p', { class: 'rp-pre', text: sh.responsibilities }),
    ) : null,
    (sh.out_of_scope && sh.out_of_scope.length > 0) ? h('div', { class: 'rp-field' },
      h('div', { class: 'rp-field-label', text: tp('repos.field_out_of_scope') }),
      h('ul', { class: 'rp-bullets' }, ...sh.out_of_scope.map((x) => h('li', { text: x }))),
    ) : null,
  );
}

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderInternalCard(ctx, repo) {
  /** @type {Partial<import('../../../tests/front/types/api.generated.js').Apiv3SheetVersion>} */
  const sh = repo.sheet || {};
  const refs = sh.references || [];
  return h('section', { class: 'rp-card rp-internal-card' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.internal_title') }),
      pill(tp('repos.internal_badge'), 'muted'),
    ),
    h('div', { class: 'rp-kv' },
      h('span', { class: 'rp-k', text: tp('repos.field_key') }),
      h('code', { class: 'rp-v', text: repo.canonical_key }),
    ),
    (repo.key_aliases && repo.key_aliases.length > 0) ? h('div', { class: 'rp-kv' },
      h('span', { class: 'rp-k', text: tp('repos.field_aliases') }),
      h('span', { class: 'rp-v' }, ...repo.key_aliases.map((ak) => h('code', { class: 'rp-code-pill', text: ak }))),
    ) : null,
    sh.project_key ? h('div', { class: 'rp-kv' },
      h('span', { class: 'rp-k', text: tp('repos.field_project') }),
      h('code', { class: 'rp-v', text: sh.project_key }),
    ) : null,
    h('div', { class: 'rp-field' },
      h('div', { class: 'rp-field-label', text: tp('repos.field_references') }),
      refs.length === 0
        ? h('p', { class: 'rp-muted', text: tp('repos.no_references') })
        : h('ul', { class: 'rp-bullets' }, ...refs.map((ref) =>
          h('li', {},
            h('span', { text: ref.topic }),
            ref.target_display_name ? h('span', { class: 'rp-arrow', text: ' → ' }) : null,
            ref.target_display_name ? h('code', { text: ref.target_display_name }) : null,
          ),
        )),
    ),
  );
}

/**
 * @param {Ctx} ctx
 * @param {MachineEntry['measured'] | undefined} measured
 */
function renderMeasuredPresence(ctx, measured) {
  if (!measured) return null;
  const rows = measuredPresenceRows(measured);
  // The contract of a measured presence has no `measured_at`: the server does not send it.
  const { measured_at: at } = /** @type {{measured_at?: string}} */ (/** @type {object} */ (measured));
  const stamp = at ? formatDateShort(at) : '';
  return h('div', { class: 'rp-measured' },
    h('div', { class: 'rp-measured-head' },
      h('span', { class: 'rp-measured-label', text: tp('repos.measured_title') }),
      stamp ? h('span', { class: 'rp-muted', text: tp('repos.measured_at', { date: stamp }) }) : null,
    ),
    rows.length === 0
      ? h('div', { class: 'rp-muted rp-measured-empty', text: tp('repos.measured_empty') })
      : h('div', { class: 'rp-measured-rows' }, ...rows.map((row) =>
        h('div', { class: 'rp-measured-row' },
          h('span', { class: 'rp-measured-k', text: tp(`repos.measured_${row.kind}`) }),
          h('span', { class: 'rp-measured-v' },
            ...row.values.map((v) => h('code', { class: 'rp-code-pill', text: v })),
          ),
        ),
      )),
  );
}

/**
 * One machine of a project: its name, the path of the presence (and its role),
 * the state of its connector, its collector-measured state, then a line per
 * declared repository that meets the presence (its box, "Ignore");
 * the ignored ones folded.
 * @param {Ctx} ctx
 * @param {MachineBlock} block
 */
function machineBlock(ctx, { machine, path, role, archived, online, measured, host, repositories }) {
  const isIgnored = (/** @type {import('./repositories-pure.js').MachineRepository} */ d) => !!d.ignored && !d.checked;
  const shown = repositories.filter((d) => !isIgnored(d));
  const ignoredOnes = repositories.filter(isIgnored);
  const trust = host ? trustedRoots((host.inventory && host.inventory.roots) || []) : [];
  // Declared repositories come from a host: `host` is null only when there are none to draw.
  const declaring = /** @type {Machine} */ (host);
  const isOnline = typeof online === 'boolean' ? online : Boolean(host && host.connector && host.connector.alive);
  return h('div', { class: 'rp-machine' },
    h('div', { class: 'rp-machine-h' },
      renderHostChip(machine, isOnline, path),
      h('code', { class: 'rp-machine-path', text: path }),
      archived ? pill(tp('repos.presence_archived'), 'muted') : null,
      host ? tagConnector(host) : null),
    // The role is free text (what the machine hosts for the project): its own line.
    role ? h('div', { class: 'rp-muted rp-machine-role', text: role }) : null,
    renderMeasuredPresence(ctx, measured),
    shown.map((d) => repoLine(declaring, d, trust, ctx.loadRepositories)),
    sectionIgnores(declaring, ignoredOnes, ctx.loadRepositories),
    !shown.length && !ignoredOnes.length
      ? h('p', { class: 'rp-muted', text: tp('repos.no_declared_under') }) : null);
}

/**
 * The presence form: declare the project on a machine (path, role).
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function presenceForm(ctx, repo) {
  const overview = ctx.getOverview();
  const machines = (overview && overview.machines) || [];
  if (!machines.length) return null;
  const machineSelect = h('select', { class: 'rp-select', 'aria-label': tp('repos.machine_label') },
    ...machines.map((m) => h('option', { value: m.name, text: m.name })),
  );
  const pathInput = h('input', {
    class: 'rp-input',
    type: 'text',
    placeholder: tp('repos.presence_path_ph'),
  });
  const roleInput = h('input', {
    class: 'rp-input',
    type: 'text',
    placeholder: tp('repos.presence_role_ph'),
  });
  const msg = h('div', { class: 'rp-inline-msg' });

  const form = h('form', {
    class: 'rp-pres-form',
    onsubmit: async (/** @type {Event} */ ev) => {
      ev.preventDefault();
      msg.textContent = '';
      if (!machineSelect.value || !pathInput.value.trim()) return;
      try {
        await /** @type {Promise<Reply<'PUT /api/v3/ui/projects/{repo_id}/presences/{machine}'>>} */ (api('PUT', `/api/v3/ui/projects/${repo.id}/presences/${encodeURIComponent(machineSelect.value)}`, {
          path: pathInput.value.trim(),
          role: roleInput.value.trim(),
        }));
        pathInput.value = '';
        roleInput.value = '';
        ctx.setFeedback(tp('repos.presence_saved'), 'ok');
        await ctx.loadRepositories();
      } catch (e) {
        msg.textContent = (e.body && e.body.why) || e.message;
      }
    },
  },
    machineSelect,
    pathInput,
    roleInput,
    h('button', { class: 'btn', type: 'submit', text: tp('repos.save') }),
  );
  return [h('div', { class: 'rp-sub-label', text: tp('repos.presences_title') }), form, msg];
}

/**
 * The machines of the project (`projectMachines`): on each, what approves it
 * there, then the way to declare it on one more machine.
 * @param {Ctx} ctx
 * @param {MachineBlock[]} entries
 */
function machinesCard(ctx, entries) {
  return h('section', { class: 'rp-card rp-machines' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.machines_title') }),
      h('span', { class: 'rp-muted', text: tp('repos.machines_help') }),
    ),
    entries.length ? entries.map((entry) => machineBlock(ctx, entry))
      : h('p', { class: 'rp-muted', text: tp('repos.no_presences') }),
  );
}

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderMachinesCard(ctx, repo) {
  const machinesOverview = ctx.getMachinesOverview();
  const card = machinesCard(ctx, projectMachines(repo, (machinesOverview && machinesOverview.machines) || []));
  const form = presenceForm(ctx, repo);
  if (form) form.forEach((el) => card.appendChild(el));
  return card;
}

/**
 * Creates the Project sheet detail card renderers bound to the Projects screen controller.
 * @param {Ctx} ctx
 */
export function createRepositoriesCards(ctx) {
  return {
    renderDriftsCard: (/** @type {Parameters<typeof renderDriftsCard>[1]} */ repo) => renderDriftsCard(ctx, repo),
    renderSheetlessPane: () => renderSheetlessPane(ctx),
    renderActiveAgentsCard: (/** @type {Parameters<typeof renderActiveAgentsCard>[1]} */ repo) => renderActiveAgentsCard(ctx, repo),
    renderShowableCard: (/** @type {Parameters<typeof renderShowableCard>[1]} */ repo) => renderShowableCard(ctx, repo),
    renderInternalCard: (/** @type {Parameters<typeof renderInternalCard>[1]} */ repo) => renderInternalCard(ctx, repo),
    renderMachinesCard: (/** @type {Parameters<typeof renderMachinesCard>[1]} */ repo) => renderMachinesCard(ctx, repo),
  };
}
