
import { clear, h } from '../core/core.ts';
import { renderMermaid } from '../messages/messages.ts';
import { imageFrame, fileCard, videoReader, audioReader, download } from '../attachments/attachments.ts';
import { classifyDeckAttachment, fileOf } from './decks-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckAttachment = import('./decks-blocks-pure.ts').DeckAttachment;
export type Attachment = import('../attachments/attachments-pure.ts').Attachment;
export type ContentKind = import('./decks-attachments-pure.ts').ContentKind;
export type ContentContext = Pick<import('./decks-screen-shared.ts').DeckDeps, 'tid' | 'renderedText' | 'mediaViewer'>;
export type Shown = {
  ctx: ContentContext;
  b: DeckBlock;
  p: DeckAttachment;
  attachment: Attachment;
  size: 'm' | 'l';
  write: ContentContext['renderedText'];
};

const num = (b: DeckBlock) => h('span', { class: 'trv-num', text: `#${b.id}` });

function header({ ctx, b, p, attachment }: Shown, badge: string) {
  const size = !p.size ? '' : p.size < 1024 ? `${p.size} B` : p.size < 1048576 ? `${(p.size / 1024).toFixed(1)} KB` : `${(p.size / 1048576).toFixed(1)} MB`;
  return h('div', { class: 'trv-att-head' }, num(b),
    h('span', { class: 'trv-att-name', text: p.name || 'File' }),
    h('span', { class: 'trv-att-badge', text: badge }),
    size ? h('span', { class: 'trv-att-size', text: size }) : null,
    h('button', { class: 'trv-att-dl', type: 'button', title: p.name || 'Download', text: '↓',
      onclick: (ev: Event) => { ev.stopPropagation(); download(ctx.tid, attachment, h('div')); } }));
}

function image({ ctx, b, attachment, size }: Shown) {
  return h('div', { class: 'trv-img' },
    imageFrame(ctx.tid, attachment, { size, viewer: () => ctx.mediaViewer(b) }), num(b));
}

function readInCard(s: Shown, kind: 'markdown' | 'html' | 'text') {
  const { ctx, b, p, write } = s;
  const bodyBox = h('div', { class: 'trv-att-body faint', text: '…' });
  fetch(`/api/v3/threads/${ctx.tid}/attachments/${p.id}`, { credentials: 'same-origin', headers: { 'X-Odea-Interface': '1' } })
    .then((r) => (r.ok ? r.text() : Promise.reject(new Error(String(r.status)))))
    .then((txt) => {
      bodyBox.classList.remove('faint');
      if (kind === 'markdown') {
        clear(bodyBox).appendChild(write(b.id, txt, 'msg-body trv-md'));
        renderMermaid();
      } else if (kind === 'html') {
        const iframe = h('iframe', { class: 'trv-html-frame', sandbox: 'allow-scripts', referrerpolicy: 'no-referrer',
          title: p.name || 'HTML preview' });
        iframe.srcdoc = txt;
        clear(bodyBox).appendChild(iframe);
      } else {
        const code = h('code', { text: txt.length > 60000 ? `${txt.slice(0, 60000)}\n…` : txt });
        clear(bodyBox).appendChild(h('pre', { class: 'trv-code-att' }, code));
      }
    })
    .catch(() => { bodyBox.textContent = p.name || 'Unable to load attachment'; });
  return h('div', { class: `trv-att-card trv-att-${kind}` },
    header(s, kind === 'html' ? 'HTML' : kind === 'markdown' ? 'Markdown' : 'Text'), bodyBox);
}

function file(s: Shown) {
  const { ctx, b, attachment } = s;
  // Keep fallback card header when file has no inline preview.
  const sheet = () => h('div', { class: 'trv-att-card' }, header(s, tp('pieces.badge_file')));
  return h('div', { class: 'trv-file' }, fileCard(ctx.tid, attachment, { sheet, num: b.id, caption: b.caption || undefined }));
}

const RENDERERS: Record<ContentKind, (s: Shown) => HTMLElement> = {
  image,
  video: (s) => h('div', { class: 'trv-att-card trv-att-video' }, header(s, 'Video'), videoReader(s.ctx.tid, s.attachment)),
  audio: (s) => h('div', { class: 'trv-att-card trv-att-audio' }, header(s, 'Audio'), audioReader(s.ctx.tid, s.attachment)),
  markdown: (s) => readInCard(s, 'markdown'),
  html: (s) => readInCard(s, 'html'),
  text: (s) => readInCard(s, 'text'),
  file,
  deleted: ({ b }) => h('div', { class: 'trv-img' }, h('div', { class: 'trv-sheet-card faint', text: tp('te.file_deleted') }), num(b)),
};

export function createDeckContent({ tid, renderedText, mediaViewer }: ContentContext): { content: (b: DeckBlock, size: 'm' | 'l', write?: ContentContext['renderedText']) => HTMLElement } {
  const ctx = { tid, renderedText, mediaViewer };
  const content = (b: DeckBlock, size: 'm' | 'l', write = renderedText) => {
    const p = ((b.attachment || {}) as DeckAttachment);
    const attachment = (fileOf(p) as Attachment);
    return RENDERERS[b.attachment ? classifyDeckAttachment(p) : 'deleted']({ ctx, b, p, attachment, size, write });
  };
  return { content };
}
