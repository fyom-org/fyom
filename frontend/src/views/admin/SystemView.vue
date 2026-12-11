<template>
  <main class="system-view">
    <header class="page-header">
      <div>
        <h1>{{ $t('admin.system.title') }}</h1>
        <p class="page-subtitle">
          {{ $t('admin.system.subtitle') }}
        </p>
      </div>

      <button type="button" class="refresh-btn" :disabled="loading" @click="loadSystemData">
        {{ loading ? $t('common.loading') : $t('common.reload') }}
      </button>
    </header>

    <div v-if="loading && !stats" class="loading">{{ $t('admin.system.loadingSystemHealth') }}</div>

    <div v-else-if="error" class="error-card" role="alert">
      <div>
        <strong>{{ $t('admin.system.unableToLoad') }}</strong>
        <p>{{ error }}</p>
      </div>

      <button type="button" class="error-action" @click="loadSystemData">
        {{ $t('common.retry') }}
      </button>
    </div>

    <template v-else-if="stats">
      <section class="stats-grid" aria-label="System statistics">
        <article class="stat-card">
          <div class="stat-value">
            {{ stats.library.total_items }}
          </div>
          <div class="stat-label">{{ $t('admin.system.libraryItems') }}</div>
          <div class="stat-detail">
            {{ stats.library.movies }} {{ $t('admin.libraries.statsMovies') }} ·
            {{ stats.library.shows }} {{ $t('admin.libraries.statsShows') }} ·
            {{ stats.library.episodes }} {{ $t('admin.libraries.statsEpisodes') }}
          </div>
        </article>

        <article class="stat-card">
          <div class="stat-value" :class="{ warn: stats.imports.error > 0 }">
            {{ stats.imports.done }}/{{ stats.imports.total }}
          </div>
          <div class="stat-label">{{ $t('admin.system.importsCompleted') }}</div>
          <div v-if="stats.imports.running > 0" class="stat-detail">
            {{ stats.imports.running }} {{ $t('admin.system.running') }}
          </div>
          <div v-if="stats.imports.error > 0" class="stat-detail error-text">
            {{ stats.imports.error }} {{ $t('admin.system.failed') }}
          </div>
          <div v-if="stats.imports.running === 0 && stats.imports.error === 0" class="stat-detail">
            {{ $t('admin.system.noImportIssues') }}
          </div>
        </article>

        <article class="stat-card">
          <div class="stat-value">{{ stats.providers.enabled }}/{{ stats.providers.total }}</div>
          <div class="stat-label">{{ $t('admin.system.providersActive') }}</div>
          <div class="stat-detail">
            {{ providerTypesLabel }}
          </div>
        </article>

        <article class="stat-card">
          <div class="stat-value">
            {{ stats.users.total }}
          </div>
          <div class="stat-label">{{ $t('admin.system.users') }}</div>
          <div class="stat-detail">
            {{ stats.users.admins }} {{ $t('admin.system.adminCount', stats.users.admins) }}
          </div>
        </article>
      </section>

      <section class="section">
        <div class="section-header">
          <div>
            <h2>{{ $t('admin.system.recentImports') }}</h2>
            <p class="section-subtitle">
              {{ $t('admin.system.recentImportsHint') }}
            </p>
          </div>

          <span v-if="jobsTotal > jobs.length" class="count">
            {{ jobsTotal }} {{ $t('admin.system.total') }}
          </span>
        </div>

        <div v-if="jobsError" class="inline-warning" role="status">
          {{ jobsError }}
        </div>

        <div v-if="jobs.length > 0" class="jobs-list">
          <article v-for="job in jobs" :key="job.id" class="job-row">
            <span class="job-status" :class="statusClass(job.status)">
              {{ statusLabel(job.status) }}
            </span>

            <span class="job-path" :title="job.source_path || $t('admin.system.unknownSourcePath')">
              {{ job.source_path || $t('admin.system.unknownSourcePath') }}
            </span>

            <span class="job-progress-cell">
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
            </span>

            <span class="job-date">
              {{ formatDate(job.created_at) }}
            </span>

            <span
              v-if="job.error_msg"
              class="job-error"
              :title="job.error_msg"
              :aria-label="$t('admin.system.importJobError')"
            >
              {{ $t('admin.system.warning') }}
            </span>
          </article>
        </div>

        <p v-else-if="!jobsError" class="empty">{{ $t('admin.system.noImportJobs') }}</p>
      </section>

      <section class="section">
        <div class="section-header">
          <div>
            <h2>{{ $t('admin.system.storageDistribution') }}</h2>
            <p class="section-subtitle">{{ $t('admin.system.storageHint') }}</p>
          </div>
        </div>

        <div v-if="storageRows.length > 0" class="storage-bars">
          <div v-for="row in storageRows" :key="row.provider" class="storage-row">
            <span class="storage-provider">
              {{ row.provider }}
            </span>

            <div class="storage-bar-track" aria-hidden="true">
              <div class="storage-bar-fill" :style="{ transform: `scaleX(${row.ratio})` }"></div>
            </div>

            <span class="storage-count"> {{ row.count }} {{ $t('admin.media.itemsCount') }} </span>
          </div>
        </div>

        <p v-else class="empty">{{ $t('admin.system.noStorageData') }}</p>
      </section>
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
const { formatDateTime: formatDateTimeForLocale } = useLocaleFormat();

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
}

const stats = ref<Stats | null>(null);
const jobs = ref<Job[]>([]);
const jobsTotal = ref(0);
const loading = ref(true);
const error = ref('');
const jobsError = ref('');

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

const storageRows = computed<StorageRow[]>(() => {
  const currentStats = stats.value;

  if (!currentStats) return [];

  return Object.entries(currentStats.storage)
    .map(([provider, count]) => ({
      provider,
      count,
      ratio: safeRatio(count, currentStats.library.total_items),
    }))
    .sort((a, b) => b.count - a.count);
});

onMounted(() => {
  void loadSystemData();
});

onBeforeUnmount(() => {
  systemViewDisposed = true;
  stopJobsPolling();
});

function hasActiveImportJob(): boolean {
  return jobs.value.some(
    (job) =>
      !['done', 'completed', 'success', 'error', 'failed', 'cancelled'].includes(
        job.status.toLowerCase()
      )
  );
}

// While any listed import is still running, keep the recent-imports list
// (and the import counters above it) fresh instead of freezing at load.
function syncJobsPolling(): void {
  if (systemViewDisposed || !hasActiveImportJob()) {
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
  try {
    stats.value = await fetchStats();
    const recentJobs = await fetchRecentJobs();
    if (systemViewDisposed) return;
    jobs.value = recentJobs.items;
    jobsTotal.value = recentJobs.total;
  } catch {
    stopJobsPolling();
    return;
  }
  syncJobsPolling();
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
    authFailureMode: 'forbidden',
  });

  return normalizeStats(response.data);
}

async function fetchRecentJobs(): Promise<JobsResponse> {
  try {
    const response = await authRequest.get<ApiEnvelope<JobsResponse>>('/admin/import-jobs', {
      params: {
        limit: 5,
      },
      authFailureMode: 'forbidden',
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
  padding: 24px;
  box-sizing: border-box;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 24px;
}

h1 {
  margin: 0;
  color: #e0e0e0;
  font-size: 24px;
  font-weight: 800;
}

.page-subtitle {
  margin: 6px 0 0;
  color: #666688;
  font-size: 13px;
  line-height: 1.45;
}

.refresh-btn,
.error-action {
  padding: 8px 14px;
  color: #fff;
  background: #6c63ff;
  border: 0;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 700;
  transition:
    background-color 0.15s ease,
    opacity 0.15s ease;
}

.refresh-btn:hover:not(:disabled),
.error-action:hover {
  background: #5a52e0;
}

.refresh-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.loading {
  padding: 48px 0;
  color: #555577;
  text-align: center;
  font-size: 14px;
}

.error-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px;
  color: #ffb3b3;
  background: #2a1a1a;
  border: 1px solid #5a2a2a;
  border-radius: 12px;
  font-size: 14px;
}

.error-card strong {
  display: block;
  color: #ffd0d0;
  margin-bottom: 4px;
}

.error-card p {
  margin: 0;
  line-height: 1.45;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 16px;
  margin-bottom: 32px;
}

.stat-card {
  padding: 20px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 12px;
}

.stat-value {
  color: #e0e0e0;
  font-size: 34px;
  font-weight: 800;
  line-height: 1;
}

.stat-value.warn {
  color: #ff9800;
}

.stat-label {
  margin-top: 8px;
  color: #8888aa;
  font-size: 13px;
  font-weight: 700;
}

.stat-detail {
  margin-top: 8px;
  color: #555577;
  font-size: 12px;
  line-height: 1.45;
}

.error-text {
  color: #ff6b6b;
}

.section {
  margin-bottom: 32px;
}

.section-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
}

h2 {
  margin: 0;
  color: #c0c0d0;
  font-size: 17px;
  font-weight: 800;
}

.section-subtitle {
  margin: 4px 0 0;
  color: #555577;
  font-size: 12px;
  line-height: 1.45;
}

.count {
  flex: 0 0 auto;
  color: #555577;
  font-size: 12px;
}

.inline-warning {
  margin-bottom: 12px;
  padding: 10px 12px;
  color: #ffcc80;
  background: #2a2115;
  border: 1px solid #5a4320;
  border-radius: 8px;
  font-size: 12px;
  line-height: 1.45;
}

.jobs-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.job-row {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr) 150px 120px 72px;
  align-items: center;
  gap: 12px;
  padding: 11px 14px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 8px;
  font-size: 13px;
}

.job-status {
  font-size: 12px;
  font-weight: 800;
}

.job-status.status-ok {
  color: #4caf50;
}

.job-status.status-running {
  color: #2196f3;
}

.job-status.status-error {
  color: #ff6b6b;
}

.job-status.status-cancelled {
  color: #ff9800;
}

.job-status.status-pending {
  color: #666688;
}

.job-path {
  min-width: 0;
  color: #aaaacc;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.job-progress-cell {
  min-width: 0;
}

.job-date {
  color: #555577;
  font-size: 12px;
  text-align: right;
}

.job-error {
  color: #ff9800;
  cursor: help;
  font-size: 12px;
  text-align: right;
}

.empty {
  padding: 40px 0;
  color: #555577;
  text-align: center;
  font-size: 14px;
}

.storage-bars {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.storage-row {
  display: grid;
  grid-template-columns: 100px minmax(0, 1fr) 90px;
  align-items: center;
  gap: 12px;
}

.storage-provider {
  color: #aaaacc;
  font-size: 13px;
  text-transform: capitalize;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.storage-bar-track {
  height: 8px;
  overflow: hidden;
  background: #1a1a2e;
  border-radius: 999px;
}

.storage-bar-fill {
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, #6c63ff, #2196f3);
  border-radius: inherit;
  transform-origin: left;
  transition: transform 0.3s ease;
}

.storage-count {
  color: #555577;
  font-size: 12px;
  text-align: right;
}

@media (max-width: 820px) {
  .system-view {
    padding: 18px;
  }

  .page-header,
  .section-header,
  .error-card {
    flex-direction: column;
  }

  .refresh-btn,
  .error-action {
    width: 100%;
  }

  .job-row {
    grid-template-columns: 1fr;
    gap: 6px;
  }

  .job-progress-cell,
  .job-date,
  .job-error {
    text-align: left;
  }

  .storage-row {
    grid-template-columns: 1fr;
    gap: 6px;
  }

  .storage-count {
    text-align: left;
  }
}

@media (prefers-reduced-motion: reduce) {
  .refresh-btn,
  .error-action,
  .storage-bar-fill {
    transition: none;
  }
}
</style>
