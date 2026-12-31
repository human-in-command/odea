import { createSendGestures } from '../../../web/js/threads/thread-send-gestures-pure.ts';
import { simulatedServer } from '../gesture-story.mjs';

export function sendStory({ typed = '', tracked = true } = {}) {
  const server = simulatedServer();
  const field = { value: typed, status: '' };
  const bubbles = [];

  function press({ content = field.value.trim(), keepDraft = false, tooLong = null, replyTo = null } = {}) {
    let bubble = null;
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
      show: (effect) => {
        if (effect.type === 'refused') field.status = effect.text;
        if (effect.type === 'show_local') { bubble = { content: effect.out.content, state: 'sending' }; bubbles.push(bubble); }
        if (effect.type === 'write_field') field.value = effect.text;
        if (effect.type === 'confirm') bubble.state = 'sent';
        if (effect.type === 'mark_failed') bubble.state = 'failed';
        if (effect.type === 'show_retrying') bubble.state = 'sending';
        if (effect.type === 'drop_local' && bubbles.includes(bubble)) bubbles.splice(bubbles.indexOf(bubble), 1);
      },
    });
    const done = gesture({ type: 'send_pressed', content, forTarget: '', replyTo, tooLong, tracked, keepDraft, keepPosition: false });
    return {
      done,
      retry: () => gesture({ type: 'retry_pressed' }),
      resume: () => gesture({ type: 'resume_pressed', content, typed: field.value }),
    };
  }

  return {
    server, field, press,
    type: (text) => { field.value = text; },
    leaveScreen: () => { bubbles.splice(0); },
    bubbles: () => bubbles.map((b) => [b.content, b.state]),
    sent: () => server.take().map((call) => call.body),
  };
}
