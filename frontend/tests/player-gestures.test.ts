/**
 * Touch gesture math for the player canvas: left/right halves drive
 * brightness/volume, a horizontal swipe seeks, long-press boosts rate
 * temporarily.
 */
import { describe, it, expect } from 'vitest';
import {
  arrowKeyDown,
  arrowKeyUp,
  brightnessForDrag,
  exceedsTapThreshold,
  focusTakesArrows,
  gestureSide,
  isHorizontalSwipe,
  longPressRate,
  volumeForDrag,
  MIN_BRIGHTNESS,
  seekForDrag,
  SEEK_SWEEP_SECONDS,
} from '@/lib/player/gestures';

describe('gestureSide', () => {
  it('splits at the rect midpoint', () => {
    expect(gestureSide(49, 0, 100)).toBe('left');
    expect(gestureSide(50, 0, 100)).toBe('right');
    expect(gestureSide(150, 100, 100)).toBe('right');
    expect(gestureSide(149, 100, 100)).toBe('left');
  });
});

describe('exceedsTapThreshold', () => {
  it('ignores movement within the threshold', () => {
    expect(exceedsTapThreshold(100, 100, 105, 108)).toBe(false);
    expect(exceedsTapThreshold(100, 100, 100, 100)).toBe(false);
  });

  it('triggers beyond the threshold in any direction', () => {
    expect(exceedsTapThreshold(100, 100, 100, 120)).toBe(true);
    expect(exceedsTapThreshold(100, 100, 80, 100)).toBe(true);
    expect(exceedsTapThreshold(100, 100, 112, 112)).toBe(true);
  });
});

describe('isHorizontalSwipe', () => {
  it('locks horizontal and vertical drags by dominant axis', () => {
    expect(isHorizontalSwipe(100, 100, 130, 110)).toBe(true);
    expect(isHorizontalSwipe(100, 100, 70, 100)).toBe(true);
    expect(isHorizontalSwipe(100, 100, 110, 130)).toBe(false);
    expect(isHorizontalSwipe(100, 100, 130, 130)).toBe(false);
  });
});

describe('seekForDrag', () => {
  it('moves right forward and left backward by the fraction of width swept', () => {
    // A 200px canvas over 1000s: the 600s cap spans the width, so 50px = 150s.
    expect(seekForDrag(100, 100, 150, 200, 1000)).toBeCloseTo(250);
    expect(seekForDrag(100, 100, 50, 200, 1000)).toBeCloseTo(0);
    expect(seekForDrag(500, 200, 150, 200, 1000)).toBeCloseTo(350);
  });

  it('clamps to [0, duration]', () => {
    expect(seekForDrag(950, 100, 300, 200, 1000)).toBe(1000);
    expect(seekForDrag(5, 100, 0, 200, 1000)).toBe(0);
  });

  it('caps a full sweep at SEEK_SWEEP_SECONDS on long content', () => {
    expect(seekForDrag(1000, 100, 300, 200, 7200)).toBeCloseTo(1000 + SEEK_SWEEP_SECONDS);
  });

  it('holds the start time without a usable width or duration', () => {
    expect(seekForDrag(100, 100, 200, 0, 1000)).toBe(100);
    expect(seekForDrag(100, 100, 200, 200, 0)).toBe(100);
  });
});

describe('volumeForDrag', () => {
  it('maps 160px of upward travel to full volume swing', () => {
    expect(volumeForDrag(0.5, 400, 240)).toBeCloseTo(1);
    expect(volumeForDrag(0.5, 400, 560)).toBeCloseTo(0);
    expect(volumeForDrag(0.5, 400, 320)).toBeCloseTo(1);
  });

  it('clamps to [0, 1]', () => {
    expect(volumeForDrag(0.9, 400, 0)).toBe(1);
    expect(volumeForDrag(0.1, 0, 400)).toBe(0);
  });

  it('horizontal movement does not affect volume', () => {
    expect(volumeForDrag(0.4, 300, 300)).toBeCloseTo(0.4);
  });
});

describe('brightnessForDrag', () => {
  it('dims on downward drag and restores on upward drag', () => {
    expect(brightnessForDrag(1, 400, 480)).toBeCloseTo(0.5);
    expect(brightnessForDrag(0.5, 480, 400)).toBeCloseTo(1);
  });

  it('clamps to [MIN_BRIGHTNESS, 1]', () => {
    expect(brightnessForDrag(0.2, 400, 900)).toBe(MIN_BRIGHTNESS);
    expect(brightnessForDrag(0.9, 400, 0)).toBe(1);
  });
});

describe('arrowKeyDown / arrowKeyUp', () => {
  it('takes the first press as a tap, then only holds', () => {
    const held = new Set<string>();
    expect(arrowKeyDown(held, 'ArrowRight', false, false)).toBe('tap');
    // Auto-repeat of the key still held.
    expect(arrowKeyDown(held, 'ArrowRight', true, false)).toBe('ignored');
    expect(arrowKeyDown(held, 'ArrowRight', false, false)).toBe('ignored');
  });

  it('does not seek a repeat that is the first event seen', () => {
    const held = new Set<string>();
    // The stage took the focus mid-hold: the repeat seeks nothing.
    expect(arrowKeyDown(held, 'ArrowLeft', true, false)).toBe('hold');
  });

  it('ignores presses while a boost is active', () => {
    const held = new Set<string>();
    expect(arrowKeyDown(held, 'ArrowRight', false, false)).toBe('tap');
    expect(arrowKeyDown(held, 'ArrowLeft', false, true)).toBe('ignored');
    expect(held.has('ArrowLeft')).toBe(false);
  });

  it('ends only when the last arrow is released', () => {
    const held = new Set<string>();
    arrowKeyDown(held, 'ArrowLeft', false, false);
    expect(arrowKeyDown(held, 'ArrowRight', false, false)).toBe('hold');
    expect(arrowKeyUp(held, 'ArrowLeft')).toBe(false);
    expect(arrowKeyUp(held, 'ArrowRight')).toBe(true);
    expect(arrowKeyUp(held, 'ArrowRight')).toBe(true);
  });
});

describe('focusTakesArrows', () => {
  function el(html: string): HTMLElement {
    const host = document.createElement('div');
    host.innerHTML = html;
    return host.firstElementChild as HTMLElement;
  }

  it('leaves the arrows to controls and text fields', () => {
    expect(focusTakesArrows(el('<button></button>'))).toBe(true);
    expect(focusTakesArrows(el('<select></select>'))).toBe(true);
    expect(focusTakesArrows(el('<input />'))).toBe(true);
    expect(focusTakesArrows(el('<textarea></textarea>'))).toBe(true);
    expect(focusTakesArrows(el('<a href="#"></a>'))).toBe(true);
    expect(focusTakesArrows(el('<div class="seek-bar"></div>'))).toBe(true);
    // A child of a control: the control still takes the key.
    expect(focusTakesArrows(el('<button><span></span></button>').firstElementChild)).toBe(true);
  });

  it('takes the arrows with nothing, or the page itself, focused', () => {
    expect(focusTakesArrows(null)).toBe(false);
    expect(focusTakesArrows(document.body)).toBe(false);
    expect(focusTakesArrows(document.documentElement)).toBe(false);
    // The player stage is not a control.
    expect(focusTakesArrows(el('<div class="stage"></div>'))).toBe(false);
  });

  it('leaves the arrows to editable text', () => {
    const editable = el('<div contenteditable="true"><span></span></div>');
    expect(focusTakesArrows(editable)).toBe(true);
    expect(focusTakesArrows(editable.firstElementChild)).toBe(true);
    // A non-editable island inside an editor takes the keys itself.
    const island = el(
      '<div contenteditable="true"><div contenteditable="false"><span></span></div></div>'
    );
    expect(focusTakesArrows(island.firstElementChild)).toBe(false);
    expect(focusTakesArrows(island.firstElementChild?.firstElementChild ?? null)).toBe(false);
  });
});

describe('longPressRate', () => {
  it('doubles the current rate floored at 2x', () => {
    expect(longPressRate(1)).toBe(2);
    expect(longPressRate(1.25)).toBe(2.5);
    expect(longPressRate(1.5)).toBe(3);
  });

  it('caps at 4x', () => {
    expect(longPressRate(2)).toBe(4);
    expect(longPressRate(3)).toBe(4);
    expect(longPressRate(4)).toBe(4);
  });

  it('falls back to 2x for invalid rates', () => {
    expect(longPressRate(0)).toBe(2);
    expect(longPressRate(Number.NaN)).toBe(2);
    expect(longPressRate(-1)).toBe(2);
  });
});
