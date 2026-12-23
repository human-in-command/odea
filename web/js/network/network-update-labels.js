/*
 * Odea v2 — the user's interface, network-update-labels.js:
 * the label layer of the Network scene at each rebuild: one element per entity (session, human,
 * guest, teammate, thread), created, retexted, and removed when the entity leaves.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { appendAll, clear, h } from '../core/core.js';
import { guestTag, humLabel, threadTag } from './network-names.js';
import { humKey, sceneGraph, sessKey } from './network-facts.js';
import { humanPresenceLine } from '../participants/human-presence-pure.js';
import { markGraph } from '../activity/activity.js';
import { sessionTag } from './network-tags.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewHuman} UiHuman */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewGuest} UiGuest */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiUserPresence} UiUserPresence */
/**
 * A teammate of the scene: a person of the team, drawn as a human. Its name is `display_name`
 * (or `name`); `presence` is its live state.
 * @typedef {{ handle: string, name?: string, display_name?: string, presence?: UiUserPresence | null }} Teammate
 */

/**
 * Bring the label elements in line with the read; `M` is what `collectTeammates` returned.
 * @param {{ sessions: UiSession[], threadList: UiThread[], humans: UiHuman[], guests: UiGuest[] }} R
 * @param {{ teammates: Teammate[], teammatePeerNameByHandle: Map<string, string> }} M
 */
export function syncLabels(R, M) {
  const { sessions, threadList, humans, guests } = R;
  const { teammates, teammatePeerNameByHandle } = M;
  // Labels follow (one per entity, for hover): departed ones go. The text is realigned at
  // each refresh.
  if (sceneGraph().labelLayer) {
    /** @type {Set<string>} */
    const seenOnes = new Set();
    /**
     * @param {string} key
     * @param {string|null} text the label's text, or null to keep the text
     * @param {string} thread the classes of the label
     */
    const ensure = (key, text, thread) => {
      seenOnes.add(key);
      let el = sceneGraph().labels.get(key);
      if (!el) {
        // the transition softens hiding/showing on overlap (resolveTags, without
        // touching odea.css); the ellipsis cuts a title too long for the frame (max-width
        // set each frame by resolveTags according to real width).
        // h() returns any by design (core-dom.js): the label is a span
        el = /** @type {HTMLElement} */ (h('span', { class: `glabel ${thread} entree`,   // fade in (odea.css)
          style: 'transition: opacity .12s; overflow: hidden; text-overflow: ellipsis' }));
        sceneGraph().labelLayer.appendChild(el);
        sceneGraph().labels.set(key, el);
      }
      if (text !== null && el.textContent !== text) el.textContent = text;
    };
    // the label of a session carries its state (dot) and, if it measures context, its
    // percentage: what reads without hover, hence also with a finger. Rebuilt only if one of
    // the three changes.
    for (const s of sessions) {
      const key = sessKey(s);
      ensure(key, null, 'agent');
      // ensure() above has set this label
      const el = /** @type {HTMLElement} */ (sceneGraph().labels.get(key));
      if (s.session_id != null) el.dataset.s = String(s.session_id);
      sessionTag(el, s);
    }
    sceneGraph().sessionsEtiquetees = sessions;
    for (const x of humans) {
      const peerName = teammatePeerNameByHandle.get(x.handle);
      if (peerName) ensure(humKey(x), peerName, 'humain teammate');
      else ensure(humKey(x), humLabel(x), 'humain');
    }
    // "Jean · INVITÉ", amber (odea.css, `.glabel.humain.invite`)
    for (const x of guests) {
      ensure(humKey(x), null, 'humain invite');
      guestTag(sceneGraph().labels.get(humKey(x)), x);
    }
    for (const x of teammates) {
      const k = humKey(x);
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
    for (const t of threadList) {
      ensure('t:' + t.id, null, 'fil');
      // ensure() above has set this label
      threadTag(/** @type {HTMLElement} */ (sceneGraph().labels.get('t:' + t.id)), t);
    }
    for (const [key, el] of sceneGraph().labels) {
      if (!seenOnes.has(key)) { el.remove(); sceneGraph().labels.delete(key); }
    }
    sceneGraph().updating = true;
    try { markGraph(); } finally { sceneGraph().updating = false; }
  }
}
