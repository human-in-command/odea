export type Outgoing = { content: string, forTarget: string, replyTo: number | null };

export type SendEvent =
  | ({ type: 'send_pressed', tooLong: string | null, tracked: boolean, keepDraft: boolean, keepPosition: boolean } & Outgoing)
  | { type: 'send_returned', response: unknown, shown: boolean }
  | { type: 'direct_returned', response: unknown, keepDraft: boolean }
  | { type: 'length_refused', content: string, refusal: string }
  | { type: 'retry_pressed' }
  | { type: 'resume_pressed', content: string, typed: string };

export type SendEffect =
  | { type: 'refused', text: string }
  | { type: 'post_direct', out: Outgoing, keepDraft: boolean }
  | { type: 'show_local', out: Outgoing }
  | { type: 'write_field', text: string }
  | { type: 'follow', keepPosition: boolean }
  | { type: 'post', out: Outgoing }
  | { type: 'confirm', response: unknown }
  | { type: 'mark_failed' }
  | { type: 'drop_local' }
  | { type: 'show_retrying' }
  | { type: 'focus_field' };

function pressed(event: Extract<SendEvent, { type: 'send_pressed' }>): SendEffect[] {
  if (event.tooLong !== null) return [{ type: 'refused', text: event.tooLong }];
  const out = { content: event.content, forTarget: event.forTarget, replyTo: event.replyTo };
  if (!event.tracked) return [{ type: 'post_direct', out, keepDraft: event.keepDraft }];
  // Empty the field only after the local message is shown, so a failure never loses both (#2108).
  const emptied: SendEffect[] = event.keepDraft ? [] : [{ type: 'write_field', text: '' }];
  return [{ type: 'show_local', out }, ...emptied, { type: 'follow', keepPosition: event.keepPosition }, { type: 'post', out }];
}

export function sendStep(event: SendEvent, out: Outgoing | null): SendEffect[] {
  switch (event.type) {
    case 'send_pressed':
      return pressed(event);
    case 'send_returned':
      if (event.response) return [{ type: 'confirm', response: event.response }];
      return event.shown ? [{ type: 'mark_failed' }] : [];
    case 'direct_returned':
      return event.response && !event.keepDraft ? [{ type: 'write_field', text: '' }] : [];
    case 'length_refused':
      return [{ type: 'write_field', text: event.content }, { type: 'drop_local' }, { type: 'refused', text: event.refusal }];
    case 'retry_pressed':
      return out ? [{ type: 'show_retrying' }, { type: 'post', out }] : [];
    case 'resume_pressed': {
      const rest = event.typed.trim();
      return [{ type: 'write_field', text: rest ? `${event.content}\n\n${rest}` : event.content },
        { type: 'drop_local' }, { type: 'focus_field' }];
    }
  }
}

export type SendPorts = {
  post: (out: Outgoing, onRefusal: (content: string, refusal: string) => void) => Promise<unknown>,
  postDirect: (out: Outgoing) => Promise<unknown>,
  shown: () => boolean,
  show: (effect: Exclude<SendEffect, { type: 'post' | 'post_direct' }>) => void,
};

export function createSendGestures(ports: SendPorts): (event: SendEvent) => Promise<boolean> {
  let out: Outgoing | null = null;

  const run = async (event: SendEvent): Promise<boolean> => {
    let sent = false;
    for (const effect of sendStep(event, out)) {
      if (effect.type === 'post') {
        out = effect.out;
        const response = await ports.post(effect.out, (content, refusal) => { void run({ type: 'length_refused', content, refusal }); });
        await run({ type: 'send_returned', response, shown: ports.shown() });
        sent = !!response;
      } else if (effect.type === 'post_direct') {
        const response = await ports.postDirect(effect.out);
        await run({ type: 'direct_returned', response, keepDraft: effect.keepDraft });
        sent = !!response;
      } else {
        ports.show(effect);
      }
    }
    return sent;
  };

  return run;
}
