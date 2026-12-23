// @ts-check
/*
 * Odea v2 — usage-explore-sessions.js:
 * Renders Notable sessions (Point 8: role and thread first, measures with unknown=`null`
 * and partiality kept explicit, expandable lineage history & minute-by-minute detail
 * shown ONLY when populated — never rendering an empty block for unserved fields).
 * Native ES module, no build tool; zero innerHTML.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageLineageStep} Apiv3UsageLineageStep */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {NonNullable<Reply<'GET /api/v3/ui/usage'>['sessions']>[number]} UiUsageSessionItem */
/** @typedef {import('./usage-explore-pure.js').UsageSessionMinuteItem} UsageSessionMinuteItem */
/** @typedef {import('./usage-explore-pure.js').UsageSessionMinutesPayload} UsageSessionMinutesPayload */

import { formatHourMinute, formatInteger, formatPercent, formatShortDayTime, formatUsage } from '../core/formats-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { ago, h } from '../core/core.js';
import { unreadSentence } from '../core/unread-pure.js';
import { modelPill } from '../participants/model-pure.js';
import { toolDisplayName } from '../core/tools.js';
import { toolIcon } from '../machines/tool-icons.js';
import {
  MEASURE_META,
  formatMeasureDisplay,
  measureFieldValue,
  originLabel,
  sessionPrimaryTitle,
  hasSessionDetail,
} from './usage-explore-pure.js';
import {
  EXPLORE_SESSIONS_PAGE_SIZE,
  paginateExploreSessions,
} from './usage-explore-view-pure.js';
import { buildSessionQuotaModel, formatSessionQuotaShare } from './usage-quota-share-pure.js';

/**
 * @typedef {object} SessionDetailCacheEntry
 * @property {'idle' | 'loading' | 'loaded' | 'unavailable'} status
 * @property {UsageSessionMinutesPayload | null} data
 */

const MEASURE_ORDER = /** @type {readonly (Apiv3UsageMetric | 'total_input')[]} */ ([
  'calls', 'input', 'cache_write', 'cache_read', 'output', 'total_input',
]);

/** @param {Apiv3UsageMetric | 'total_input'} m @returns {{ label: string, tip: string }} */
function measureHeadInfo(m) {
  if (m === 'total_input') {
    return {
      label: tr('usage_explore.total_input_label'),
      tip: tr('usage_explore.total_input_tip'),
    };
  }
  const meta = MEASURE_META[m];
  return { label: tr(meta.labelKey), tip: tr(meta.tipKey) };
}

/** @param {UiUsageSessionItem} s @returns {HTMLElement | null} */
function renderSessionModelBadge(s) {
  const pill = modelPill(s.model, s.reasoning ? { level: s.reasoning, source: 'metric' } : null, s.level);
  if (!pill) return null;
  if (pill.niveau) {
    return h('span', {
      class: 'tag modele ppl-niveau',
      text: pill.niveau.label,
      title: pill.titre,
      'aria-label': pill.titre,
    });
  }
  return h('span', { class: 'tag modele', title: pill.titre },
    pill.modele, pill.effort ? h('span', { class: 'eff', text: ` · ${pill.effort}` }) : null);
}

/** @param {number | null | undefined} sec @returns {string} */
function formatPauseSeconds(sec) {
  if (sec == null || !(sec > 0)) return '';
  if (sec < 60) return tp('usage_explore.step_s', { n: Math.round(sec) });
  if (sec < 3600) return tp('usage_explore.step_m', { n: Math.round(sec / 60) });
  return tp('usage_explore.step_h', { n: Math.round(sec / 3600) });
}

/** @param {Apiv3UsageLineageStep[]} steps @returns {HTMLElement | null} */
function renderLineageBlock(steps) {
  if (!Array.isArray(steps) || steps.length === 0) return null;
  return h('div', { class: 'ue-lineage', dataset: { ueLineage: '1' } },
    h('h3', { class: 'ue-detail-title', text: tr('usage_explore.lineage_title') }),
    h('ol', { class: 'ue-lineage-list' },
      steps.map((step) => {
        const who = (step.role || '').trim() || toolDisplayName(step.tool) || `#${step.session_id}`;
        const cause = step.handoff_cause ? tr(`usage_explore.lineage_cause_${step.handoff_cause}`) : '';
        const dur = step.handoff_duration_s != null ? formatPauseSeconds(step.handoff_duration_s) : '';
        const started = step.started_at ? formatShortDayTime(new Date(step.started_at)) : '';
        const metaParts = [
          step.code ? `#${step.code}` : `#${step.session_id}`,
          toolDisplayName(step.tool),
          step.billing_tier ? originLabel(step.billing_tier) : '',
          step.account_label || '',
          started,
        ].filter(Boolean);

        return h('li', { class: 'ue-lineage-step' },
          h('div', { class: 'ue-lineage-main' },
            h('strong', { text: who }),
            h('span', { class: 'ue-sub', text: metaParts.join(' · ') })),
          (cause || dur) ? h('span', { class: 'ue-lineage-handoff', text: [cause, dur].filter(Boolean).join(' · ') }) : null);
      })));
}

/** @param {UsageSessionMinuteItem[]} minutes @returns {HTMLElement | null} */
function renderMinutesBlock(minutes) {
  if (!Array.isArray(minutes) || minutes.length === 0) return null;
  return h('div', { class: 'ue-minutes', dataset: { ueMinutes: '1' } },
    h('h3', { class: 'ue-detail-title', text: tr('usage_explore.minutes_title') }),
    h('div', { class: 'ue-min-table' },
      h('div', { class: 'ue-min-head', role: 'row' },
        h('span', { text: tr('usage_explore.minutes_col_time') }),
        h('span', { class: 'ta-r', text: tr(MEASURE_META.calls.labelKey), title: tr(MEASURE_META.calls.tipKey) }),
        h('span', { class: 'ta-r', text: tr(MEASURE_META.input.labelKey), title: tr(MEASURE_META.input.tipKey) }),
        h('span', { class: 'ta-r', text: tr(MEASURE_META.cache_write.labelKey), title: tr(MEASURE_META.cache_write.tipKey) }),
        h('span', { class: 'ta-r', text: tr(MEASURE_META.cache_read.labelKey), title: tr(MEASURE_META.cache_read.tipKey) }),
        h('span', { class: 'ta-r', text: tr(MEASURE_META.output.labelKey), title: tr(MEASURE_META.output.tipKey) }),
        h('span', { class: 'ta-r', text: tr('usage_explore.minutes_col_hit') }),
        h('span', { text: tr('usage_explore.minutes_col_events') })),
      minutes.map((m) => {
        const callsD = formatMeasureDisplay(m.measures.calls, m.measures.calls_partial, 'calls');
        const inD = formatMeasureDisplay(m.measures.input, m.measures.input_partial, 'input');
        const cwD = formatMeasureDisplay(m.measures.cache_write, m.measures.cache_write_partial, 'cache_write');
        const crD = formatMeasureDisplay(m.measures.cache_read, m.measures.cache_read_partial, 'cache_read');
        const outD = formatMeasureDisplay(m.measures.output, m.measures.output_partial, 'output');
        const hitTxt = m.hit_rate_pct != null ? formatPercent(m.hit_rate_pct, 1) : '—';
        const pauseTxt = m.pause_seconds ? tp('usage_explore.minutes_pause', { dur: formatPauseSeconds(m.pause_seconds) }) : '';
        const evKinds = Array.isArray(m.events) ? m.events.map((ev) => ev.event_kind).filter(Boolean) : [];
        const notes = [pauseTxt, ...evKinds].filter(Boolean).join(' · ');

        return h('div', { class: 'ue-min-row', role: 'row' },
          h('span', { class: 'ue-num', text: formatHourMinute(new Date(m.minute)) }),
          h('span', { class: `ue-num ta-r${callsD.unknown ? ' is-unknown' : ''}`, text: callsD.text }),
          h('span', { class: `ue-num ta-r${inD.unknown ? ' is-unknown' : ''}`, text: inD.text }),
          h('span', { class: `ue-num ta-r${cwD.unknown ? ' is-unknown' : ''}`, text: cwD.text }),
          h('span', { class: `ue-num ta-r${crD.unknown ? ' is-unknown' : ''}`, text: crD.text }),
          h('span', { class: `ue-num ta-r${outD.unknown ? ' is-unknown' : ''}`, text: outD.text }),
          h('span', { class: 'ue-num ta-r', text: hitTxt }),
          h('span', { class: 'ue-sub', text: notes || '—' }));
      })));
}

/**
 * Renders the session quota cell (7th measure cell): estimated share with its margin.
 * Free and local sessions show their outside-quota text; a paid session without a share
 * shows the unknown state, never a guessed number.
 * @param {UiUsageSessionItem} s
 * @returns {HTMLElement}
 */
function renderSessionQuotaCell(s) {
  const text = formatSessionQuotaShare(s.quota_share_pct, s.quota_error_margin_pct, s.billing_tier);
  const unknown = s.billing_tier !== 'free' && s.billing_tier !== 'local' && s.quota_share_pct == null;
  return h('div', { class: 'ue-mcell ue-mcell-quota', title: tr('usage_explore.quota_cell_tip') },
    h('span', { class: 'ue-mcell-lbl', text: tr('usage_explore.quota_cell_label') }),
    h('strong', { class: `ue-mcell-val${unknown ? ' is-unknown' : ''}`, text }));
}

/**
 * Renders the session quota attribution block of the detail drawer, only for a paid
 * session with a known share (see buildSessionQuotaModel).
 * @param {UiUsageSessionItem} s
 * @returns {HTMLElement | null}
 */
function renderSessionQuotaEncart(s) {
  const model = buildSessionQuotaModel(s.quota_share_pct, s.quota_error_margin_pct, s.billing_tier);
  if (!model) return null;
  return h('div', { class: 'ue-quota-encart', dataset: { ueQuotaEncart: '1' } },
    h('h3', { class: 'ue-detail-title', text: tr('usage.quota_detail_share') }),
    h('div', { class: 'ue-quota-encart-row' },
      h('strong', { class: 'ue-quota-encart-val', text: model.shareText }),
      model.marginExceedsShare ? h('span', { class: 'ue-origin-tag', text: tr('usage.quota_share_margin_high') }) : null),
    h('p', { class: 'ue-sub', text: model.note }));
}

/**
 * Renders the expandable detail drawer ONLY when populated data exists (quota attribution,
 * lineage or minute detail) or while actively fetching minute detail. Never leaves an empty block.
 * @param {UiUsageSessionItem} session
 * @param {SessionDetailCacheEntry | undefined} entry
 * @returns {HTMLElement | null}
 */
function renderSessionDrawer(session, entry) {
  const lineageSteps = (entry && entry.data && Array.isArray(entry.data.lineage) && entry.data.lineage.length > 0)
    ? entry.data.lineage
    : (Array.isArray(session.lineage) ? session.lineage : []);
  const minutes = (entry && entry.data && Array.isArray(entry.data.minutes)) ? entry.data.minutes : [];

  const quotaNode = renderSessionQuotaEncart(session);
  const lineageNode = renderLineageBlock(lineageSteps);
  const minutesNode = renderMinutesBlock(minutes);
  const loadingNode = (!minutesNode && entry && entry.status === 'loading')
    ? h('p', { class: 'ue-sub ue-detail-loading', text: tr('usage_explore.minutes_loading') })
    : null;
  const unread = unreadSentence(entry?.data?.unread);
  const unreadNode = unread ? h('div', { class: 'error-line', role: 'status', text: unread }) : null;

  if (!quotaNode && !lineageNode && !minutesNode && !loadingNode && !unreadNode) return null;

  return h('div', { class: 'ue-sess-drawer' },
    session.thread_id ? h('div', { class: 'ue-drawer-thread' },
      h('a', {
        class: 'ue-thread-link',
        href: `/threads/${session.thread_id}`,
        text: session.thread_subject
          ? `#${session.thread_id} ${session.thread_subject}`
          : tp('usage_explore.session_thread_link', { id: session.thread_id }),
      })) : null,
    unreadNode,
    quotaNode,
    lineageNode,
    minutesNode || loadingNode);
}

/**
 * Renders one Notable session row (Point 8).
 * @param {UiUsageSessionItem} s
 * @param {Apiv3UsageMetric} activeMetric
 * @param {boolean} isExpanded
 * @param {SessionDetailCacheEntry | undefined} detailEntry
 * @param {boolean} minuteFetchSupported
 * @param {(sessionId: number) => void} onToggleExpand
 * @returns {HTMLElement}
 */
function renderSessionRow(s, activeMetric, isExpanded, detailEntry, minuteFetchSupported, onToggleExpand) {
  const title = sessionPrimaryTitle(s);
  const hasLineage = Array.isArray(s.lineage) && s.lineage.length > 0;
  const hasLoadedDetail = hasSessionDetail(detailEntry?.data);
  const hasQuotaEncart = buildSessionQuotaModel(s.quota_share_pct, s.quota_error_margin_pct, s.billing_tier) !== null;
  const canExpand = hasLineage || hasLoadedDetail || hasQuotaEncart
    || (minuteFetchSupported && (!detailEntry || detailEntry.status !== 'unavailable'));

  const originCls = s.billing_tier ? `is-${s.billing_tier}` : 'is-unknown';
  const ctxUsed = s.context_nature !== 'cumulative' && s.context_used != null && s.context_used > 0
    ? tp('usage_explore.session_ctx', { used: formatUsage(s.context_used) })
    : '';
  const metaParts = [
    s.code ? `#${s.code}` : `#${s.id}`,
    toolDisplayName(s.tool),
    s.account_label || '',
    s.repository || '',
    s.machine || '',
    ctxUsed,
  ].filter(Boolean);

  const threadNode = s.thread_id ? h('a', {
    class: 'ue-thread-link',
    href: `/threads/${s.thread_id}`,
    text: s.thread_subject ? `#${s.thread_id} ${s.thread_subject}` : tp('usage_explore.session_thread_link', { id: s.thread_id }),
  }) : h('span', { class: 'ue-sub', text: tr('usage_explore.session_no_thread') });

  const pillNode = renderSessionModelBadge(s);
  const drawer = isExpanded ? renderSessionDrawer(s, detailEntry) : null;

  return h('article', {
    class: `ue-sess-card${s.open ? ' is-open' : ' is-ended'}${isExpanded && drawer ? ' is-expanded' : ''}`,
    dataset: { sessionId: String(s.id) },
  },
  h('div', { class: 'ue-sess-main' },
    h('div', { class: 'ue-sess-who' },
      h('div', { class: 'ue-sess-title-row' },
        toolIcon(s.tool),
        h('a', { class: 'ue-sess-name', href: `/sessions#s${s.id}`, text: title }),
        s.billing_tier ? h('span', { class: `ue-origin-tag ${originCls}`, text: originLabel(s.billing_tier) }) : null,
        pillNode),
      h('div', { class: 'ue-sess-thread-row' }, threadNode),
      h('div', { class: 'ue-sess-meta', text: metaParts.join(' · ') })),
    h('div', { class: 'ue-sess-measures' },
      MEASURE_ORDER.map((m) => {
        const info = measureHeadInfo(m);
        const f = measureFieldValue(s.measures, m);
        const disp = formatMeasureDisplay(f.value, f.partial, m);
        const isCurrent = m === activeMetric;
        return h('div', { class: `ue-mcell${isCurrent ? ' is-active' : ''}`, title: info.tip },
          h('span', { class: 'ue-mcell-lbl', text: info.label }),
          h('strong', { class: `ue-mcell-val${disp.unknown ? ' is-unknown' : ''}`, text: disp.text }));
      }),
      renderSessionQuotaCell(s)),
    h('div', { class: 'ue-sess-tail' },
      h('span', {
        class: s.open ? 'ue-state-open' : 'ue-state-ended',
        title: s.ended_at || null,
        text: s.open ? tr('usage_explore.session_open') : tp('usage_explore.session_ended', { ago: ago(s.ended_at) }),
      }),
      canExpand ? h('button', {
        type: 'button',
        class: `ue-expand-btn${isExpanded && drawer ? ' is-on' : ''}`,
        'aria-expanded': isExpanded && drawer ? 'true' : 'false',
        onclick: () => onToggleExpand(s.id),
        text: tr(isExpanded && drawer ? 'usage_explore.session_collapse' : 'usage_explore.session_expand'),
      }) : null)),
  drawer);
}

/**
 * Renders Notable sessions panel (Point 8) with bounded client-side pagination while
 * preserving the full-list total count and `sum(sessions) == compare.total` invariant.
 * @param {object} opts
 * @param {UiUsageSessionItem[] | null | undefined} opts.sessions
 * @param {Apiv3UsageMetric} opts.metric
 * @param {Set<number>} opts.expandedIds
 * @param {Map<number, SessionDetailCacheEntry>} opts.detailsById
 * @param {boolean} opts.minuteFetchSupported
 * @param {number} [opts.visibleLimit]
 * @param {() => void} [opts.onShowMore]
 * @param {(sessionId: number) => void} opts.onToggleExpand
 * @returns {HTMLElement}
 */
export function renderSessionsPanel({
  sessions, metric, expandedIds, detailsById, minuteFetchSupported, visibleLimit, onShowMore, onToggleExpand,
}) {
  const page = paginateExploreSessions(sessions, visibleLimit);
  const nextStep = Math.min(EXPLORE_SESSIONS_PAGE_SIZE, page.remaining);

  return h('section', { class: 'panel ue-sessions', dataset: { ueSection: 'sessions' } },
    h('div', { class: 'ue-sec-head' },
      h('div', { class: 'ue-sec-title' },
        h('h2', { text: tr('usage_explore.sessions_title') }),
        h('span', { class: 'ue-sub', dataset: { ueSessionsTotal: String(page.total) }, text: tn('usage_explore.sessions_count', page.total) }),
        page.hasMore ? h('span', {
          class: 'ue-sub',
          dataset: { ueSessionsShown: String(page.shown) },
          text: tp('usage_explore.sessions_shown_of', { shown: page.shown, total: page.total }),
        }) : null),
      h('span', { class: 'ue-sub', text: tr('usage_explore.estimate_note') })),
    page.total === 0
      ? h('p', { class: 'ue-empty', text: tr('usage_explore.empty_data') })
      : [
        h('div', { class: 'ue-sess-list' },
          page.items.map((s) => renderSessionRow(
            s, metric, expandedIds.has(s.id), detailsById.get(s.id), minuteFetchSupported, onToggleExpand,
          ))),
        page.hasMore && onShowMore ? h('div', { class: 'ue-sessions-more' },
          h('button', {
            type: 'button',
            class: 'ue-show-more-btn',
            dataset: { ueShowMoreSessions: '1' },
            onclick: onShowMore,
            text: tn('usage_explore.sessions_show_more', page.remaining, { step: nextStep }),
          })) : null,
      ]);
}
