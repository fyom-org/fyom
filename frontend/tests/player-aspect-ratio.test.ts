import { describe, it, expect } from 'vitest';
import {
  ASPECT_RATIO_CHOICES,
  aspectRatioValue,
  canvasScaleForAspect,
} from '@/lib/player/aspectRatio';

describe('aspectRatioValue', () => {
  it('maps explicit ratios and treats auto/unknown as no override', () => {
    expect(aspectRatioValue('auto')).toBeNull();
    expect(aspectRatioValue('unknown')).toBeNull();
    expect(aspectRatioValue('16:9')).toBeCloseTo(16 / 9);
    expect(aspectRatioValue('4:3')).toBeCloseTo(4 / 3);
    expect(aspectRatioValue('1:1')).toBe(1);
    expect(aspectRatioValue('21:9')).toBeCloseTo(21 / 9);
    expect(ASPECT_RATIO_CHOICES.map((choice) => choice.value)).toEqual([
      'auto',
      '16:9',
      '4:3',
      '1:1',
      '21:9',
    ]);
  });
});

describe('canvasScaleForAspect', () => {
  it('stretches a 4:3 source to 16:9 inside a 16:9 stage', () => {
    const scales = canvasScaleForAspect(4 / 3, 16 / 9, 16 / 9);
    expect(scales.scaleX).toBeCloseTo(4 / 3);
    expect(scales.scaleY).toBeCloseTo(1);
  });

  it('pillarboxes a 16:9 source to 4:3 inside a 16:9 stage', () => {
    const scales = canvasScaleForAspect(16 / 9, 4 / 3, 16 / 9);
    expect(scales.scaleX).toBeCloseTo(0.75);
    expect(scales.scaleY).toBeCloseTo(1);
  });

  it('stretches vertically when the stage is narrower than both ratios', () => {
    const scales = canvasScaleForAspect(16 / 9, 4 / 3, 4 / 3);
    expect(scales.scaleX).toBeCloseTo(1);
    expect(scales.scaleY).toBeCloseTo(4 / 3);
  });

  it('is a no-op when source and target match', () => {
    const scales = canvasScaleForAspect(16 / 9, 16 / 9, 2.35);
    expect(scales.scaleX).toBeCloseTo(1);
    expect(scales.scaleY).toBeCloseTo(1);
  });

  it('falls back to identity for invalid dimensions', () => {
    expect(canvasScaleForAspect(0, 16 / 9, 16 / 9)).toEqual({ scaleX: 1, scaleY: 1 });
    expect(canvasScaleForAspect(4 / 3, NaN, 16 / 9)).toEqual({ scaleX: 1, scaleY: 1 });
    expect(canvasScaleForAspect(4 / 3, 16 / 9, -1)).toEqual({ scaleX: 1, scaleY: 1 });
  });
});
