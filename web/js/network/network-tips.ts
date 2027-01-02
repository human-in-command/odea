
import { $, ago, agoView, appendAll, clear, doSessionName, h, sessionAddress, sessionState, statePill, textPresence, toolLabel } from '../core/core.ts';
import { armedWakeup, livelinessState, sessionFactsText } from './network-pure.ts';
import { clockIcon } from '../wakeups/wakeups-display.ts';
import { periodLabel, threadLiveliness } from './network-view-state.ts';
import { fmtNum } from './network-palette.ts';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { humLabel } from './network-names.ts';
import { humanDrawnThreads, recentMin, relayedText, sessionDrawnThreads } from './network-facts.ts';
import { humanLastMessageText, humanPresenceLine } from '../participants/human-presence-pure.ts';
import { noticeText, tn, tp } from '../i18n/i18n-pure.ts';
import { sessionAnswerLine } from '../sessions/session-answer-pure.ts';
import { measureState } from '../sessions/sessions-pure.ts';
import { liveContextMetrics } from '../sessions/warm-hibernate-pure.ts';
import { cumulativeContextDetail } from './network-texts-pure.ts';
import { teamLabel, who } from '../threads/share-pure.ts';
import { wakeupTip } from '../wakeups/wakeups-display-pure.ts';
import { shownCrewName, shownSeatName } from './network-structure-layer-pure.ts';
import { structureIcon, structureLayerActive } from './network-structure-sign.ts';

import type { UiOverviewThread, UiOverviewThreadHuman } from '../../../tests/front/types/api.generated.js';
import type { NodeSession, SceneLink, SceneNode } from '../../../tests/front/types/network-scene.ts';

type OverviewThread = UiOverviewThread;
type ThreadHuman = UiOverviewThreadHuman & { guest?: boolean };

const graph = sharedGraph as unknown as {
  find: (number: number | null | undefined, code: string) => { s: NodeSession; node?: SceneNode } | undefined;
  nodes: Map<string, SceneNode>;
};

function showTip(kids: unknown[]) {
  const tip = $('#gtip') as HTMLElement;
  tip.hidden = false;
  clear(tip);
  appendAll(tip, kids);
}

export function hideTip() {
  const tip = $('#gtip');
  if (tip) (tip as HTMLElement).hidden = true;
}

export function placeTip(cx: number, cy: number) {
  const wrap = $('#graph-wrap') as HTMLElement;
  const tip = $('#gtip') as HTMLElement;
  const r = wrap.getBoundingClientRect();
  let x = cx - r.left + 16, y = cy - r.top + 16;
  const tw = tip.offsetWidth || 220, th = tip.offsetHeight || 80;
  if (x + tw > r.width - 8) x = cx - r.left - tw - 14;
  if (y + th > r.height - 8) y = cy - r.top - th - 14;
  tip.style.left = `${Math.max(6, x)}px`;
  tip.style.top = `${Math.max(6, y)}px`;
}

export function showTipNode(n: SceneNode, inFinger = false) {
  if (n.fil) {
    const t = n.fil;
    const shares = (t.sessions || []).map((p) => {
      const v = graph.find(p.session_id, p.code);
      return h('span', {
        text: `${v ? doSessionName(v.s) : p.code} — ${tn('net.n_msgs', p.messages)}` });
    });
    const V = threadLiveliness(t);
    const state = livelinessState(V);
    const LABEL: Record<string, string> = { actif: tp('net.th_active'), pause: tp('ss.paused'), eteint: tp('net.th_idle') };
    const structure = shownCrewName(t, structureLayerActive());
    return showTip([
      h('div', { class: 'tt-name', text: t.subject }),
      armedWakeup(t) ? h('div', { class: 'tt-wakeup' }, clockIcon(), wakeupTip(armedWakeup(t))) : null,
      structure ? h('div', { class: 'tt-structure' }, structureIcon(), h('span', { text: tp('net.tip_structure', { name: structure }) })) : null,
      h('div', { class: 'tt-ident',
        text: t.sharing ? tp('net.tip_team_thread', { eq: teamLabel(t.sharing) })
          + (t.sharing.visibility === 'participants' ? tp('net.tip_1to1_liaisons') : '') + ` · #${t.id}`
          : tp('net.tip_personal_thread', { id: t.id }) }),
      h('div', { class: 'tt-state' },
        h('span', { class: 'st ' + (state === 'actif' ? 'frais' : state === 'pause' ? 'tiede' : 'froid'),
                    text: LABEL[state] + (t.state !== 'open' ? tp('net.th_closed_part') : '') }),
        tp('net.liveliness_part', { pct: Math.round(V * 100) }),
        ` · ${tp('net.msgs_total', { n: fmtNum(t.messages_total) })} · ${tp('net.tip_last_ago', { ago: ago(t.last_activity_at) })}`),
      shares.length ? h('div', { class: 'tt-sess' }, shares) : null,
      (t.humans || []).length ? h('div', { class: 'tt-sess' },
        (t.humans || []).map((x: ThreadHuman) => h('span', {
          text: `${x.name} · ${x.guest ? tp('net.guest') : tp('net.human_one')} — ${tn('net.n_msgs', x.messages)}` }))) : null,
      (t.external || []).length ? h('div', { class: 'tt-sess' },
        (t.external || []).map((x) => h('span', {
          text: `${who(x)} · ${tp('net.external')} — ${tn('net.n_msgs', x.messages)}` }))) : null,
      h('div', { class: 'tt-facts',
        text: tp('net.msgs_on_period', { msgs: tn('net.n_msgs', t.messages), periode: periodLabel() })
          + (t.recent ? ` (${tp('net.n_in_min', { n: t.recent, min: recentMin() })})` : '')
          + tp('net.tip_click_dblclick') }),
    ]);
  }
  if (n.humain && n.invite) {
    const x = n.humain;
    const t = (graph.nodes.get('t:' + x.thread_id) || {}).fil;
    return showTip([
      h('div', { class: 'tt-name', text: `${x.display_name || humLabel(x)} · ${tp('net.guest')}` }),
      h('div', { class: 'tt-state', text: tp('net.tip_guest_state')
        + (x.active ? '' : tp('net.tip_guest_closed')) }),
      h('div', { class: 'tt-ident', text: t ? tp('net.tip_thread_subj', { id: x.thread_id, sujet: t.subject }) : tp('net.tip_thread_id', { id: x.thread_id }) }),
      h('div', { class: 'tt-facts', text: tp('net.msgs_on_period', { msgs: tn('net.n_msgs', x.messages || 0), periode: periodLabel() }) }),
    ]);
  }
  if (n.humain && n.teammate) {
    const x = n.humain;
    const teamNames = (n.teams || []).map((t) => teamLabel({ team: t })).filter(Boolean).join(', ');
    const presLine = humanPresenceLine(n.presence);
    const lastMsgText = humanLastMessageText(n.last_message_at, n.last_message_since_s, { includeEmpty: true });
    return showTip([
      h('div', { class: 'tt-name', text: x.display_name || humLabel(x) }),
      h('div', { class: 'tt-ident', text: tp('net.teammate_tip', { name: x.display_name || x.name }) }),
      teamNames ? h('div', { class: 'tt-state', text: teamNames }) : null,
      presLine ? h('div', { class: `tt-state tt-presence tt-presence-${presLine.etat}`, text: presLine.texte }) : null,
      lastMsgText ? h('div', { class: 'tt-facts', text: lastMsgText }) : null,
    ]);
  }
  if (n.humain) {
    const x = n.humain;
    const threads = humanDrawnThreads(x);
    return showTip([
      h('div', { class: 'tt-name', text: humLabel(x) }),
      h('div', { class: 'tt-ident', text: tp('net.tip_human_ident', { handle: x.handle, machine: x.machine }) }),
      h('div', { class: 'tt-state', text: tp('net.tip_human_state') }),
      h('div', { class: 'tt-facts',
        text: `${tp('net.msgs_on_period', { msgs: tn('net.n_msgs', x.messages || 0), periode: periodLabel() })} · ${tn('net.n_threads', threads)}` }),
    ]);
  }
  const s = n.sess as NodeSession;
  if (s.agrege) {
    return showTip([
      h('div', { class: 'tt-name', text: tn('net.tip_agg_title', s.agrege.n) }),
      h('div', { class: 'tt-ident', text: s.repo ? tp('net.tip_repo', { repo: s.repo }) : tp('ss.no_repo') }),
      h('div', { class: 'tt-state', text: tp('net.tip_agg_state') }),
      h('div', { class: 'tt-facts',
        text: `${tp('net.msgs_on_period', { msgs: tn('net.n_msgs', s.messages), periode: periodLabel() })} · ${tn('net.tip_drawn_threads', sessionDrawnThreads(s))}`
          + tp('net.tip_click_sessions') }),
    ]);
  }
  // Desktop sessions show an open card on hover; only touch needs the tooltip.
  if (!inFinger) { hideTip(); return; }
  showTip([h('div', { class: 'tt-name', text: doSessionName(s) }), ...detailsSession(s)]);
}

export function detailsSession(s: NodeSession) {
  const view = agoView(s);
  const state = sessionState(s);
  const cm = liveContextMetrics(s);
  const isCumulative = measureState(cm) === 'cumul';
  const seat = shownSeatName(s, structureLayerActive());
  return [
    h('div', { class: 'tt-ident', text: formatAgentAddress(s, { shortModel: false }) || [sessionAddress(s), toolLabel(s)].filter(Boolean).join(' · ') }),
    seat ? h('div', { class: 'tt-structure' }, structureIcon(), h('span', { text: seat })) : null,
    (s.liaisons || []).length ? h('div', { class: 'tt-ident',
      text: tp('net.liaison_prefix', { eq: (s.liaisons || []).map((t) => teamLabel({ team: t })).join(', ') }) }) : null,
    h('div', { class: 'tt-state' }, statePill(state),
      textPresence(s) ? ` · ${textPresence(s)}` : '',
      view && s.state !== 'ended' ? ` · ${view}` : ''),
    isCumulative ? h('div', { class: 'tt-cumul', text: cumulativeContextDetail(cm), title: tp('net.ctx_cumul_tip') }) : null,
    // One state and its reason when a session cannot answer (#895).
    sessionAnswerLine(s.answer) ? h('div', { class: 'tt-ident', text: sessionAnswerLine(s.answer) }) : null,
    s.waiting ? h('div', { class: 'tt-waiting', text: s.waiting }) : null,
    s.warning_code ? h('div', { class: 'tt-warn', text: noticeText(s.warning_code) }) : null,
    s.handed_off ? h('div', { class: 'tt-ident', text: relayedText(s) }) : null,
    h('div', { class: 'tt-facts', text: sessionFactsText(s, periodLabel(), recentMin(), sessionDrawnThreads(s)) }),
  ];
}

export function showTipLink(l: SceneLink) {
  const A = l.source;
  const who = A.sess ? doSessionName(A.sess)
    : A.humain ? humLabel(A.humain) : String(A.id);
  showTip([
    h('div', { class: 'tt-name', text: tp('net.tip_link_spoke', { qui: who, id: l.__tid }) }),
    h('div', { class: 'tt-ident',
      text: l.membre ? tp('net.tip_link_member', { periode: periodLabel() })
        : tp('net.msgs_on_period', { msgs: tn('net.n_msgs', l.msgs || 0), periode: periodLabel() })
          + (l.recents ? ` (${tp('net.n_in_min', { n: l.recents, min: recentMin() })})` : '')
          + tp('net.tip_link_membership') }),
    h('div', { class: 'tt-facts', text: tp('net.tip_click_thread') }),
  ]);
}
