<template>
  <div class="import-progress" :class="[`is-${variant}`]">
    <ol
      v-if="variant === 'full'"
      class="stage-steps"
      :aria-label="$t('importProgress.progressLabel')"
    >
      <li
        v-for="(stageKey, index) in IMPORT_STAGES"
        :key="stageKey"
        class="stage-step"
        :class="stepClass(index)"
        :aria-current="index === derived.stageIndex && !derived.isTerminal ? 'step' : undefined"
      >
        <span class="step-dot" aria-hidden="true"></span>
        <span class="step-label">{{ $t(`importProgress.${stageKey}`) }}</span>
      </li>
    </ol>

    <div
      class="progress-track"
      role="progressbar"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="derived.percent === null ? undefined : Math.round(derived.percent)"
      :aria-label="barLabel"
    >
      <div class="progress-fill" :class="fillClass" :style="fillStyle"></div>
    </div>

    <p class="progress-meta">
      <span v-if="derived.percent !== null && derived.totalItems > 0">
        {{ $t('importProgress.ofItems', { done: derived.doneItems, total: derived.totalItems }) }}
        &middot; {{ Math.round(derived.percent) }}%
      </span>
      <span v-else-if="derived.percent !== null">{{ Math.round(derived.percent) }}%</span>
      <span v-else-if="derived.stage">{{ $t(`importProgress.${derived.stage}`) }}</span>
      <template v-if="elapsedText">
        &middot; {{ $t('importProgress.elapsed', { time: elapsedText }) }}
      </template>
      <template v-if="remainingText">
        &middot; {{ $t('importProgress.remaining', { time: remainingText }) }}
      </template>
    </p>

    <p
      v-if="variant === 'full' && derived.isDone && summaryParts.length > 0"
      class="progress-summary"
    >
      <span v-for="(part, index) in summaryParts" :key="index">
        <span v-if="index > 0" aria-hidden="true"> &middot; </span>{{ part }}
      </span>
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useLocaleFormat } from '@/composables/useLocaleFormat';
import {
  IMPORT_STAGES,
  deriveImportProgress,
  estimateRemainingMs,
  type ImportStageKey,
} from '@/lib/importProgress';

interface ImportProgressProps {
  status?: string;
  stage?: string;
  totalItems?: number;
  doneItems?: number;
  progress?: number;
  /** ISO timestamp or epoch-ms when the job was created; drives elapsed time. */
  startedAt?: string | number;
  /** Server-recorded duration for finished jobs (ms). */
  durationMs?: number;
  importedItems?: number;
  updatedItems?: number;
  skippedFiles?: number;
  variant?: 'full' | 'compact';
}

const props = withDefaults(defineProps<ImportProgressProps>(), {
  variant: 'compact',
  status: undefined,
  stage: undefined,
  totalItems: undefined,
  doneItems: undefined,
  progress: undefined,
  startedAt: undefined,
  durationMs: undefined,
  importedItems: undefined,
  updatedItems: undefined,
  skippedFiles: undefined,
});

const { t } = useI18n();
const { formatDuration } = useLocaleFormat();

const derived = computed(() =>
  deriveImportProgress({
    status: props.status,
    stage: props.stage,
    totalItems: props.totalItems,
    doneItems: props.doneItems,
    progress: props.progress,
  })
);

// Elapsed clock: ticks once per second while a full-variant job is running.
const mountedAt = Date.now();
const now = ref(mountedAt);
let clockTimer: number | undefined;

function startClock(): void {
  stopClock();
  if (props.variant !== 'full' || derived.value.isTerminal) return;
  clockTimer = window.setInterval(() => {
    now.value = Date.now();
  }, 1000);
}

function stopClock(): void {
  if (clockTimer !== undefined) {
    window.clearInterval(clockTimer);
    clockTimer = undefined;
  }
}

watch(
  () => derived.value.isTerminal,
  () => startClock(),
  { immediate: true }
);
onBeforeUnmount(stopClock);

const startMs = computed(() => {
  const startedAt = props.startedAt;
  if (typeof startedAt === 'number' && Number.isFinite(startedAt) && startedAt > 0)
    return startedAt;
  if (typeof startedAt === 'string' && startedAt) {
    const parsed = Date.parse(startedAt);
    if (Number.isFinite(parsed)) return parsed;
  }
  return mountedAt;
});

const elapsedMs = computed<number | null>(() => {
  if (derived.value.isDone && props.durationMs && props.durationMs > 0) return props.durationMs;
  if (derived.value.isTerminal) return null;
  return Math.max(0, now.value - startMs.value);
});

const elapsedText = computed(() => {
  if (elapsedMs.value === null) return '';
  return formatDuration(elapsedMs.value / 1000);
});

const remainingText = computed(() => {
  if (derived.value.isTerminal || elapsedMs.value === null) return '';
  const remaining = estimateRemainingMs(
    elapsedMs.value,
    derived.value.doneItems,
    derived.value.totalItems
  );
  return remaining === null ? '' : formatDuration(remaining / 1000);
});

const summaryParts = computed<string[]>(() => {
  const parts: string[] = [];
  if (props.importedItems !== undefined)
    parts.push(t('importProgress.imported', { n: props.importedItems }));
  if (props.updatedItems !== undefined)
    parts.push(t('importProgress.updated', { n: props.updatedItems }));
  if (props.skippedFiles !== undefined)
    parts.push(t('importProgress.skipped', { n: props.skippedFiles }));
  return parts;
});

const barLabel = computed(() =>
  derived.value.stage
    ? t(`importProgress.${derived.value.stage as ImportStageKey}`)
    : t('importProgress.progressLabel')
);

function stepClass(index: number): string {
  if (derived.value.isDone || index < derived.value.stageIndex) return 'is-done';
  if (index === derived.value.stageIndex) {
    return derived.value.isFailed || derived.value.isCancelled ? 'is-interrupted' : 'is-active';
  }
  return 'is-upcoming';
}

const fillClass = computed(() => {
  if (derived.value.isFailed) return 'is-failed';
  if (derived.value.isCancelled) return 'is-cancelled';
  if (derived.value.percent === null) return 'is-indeterminate';
  return '';
});

const fillStyle = computed(() => {
  if (derived.value.percent !== null) return { width: `${derived.value.percent}%` };
  if (derived.value.isTerminal) return { width: '100%' };
  return {};
});
</script>

<style scoped>
.import-progress {
  min-width: 0;
}

.stage-steps {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin: 0 0 10px;
  padding: 0;
  list-style: none;
}

.stage-step {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: #555577;
  font-size: 12px;
}

.step-dot {
  flex: 0 0 auto;
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: #2a2a3e;
}

.stage-step.is-done {
  color: #4caf50;
}

.stage-step.is-done .step-dot {
  background: #4caf50;
}

.stage-step.is-active {
  color: #e0e0e0;
  font-weight: 700;
}

.stage-step.is-active .step-dot {
  background: #2196f3;
  box-shadow: 0 0 0 3px rgb(33 150 243 / 22%);
}

.stage-step.is-interrupted {
  color: #ff8f8f;
}

.stage-step.is-interrupted .step-dot {
  background: #ff6b6b;
}

.progress-track {
  height: 6px;
  overflow: hidden;
  background: #1a1a2e;
  border-radius: 999px;
}

.import-progress.is-compact .progress-track {
  height: 5px;
}

.progress-fill {
  height: 100%;
  background: linear-gradient(90deg, #6c63ff, #2196f3);
  border-radius: inherit;
  transition: width 0.3s ease;
}

.progress-fill.is-failed {
  background: linear-gradient(90deg, #c62828, #ff6b6b);
}

.progress-fill.is-cancelled {
  background: #555577;
}

.progress-fill.is-indeterminate {
  width: 40%;
  animation: import-progress-slide 1.4s ease-in-out infinite;
}

@keyframes import-progress-slide {
  0% {
    transform: translateX(-110%);
  }

  100% {
    transform: translateX(280%);
  }
}

.progress-meta {
  margin: 6px 0 0;
  color: #8888aa;
  font-size: 12px;
  line-height: 1.45;
}

.import-progress.is-compact .progress-meta {
  margin-top: 4px;
  color: #666688;
  font-size: 11px;
}

.progress-summary {
  margin: 4px 0 0;
  color: #4caf50;
  font-size: 12px;
  line-height: 1.45;
}

@media (prefers-reduced-motion: reduce) {
  .progress-fill {
    transition: none;
  }

  .progress-fill.is-indeterminate {
    animation: none;
    transform: translateX(75%);
  }
}
</style>
