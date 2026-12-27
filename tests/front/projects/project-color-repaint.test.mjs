import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  applyProjectColor,
  COLOR_KEY_ATTR,
  paintProjectColor,
  setProjectPalette,
} from '../../../web/js/projects/project-catalog.js';

class FakeDot {
  constructor(key) {
    this.key = key;
    this.props = new Map();
    this.style = { setProperty: (name, value) => this.props.set(name, String(value)) };
  }
  getAttribute(name) { return name === COLOR_KEY_ATTR ? this.key : null; }
  getProperty(name) { return this.props.get(name); }
}

let dots = [];

function installDom() {
  globalThis.document = {
    querySelectorAll: (selector) => (selector.includes(COLOR_KEY_ATTR) ? dots : []),
  };
}

test('a color change repaints the dots of that project only, without a reload', () => {
  installDom();
  setProjectPalette({ colorOf: (slot, hex) => hex || `slot-${slot}`, slotCount: 20, slotColor: (i) => `s${i}` });
  const odea = new FakeDot('odea');
  const other = new FakeDot('other');
  dots = [odea, other];
  paintProjectColor(odea, 'before');
  paintProjectColor(other, 'untouched');

  applyProjectColor('odea', 4, null);

  assert.equal(odea.getProperty('--proj-color'), 'slot-4');
  assert.equal(other.getProperty('--proj-color'), 'untouched');
  dots = [];
});
