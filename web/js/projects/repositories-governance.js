/*
 * Odea v2 — repositories-governance.js:
 * Project mandate (grant/edit/revoke/history) and published services (withdraw)
 * detail cards on the Projects screen.
 *
 * Native ES module, no build tool; imported by repositories.js.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./repositories.js').RepositoriesCtx} Ctx */
/** @typedef {import('./repositories-pure.js').ProjectView} ProjectView */


import { api, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import {
  activeMandate,
  revokedMandates,
} from './repositories-pure.js';
import { serviceExposureSummary, servicesCard } from './repositories-services-pure.js';
import { formatDateShort, pill } from './repositories-shared.js';

/**
 * The inline grant/edit form of the mandate.
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 * @param {ReturnType<typeof activeMandate>} active
 */
function mandateForm(ctx, repo, active) {
  const scopeIn = h('textarea', {
    class: 'rp-textarea',
    rows: '3',
    maxlength: '2000',
    required: true,
    placeholder: tp('repos.mandate_scope_ph'),
    value: active ? active.scope : '',
  });
  const excIn = h('textarea', {
    class: 'rp-textarea',
    rows: '3',
    maxlength: '4000',
    placeholder: tp('repos.mandate_exceptions_ph'),
    value: active ? active.exceptions : '',
  });
  return h('form', {
    class: 'rp-mandate-form',
    onsubmit: async (/** @type {Event} */ ev) => {
      ev.preventDefault();
      try {
        const updated = await /** @type {Promise<Reply<'POST /api/v3/ui/projects/{repo_id}/mandate'>>} */ (api('POST', `/api/v3/ui/projects/${repo.id}/mandate`, {
          scope: scopeIn.value.trim(),
          exceptions: excIn.value.trim(),
        }));
        ctx.setDetail(updated);
        ctx.setShowMandateForm(false);
        ctx.setFeedback(tp('repos.mandate_saved_ok'), 'ok');
        await ctx.loadRepositories();
      } catch (err) {
        ctx.setFeedback((err.body && err.body.why) || err.message || String(err), 'bad');
        ctx.render();
      }
    },
  },
    h('label', { class: 'rp-form-row' },
      h('span', { class: 'rp-field-label', text: tp('repos.mandate_scope') }),
      scopeIn,
    ),
    h('label', { class: 'rp-form-row' },
      h('span', { class: 'rp-field-label', text: tp('repos.mandate_exceptions') }),
      excIn,
    ),
    h('div', { class: 'rp-form-actions' },
      h('button', { type: 'submit', class: 'btn primary', text: tp('repos.mandate_save') }),
      h('button', {
        type: 'button',
        class: 'btn',
        text: tp('repos.mandate_cancel'),
        onclick: () => { ctx.setShowMandateForm(false); ctx.render(); },
      }),
    ),
  );
}

/**
 * The folded list of the revoked mandates.
 * @param {ReturnType<typeof revokedMandates>} past
 */
function mandateHistory(past) {
  return h('details', { class: 'rp-mandate-history' },
    h('summary', {
      class: 'rp-muted',
      text: tp('repos.mandate_history', { n: past.length }),
    }),
    h('ul', { class: 'rp-mandate-history-list' }, ...past.map((item) =>
      h('li', { class: 'rp-mandate-history-item' },
        h('div', { class: 'rp-pre', text: item.scope }),
        item.exceptions ? h('div', { class: 'rp-muted', text: `${tp('repos.mandate_exceptions')}: ${item.exceptions}` }) : null,
        h('div', {
          class: 'rp-muted',
          text: tp('repos.mandate_revoked_meta', {
            by: item.granted_by || '—',
            at: formatDateShort(item.granted_at),
            rby: item.revoked_by || '—',
            rat: formatDateShort(item.revoked_at),
          }),
        }),
      ),
    )),
  );
}

/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderMandateCard(ctx, repo) {
  const active = activeMandate(repo);
  const past = revokedMandates(repo);
  const showMandateForm = ctx.getShowMandateForm();

  const formEl = showMandateForm ? mandateForm(ctx, repo, active) : null;

  const activeBody = active
    ? h('div', { class: 'rp-mandate-body' },
      h('div', { class: 'rp-field' },
        h('span', { class: 'rp-field-label', text: tp('repos.mandate_scope') }),
        h('p', { class: 'rp-pre', text: active.scope }),
      ),
      active.exceptions ? h('div', { class: 'rp-field' },
        h('span', { class: 'rp-field-label', text: tp('repos.mandate_exceptions') }),
        h('p', { class: 'rp-pre', text: active.exceptions }),
      ) : null,
      h('div', {
        class: 'rp-muted',
        text: tp('repos.mandate_granted', {
          by: active.granted_by || '—',
          at: formatDateShort(active.granted_at),
        }),
      }),
    )
    : h('p', { class: 'rp-muted', text: tp('repos.mandate_empty') });

  const historyEl = past.length > 0 ? mandateHistory(past) : null;

  const actions = [];
  if (!showMandateForm) {
    actions.push(h('button', {
      type: 'button',
      class: active ? 'btn' : 'btn primary',
      text: active ? tp('repos.mandate_edit') : tp('repos.mandate_grant'),
      onclick: () => { ctx.setShowMandateForm(true); ctx.render(); },
    }));
  }
  if (active) {
    actions.push(h('button', {
      type: 'button',
      class: 'btn',
      text: tp('repos.mandate_revoke'),
      onclick: async () => {
        try {
          const updated = await /** @type {Promise<Reply<'DELETE /api/v3/ui/projects/{repo_id}/mandate'>>} */ (api('DELETE', `/api/v3/ui/projects/${repo.id}/mandate`));
          ctx.setDetail(updated);
          ctx.setShowMandateForm(false);
          ctx.setFeedback(tp('repos.mandate_revoked_ok'), 'ok');
          await ctx.loadRepositories();
        } catch (err) {
          ctx.setFeedback((err.body && err.body.why) || err.message || String(err), 'bad');
          ctx.render();
        }
      },
    }));
  }

  return h('section', { class: 'rp-card rp-internal-card rp-mandate-card' },
    h('div', { class: 'rp-card-head' },
      h('div', { class: 'rp-detail-sub' },
        h('h3', { text: tp('repos.mandate_title') }),
        pill(tp('repos.mandate_internal_tag'), 'muted'),
        active
          ? pill(tp('repos.mandate_active'), 'live')
          : pill(tp('repos.mandate_inactive'), 'muted'),
      ),
      h('div', { class: 'rp-detail-actions' }, ...actions),
    ),
    h('p', { class: 'rp-muted', text: tp('repos.mandate_help') }),
    formEl || activeBody,
    historyEl,
  );
}

// Shown only while a service is published: nobody stays exposed without a way to stop it.
/**
 * @param {Ctx} ctx
 * @param {ProjectView} repo
 */
function renderServicesCard(ctx, repo) {
  const card = servicesCard(ctx.getRepoServices());
  if (!card) return null;
  if (card.unread) {
    return h('section', { class: 'rp-card rp-services-card' },
      h('div', { class: 'rp-card-head' }, h('h3', { text: tp('repos.services_title') })),
      h('p', { class: 'rp-muted', role: 'status', text: tp('repos.services_unread') }),
    );
  }
  const { items } = card;
  const rows = h('ul', { class: 'rp-bullets rp-services-list' }, ...items.map((svc) => {
    const exp = serviceExposureSummary(svc);
    const expPill = !exp.measured
      ? pill(tp('repos.services_not_measured'), 'muted')
      : exp.dangerous
        ? pill(tp('repos.services_exposure_gap', { summary: exp.summary }), 'bad')
        : pill(tp('repos.services_exposure_ok', { scope: exp.scope }), 'live');
    const audienceLabel = svc.audience_target
      ? `${svc.audience_kind}: ${svc.audience_target}`
      : svc.audience_kind;
    return h('li', { class: 'rp-service-row' },
      h('strong', { text: svc.public_name }), ' ',
      pill(audienceLabel, 'muted'), ' ',
      expPill, ' ',
      h('button', {
        type: 'button',
        class: 'btn',
        text: tp('repos.services_withdraw'),
        onclick: async () => {
          try {
            await api('POST', `/api/v3/ui/services/${svc.id}/publish`, { action: 'withdraw' });
            ctx.setFeedback(tp('repos.services_withdrawn_ok'), 'ok');
            await ctx.refreshDetail(repo.id);
            ctx.render();
          } catch (err) {
            ctx.setFeedback(err.message || String(err), 'bad');
            ctx.render();
          }
        },
      }),
      svc.description ? h('div', { class: 'rp-muted', text: svc.description }) : null,
    );
  }));

  return h('section', { class: 'rp-card rp-services-card' },
    h('div', { class: 'rp-card-head' },
      h('h3', { text: tp('repos.services_title') }),
      h('div', { class: 'rp-detail-actions' }, pill(String(items.length), 'muted')),
    ),
    rows,
  );
}

/**
 * Creates the mandate and services detail card renderers bound to the Projects controller.
 * @param {Ctx} ctx
 */
export function createRepositoriesGovernance(ctx) {
  return {
    renderMandateCard: (/** @type {Parameters<typeof renderMandateCard>[1]} */ repo) => renderMandateCard(ctx, repo),
    renderServicesCard: (/** @type {Parameters<typeof renderServicesCard>[1]} */ repo) => renderServicesCard(ctx, repo),
  };
}
