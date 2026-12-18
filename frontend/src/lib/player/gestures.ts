// Pure helpers for canvas touch gestures (brightness/volume swipe,
// horizontal seek swipe and long-press speed). The view owns timers and
// pointer capture; these functions only classify geometry and map drags
// to values.

export type GestureSide = 'left' | 'right';

export const TAP_THRESHOLD_PX = 12;
export const LONG_PRESS_MS = 450;
export const DRAG_RANGE_PX = 160;
export const MIN_BRIGHTNESS = 0.15;
/** A full-width horizontal sweep spans at most this much media time. */
export const SEEK_SWEEP_SECONDS = 600;

export function gestureSide(clientX: number, rectLeft: number, rectWidth: number): GestureSide {
  return clientX < rectLeft + rectWidth / 2 ? 'left' : 'right';
}

export function exceedsTapThreshold(
  startX: number,
  startY: number,
  clientX: number,
  clientY: number,
  threshold: number = TAP_THRESHOLD_PX
): boolean {
  return Math.hypot(clientX - startX, clientY - startY) > threshold;
}

/** A drag that moved further horizontally than vertically is a seek swipe. */
export function isHorizontalSwipe(
  startX: number,
  startY: number,
  clientX: number,
  clientY: number
): boolean {
  return Math.abs(clientX - startX) > Math.abs(clientY - startY);
}

/**
 * Horizontal drag → target time. Sweeping the full canvas width moves by
 * the whole duration, capped at SEEK_SWEEP_SECONDS so long content stays
 * adjustable at a usable precision.
 */
export function seekForDrag(
  startSeconds: number,
  startX: number,
  clientX: number,
  rectWidth: number,
  durationSeconds: number
): number {
  if (!(rectWidth > 0) || !(durationSeconds > 0)) return startSeconds;
  const offset = ((clientX - startX) / rectWidth) * Math.min(durationSeconds, SEEK_SWEEP_SECONDS);
  return Math.min(durationSeconds, Math.max(0, startSeconds + offset));
}

function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/** Vertical drag → volume in [0, 1]; DRAG_RANGE_PX of travel spans the full range. */
export function volumeForDrag(startVolume: number, startY: number, currentY: number): number {
  return clamp01(startVolume + (startY - currentY) / DRAG_RANGE_PX);
}

/** Vertical drag → brightness in [MIN_BRIGHTNESS, 1] (1 = no dimming overlay). */
export function brightnessForDrag(
  startBrightness: number,
  startY: number,
  currentY: number
): number {
  const next = startBrightness + (startY - currentY) / DRAG_RANGE_PX;
  return Math.min(1, Math.max(MIN_BRIGHTNESS, next));
}

/**
 * Arrow key pressed on the stage. The first arrow held is a tap, which
 * seeks when it is released before the boost begins ('tap'); the key's
 * auto-repeat and further arrows held are no tap ('hold'), so a hold
 * seeks nothing, before or under the boost. 'ignored' while a boost
 * is active, or for a key already held.
 */
export function arrowKeyDown(
  held: Set<string>,
  key: string,
  repeat: boolean,
  boosting: boolean
): 'ignored' | 'tap' | 'hold' {
  if (boosting || held.has(key)) return 'ignored';
  held.add(key);
  return held.size === 1 && !repeat ? 'tap' : 'hold';
}

/**
 * Whether the focused element takes the arrow keys itself: a control
 * or a text field does, and the player must leave its keys alone.
 * False with nothing focused, or the page itself, so the arrows seek
 * as soon as the page opens.
 */
export function focusTakesArrows(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  // By the attribute, walked up: the nearest editor says whether this
  // element is edited, as isContentEditable would.
  const editor = target.closest('[contenteditable]');
  if (editor && editor.getAttribute('contenteditable') !== 'false') return true;
  return Boolean(target.closest('button, select, input, a, textarea, .seek-bar'));
}

/** Arrow key released: true once no arrow is held, which ends a boost. */
export function arrowKeyUp(held: Set<string>, key: string): boolean {
  held.delete(key);
  return held.size === 0;
}

/** Temporary long-press speed: double the current rate, floored at 2x, capped at 4x. */
export function longPressRate(currentRate: number): number {
  if (!Number.isFinite(currentRate) || currentRate <= 0) return 2;
  return Math.min(Math.max(currentRate * 2, 2), 4);
}
