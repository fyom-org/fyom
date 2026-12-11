/**
 * Pure derivation of import-progress display state from a job's raw fields.
 *
 * The backend reports a run as four stages (scanning → parsing → importing
 * → done). Only the importing stage is determinate (candidate done/total);
 * earlier stages are indeterminate because the total is not known yet (or,
 * during parsing, done stays 0 for the whole stage), so the UI must show an
 * animated bar instead of a misleading frozen 0%.
 */

export type ImportStageKey = 'scanning' | 'parsing' | 'importing' | 'done';

export const IMPORT_STAGES: ImportStageKey[] = ['scanning', 'parsing', 'importing', 'done'];

export interface ImportProgressInput {
  status?: string | null;
  stage?: string | null;
  totalItems?: number | null;
  doneItems?: number | null;
  /** Server-computed percentage (0-100); used only when counts are absent. */
  progress?: number | null;
}

export interface DerivedImportProgress {
  /** Effective stage for the stepper, or null when not started/unknown. */
  stage: ImportStageKey | null;
  /** 0-3 for scanning/parsing/importing/done, -1 when there is no stage. */
  stageIndex: number;
  /** 0-100, or null when indeterminate (scanning/parsing, total unknown). */
  percent: number | null;
  isDone: boolean;
  isFailed: boolean;
  isCancelled: boolean;
  isTerminal: boolean;
  doneItems: number;
  totalItems: number;
}

const DONE_STATUSES = ['done', 'completed', 'success'];
const FAILED_STATUSES = ['error', 'failed'];
const NOT_STARTED_STATUSES = ['pending', 'queued'];

function saneCount(value: number | null | undefined): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

export function deriveImportProgress(input: ImportProgressInput): DerivedImportProgress {
  const status = (input.status ?? '').toLowerCase();
  const isDone = DONE_STATUSES.includes(status);
  const isFailed = FAILED_STATUSES.includes(status);
  const isCancelled = status === 'cancelled';
  const isTerminal = isDone || isFailed || isCancelled;

  const totalItems = saneCount(input.totalItems);
  const rawDone = saneCount(input.doneItems);
  const doneItems = totalItems > 0 ? Math.min(rawDone, totalItems) : rawDone;

  const explicitStage =
    IMPORT_STAGES.find((stage) => stage === (input.stage ?? '').toLowerCase()) ?? null;

  const inDiscoveryStage = explicitStage === 'scanning' || explicitStage === 'parsing';

  let percent: number | null = null;
  if (isDone) {
    percent = 100;
  } else if (!inDiscoveryStage && totalItems > 0) {
    percent = Math.min(100, Math.max(0, (doneItems / totalItems) * 100));
  } else if (
    !inDiscoveryStage &&
    typeof input.progress === 'number' &&
    Number.isFinite(input.progress)
  ) {
    percent = Math.min(100, Math.max(0, input.progress));
  }

  let stage = explicitStage;
  if (isDone) {
    stage = 'done';
  } else if (stage === null && !isCancelled) {
    if (NOT_STARTED_STATUSES.includes(status)) {
      stage = null;
    } else if (totalItems > 0) {
      // Counts exist but no stage (pre-stage backend or legacy row):
      // work has moved past discovery into the importing stage.
      stage = 'importing';
    } else if (status !== '') {
      stage = 'scanning';
    }
  }

  return {
    stage,
    stageIndex: stage === null ? -1 : IMPORT_STAGES.indexOf(stage),
    percent,
    isDone,
    isFailed,
    isCancelled,
    isTerminal,
    doneItems,
    totalItems,
  };
}

/**
 * Estimated remaining time in milliseconds from a linear extrapolation of
 * candidates processed so far. Null when it cannot be estimated yet.
 */
export function estimateRemainingMs(
  elapsedMs: number,
  doneItems: number,
  totalItems: number
): number | null {
  if (!Number.isFinite(elapsedMs) || elapsedMs <= 0) return null;
  if (doneItems <= 0 || totalItems <= doneItems) return null;
  return Math.round((elapsedMs / doneItems) * (totalItems - doneItems));
}
