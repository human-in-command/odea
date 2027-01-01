
export type Apiv3UsageLineageStep = import('../../../tests/front/types/api.generated.js').Apiv3UsageLineageStep;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
export type UiUsageSessionItem = NonNullable<Reply<'GET /api/v3/ui/usage'>['sessions']>[number];
export type UsageSessionMinuteItem = import('./usage-explore-pure.ts').UsageSessionMinuteItem;
export type UsageSessionMinutesPayload = import('./usage-explore-pure.ts').UsageSessionMinutesPayload;

import { formatHourMinute, formatInteger, formatPercent, formatShortDayTime, formatUsage } from '../core/formats-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import { ago, h } from '../core/core.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { modelPill } from '../participants/model-pure.ts';
import { toolDisplayName } from '../core/tools.ts';
import { toolIcon } from '../machines/tool-icons.ts';
import {
  MEASURE_META,
  formatMeasureDisplay,
  formatPauseSeconds,
  measureFieldValue,
  originLabel,
  sessionPrimaryTitle,
  hasSessionDetail,
  lineageSharedCode,
  lineageStepRef,
} from './usage-explore-pure.ts';
import {
  EXPLORE_SESSIONS_PAGE_SIZE,
  paginateExploreSessions,
} from './usage-explore-view-pure.ts';
import { buildSessionQuotaModel, formatSessionQuotaShare } from './usage-quota-share-pure.ts';

export type SessionDetailCacheEntry = {
  status: 'idle' | 'loading' | 'loaded' | 'unavailable';
  data: UsageSessionMinutesPayload | null;
};

const MEASURE_ORDER = ([
  'calls', 'input', 'cache_write', 'cache_read', 'output', 'total_input',
] as readonly (Apiv3UsageMetric | 'total_input')[]);

function measureHeadInfo(m: Apiv3UsageMetric | 'total_input'): { label: string, tip: string } {
  if (m === 'total_input') {
    return {
      label: tr('usage_explore.total_input_label'),
      tip: tr('usage_explore.total_input_tip'),
    };
  }
  const meta = MEASURE_META[m];
  return { label: tr(meta.labelKey), tip: tr(meta.tipKey) };
}

function renderSessionModelBadge(s: UiUsageSessionItem): HTMLElement | null {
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

function renderLineageBlock(steps: Apiv3UsageLineageStep[]): HTMLElement | null {
  if (!Array.isArray(steps) || steps.length === 0) return null;
  const code = lineageSharedCode(steps);
  return h('div', { class: 'ue-lineage', dataset: { ueLineage: '1' } },
    h('h3', { class: 'ue-detail-title', text: [tr('usage_explore.lineage_title'), code ? `#${code}` : ''].filter(Boolean).join(' · ') }),
    h('ol', { class: 'ue-lineage-list' },
      steps.map((step) => {
        const who = (step.role || '').trim() || toolDisplayName(step.tool) || `#${step.session_id}`;
        const cause = step.handoff_cause ? tr(`usage_explore.lineage_cause_${step.handoff_cause}`) : '';
        const dur = step.handoff_duration_s != null ? formatPauseSeconds(step.handoff_duration_s) : '';
        const started = step.started_at ? formatShortDayTime(new Date(step.started_at)) : '';
        const metaParts = [
          lineageStepRef(step, steps),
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

function renderMinutesBlock(minutes: UsageSessionMinuteItem[]): HTMLElement | null {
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

/** Paid sessions without a share show unknown, never a guessed number. */
function renderSessionQuotaCell(s: UiUsageSessionItem): HTMLElement {
  const text = formatSessionQuotaShare(s.quota_share_pct, s.quota_error_margin_pct, s.billing_tier);
  const unknown = s.billing_tier !== 'free' && s.billing_tier !== 'local' && s.quota_share_pct == null;
  return h('div', { class: 'ue-mcell ue-mcell-quota', title: tr('usage_explore.quota_cell_tip') },
    h('span', { class: 'ue-mcell-lbl', text: tr('usage_explore.quota_cell_label') }),
    h('strong', { class: `ue-mcell-val${unknown ? ' is-unknown' : ''}`, text }));
}

function renderSessionQuotaEncart(s: UiUsageSessionItem): HTMLElement | null {
  const model = buildSessionQuotaModel(s.quota_share_pct, s.quota_error_margin_pct, s.billing_tier);
  if (!model) return null;
  return h('div', { class: 'ue-quota-encart', dataset: { ueQuotaEncart: '1' } },
    h('h3', { class: 'ue-detail-title', text: tr('usage.quota_detail_share') }),
    h('div', { class: 'ue-quota-encart-row' },
      h('strong', { class: 'ue-quota-encart-val', text: model.shareText }),
      model.marginExceedsShare ? h('span', { class: 'ue-origin-tag', text: tr('usage.quota_share_margin_high') }) : null),
    h('p', { class: 'ue-sub', text: model.note }));
}

/** Omit drawer unless data exists or is loading to avoid an empty block. */
function renderSessionDrawer(session: UiUsageSessionItem, entry: SessionDetailCacheEntry | undefined): HTMLElement | null {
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

function renderSessionRow(s: UiUsageSessionItem, activeMetric: Apiv3UsageMetric, isExpanded: boolean, detailEntry: SessionDetailCacheEntry | undefined, minuteFetchSupported: boolean, onToggleExpand: (sessionId: number) => void): HTMLElement {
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

export function renderSessionsPanel({
  sessions, omitted, metric, expandedIds, detailsById, minuteFetchSupported, visibleLimit, onShowMore, onToggleExpand,
}: {
  sessions: UiUsageSessionItem[] | null | undefined;
  omitted?: number;
  metric: Apiv3UsageMetric;
  expandedIds: Set<number>;
  detailsById: Map<number, SessionDetailCacheEntry>;
  minuteFetchSupported: boolean;
  visibleLimit?: number;
  onShowMore?: () => void;
  onToggleExpand: (sessionId: number) => void;
}): HTMLElement {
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
      ],
    omitted && omitted > 0 ? h('p', {
      class: 'ue-sub ue-sessions-omitted',
      dataset: { ueSessionsOmitted: String(omitted) },
      text: tn('usage_explore.sessions_omitted', omitted),
    }) : null);
}
