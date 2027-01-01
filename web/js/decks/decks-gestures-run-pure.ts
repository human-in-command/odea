import { applyGesture, type GestureEffect, type GestureEvent, type GestureState, type Refusal } from './decks-gestures-pure.ts';
import { documentFeedbackPath } from './decks-review-pure.ts';
import { onVersion, sendPath } from './decks-version-pure.ts';
import type { Anchor } from './decks-anchors-pure.ts';
import { listPath } from '../documents/documents-paths-pure.ts';

export type ViewEffect = Extract<GestureEffect, { type: 'ask_file_anyway' | 'redraw' | 'show_refusal' | 'close' | 'notice' | 'draw_menu' | 'mark_listed' | 'refresh_next' | 'read_deck' }>;

export type GesturePorts = {
  post?: (path: string, body: object) => Promise<any>,
  remark?: (block: number | null, anchor: Anchor | null, text: string) => Promise<unknown>,
  drafts?: { read(id: number): string, readDocument(): string, clear(id: number): void, clearDocument(): void },
  show?: (effect: ViewEffect) => void,
  alive?: () => boolean,
  settled?: (event: GestureEvent, effects: GestureEffect[]) => void,
  choiceNames?: () => Pick<Extract<GestureEvent, { type: 'choice_refused' }>, 'nameIt' | 'words'>,
};

export type GestureRun = { state: object, tid?: number, docId?: number, ports: GesturePorts };

export function createGestures({ state, tid, docId, ports }: GestureRun): (event: GestureEvent) => Promise<void> {
  const run = async (event: GestureEvent): Promise<void> => {
    const effects = applyGesture(state, event);
    ports.settled?.(event, effects);
    for (const effect of effects) await perform(effect);
  };

  async function outcome(request: () => Promise<unknown>, confirmed: (reply: any) => GestureEvent, refused: (refusal: Refusal) => GestureEvent) {
    let next: GestureEvent;
    try {
      next = confirmed(await request());
    } catch (e) {
      next = refused(e as Refusal);
    }
    await run(next);
  }

  const sendRefused = (refusal: Refusal): GestureEvent => ({ type: 'send_refused', refusal });

  async function perform(effect: GestureEffect): Promise<void> {
    const drafts = ports.drafts!;
    switch (effect.type) {
      case 'post_panel_remark':
        return outcome(() => ports.remark!(effect.block, effect.anchor, effect.text), () => ({ type: 'panel_remark_confirmed', drafts }), sendRefused);
      case 'post_document_remark':
        return outcome(() => ports.remark!(null, null, effect.text), () => ({ type: 'document_remark_confirmed', drafts }), sendRefused);
      case 'post_feedback':
        return outcome(() => ports.post!(sendPath(documentFeedbackPath(tid!, docId!), effect.round, effect.told), { action: 'send' }),
          (reply) => ({ type: 'feedback_confirmed', reply }), sendRefused);
      case 'post_list':
        return outcome(() => ports.post!(onVersion(listPath(effect.action), effect.round), { ids: [docId!] }),
          (reply) => ({ type: 'list_confirmed', newer: !!reply?.newer?.length }),
          (refusal) => ({ type: 'list_refused', refusal }));
      case 'post_status': {
        const path = onVersion(`/api/v3/ui/threads/${tid}/blocks/${effect.block}/status`, effect.round);
        return outcome(() => ports.post!(path, { status: effect.status, version: effect.version }),
          (reply) => ({ type: 'choice_confirmed', block: effect.block, status: effect.status, updated: (reply?.block as GestureState['blocks'][number]) ?? null }),
          (refusal) => ({ type: 'choice_refused', block: effect.block, refusal, ...ports.choiceNames!() }));
      }
      case 'post_note':
        await ports.remark!(effect.block, effect.anchor, effect.text);
        return run({ type: 'note_confirmed', block: effect.block, text: effect.text, draft: drafts.read(effect.block) });
      case 'clear_panel_draft':
        return drafts.clear(effect.block);
      case 'clear_document_draft':
        return drafts.clearDocument();
      default:
        if (ports.alive?.() ?? true) ports.show!(effect);
    }
  }

  return run;
}

export type DraftStore = { read(id: number): string, keep(id: number, text: string): void, readDocument(id: number): string, keepDocument(id: number, text: string): void };

export function draftPorts(brs: DraftStore, docId: number): NonNullable<GesturePorts['drafts']> {
  return {
    read: (id) => brs.read(id),
    readDocument: () => brs.readDocument(docId),
    clear: (id) => brs.keep(id, ''),
    clearDocument: () => brs.keepDocument(docId, ''),
  };
}

export function noteRemark({ state, docId, brs, remark }: { state: object, docId: number, brs: DraftStore, remark: NonNullable<GesturePorts['remark']> }, block: number, text: string, anchor: Anchor | null): Promise<void> {
  return createGestures({ state, docId, ports: { remark, drafts: draftPorts(brs, docId) } })({ type: 'remark_noted', block, text, anchor });
}
