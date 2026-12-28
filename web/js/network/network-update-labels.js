
import { appendAll, clear, h } from '../core/core.js';
import { guestTag, humLabel, threadTag } from './network-names.js';
import { humKey, sceneGraph, sessKey } from './network-facts.js';
import { humanPresenceLine } from '../participants/human-presence-pure.js';
import { markGraph } from '../activity/activity.ts';
import { rendered } from './network-renders.js';
import { sessionTag } from './network-tags.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewHuman} UiHuman */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewGuest} UiGuest */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiUserPresence} UiUserPresence */
/** @typedef {{ handle: string, name?: string, display_name?: string, presence?: UiUserPresence | null }} Teammate */

/**
 * @param {{ sessions: UiSession[], threadList: UiThread[], humans: UiHuman[], guests: UiGuest[] }} R
 * @param {{ teammates: Teammate[], teammatePeerNameByHandle: Map<string, string> }} M
 */
export function syncLabels(R, M) {
  const { sessions, threadList, humans, guests } = R;
  const { teammates, teammatePeerNameByHandle } = M;
  if (sceneGraph().labelLayer) {
    /** @type {Set<string>} */
    const seenOnes = new Set();
    const circuit = !!rendered().circuit;
    /**
     * @param {string} key
     * @param {string|null} text
     * @param {string} thread
     */
    const ensure = (key, text, thread) => {
      seenOnes.add(key);
      let el = sceneGraph().labels.get(key);
      if (!el) {
        // Transition and ellipsis live inline because resolveTags sets maxWidth per frame.
        const created = /** @type {HTMLElement} */ (h('span', { class: circuit ? `glabel ${thread}` : `glabel ${thread} entree`,
          style: 'transition: opacity .12s; overflow: hidden; text-overflow: ellipsis' }));
        if (!circuit) created.addEventListener('animationend', () => created.classList.remove('entree'), { once: true });
        sceneGraph().labelLayer.appendChild(created);
        sceneGraph().labels.set(key, created);
        el = created;
      } else if (circuit && el.classList.contains('entree')) {
        el.classList.remove('entree');
      }
      if (text !== null && el.textContent !== text) {
        delete el.dataset.tmSig;
        el.textContent = text;
      }
    };
    for (const s of sessions) {
      const key = sessKey(s);
      ensure(key, null, 'agent');
      const el = /** @type {HTMLElement} */ (sceneGraph().labels.get(key));
      if (s.session_id != null) el.dataset.s = String(s.session_id);
      sessionTag(el, s);
    }
    sceneGraph().sessionsEtiquetees = sessions;
    const teammateKeys = new Set();
    for (const x of teammates) {
      const k = humKey(x);
      teammateKeys.add(k);
      ensure(k, null, 'humain teammate');
      const el = sceneGraph().labels.get(k);
      const presLine = humanPresenceLine(x.presence);
      const subText = presLine ? presLine.texte : '';
      const tagSig = `${x.display_name || x.name}|${subText}`;
      if (el && el.dataset.tmSig !== tagSig) {
        el.dataset.tmSig = tagSig;
        appendAll(clear(el), [
          h('span', { class: 'gl-tm-name', text: x.display_name || x.name }),
          subText ? h('span', { class: 'gl-tm-sub', text: subText }) : null,
        ]);
      }
    }
    for (const x of humans) {
      if (teammateKeys.has(humKey(x))) continue;
      const peerName = teammatePeerNameByHandle.get(x.handle);
      if (peerName) ensure(humKey(x), peerName, 'humain teammate');
      else ensure(humKey(x), humLabel(x), 'humain');
    }
    for (const x of guests) {
      ensure(humKey(x), null, 'humain invite');
      guestTag(sceneGraph().labels.get(humKey(x)), x);
    }
    for (const t of threadList) {
      ensure('t:' + t.id, null, 'fil');
      threadTag(/** @type {HTMLElement} */ (sceneGraph().labels.get('t:' + t.id)), t);
    }
    for (const [key, el] of sceneGraph().labels) {
      if (!seenOnes.has(key)) { el.remove(); sceneGraph().labels.delete(key); }
    }
    sceneGraph().updating = true;
    try { markGraph(); } finally { sceneGraph().updating = false; }
  }
}
