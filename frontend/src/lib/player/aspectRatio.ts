/**
 * Display aspect-ratio override math for the browser player.
 *
 * The canvas keeps its backing size and draws the source video fitted
 * inside the stage. To display a different ratio we scale the canvas
 * about its center so the fitted video box becomes the target ratio's
 * fitted box. Scale factors are relative to the normalized stage box
 * (stage width = stageAspect, height = 1).
 */
export const ASPECT_RATIO_CHOICES = [
  { value: 'auto', ratio: null },
  { value: '16:9', ratio: 16 / 9 },
  { value: '4:3', ratio: 4 / 3 },
  { value: '1:1', ratio: 1 },
  { value: '21:9', ratio: 21 / 9 },
] as const;

export function aspectRatioValue(value: string): number | null {
  const choice = ASPECT_RATIO_CHOICES.find((option) => option.value === value);
  return choice && choice.ratio !== null ? choice.ratio : null;
}

export function canvasScaleForAspect(
  sourceAspect: number,
  targetAspect: number,
  stageAspect: number
): { scaleX: number; scaleY: number } {
  if (
    ![sourceAspect, targetAspect, stageAspect].every(
      (value) => Number.isFinite(value) && value > 0
    )
  ) {
    return { scaleX: 1, scaleY: 1 };
  }

  const sourceWidth = Math.min(sourceAspect, stageAspect);
  const sourceHeight = sourceWidth / sourceAspect;
  const targetWidth = Math.min(targetAspect, stageAspect);
  const targetHeight = targetWidth / targetAspect;

  return {
    scaleX: targetWidth / sourceWidth,
    scaleY: targetHeight / sourceHeight,
  };
}
