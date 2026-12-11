import { describe, expect, it } from 'vitest';
import { deriveImportProgress, estimateRemainingMs } from '@/lib/importProgress';

describe('deriveImportProgress', () => {
  it('scanning without a total is indeterminate at the first stage', () => {
    const derived = deriveImportProgress({ status: 'running', stage: 'scanning' });
    expect(derived.stage).toBe('scanning');
    expect(derived.stageIndex).toBe(0);
    expect(derived.percent).toBeNull();
    expect(derived.isTerminal).toBe(false);
  });

  it('parsing carries the known total but stays indeterminate', () => {
    const derived = deriveImportProgress({
      status: 'running',
      stage: 'parsing',
      totalItems: 40,
      doneItems: 0,
    });
    expect(derived.stage).toBe('parsing');
    expect(derived.stageIndex).toBe(1);
    expect(derived.percent).toBeNull();
    expect(derived.totalItems).toBe(40);
  });

  it('importing reports done/total as percent', () => {
    const derived = deriveImportProgress({
      status: 'running',
      stage: 'importing',
      totalItems: 40,
      doneItems: 10,
    });
    expect(derived.stageIndex).toBe(2);
    expect(derived.percent).toBe(25);
  });

  it('done is forced to the final stage at 100%', () => {
    const derived = deriveImportProgress({
      status: 'done',
      stage: 'importing',
      totalItems: 3,
      doneItems: 3,
    });
    expect(derived.stage).toBe('done');
    expect(derived.stageIndex).toBe(3);
    expect(derived.percent).toBe(100);
    expect(derived.isDone).toBe(true);
    expect(derived.isTerminal).toBe(true);
  });

  it('failed jobs keep their partial percent instead of jumping to 100', () => {
    const derived = deriveImportProgress({
      status: 'error',
      stage: 'importing',
      totalItems: 4,
      doneItems: 1,
    });
    expect(derived.percent).toBe(25);
    expect(derived.isFailed).toBe(true);
    expect(derived.isTerminal).toBe(true);
  });

  it('cancelled before discovery has no active stage and no percent', () => {
    const derived = deriveImportProgress({ status: 'cancelled', stage: '' });
    expect(derived.stage).toBeNull();
    expect(derived.stageIndex).toBe(-1);
    expect(derived.percent).toBeNull();
    expect(derived.isCancelled).toBe(true);
  });

  it('pending jobs have no stage yet', () => {
    const derived = deriveImportProgress({ status: 'pending', stage: '' });
    expect(derived.stage).toBeNull();
    expect(derived.percent).toBeNull();
  });

  it('legacy rows without a stage infer importing from counts', () => {
    const derived = deriveImportProgress({ status: 'running', totalItems: 10, doneItems: 5 });
    expect(derived.stage).toBe('importing');
    expect(derived.percent).toBe(50);
  });

  it('falls back to the server progress only when counts are absent', () => {
    expect(deriveImportProgress({ status: 'running', progress: 42 }).percent).toBe(42);
    expect(deriveImportProgress({ status: 'running', progress: 250 }).percent).toBe(100);
    expect(deriveImportProgress({ status: 'running', progress: null }).percent).toBeNull();
    expect(deriveImportProgress({ status: 'running', progress: undefined }).percent).toBeNull();
  });

  it('caps done at total and ignores invalid counts', () => {
    const derived = deriveImportProgress({ status: 'running', totalItems: 4, doneItems: 99 });
    expect(derived.doneItems).toBe(4);
    expect(derived.percent).toBe(100);
    expect(
      deriveImportProgress({ status: 'running', totalItems: -1, doneItems: -5 }).totalItems
    ).toBe(0);
  });
});

describe('estimateRemainingMs', () => {
  it('extrapolates linearly from processed candidates', () => {
    expect(estimateRemainingMs(10_000, 25, 100)).toBe(30_000);
  });

  it('returns null when it cannot be estimated yet', () => {
    expect(estimateRemainingMs(0, 25, 100)).toBeNull();
    expect(estimateRemainingMs(10_000, 0, 100)).toBeNull();
    expect(estimateRemainingMs(10_000, 100, 100)).toBeNull();
    expect(estimateRemainingMs(Number.NaN, 25, 100)).toBeNull();
  });
});
