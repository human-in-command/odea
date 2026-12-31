import { createOutbox } from '../../../web/js/threads/thread-outbox-pure.ts';
import { createSendGestures, givenBack } from '../../../web/js/threads/thread-send-gestures-pure.ts';
import { memoryStorage, simulatedServer } from '../gesture-story.mjs';

export function sendStory({ typed = '', tracked = true } = {}) {
  const drafts = new Map();
  let shown = true;
  const storage = memoryStorage();
  let outbox = createOutbox(() => storage);
  let sends = 0;
  const reopen = () => {
    bubbles.splice(0);
    shown = true;
    field.status = '';
    const texts = outbox.reclaim(7);
    field.value = texts.reduceRight((rest, text) => givenBack(text, rest), drafts.get(7) ?? '');
    drafts.set(7, field.value);
    if (texts.length) field.status = 'unconfirmed';
  };
  const server = simulatedServer();
  const field = { value: typed, status: '' };
  const bubbles = [];

  const read = () => (shown ? field.value : drafts.get(7) ?? '');

  function press({ typed: pressed = read(), content = field.value.trim(), keepDraft = false, tooLong = null, replyTo = null } = {}) {
    let bubble = null;
    const id = `send-${++sends}`;
    const gesture = createSendGestures({
      post: async (out, onRefusal) => {
        try {
          return await server.answer({ body: out.content });
        } catch (refused) {
          if (refused.body.length) onRefusal(out.content, 'too long');
          return false;
        }
      },
      postDirect: (out) => server.answer({ body: out.content }).catch(() => false),
      shown: () => bubbles.includes(bubble),
      field: read,
      show: (effect) => {
        if (effect.type === 'refused') field.status = effect.text;
        if (effect.type === 'hold') outbox.hold(7, id, effect.content);
        if (effect.type === 'stranded') outbox.stranded(id);
        if (effect.type === 'release') outbox.release(7, id);
        if (effect.type === 'show_local') { bubble = { content: effect.out.content, state: 'sending' }; bubbles.push(bubble); }
        if (effect.type === 'write_field') {
          drafts.set(7, effect.text);
          if (shown) field.value = effect.text;
        }
        if (effect.type === 'say_not_sent' && shown) field.status = 'not sent';
        if (effect.type === 'confirm') bubble.state = 'sent';
        if (effect.type === 'mark_failed') bubble.state = 'failed';
        if (effect.type === 'show_retrying') bubble.state = 'sending';
        if (effect.type === 'drop_local' && bubbles.includes(bubble)) bubbles.splice(bubbles.indexOf(bubble), 1);
      },
    });
    const done = gesture({ type: 'send_pressed', content, forTarget: '', replyTo, tooLong, tracked, typed: pressed, field: read(), keepDraft, keepPosition: false });
    return {
      done,
      retry: () => gesture({ type: 'retry_pressed' }),
      resume: () => gesture({ type: 'resume_pressed', content, field: read() }),
    };
  }

  return {
    server, field, press,
    type: (text) => { field.value = text; drafts.set(7, text); },
    rebuild: reopen,
    reload: () => { outbox = createOutbox(() => storage); reopen(); },
    leave: () => { bubbles.splice(0); shown = false; },
    draft: () => drafts.get(7) ?? '',
    bubbles: () => bubbles.map((b) => [b.content, b.state]),
    sent: () => server.take().map((call) => call.body),
  };
}
