export type Outgoing = { content: string, forTarget: string, replyTo: number | null };

export type SendEvent =
  | ({ type: 'send_pressed', tooLong: string | null, tracked: boolean, typed: string, field: string, keepDraft: boolean, keepPosition: boolean } & Outgoing)
  | { type: 'send_returned', response: unknown, shown: boolean, refused: boolean, content: string, field: string }
  | { type: 'direct_returned', response: unknown, keepDraft: boolean, typed: string, field: string }
  | { type: 'length_refused', content: string, refusal: string, field: string }
  | { type: 'retry_pressed' }
  | { type: 'resume_pressed', content: string, field: string };

export type SendEffect =
  | { type: 'refused', text: string }
  | { type: 'post_direct', out: Outgoing, keepDraft: boolean, typed: string }
  | { type: 'show_local', out: Outgoing }
  | { type: 'write_field', text: string }
  | { type: 'follow', keepPosition: boolean }
  | { type: 'post', out: Outgoing }
  | { type: 'confirm', response: unknown }
  | { type: 'mark_failed' }
  | { type: 'say_not_sent' }
  | { type: 'hold', content: string }
  | { type: 'stranded' }
  | { type: 'release' }
  | { type: 'drop_local' }
  | { type: 'show_retrying' }
  | { type: 'focus_field' };

function emptied(field: string, typed: string): SendEffect[] {
  return field.trim() === typed.trim() ? [{ type: 'write_field', text: '' }] : [];
}

export function givenBack(content: string, field: string): string {
  const rest = field.trim();
  return rest ? `${content}\n\n${rest}` : content;
}

const putBack = (content: string, field: string): SendEffect => ({ type: 'write_field', text: givenBack(content, field) });

function pressed(event: Extract<SendEvent, { type: 'send_pressed' }>): SendEffect[] {
  if (event.tooLong !== null) return [{ type: 'refused', text: event.tooLong }];
  const out = { content: event.content, forTarget: event.forTarget, replyTo: event.replyTo };
  if (!event.tracked) return [{ type: 'post_direct', out, keepDraft: event.keepDraft, typed: event.typed }];
  // Empty the field only after the local message is shown, so a failure never loses both (#2108).
  const cleared = event.keepDraft ? [] : emptied(event.field, event.typed);
  return [{ type: 'show_local', out }, { type: 'hold', content: out.content }, ...cleared, { type: 'follow', keepPosition: event.keepPosition }, { type: 'post', out }];
}

export function sendStep(event: SendEvent, out: Outgoing | null): SendEffect[] {
  switch (event.type) {
    case 'send_pressed':
      return pressed(event);
    case 'send_returned':
      if (event.response) return [{ type: 'release' }, { type: 'confirm', response: event.response }];
      if (event.shown) return [{ type: 'stranded' }, { type: 'mark_failed' }];
      return event.refused ? [] : [putBack(event.content, event.field), { type: 'release' }, { type: 'say_not_sent' }];
    case 'direct_returned':
      return event.response && !event.keepDraft ? emptied(event.field, event.typed) : [];
    case 'length_refused':
      return [putBack(event.content, event.field), { type: 'release' }, { type: 'drop_local' }, { type: 'refused', text: event.refusal }];
    case 'retry_pressed':
      return out ? [{ type: 'show_retrying' }, { type: 'hold', content: out.content }, { type: 'post', out }] : [];
    case 'resume_pressed':
      return [putBack(event.content, event.field), { type: 'release' }, { type: 'drop_local' }, { type: 'focus_field' }];
  }
}

export type SendPorts = {
  post: (out: Outgoing, onRefusal: (content: string, refusal: string) => void) => Promise<unknown>,
  postDirect: (out: Outgoing) => Promise<unknown>,
  shown: () => boolean,
  field: () => string,
  show: (effect: Exclude<SendEffect, { type: 'post' | 'post_direct' }>) => void,
};

export function createSendGestures(ports: SendPorts): (event: SendEvent) => Promise<boolean> {
  let out: Outgoing | null = null;

  const run = async (event: SendEvent): Promise<boolean> => {
    let sent = false;
    for (const effect of sendStep(event, out)) {
      if (effect.type === 'post') {
        out = effect.out;
        let refused = false;
        const response = await ports.post(effect.out, (content, refusal) => {
          refused = true;
          void run({ type: 'length_refused', content, refusal, field: ports.field() });
        });
        await run({ type: 'send_returned', response, shown: ports.shown(), refused, content: effect.out.content, field: ports.field() });
        sent = !!response;
      } else if (effect.type === 'post_direct') {
        const response = await ports.postDirect(effect.out);
        await run({ type: 'direct_returned', response, keepDraft: effect.keepDraft, typed: effect.typed, field: ports.field() });
        sent = !!response;
      } else {
        ports.show(effect);
      }
    }
    return sent;
  };

  return run;
}
