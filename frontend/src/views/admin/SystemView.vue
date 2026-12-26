<template>
  <main class="system-view">
    <header class="page-header">
      <div class="header-copy">
        <p class="eyebrow">{{ $t('admin.system.overview') }}</p>
        <h1>{{ $t('admin.system.title') }}</h1>
        <p class="page-subtitle">{{ $t('admin.system.subtitle') }}</p>
      </div>

      <div class="header-actions">
        <span v-if="lastUpdated" class="last-updated">
          {{ $t('admin.system.lastUpdated', { time: formatDate(lastUpdated) }) }}
        </span>
        <button
          type="button"
          class="refresh-btn"
          :disabled="loading || clearingJobs"
          :aria-busy="loading || clearingJobs"
          @click="loadSystemData"
        >
          <span class="refresh-icon" :class="{ spinning: loading }" aria-hidden="true">↻</span>
          {{ loading ? $t('common.loading') : $t('common.reload') }}
        </button>
      </div>
    </header>

    <div v-if="loading && !stats" class="loading-state" role="status">
      <span class="loading-spinner" aria-hidden="true"></span>
      {{ $t('admin.system.loadingSystemHealth') }}
    </div>

    <div v-else-if="error && !stats" class="error-card" role="alert">
      <div>
        <strong>{{ $t('admin.system.unableToLoad') }}</strong>
        <p>{{ error }}</p>
      </div>
      <button type="button" class="error-action" @click="loadSystemData">
        {{ $t('common.retry') }}
      </button>
    </div>

    <template v-else-if="stats">
      <div v-if="error" class="error-card inline-error" role="alert">
        <div>
          <strong>{{ $t('admin.system.unableToLoad') }}</strong>
          <p>{{ error }}</p>
        </div>
        <button type="button" class="error-action" @click="loadSystemData">
          {{ $t('common.retry') }}
        </button>
      </div>

      <section class="health-banner" :class="`is-${healthTone}`" aria-live="polite">
        <span class="health-indicator" aria-hidden="true"></span>
        <div class="health-copy">
          <h2>{{ healthTitle }}</h2>
          <p>{{ healthDescription }}</p>
        </div>
        <span class="health-badge">{{ healthBadge }}</span>
      </section>

      <section class="stats-grid" :aria-label="$t('admin.system.statisticsLabel')">
        <article class="stat-card accent-library">
          <div class="stat-label">{{ $t('admin.system.libraryItems') }}</div>
          <div class="stat-value">{{ formatNumber(stats.library.total_items) }}</div>
          <div class="stat-detail">
            {{ formatNumber(stats.library.movies) }} {{ $t('admin.libraries.statsMovies') }}
            <span aria-hidden="true">·</span>
            {{ formatNumber(stats.library.shows) }} {{ $t('admin.libraries.statsShows') }}
            <span aria-hidden="true">·</span>
            {{ formatNumber(stats.library.episodes) }} {{ $t('admin.libraries.statsEpisodes') }}
          </div>
        </article>

        <article class="stat-card accent-imports">
          <div class="stat-label">{{ $t('admin.system.importsCompleted') }}</div>
          <div class="stat-value">
            {{ formatNumber(stats.imports.done)
            }}<span class="stat-value-total">/{{ formatNumber(stats.imports.total) }}</span>
          </div>
          <div class="stat-detail stat-flags">
            <span v-if="stats.imports.running > 0" class="stat-flag active">
              {{ formatNumber(stats.imports.running) }} {{ $t('admin.system.running') }}
            </span>
            <span v-if="stats.imports.error > 0" class="stat-flag error">
              {{ formatNumber(stats.imports.error) }} {{ $t('admin.system.failed') }}
            </span>
            <span v-if="stats.imports.running === 0 && stats.imports.error === 0">
              {{ $t('admin.system.noImportIssues') }}
            </span>
          </div>
        </article>

        <article class="stat-card accent-providers">
          <div class="stat-label">{{ $t('admin.system.providersActive') }}</div>
          <div class="stat-value">
            {{ formatNumber(stats.providers.enabled)
            }}<span class="stat-value-total">/{{ formatNumber(stats.providers.total) }}</span>
          </div>
          <div class="stat-detail" :title="providerTypesLabel">{{ providerTypesLabel }}</div>
        </article>

        <article class="stat-card accent-users">
          <div class="stat-label">{{ $t('admin.system.users') }}</div>
          <div class="stat-value">{{ formatNumber(stats.users.total) }}</div>
          <div class="stat-detail">
            {{ formatNumber(stats.users.admins) }}
            {{ $t('admin.system.adminCount', stats.users.admins) }}
          </div>
        </article>
      </section>

      <div class="workspace">
        <section class="panel imports-panel" aria-labelledby="recent-imports-title">
          <div class="section-header">
            <div>
              <h2 id="recent-imports-title">{{ $t('admin.system.recentImports') }}</h2>
              <p class="section-subtitle">{{ $t('admin.system.recentImportsHint') }}</p>
            </div>
            <div class="section-actions">
              <span class="section-count"
                >{{ formatNumber(jobsTotal) }} {{ $t('admin.system.total') }}</span
              >
              <button
                v-if="clearableJobsCount > 0 && !confirmingClear"
                type="button"
                class="clear-history-btn"
                :disabled="clearingJobs || loading"
                @click="openClearConfirmation"
              >
                {{ $t('admin.system.clearHistory') }}
              </button>
            </div>
          </div>

          <div v-if="confirmingClear" class="clear-confirmation" role="alert">
            <p>{{ $t('admin.system.clearHistoryConfirm') }}</p>
            <div class="clear-confirmation-actions">
              <button
                type="button"
                class="clear-cancel-btn"
                :disabled="clearingJobs"
                @click="confirmingClear = false"
              >
                {{ $t('common.cancel') }}
              </button>
              <button
                type="button"
                class="confirm-clear-btn"
                :disabled="clearingJobs"
                @click="clearFinishedJobs"
              >
                {{
                  clearingJobs
                    ? $t('admin.system.clearingHistory')
                    : $t('admin.system.clearHistory')
                }}
              </button>
            </div>
          </div>
          <p v-if="clearJobsNotice" class="clear-jobs-notice" role="status">
            {{ clearJobsNotice }}
          </p>
          <p v-if="clearJobsError" class="clear-jobs-error" role="alert">{{ clearJobsError }}</p>

          <div v-if="jobsError" class="inline-warning" role="status">{{ jobsError }}</div>

          <div v-if="jobs.length > 0" class="jobs-list">
            <article v-for="job in jobs" :key="job.id" class="job-card">
              <div class="job-topline">
                <span class="job-status" :class="statusClass(job.status)">
                  <span class="status-dot" aria-hidden="true"></span>
                  {{ statusLabel(job.status) }}
                </span>
                <time class="job-date" :datetime="job.created_at">{{
                  formatDate(job.created_at)
                }}</time>
              </div>
              <div
                class="job-path"
                :title="job.source_path || $t('admin.system.unknownSourcePath')"
              >
                {{ job.source_path || $t('admin.system.unknownSourcePath') }}
              </div>
              <div class="job-progress-cell">
                <ImportProgress
                  variant="compact"
                  :status="job.status"
                  :stage="job.stage"
                  :total-items="job.total_items"
                  :done-items="job.done_items"
                  :progress="job.progress"
                  :started-at="job.created_at"
                  :duration-ms="job.duration_ms"
                  :imported-items="job.imported_items"
                  :updated-items="job.updated_items"
                  :skipped-files="job.skipped_files"
                />
              </div>
              <div v-if="job.error_msg" class="job-error" :title="job.error_msg">
                <strong>{{ $t('admin.system.warning') }}</strong>
                <span>{{ job.error_msg }}</span>
              </div>
            </article>
          </div>
          <p v-else-if="!jobsError" class="empty-state">{{ $t('admin.system.noImportJobs') }}</p>
        </section>

        <section class="panel storage-panel" aria-labelledby="storage-title">
          <div class="section-header">
            <div>
              <h2 id="storage-title">{{ $t('admin.system.storageDistribution') }}</h2>
              <p class="section-subtitle">{{ $t('admin.system.storageHint') }}</p>
            </div>
          </div>

          <div v-if="storageRows.length > 0" class="storage-bars">
            <div v-for="row in storageRows" :key="row.provider" class="storage-row">
              <div class="storage-row-header">
                <span class="storage-provider" :title="row.provider">{{ row.provider }}</span>
                <span class="storage-count">
                  {{ formatNumber(row.count) }} · {{ row.percentage }}%
                </span>
              </div>
              <div
                class="storage-bar-track"
                role="progressbar"
                :aria-label="row.provider"
                :aria-valuenow="row.percentage"
                aria-valuemin="0"
                aria-valuemax="100"
              >
                <div class="storage-bar-fill" :style="{ transform: `scaleX(${row.ratio})` }"></div>
              </div>
            </div>
          </div>
          <p v-else class="empty-state">{{ $t('admin.system.noStorageData') }}</p>
        </section>
      </div>
    </template>
  </main>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { authRequest } from '@/api/request';
import { getSafeApiErrorMessage, isUnauthorizedOrForbidden, isRecord } from '@/lib/api/errors';
import type { ApiEnvelope } from '@/api/types';
import { useLocaleFormat } from '@/composables/useLocaleFormat';
import ImportProgress from '@/components/ImportProgress.vue';

const { t } = useI18n();
// Phase 8: locale-aware datetime formatting. Previously this view called
// `date.toLocaleDateString(undefined, …)` which used the BROWSER locale.
const { formatDateTime: formatDateTimeForLocale, formatNumber } = useLocaleFormat();

interface Stats {
  library: {
    total_items: number;
    movies: number;
    shows: number;
    episodes: number;
  };
  imports: {
    total: number;
    done: number;
    running: number;
    error: number;
  };
  providers: {
    total: number;
    enabled: number;
    types: string[];
  };
  users: {
    total: number;
    admins: number;
  };
  storage: Record<string, number>;
}

interface Job {
  id: string;
  status: string;
  stage: string;
  source_path: string;
  total_items: number;
  done_items: number;
  progress?: number;
  imported_items?: number;
  updated_items?: number;
  skipped_files?: number;
  duration_ms?: number;
  created_at: string;
  updated_at: string;
  error_msg?: string;
}

interface JobsResponse {
  items: Job[];
  total: number;
}

interface StorageRow {
  provider: string;
  count: number;
  ratio: number;
  percentage: number;
}

const stats = ref<Stats | null>(null);
const jobs = ref<Job[]>([]);
const jobsTotal = ref(0);
const loading = ref(true);
const error = ref('');
const jobsError = ref('');
const lastUpdated = ref('');
const clearingJobs = ref(false);
const confirmingClear = ref(false);
const clearJobsError = ref('');
const clearJobsNotice = ref('');

const JOBS_POLL_INTERVAL_MS = 2500;

let jobsPollTimer: number | undefined;
let systemViewDisposed = false;

const providerTypesLabel = computed(() => {
  const types = stats.value?.providers.types || [];

  if (types.length === 0) {
    return t('admin.system.noProviderTypes');
  }

  return types.join(', ');
});

const health = computed(() => {
  const current = stats.value;
  if (!current) {
    return { tone: 'healthy', title: '', description: '', badge: '' };
  }
  if (current.imports.error > 0) {
    return {
      tone: 'attention',
      title: t('admin.system.attentionNeeded'),
      description: t('admin.system.failedImportsHint', {
        count: formatNumber(current.imports.error),
      }),
      badge: t('admin.system.actionRequired'),
    };
  }
  if (current.imports.running > 0) {
    return {
      tone: 'active',
      title: t('admin.system.importsInProgress'),
      description: t('admin.system.importsInProgressHint'),
      badge: `${formatNumber(current.imports.running)} ${t('admin.system.running')}`,
    };
  }
  if (current.providers.enabled < current.providers.total) {
    const disabled = current.providers.total - current.providers.enabled;
    return {
      tone: 'attention',
      title: t('admin.system.providersNeedAttention'),
      description: t('admin.system.providersDisabledHint', { count: formatNumber(disabled) }),
      badge: `${formatNumber(current.providers.enabled)}/${formatNumber(current.providers.total)}`,
    };
  }
  return {
    tone: 'healthy',
    title: t('admin.system.allOperational'),
    description: t('admin.system.allOperationalHint'),
    badge: t('admin.system.healthy'),
  };
});
const clearableJobsCount = computed(
  () => jobs.value.filter((job) => isFinishedJobStatus(job.status)).length
);
const healthTone = computed(() => health.value.tone);
const healthTitle = computed(() => health.value.title);
const healthDescription = computed(() => health.value.description);
const healthBadge = computed(() => health.value.badge);

const storageRows = computed<StorageRow[]>(() => {
  const currentStats = stats.value;

  if (!currentStats) return [];

  return Object.entries(currentStats.storage)
    .map(([provider, count]) => {
      const ratio = safeRatio(count, currentStats.library.total_items);
      return {
        provider,
        count,
        ratio,
        percentage: Math.round(ratio * 100),
      };
    })
    .sort((a, b) => b.count - a.count);
});

onMounted(() => {
  void loadSystemData();
});

onBeforeUnmount(() => {
  systemViewDisposed = true;
  stopJobsPolling();
});

function isFinishedJobStatus(status: string): boolean {
  return ['done', 'completed', 'success', 'error', 'failed', 'cancelled'].includes(
    status.toLowerCase()
  );
}

function hasActiveImportJob(): boolean {
  return jobs.value.some((job) => !isFinishedJobStatus(job.status));
}

// While any listed import is still running, keep the recent-imports list
// (and the import counters above it) fresh instead of freezing at load.
function syncJobsPolling(): void {
  if (systemViewDisposed || clearingJobs.value || !hasActiveImportJob()) {
    stopJobsPolling();
    return;
  }
  if (jobsPollTimer !== undefined) return;
  jobsPollTimer = window.setInterval(() => {
    void pollJobs();
  }, JOBS_POLL_INTERVAL_MS);
}

function stopJobsPolling(): void {
  if (jobsPollTimer !== undefined) {
    window.clearInterval(jobsPollTimer);
    jobsPollTimer = undefined;
  }
}

async function pollJobs(): Promise<void> {
  if (clearingJobs.value) return;
  try {
    const nextStats = await fetchStats();
    const recentJobs = await fetchRecentJobs();
    if (systemViewDisposed || clearingJobs.value) return;
    stats.value = nextStats;
    jobs.value = recentJobs.items;
    jobsTotal.value = recentJobs.total;
    lastUpdated.value = new Date().toISOString();
  } catch {
    if (!clearingJobs.value) stopJobsPolling();
    return;
  }
  syncJobsPolling();
}

function openClearConfirmation(): void {
  clearJobsError.value = '';
  clearJobsNotice.value = '';
  confirmingClear.value = true;
}

async function clearFinishedJobs(): Promise<void> {
  if (clearingJobs.value) return;
  clearingJobs.value = true;
  confirmingClear.value = false;
  clearJobsError.value = '';
  clearJobsNotice.value = '';
  stopJobsPolling();

  try {
    const response = await authRequest.delete<ApiEnvelope<{ deleted: number }>>(
      '/admin/import-jobs',
      { authFailureMode: 'soft' }
    );
    const payload = unwrapUnknownEnvelope(response.data);
    const deleted = isRecord(payload) ? toNumber(payload.deleted) : 0;
    jobs.value = jobs.value.filter((job) => !isFinishedJobStatus(job.status));
    jobsTotal.value = Math.max(0, jobsTotal.value - deleted);
    clearJobsNotice.value = t('admin.system.clearHistorySuccess', {
      count: formatNumber(deleted),
    });
    await loadSystemData();
  } catch (unknownError) {
    if (isUnauthorizedOrForbidden(unknownError)) {
      clearJobsError.value = t('admin.system.noPermission');
    } else {
      console.error('[fyom] clear import history failed:', unknownError);
      clearJobsError.value = getSafeApiErrorMessage(
        unknownError,
        'admin.system.clearHistoryFailed'
      );
    }
  } finally {
    clearingJobs.value = false;
    syncJobsPolling();
  }
}

async function loadSystemData(): Promise<void> {
  loading.value = true;
  error.value = '';
  jobsError.value = '';

  try {
    stats.value = await fetchStats();

    const recentJobs = await fetchRecentJobs();
    jobs.value = recentJobs.items;
    jobsTotal.value = recentJobs.total;
    lastUpdated.value = new Date().toISOString();
  } catch (unknownError) {
    if (isUnauthorizedOrForbidden(unknownError)) {
      error.value = t('admin.system.noPermission');
      return;
    }

    console.error('[fyom] load system health failed:', unknownError);
    error.value = getSafeApiErrorMessage(unknownError, 'admin.system.loadFailed');
  } finally {
    loading.value = false;
    syncJobsPolling();
  }
}

async function fetchStats(): Promise<Stats> {
  const response = await authRequest.get<ApiEnvelope<Stats>>('/admin/stats', {
    authFailureMode: 'soft',
  });

  return normalizeStats(response.data);
}

async function fetchRecentJobs(): Promise<JobsResponse> {
  try {
    const response = await authRequest.get<ApiEnvelope<JobsResponse>>('/admin/import-jobs', {
      params: {
        limit: 5,
      },
      authFailureMode: 'soft',
    });

    return normalizeJobsResponse(response.data);
  } catch (unknownError) {
    if (isUnauthorizedOrForbidden(unknownError)) {
      jobsError.value = t('admin.system.importsUnavailable');
      return {
        items: [],
        total: 0,
      };
    }

    console.error('[fyom] load recent import jobs failed:', unknownError);
    jobsError.value = getSafeApiErrorMessage(unknownError, 'admin.system.importsLoadFailed');

    return {
      items: [],
      total: 0,
    };
  }
}

function normalizeStats(value: ApiEnvelope<Stats> | Stats | unknown): Stats {
  const data = unwrapUnknownEnvelope(value);
  const record = isRecord(data) ? data : {};

  const library = isRecord(record.library) ? record.library : {};
  const imports = isRecord(record.imports) ? record.imports : {};
  const providers = isRecord(record.providers) ? record.providers : {};
  const users = isRecord(record.users) ? record.users : {};

  return {
    library: {
      total_items: toNumber(library.total_items),
      movies: toNumber(library.movies),
      shows: toNumber(library.shows),
      episodes: toNumber(library.episodes),
    },
    imports: {
      total: toNumber(imports.total),
      done: toNumber(imports.done),
      running: toNumber(imports.running),
      error: toNumber(imports.error),
    },
    providers: {
      total: toNumber(providers.total),
      enabled: toNumber(providers.enabled),
      types: toStringArray(providers.types),
    },
    users: {
      total: toNumber(users.total),
      admins: toNumber(users.admins),
    },
    storage: toNumberRecord(record.storage),
  };
}

function normalizeJobsResponse(
  value: ApiEnvelope<JobsResponse> | JobsResponse | unknown
): JobsResponse {
  const data = unwrapUnknownEnvelope(value);

  if (!isRecord(data)) {
    return {
      items: [],
      total: 0,
    };
  }

  const rawItems = Array.isArray(data.items) ? data.items : [];

  const items = rawItems
    .filter(isRecord)
    .map((job): Job => ({
      id: toStringValue(job.id),
      status: toStringValue(job.status || 'pending'),
      stage: toStringValue(job.stage),
      source_path: toStringValue(job.source_path),
      total_items: toNumber(job.total_items),
      done_items: toNumber(job.done_items),
      progress: toOptionalNumber(job.progress),
      imported_items: toOptionalNumber(job.imported_items),
      updated_items: toOptionalNumber(job.updated_items),
      skipped_files: toOptionalNumber(job.skipped_files),
      duration_ms: toOptionalNumber(job.duration_ms),
      created_at: toStringValue(job.created_at),
      updated_at: toStringValue(job.updated_at),
      error_msg: typeof job.error_msg === 'string' ? job.error_msg : undefined,
    }))
    .filter((job) => job.id);

  const total = toNumber(data.total);

  return {
    items,
    total: total > 0 ? total : items.length,
  };
}

function unwrapUnknownEnvelope(value: unknown): unknown {
  if (isRecord(value) && 'data' in value) {
    return value.data;
  }

  return value;
}

function safeRatio(a: number, b: number): number {
  if (!Number.isFinite(a) || !Number.isFinite(b) || b <= 0) return 0;

  return Math.min(1, Math.max(0, a / b));
}

function statusClass(status: string): string {
  switch (status.toLowerCase()) {
    case 'done':
    case 'completed':
    case 'success':
      return 'status-ok';
    case 'running':
    case 'processing':
      return 'status-running';
    case 'error':
    case 'failed':
      return 'status-error';
    case 'cancelled':
      return 'status-cancelled';
    default:
      return 'status-pending';
  }
}

function statusLabel(status: string): string {
  switch (status.toLowerCase()) {
    case 'done':
    case 'completed':
    case 'success':
      return t('admin.system.statusDone');
    case 'running':
    case 'processing':
      return t('admin.system.statusRunning');
    case 'error':
    case 'failed':
      return t('admin.system.statusError');
    case 'cancelled':
      return t('admin.system.statusCancelled');
    case 'queued':
      return t('admin.system.statusQueued');
    default:
      return t('admin.system.statusPending');
  }
}

function formatDate(iso: string): string {
  if (!iso) return '—';

  // Delegate to the locale-aware composable. The original used a custom
  // Intl.DateTimeFormat with month/day/hour/minute (no year); the composable's
  // formatDateTime adds the year which is strictly more informative for a job
  // log and keeps a single source of truth for datetime formatting.
  return formatDateTimeForLocale(iso, '—');
}

function toNumber(value: unknown): number {
  const numberValue = Number(value);

  return Number.isFinite(numberValue) ? numberValue : 0;
}

function toOptionalNumber(value: unknown): number | undefined {
  if (value === null || value === undefined || value === '') return undefined;

  const numberValue = Number(value);

  return Number.isFinite(numberValue) ? numberValue : undefined;
}

function toStringValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function toStringArray(value: unknown): string[] {
  if (!Array.isArray(value)) return [];

  return value.filter((item): item is string => typeof item === 'string' && item.trim().length > 0);
}

function toNumberRecord(value: unknown): Record<string, number> {
  if (!isRecord(value)) return {};

  const result: Record<string, number> = {};

  for (const [key, rawValue] of Object.entries(value)) {
    result[key] = toNumber(rawValue);
  }

  return result;
}
</script>

<style scoped>
.system-view {
  width: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding: 28px;
}

.page-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 24px;
}

.header-copy {
  min-width: 0;
}

.eyebrow {
  margin-bottom: 6px;
  color: var(--color-accent);
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

h1 {
  color: var(--color-text);
  font-size: 26px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.page-subtitle {
  max-width: 720px;
  margin-top: 7px;
  color: var(--color-muted);
  font-size: 13px;
  line-height: 1.55;
}

.header-actions {
  display: flex;
  flex: 0 0 auto;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
}

.last-updated {
  color: var(--color-faint);
  font-size: 11px;
  white-space: nowrap;
}

.refresh-btn,
.error-action {
  display: inline-flex;
  min-height: 40px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 8px 14px;
  color: var(--color-accent);
  background: var(--color-accent-soft);
  border: 1px solid rgb(108 99 255 / 28%);
  border-radius: var(--radius-md);
  cursor: pointer;
  font-size: 13px;
  font-weight: 700;
  transition:
    background-color 0.15s ease,
    border-color 0.15s ease,
    opacity 0.15s ease;
}

.refresh-btn:hover:not(:disabled),
.error-action:hover {
  background: rgb(108 99 255 / 20%);
  border-color: rgb(108 99 255 / 45%);
}

.refresh-btn:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.refresh-icon {
  display: inline-block;
  font-size: 17px;
  line-height: 1;
}

.spinning {
  animation: spin 0.9s linear infinite;
}

.loading-state {
  display: flex;
  min-height: 240px;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--color-muted);
  font-size: 14px;
}

.loading-spinner {
  width: 16px;
  height: 16px;
  border: 2px solid var(--color-border);
  border-top-color: var(--color-accent);
  border-radius: 50%;
  animation: spin 0.9s linear infinite;
}

.error-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
  padding: 16px;
  color: var(--color-danger);
  background: #2a1a1a;
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius-lg);
  font-size: 13px;
}

.error-card strong {
  display: block;
  margin-bottom: 4px;
  color: #ffd0d0;
}

.error-card p {
  line-height: 1.45;
}

.error-action {
  flex: 0 0 auto;
  color: #ffd0d0;
  background: rgb(255 107 107 / 8%);
  border-color: var(--color-danger-border);
}

.error-action:hover {
  background: rgb(255 107 107 / 14%);
  border-color: #8a3a3a;
}

.health-banner {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 20px;
  padding: 18px 20px;
  background: linear-gradient(110deg, rgb(123 216 143 / 10%), var(--color-surface));
  border: 1px solid rgb(123 216 143 / 24%);
  border-radius: var(--radius-lg);
}

.health-banner.is-active {
  background: linear-gradient(110deg, var(--color-accent-soft), var(--color-surface));
  border-color: rgb(108 99 255 / 28%);
}

.health-banner.is-attention {
  background: linear-gradient(110deg, rgb(240 201 138 / 10%), var(--color-surface));
  border-color: rgb(240 201 138 / 30%);
}

.health-indicator {
  width: 11px;
  height: 11px;
  flex: 0 0 auto;
  background: var(--color-success);
  border-radius: 50%;
  box-shadow: 0 0 0 5px rgb(123 216 143 / 10%);
}

.is-active .health-indicator {
  background: var(--color-accent);
  box-shadow: 0 0 0 5px var(--color-accent-soft);
}

.is-attention .health-indicator {
  background: var(--color-warning);
  box-shadow: 0 0 0 5px rgb(240 201 138 / 10%);
}

.health-copy {
  min-width: 0;
  flex: 1;
}

.health-copy h2 {
  color: var(--color-text);
  font-size: 15px;
  font-weight: 750;
}

.health-copy p {
  margin-top: 3px;
  color: var(--color-muted);
  font-size: 12px;
  line-height: 1.45;
}

.health-badge {
  flex: 0 0 auto;
  padding: 4px 9px;
  color: var(--color-success);
  background: rgb(123 216 143 / 9%);
  border-radius: 999px;
  font-size: 11px;
  font-weight: 750;
}

.is-active .health-badge {
  color: var(--color-accent);
  background: var(--color-accent-soft);
}

.is-attention .health-badge {
  color: var(--color-warning);
  background: rgb(240 201 138 / 9%);
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 24px;
}

.stat-card {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 132px;
  flex-direction: column;
  padding: 18px;
  overflow: hidden;
  background: var(--color-surface);
  border: 1px solid var(--color-border-soft);
  border-radius: var(--radius-lg);
}

.stat-card::before {
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: var(--color-accent);
  content: '';
}

.stat-card.accent-library::before {
  background: #64b5f6;
}

.stat-card.accent-imports::before {
  background: var(--color-accent);
}

.stat-card.accent-providers::before {
  background: var(--color-success);
}

.stat-card.accent-users::before {
  background: #ba68c8;
}

.stat-label {
  color: var(--color-muted);
  font-size: 12px;
  font-weight: 700;
}

.stat-value {
  margin-top: 8px;
  color: var(--color-text);
  font-size: 31px;
  font-weight: 800;
  line-height: 1.1;
  letter-spacing: -0.03em;
}

.stat-value-total {
  color: var(--color-faint);
  font-size: 18px;
  font-weight: 600;
  letter-spacing: 0;
}

.stat-detail {
  margin-top: auto;
  padding-top: 12px;
  color: var(--color-faint);
  font-size: 11px;
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-flags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.stat-flag {
  font-weight: 650;
}

.stat-flag.active {
  color: #64b5f6;
}

.stat-flag.error {
  color: #ff8a80;
}

.workspace {
  display: grid;
  grid-template-columns: minmax(0, 1.75fr) minmax(280px, 1fr);
  align-items: start;
  gap: 20px;
}

.panel {
  min-width: 0;
  padding: 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-border-soft);
  border-radius: var(--radius-lg);
}

.section-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 18px;
}

.section-header h2 {
  color: var(--color-text);
  font-size: 15px;
  font-weight: 750;
}

.section-subtitle {
  margin-top: 4px;
  color: var(--color-faint);
  font-size: 11px;
  line-height: 1.5;
}

.section-actions {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.section-count {
  flex: 0 0 auto;
  padding: 3px 8px;
  color: var(--color-muted);
  background: var(--color-bg-elevated);
  border-radius: 999px;
  font-size: 11px;
  white-space: nowrap;
}

.clear-history-btn,
.clear-cancel-btn,
.confirm-clear-btn {
  min-height: 30px;
  padding: 5px 9px;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 11px;
  font-weight: 700;
}

.clear-history-btn,
.confirm-clear-btn {
  color: #ff9b9b;
  background: rgb(255 107 107 / 7%);
  border: 1px solid var(--color-danger-border);
}

.clear-history-btn:hover:not(:disabled),
.confirm-clear-btn:hover:not(:disabled) {
  background: rgb(255 107 107 / 14%);
  border-color: #8a3a3a;
}

.clear-cancel-btn {
  color: var(--color-muted);
  background: transparent;
  border: 1px solid var(--color-border);
}

.clear-history-btn:disabled,
.clear-cancel-btn:disabled,
.confirm-clear-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.clear-confirmation {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  padding: 11px 12px;
  background: rgb(255 107 107 / 5%);
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius-sm);
}

.clear-confirmation p {
  color: var(--color-muted);
  font-size: 12px;
  line-height: 1.5;
}

.clear-confirmation-actions {
  display: flex;
  flex: 0 0 auto;
  gap: 7px;
}

.clear-jobs-notice,
.clear-jobs-error {
  margin-bottom: 12px;
  font-size: 12px;
  line-height: 1.5;
}

.clear-jobs-notice {
  color: var(--color-success);
}

.clear-jobs-error {
  color: var(--color-danger);
}

.inline-warning {
  margin-bottom: 12px;
  padding: 10px 12px;
  color: var(--color-warning);
  background: #2a2115;
  border: 1px solid #5a4320;
  border-radius: var(--radius-sm);
  font-size: 12px;
}

.jobs-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.job-card {
  min-width: 0;
  padding: 13px 14px;
  background: var(--color-bg-elevated);
  border: 1px solid var(--color-border-soft);
  border-radius: var(--radius-md);
}

.job-topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.job-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 750;
}

.status-dot {
  width: 5px;
  height: 5px;
  background: currentColor;
  border-radius: 50%;
}

.job-status.status-ok {
  color: var(--color-success);
  background: rgb(123 216 143 / 8%);
}

.job-status.status-running {
  color: #64b5f6;
  background: rgb(100 181 246 / 9%);
}

.job-status.status-error {
  color: #ff8a80;
  background: rgb(255 138 128 / 8%);
}

.job-status.status-cancelled {
  color: var(--color-warning);
  background: rgb(240 201 138 / 8%);
}

.job-status.status-pending {
  color: var(--color-muted);
  background: var(--color-surface-hover);
}

.job-date {
  flex: 0 0 auto;
  color: var(--color-faint);
  font-size: 11px;
}

.job-path {
  margin-bottom: 10px;
  color: var(--color-text-secondary);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.job-progress-cell {
  min-width: 0;
}

.job-error {
  display: flex;
  gap: 6px;
  margin-top: 9px;
  padding-top: 9px;
  color: #ff8a80;
  border-top: 1px solid var(--color-danger-border);
  font-size: 11px;
  line-height: 1.45;
}

.job-error strong {
  flex: 0 0 auto;
}

.job-error span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.empty-state {
  padding: 34px 12px;
  color: var(--color-faint);
  border: 1px dashed var(--color-border);
  border-radius: var(--radius-md);
  font-size: 12px;
  text-align: center;
}

.storage-bars {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.storage-row-header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 7px;
}

.storage-provider {
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 650;
  overflow: hidden;
  text-overflow: ellipsis;
  text-transform: capitalize;
  white-space: nowrap;
}

.storage-count {
  flex: 0 0 auto;
  color: var(--color-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.storage-bar-track {
  height: 7px;
  overflow: hidden;
  background: var(--color-bg-elevated);
  border-radius: 999px;
}

.storage-bar-fill {
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, var(--color-accent), #64b5f6);
  border-radius: inherit;
  transform-origin: left;
  transition: transform 0.25s ease;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1180px) {
  .stats-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .workspace {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .system-view {
    padding: 20px;
  }

  .page-header {
    flex-direction: column;
    gap: 16px;
  }

  .header-actions {
    width: 100%;
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
  }
}

@media (max-width: 560px) {
  .system-view {
    padding: 16px;
  }

  h1 {
    font-size: 23px;
  }

  .header-actions {
    align-items: stretch;
    flex-direction: column;
  }

  .last-updated {
    white-space: normal;
  }

  .refresh-btn {
    width: 100%;
  }

  .health-banner {
    align-items: flex-start;
    padding: 15px;
  }

  .health-badge {
    display: none;
  }

  .stats-grid {
    gap: 10px;
  }

  .stat-card {
    min-height: 122px;
    padding: 14px;
  }

  .stat-value {
    font-size: 26px;
  }

  .stat-value-total {
    font-size: 15px;
  }

  .panel {
    padding: 16px;
  }

  .clear-confirmation {
    align-items: stretch;
    flex-direction: column;
  }

  .clear-confirmation-actions {
    justify-content: flex-end;
  }

  .error-card {
    align-items: stretch;
    flex-direction: column;
  }
}

@media (prefers-reduced-motion: reduce) {
  .refresh-btn,
  .error-action,
  .clear-history-btn,
  .clear-cancel-btn,
  .confirm-clear-btn,
  .storage-bar-fill {
    transition: none;
  }

  .spinning,
  .loading-spinner {
    animation: none;
  }
}
</style>
