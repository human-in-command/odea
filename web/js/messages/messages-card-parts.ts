
import { api, doSessionName, h, when } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { attachmentEl, icon as attachmentIcon, enlargeImage, lineEl, thumbnail } from '../attachments/attachments.ts';
import { attachmentPath, isExpandedFile, lineKind, messageFiles, readableSize, rendered as attachmentRendered,
  tokenPath } from '../attachments/attachments-pure.ts';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.ts';
import { optionConfidenceText, stakesKey } from './card-signals-pure.ts';
import { getMessageIndex, repliesForParent } from './message-index-pure.ts';
import { eachChosenOptionIndices } from './question-answers-pure.ts';
import { eachAnswerStateEl } from './question-answers.ts';
import { recordImages } from '../viewer/viewer.ts';

export type CardMessage = import('./messages-card.ts').CardMessage;
export type CarriedFile = ReturnType<typeof messageFiles>[number];
export type MarkdownEngine = ReturnType<typeof import('./messages-markdown.ts').createMarkdownEngine>;

function authorName(a: Parameters<typeof doSessionName>[0]) { return doSessionName(a); }

export function questionOptionTexts(m: CardMessage | null | undefined): string[] | null {
  if (!m || m.kind !== 'request') return null;
  const opts: unknown[] | null = (m.request && Array.isArray(m.request.options) && m.request.options.length)
    ? m.request.options
    : (Array.isArray(m.options) && m.options.length ? m.options : null);
  if (!opts) return null;
  return opts.map((o) => {
    if (typeof o === 'string') return o.trim();
    // Options can be plain strings or objects with label/text/title.
    const named = (o as { label?: string, text?: string, title?: string } | null);
    return String((named && (named.label || named.text || named.title)) || o).trim();
  });
}

export function matchReplyOptions(content: string | null | undefined, optTexts: string[] | null | undefined): { matched: Set<number>, pure: boolean } {
  const matched = new Set<number>();
  if (!content || !optTexts || !optTexts.length) return { matched, pure: false };
  const raw = String(content).trim();
  if (!raw) return { matched, pure: false };
  const parts = raw.split(/\s+—\s+|\n+/).map((s) => s.trim()).filter(Boolean);
  let allPartsMatched = parts.length > 0;
  for (const part of parts) {
    const idx = optTexts.findIndex((t) => t === part);
    if (idx >= 0) matched.add(idx);
    else allPartsMatched = false;
  }
  if (matched.size === 0) {
    for (let i = 0; i < optTexts.length; i++) {
      if (optTexts[i] && raw.includes(optTexts[i])) matched.add(i);
    }
  }
  return { matched, pure: allPartsMatched && matched.size > 0 };
}

function selectedOptionsForQuestion(m: CardMessage, byId: Map<number, CardMessage>): Set<number> {
  const fromEach = eachChosenOptionIndices(m.request?.answer_state);
  if (fromEach) return fromEach;
  const optTexts = questionOptionTexts(m);
  const chosen = new Set<number>();
  if (!optTexts || !byId) return chosen;
  const idx = getMessageIndex(byId);
  const candidates = idx ? repliesForParent(idx, m.id) : byId.values();
  for (const cand of candidates) {
    if (!cand || cand.reply_to !== m.id || cand.deleted_at || cand.hidden_at) continue;
    const { matched } = matchReplyOptions(cand.content, optTexts);
    for (const i of matched) chosen.add(i);
  }
  return chosen;
}

export function isPureChoiceReply(m: CardMessage, byId: Map<number, CardMessage>) {
  if (!m || m.kind !== 'message' || !m.reply_to || !byId) return false;
  const parent = byId.get(m.reply_to);
  const optTexts = questionOptionTexts(parent);
  if (!optTexts) return false;
  return matchReplyOptions(m.content, optTexts).pure;
}

export function pillDoc(m: CardMessage) {
  const title = m.viewed_doc_title || `#${m.viewed_doc}`;
  return h('a', { class: 'doc-ref', href: `/threads/${m.thread_id}/doc/d${m.viewed_doc}`,
    title: tp('msg.see_doc_n', { n: m.viewed_doc }) },
  h('span', { class: 'doc-ref-t' }, tp('msg.on_the_document'), h('strong', { text: tp('ev.quoted', { texte: title }) })),
  h('span', { class: 'doc-sign lire', text: tp('msg.to_read') }));
}

export function evidenceEl(e: import('../../../tests/front/types/api.generated.js').Apiv3MessageEvidence) {
  return h('div', { class: 'ev' },
    h('div', { class: 'ev-head',
      text: [tp('msg.measure'), e.host, e.ran_at ? when(e.ran_at) : null,
        e.exit_code !== null && e.exit_code !== undefined ? tp('msg.exit_code', { n: e.exit_code }) : null,
        e.truncated ? tp('msg.truncated') : null].filter(Boolean).join(' · ') }),
    h('pre', { text: '$ ' + e.command }),
    e.output ? h('pre', { class: 'out', text: e.output }) : null);
}

function imageRecord(m: CardMessage, f: CarriedFile) {
  // Viewer reads the French key `auteur` (viewer-register.ts).
  return { ...f, message_id: f.message_id || m.id, auteur: m.author, created_at: m.created_at };
}

export function messageFilesEl(m: CardMessage, files: CarriedFile[]) {
  const tid = m.thread_id;
  const expanded = files.filter((f) => isExpandedFile(m, f));
  const inline = files.filter((f) => !isExpandedFile(m, f));
  const images = inline.filter((f) => !f.archived && attachmentRendered(f) === 'image');
  const others = inline.filter((f) => f.archived || attachmentRendered(f) !== 'image');
  if (images.length) {
    recordImages(tid, images.map((f) => imageRecord(m, f)));
  }
  const grid = images.length
    ? h('div', { class: 'msg-files-grid', role: 'group', 'aria-label': tn('ev.n_files', images.length) },
      images.map((f) => {
        const img = h('img', { class: 'msg-file-thumb-img', alt: f.name, loading: 'lazy' });
        thumbnail(tid, f.id, 's').then((url) => { img.src = url; }).catch(() => {});
        const btn = h('button', {
          class: 'msg-file-thumb',
          type: 'button',
          title: `${f.name} · ${readableSize(f.size)}`,
          'aria-label': f.name,
        }, img);
        btn.addEventListener('click', (ev: Event) => {
          ev.stopPropagation();
          enlargeImage(tid, imageRecord(m, f));
        });
        return btn;
      }))
    : null;
  const rows = others.map((f) => lineEl([{ ...m, attachment: f }]));
  const large = expanded.map((f) => attachmentEl({ ...m, id: f.message_id || m.id, attachment: f }));
  return h('div', { class: 'msg-files' }, ...large, grid, ...rows);
}

export function carrierCapsuleEl(m: CardMessage) {
  const files = messageFiles(m);
  const f = files[0];
  const who = authorName(m.author);
  const tid = m.thread_id;
  const isImage = !!(f && !f.archived && attachmentRendered(f) === 'image');
  if (isImage) {
    recordImages(tid, [imageRecord(m, f)]);
  }
  let preview = null;
  if (isImage) {
    const img = h('img', { class: 'msg-capsule-thumb-img', alt: f.name, loading: 'lazy' });
    thumbnail(tid, f.id, 's').then((url) => { img.src = url; }).catch(() => {});
    preview = h('span', { class: 'msg-capsule-thumb' }, img);
  } else if (f) {
    preview = h('span', { class: 'msg-capsule-ic', 'aria-hidden': 'true' }, attachmentIcon(lineKind(f) === 'fichier' ? 'fichier' : lineKind(f), '14'));
  }
  const extraCount = files.length > 1 ? ` (+${files.length - 1})` : '';
  const openCapsule = async (ev: Event) => {
    ev.stopPropagation();
    if (!f || f.archived) return;
    if (isImage) {
      enlargeImage(tid, imageRecord(m, f));
    } else {
      try {
        const r = await api('GET', tokenPath(tid, f.id));
        if (r && r.token) {
          window.open(`${attachmentPath(tid, f.id)}?token=${encodeURIComponent(r.token)}`, '_blank', 'noopener');
        }
      } catch (e) {
        if (errorStatus(e) === 401) return;
      }
    }
  };
  const pill = h('button', {
    class: 'msg-sys-pill msg-capsule-btn',
    type: 'button',
    title: f ? `${f.name} · ${readableSize(f.size)}` : '',
    onclick: openCapsule,
  },
  preview,
  h('span', { class: 'msg-sys-x' },
    h('b', { class: 'msg-sys-who', text: who }),
    ' · ',
    h('span', { class: 'msg-capsule-name', text: (f ? f.name : '') + extraCount }),
    f && f.size ? h('span', { class: 'msg-capsule-size', text: ` · ${readableSize(f.size)}` }) : null),
  h('span', { class: 'msg-sys-t', text: when(m.created_at) }));
  return h('div', { class: 'msg-sys msg-file-capsule', dataset: { mid: m.id }, role: 'note' },
    h('span', { class: 'msg-sys-rang' }, pill));
}

export function requestOptionsEl(m: CardMessage, byId: Map<number, CardMessage>, refNodes: MarkdownEngine['refNodes']) {
  const optTexts = questionOptionTexts(m);
  if (!optTexts) return null;
  const reco = (m.request && typeof m.request.recommended === 'number')
    ? m.request.recommended
    : (typeof m.recommended === 'number' ? m.recommended : -1);
  const chosen = selectedOptionsForQuestion(m, byId);
  const answered = chosen.size > 0;
  return h('div', { class: 'msg-options-ro' + (answered ? ' answered' : ''), role: 'list' },
    optTexts.map((label, i) => {
      const isReco = reco === i;
      const isChosen = chosen.has(i);
      return h('div', { class: 'msg-opt-ro' + (isChosen ? ' chosen' : '') + (isReco ? ' reco' : ''), role: 'listitem' },
        h('span', { class: 'msg-opt-k', text: isChosen ? '✓' : String.fromCharCode(65 + i) }),
        h('span', { class: 'msg-opt-t' }, refNodes(label)),
        optionConfidenceEl(m, i),
        isReco ? h('span', { class: 'msg-opt-reco', text: tp('pt.recommended_badge') }) : null);
    }));
}

function optionConfidenceEl(m: { confidences?: number[]|null }, i: number) {
  const text = optionConfidenceText(m.confidences, i, currentAppLanguage());
  return text ? h('span', { class: 'msg-opt-conf', title: tp('card.confidence_tip'), text }) : null;
}

export function requestEachAnswersEl(m: CardMessage, refNodes: MarkdownEngine['refNodes']) {
  if (!m || m.kind !== 'request') return null;
  return eachAnswerStateEl(m.request?.answer_state, {
    variant: 'thread',
    optionTexts: questionOptionTexts(m),
    formatTime: when,
    renderOptionText: refNodes,
  });
}

export function stakesEl(m: { stakes?: string|null }) {
  const key = stakesKey(m.stakes);
  return key ? h('div', { class: 'msg-stakes' }, tp('card.stakes_label'), ' ', tp(key)) : null;
}

