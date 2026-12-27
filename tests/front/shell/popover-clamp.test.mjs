import assert from 'node:assert/strict';
import test from 'node:test';

import {
  DEFAULT_VIEWPORT_MARGIN,
  clampPopoverTransform,
  clampPopoverX,
  shouldClampPopover,
} from '../../../web/js/shell/popover-clamp-pure.js';

test('clampPopoverX keeps popover within viewport with 8px margin', () => {
  assert.equal(DEFAULT_VIEWPORT_MARGIN, 8);
  assert.equal(clampPopoverX({ left: 100, right: 400, viewportWidth: 1024 }), 0);
  assert.equal(clampPopoverX({ left: 8, right: 308, viewportWidth: 1024 }), 0);
  assert.equal(clampPopoverX({ left: 716, right: 1016, viewportWidth: 1024 }), 0);
});

test('clampPopoverX shifts right when left edge overflows viewport', () => {
  assert.equal(clampPopoverX({ left: -240, right: 60, viewportWidth: 720 }), 248);
  assert.equal(clampPopoverX({ left: 0, right: 300, viewportWidth: 720 }), 8);
  assert.equal(clampPopoverX({ left: -12.5, right: 287.5, viewportWidth: 720 }), 20.5);
});

test('clampPopoverX shifts left when right edge overflows viewport', () => {
  assert.equal(clampPopoverX({ left: 500, right: 800, viewportWidth: 720 }), -88);
  assert.equal(clampPopoverX({ left: 420, right: 720, viewportWidth: 720 }), -8);
});

test('clampPopoverX aligns left edge to margin on very narrow viewports', () => {
  assert.equal(clampPopoverX({ left: -120, right: 180, viewportWidth: 260 }), 128);
  assert.equal(clampPopoverX({ left: 50, right: 350, viewportWidth: 260 }), -42);
  assert.equal(clampPopoverX({ left: -20, right: 280, viewportWidth: 12 }), 20);
});

test('clampPopoverX handles invalid or degenerate inputs without shifting', () => {
  assert.equal(clampPopoverX({ left: 0, right: 100, viewportWidth: 0 }), 0);
  assert.equal(clampPopoverX({ left: Number.NaN, right: 100, viewportWidth: 500 }), 0);
  assert.equal(clampPopoverX({ left: 100, right: 50, viewportWidth: 500 }), 0);
});

test('clampPopoverTransform formats and resets transform', () => {
  assert.equal(clampPopoverTransform(24), 'translateX(24px)');
  assert.equal(clampPopoverTransform(-16.5), 'translateX(-16.5px)');
  assert.equal(clampPopoverTransform(0), '');
  assert.equal(clampPopoverTransform(Number.NaN), '');
});

test('shouldClampPopover skips hidden and fixed mobile popovers', () => {
  assert.equal(shouldClampPopover('absolute', false), true);
  assert.equal(shouldClampPopover('relative', false), true);
  assert.equal(shouldClampPopover('fixed', false), false);
  assert.equal(shouldClampPopover('absolute', true), false);
});
