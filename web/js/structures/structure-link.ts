import { appendAll, clear, h } from '../core/core-dom.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { linkable, readerRows } from './structure-link-pure.ts';
import type { LinkCard, OpenThread } from './structure-link-pure.ts';
import { writtenAt } from './structure-lists-pure.ts';
import { head } from './structure-panel.ts';
import { source } from './structure-source.ts';

export interface LinkPlace {
  panel: HTMLElement;
  crew: { id: number; name: string };
  key: string;
  name: string;
  repaint(): void;
  close(): void;
  linked(): Promise<void>;
}

interface Draft {
  at: string;
  threads: OpenThread[] | null;
  typed: string;
  card: LinkCard | null;
  messages: number;
  note: string;
  sending: boolean;
}

let draft: Draft | null = null;

const placeOf = (place: LinkPlace): string => `${place.crew.id}:${place.key}`;
const heldBy = (place: LinkPlace): Draft | null => (draft?.at === placeOf(place) ? draft : null);

const refusal = (error: unknown): string =>
  tp(flawOf(error).code === 'already_taken' ? 'structures.link_taken' : 'structures.problem_failed');

async function unfold(place: LinkPlace): Promise<void> {
  const opened: Draft = { at: placeOf(place), threads: null, typed: '', card: null, messages: 0, note: '', sending: false };
  draft = opened;
  place.repaint();
  try {
    opened.threads = await source.openThreads();
  } catch (error) {
    opened.note = refusal(error);
  }
  if (draft === opened) place.repaint();
}

async function pick(place: LinkPlace, held: Draft, thread: OpenThread): Promise<void> {
  held.note = '';
  try {
    held.card = await source.linkCard(place.crew.id, place.key, thread.id);
    held.messages = thread.messages_count;
  } catch (error) {
    held.note = refusal(error);
  }
  if (draft === held) place.repaint();
}

async function send(place: LinkPlace, held: Draft, card: LinkCard): Promise<void> {
  if (held.sending) return;
  held.sending = true;
  held.note = '';
  place.repaint();
  try {
    await source.linkThread(place.crew.id, place.key, card);
    draft = null;
    await place.linked();
    return;
  } catch (error) {
    held.note = refusal(error);
    if (flawOf(error).code) {
      try {
        held.card = await source.linkCard(place.crew.id, place.key, card.thread_id);
        held.note = tp('structures.link_changed');
      } catch (second) {
        held.note = refusal(second);
        held.card = null;
      }
    }
  }
  held.sending = false;
  if (draft === held) place.repaint();
}

function found(place: LinkPlace, held: Draft): HTMLElement {
  const list = h('ul', { class: 'st-list' }) as HTMLElement;
  const fill = (): void => {
    clear(list);
    appendAll(list, linkable(held.threads || [], held.typed).map((thread) => h('li', {},
      h('button', { type: 'button', class: 'st-card', dataset: { thread: thread.id }, onclick: () => void pick(place, held, thread) },
        h('strong', { text: thread.subject }),
        h('p', { class: 'st-meta', text: `#${thread.id} · ${tn('structures.link_messages', thread.messages_count)} · ${writtenAt(thread.last_activity_at, new Date())}` })))));
  };
  const search = h('input', {
    type: 'search', class: 'st-entry st-grow', value: held.typed, placeholder: tp('structures.link_search'), 'aria-label': tp('structures.link_search'),
    oninput: () => {
      held.typed = search.value;
      fill();
    },
  }) as HTMLInputElement;
  fill();
  return h('div', { class: 'st-field' }, search, held.threads ? list : null) as HTMLElement;
}

function linkEntry(place: LinkPlace): HTMLElement {
  const held = heldBy(place);
  return h('div', { class: 'st-field st-link' },
    h('b', { text: tp('structures.link_in_crew', { crew: place.crew.name }) }),
    h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'link-thread' }, 'aria-expanded': String(!!held),
      text: tp('structures.link_thread'), onclick: () => {
        if (!held) return void unfold(place);
        draft = null;
        place.repaint();
      },
    }),
    held ? found(place, held) : null,
    held?.note ? h('p', { class: 'st-note', role: 'status', text: held.note }) : null,
    held ? h('hr') : null) as HTMLElement;
}

function paintLinkCard(place: LinkPlace): boolean {
  const held = heldBy(place);
  const card = held?.card;
  if (!held || !card) return false;
  const rows = readerRows(card);
  const replaced = card.replaced_thread;
  clear(place.panel);
  appendAll(place.panel, [
    head(tp('structures.link_thread'), () => {
      draft = null;
      place.close();
    }),
    h('div', { class: 'st-field' },
      h('strong', { text: card.subject }),
      h('p', { class: 'st-meta', text: `${tn('structures.link_messages', held.messages)} · ${tp('structures.link_becomes', { thread: place.name, crew: place.crew.name })}` })),
    h('div', { class: 'st-field' },
      h('b', { text: tp('structures.link_readers', { count: rows.length }) }),
      h('ul', { class: 'st-answers' }, rows.map((row) => h('li', {}, h('span', { text: row.name }), h('b', { text: row.role })))),
      h('p', { class: 'st-brief-full', text: tp('structures.link_past') })),
    card.access === 'free' ? h('p', { text: tp('structures.link_closes_free') }) : null,
    card.lost_invitations ? h('p', { text: tn('structures.link_lost', card.lost_invitations) }) : null,
    replaced ? h('p', { text: tp(replaced.closes ? 'structures.link_replaced_closes' : 'structures.link_replaced_stays', { thread: replaced.subject }) }) : null,
    h('div', { class: 'st-link-acts' },
      h('button', { type: 'button', class: 'btn small primary', dataset: { act: 'link-confirm' }, disabled: held.sending, text: tp('structures.link_confirm'), onclick: () => void send(place, held, card) }),
      h('button', {
        type: 'button', class: 'btn small', dataset: { act: 'link-back' }, text: tp('structures.link_back'), onclick: () => {
          held.card = null;
          held.note = '';
          place.repaint();
        },
      })),
    held.note ? h('p', { class: 'st-note', role: 'status', text: held.note }) : null,
  ]);
  return true;
}

export function paintLinkable(place: LinkPlace | null, paintForm: () => void): void {
  if (place && paintLinkCard(place)) return;
  paintForm();
  if (!place) return;
  const [title, ...rest] = [...place.panel.children];
  clear(place.panel);
  appendAll(place.panel, [title, linkEntry(place), ...rest]);
}
