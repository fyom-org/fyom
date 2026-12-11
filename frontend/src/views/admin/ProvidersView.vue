<template>
  <div class="admin-page">
    <div class="page-header">
      <div>
        <h1>{{ $t('admin.providers.title') }}</h1>
        <p class="page-subtitle">{{ $t('admin.providers.subtitle') }}</p>
      </div>

      <div class="header-actions">
        <button type="button" class="ghost-btn" :disabled="loading" @click="fetchProviders">
          {{ loading ? $t('common.loading') : $t('common.reload') }}
        </button>
        <button type="button" class="add-btn" :disabled="loading || saving" @click="toggleForm">
          {{ showForm ? $t('common.cancel') : $t('admin.providers.addProvider') }}
        </button>
      </div>
    </div>

    <div v-if="error && !showForm" class="error-banner" role="alert">
      <span>{{ error }}</span>
      <button type="button" class="error-action" @click="error = ''">
        {{ $t('common.dismiss') }}
      </button>
    </div>

    <section
      v-if="!loading && providers.length > 0"
      class="stats-grid"
      aria-label="Storage providers statistics"
    >
      <article class="stat-card">
        <div class="stat-value">{{ providerStats.total }}</div>
        <div class="stat-label">{{ $t('admin.providers.statTotal') }}</div>
      </article>
      <article class="stat-card">
        <div class="stat-value">{{ providerStats.enabled }}</div>
        <div class="stat-label">{{ $t('admin.providers.statEnabled') }}</div>
      </article>
      <article class="stat-card">
        <div class="stat-value">{{ providerStats.s3 }}</div>
        <div class="stat-label">{{ $t('admin.providers.statS3') }}</div>
      </article>
      <article class="stat-card">
        <div class="stat-value">{{ providerStats.items }}</div>
        <div class="stat-label">{{ $t('admin.providers.statItems') }}</div>
      </article>
    </section>

    <div v-if="showForm" class="form-card">
      <h2 class="form-title">
        {{ editingId ? $t('admin.providers.editTitle') : $t('admin.providers.createTitle') }}
      </h2>

      <div class="form-grid">
        <div class="field">
          <label for="provider-id">{{ $t('admin.providers.providerId') }}</label>
          <input
            v-if="!editingId"
            id="provider-id"
            ref="idInput"
            v-model.trim="form.id"
            :placeholder="$t('admin.providers.providerIdPlaceholder')"
            :disabled="saving"
            autocomplete="off"
            spellcheck="false"
          />
          <span v-else class="readonly-value">{{ form.id }}</span>
          <p class="field-hint">{{ $t('admin.providers.idHint') }}</p>
        </div>

        <div class="field">
          <label for="provider-type">{{ $t('admin.providers.type') }}</label>
          <select v-if="!editingId" id="provider-type" v-model="form.type" :disabled="saving">
            <option value="s3">{{ $t('admin.providers.typeS3') }}</option>
            <option value="remote_fyom" disabled>{{ $t('admin.providers.typeRemoteSoon') }}</option>
          </select>
          <span v-else class="readonly-value">{{ typeLabel(form.type) }}</span>
        </div>

        <div class="field">
          <label for="provider-display-name">{{ $t('admin.providers.displayName') }}</label>
          <input
            id="provider-display-name"
            v-model.trim="form.display_name"
            :placeholder="$t('admin.providers.displayNamePlaceholder')"
            :disabled="saving"
          />
        </div>

        <div class="field">
          <span class="field-label">{{ $t('admin.providers.enabledLabel') }}</span>
          <label class="switch-field">
            <input v-model="form.enabled" type="checkbox" :disabled="saving" />
            <span>{{ form.enabled ? $t('common.enabled') : $t('common.disabled') }}</span>
          </label>
        </div>
      </div>

      <template v-if="form.type === 's3'">
        <div class="form-grid">
          <div class="field">
            <label for="provider-bucket">{{ $t('admin.providers.bucket') }} *</label>
            <input
              id="provider-bucket"
              v-model.trim="form.bucket"
              :placeholder="$t('admin.providers.bucketPlaceholder')"
              :disabled="saving"
              autocomplete="off"
              spellcheck="false"
            />
          </div>

          <div class="field">
            <label for="provider-region">{{ $t('admin.providers.region') }} *</label>
            <input
              id="provider-region"
              v-model.trim="form.region"
              :placeholder="$t('admin.providers.regionPlaceholder')"
              :disabled="saving"
              autocomplete="off"
              spellcheck="false"
            />
          </div>

          <div class="field">
            <label for="provider-access-key-id">{{ $t('admin.providers.accessKeyId') }} *</label>
            <input
              id="provider-access-key-id"
              v-model.trim="form.accessKeyId"
              :placeholder="$t('admin.providers.accessKeyIdPlaceholder')"
              :disabled="saving"
              autocomplete="off"
              spellcheck="false"
            />
          </div>

          <div class="field">
            <label for="provider-secret-access-key"
              >{{ $t('admin.providers.secretAccessKey') }} *</label
            >
            <input
              id="provider-secret-access-key"
              v-model="form.secretAccessKey"
              type="password"
              :placeholder="editingId ? $t('admin.providers.secretPlaceholderKeep') : ''"
              :disabled="saving"
              autocomplete="new-password"
            />
            <p v-if="editingId" class="field-hint">{{ $t('admin.providers.secretKeepHint') }}</p>
          </div>
        </div>

        <details class="advanced-options" :open="hasAdvancedValues">
          <summary>{{ $t('admin.providers.advancedOptions') }}</summary>
          <div class="form-grid">
            <div class="field">
              <label for="provider-endpoint">{{ $t('admin.providers.endpoint') }}</label>
              <input
                id="provider-endpoint"
                v-model.trim="form.endpoint"
                :placeholder="$t('admin.providers.endpointPlaceholder')"
                :disabled="saving"
                autocomplete="off"
                spellcheck="false"
              />
            </div>

            <div class="field">
              <label for="provider-path-prefix">{{ $t('admin.providers.pathPrefix') }}</label>
              <input
                id="provider-path-prefix"
                v-model.trim="form.pathPrefix"
                :placeholder="$t('admin.providers.pathPrefixPlaceholder')"
                :disabled="saving"
                autocomplete="off"
                spellcheck="false"
              />
            </div>

            <div class="field">
              <label for="provider-cdn-base-url">{{ $t('admin.providers.cdnBaseUrl') }}</label>
              <input
                id="provider-cdn-base-url"
                v-model.trim="form.cdnBaseUrl"
                :placeholder="$t('admin.providers.cdnBaseUrlPlaceholder')"
                :disabled="saving"
                autocomplete="off"
                spellcheck="false"
              />
            </div>

            <div class="field">
              <label for="provider-session-token">{{ $t('admin.providers.sessionToken') }}</label>
              <input
                id="provider-session-token"
                v-model="form.sessionToken"
                type="password"
                :placeholder="editingId ? $t('admin.providers.secretPlaceholderKeep') : ''"
                :disabled="saving"
                autocomplete="new-password"
              />
              <p v-if="editingId" class="field-hint">
                {{ $t('admin.providers.sessionTokenKeepHint') }}
              </p>
            </div>

            <div class="field">
              <label for="provider-sign-url-expire">{{
                $t('admin.providers.signUrlExpire')
              }}</label>
              <input
                id="provider-sign-url-expire"
                v-model.trim="form.signUrlExpire"
                type="number"
                min="0"
                max="168"
                step="1"
                :placeholder="$t('admin.providers.signUrlExpirePlaceholder')"
                :disabled="saving"
              />
              <p class="field-hint">{{ $t('admin.providers.signUrlExpireHint') }}</p>
            </div>

            <div class="field">
              <label for="provider-force-path-style">{{
                $t('admin.providers.forcePathStyle')
              }}</label>
              <select
                id="provider-force-path-style"
                v-model="form.forcePathStyle"
                :disabled="saving"
              >
                <option value="auto">{{ $t('admin.providers.forcePathStyleAuto') }}</option>
                <option value="force">{{ $t('admin.providers.forcePathStyleOn') }}</option>
                <option value="off">{{ $t('admin.providers.forcePathStyleOff') }}</option>
              </select>
            </div>
          </div>
        </details>
      </template>

      <div v-else class="field">
        <label for="provider-config-raw">{{ $t('admin.providers.configJson') }}</label>
        <textarea
          id="provider-config-raw"
          v-model="form.configRaw"
          rows="6"
          :disabled="saving"
          spellcheck="false"
        />
      </div>

      <p v-if="formError" class="error-text" role="alert">{{ formError }}</p>

      <div class="form-actions">
        <button type="button" class="ghost-btn" :disabled="saving" @click="closeForm">
          {{ $t('common.cancel') }}
        </button>
        <button type="button" class="submit-btn" :disabled="saving" @click="submitForm">
          {{
            saving
              ? $t('common.saving')
              : editingId
                ? $t('admin.providers.saveButton')
                : $t('admin.providers.createButton')
          }}
        </button>
      </div>
    </div>

    <div v-if="providers.length > 0" class="toolbar">
      <input
        v-model.trim="searchQuery"
        class="search-input"
        type="search"
        :placeholder="$t('admin.providers.searchPlaceholder')"
        :aria-label="$t('admin.providers.searchPlaceholder')"
      />
      <select v-model="typeFilter" class="type-filter" :aria-label="$t('admin.providers.type')">
        <option value="all">{{ $t('admin.providers.filterAll') }}</option>
        <option value="local">{{ $t('admin.providers.typeLocal') }}</option>
        <option value="s3">{{ $t('admin.providers.typeS3') }}</option>
        <option value="remote_fyom">{{ $t('admin.providers.typeRemote') }}</option>
      </select>
    </div>

    <div v-if="loading" class="loading">{{ $t('common.loading') }}</div>

    <template v-else-if="providers.length > 0">
      <div v-if="filteredProviders.length > 0" class="provider-list">
        <article
          v-for="provider in filteredProviders"
          :key="provider.id"
          class="provider-card"
          :class="{ 'is-disabled': !provider.enabled, 'is-builtin': isBuiltin(provider) }"
        >
          <div class="provider-card-head">
            <div class="provider-title">
              <h3 class="provider-name">{{ provider.display_name }}</h3>
              <span v-if="isBuiltin(provider)" class="badge badge-builtin">{{
                $t('admin.providers.typeBuiltin')
              }}</span>
              <span class="badge">{{ typeLabel(provider.type) }}</span>
              <span
                v-if="provider.config_valid === false"
                class="badge badge-invalid"
                :title="provider.config_error"
              >
                {{ $t('admin.providers.configInvalid') }}
              </span>
              <span
                v-if="provider.type === 's3' && isPathStyleForced(provider.config)"
                class="badge"
              >
                {{ $t('admin.providers.pathStyleForced') }}
              </span>
            </div>

            <span class="status-pill" :class="{ on: provider.enabled }">
              <span class="status-dot" aria-hidden="true"></span>
              {{ provider.enabled ? $t('common.enabled') : $t('common.disabled') }}
            </span>
          </div>

          <p class="provider-summary">
            <span class="provider-id">{{ provider.id }}</span>
            <template v-if="providerSummary(provider)">
              &middot; {{ providerSummary(provider) }}
            </template>
          </p>

          <p class="provider-usage">
            <span
              >{{ formatNumber(provider.item_count ?? 0) }}
              {{ $t('admin.providers.itemsCount') }}</span
            >
            <span
              >{{ formatNumber(provider.library_count ?? 0) }}
              {{ $t('admin.providers.librariesCount') }}</span
            >
            <span v-if="provider.updated_at" class="muted">
              {{ $t('admin.providers.updatedAt', { date: formatDate(provider.updated_at) }) }}
            </span>
          </p>

          <p v-if="provider.config_valid === false && provider.config_error" class="config-error">
            {{ provider.config_error }}
          </p>

          <div v-if="!isBuiltin(provider)" class="provider-actions">
            <button
              type="button"
              class="action-btn"
              :disabled="isProviderBusy(provider.id)"
              @click="openEdit(provider)"
            >
              {{ $t('admin.providers.editProvider') }}
            </button>
            <button
              type="button"
              class="action-btn"
              :disabled="isProviderBusy(provider.id)"
              @click="toggleEnabled(provider)"
            >
              {{
                togglePendingId === provider.id
                  ? $t('common.saving')
                  : provider.enabled
                    ? $t('admin.providers.disableAction')
                    : $t('admin.providers.enableAction')
              }}
            </button>
            <button
              type="button"
              class="action-btn danger"
              :disabled="isProviderBusy(provider.id) || (provider.item_count ?? 0) > 0"
              :title="
                (provider.item_count ?? 0) > 0
                  ? $t('admin.providers.deleteBlockedItems')
                  : undefined
              "
              @click="deleteProvider(provider)"
            >
              {{ deletePendingId === provider.id ? $t('common.deleting') : $t('common.delete') }}
            </button>
          </div>
        </article>
      </div>

      <p v-else class="empty-text">{{ $t('admin.providers.noResults') }}</p>
    </template>

    <p v-else-if="!loading" class="empty-text">{{ $t('admin.providers.noProviders') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { authRequest } from '@/api/request';
import { getSafeApiErrorMessage, isUnauthorizedOrForbidden } from '@/lib/api/errors';
import { useNotifications } from '@/composables/useNotifications';
import { useLocaleFormat } from '@/composables/useLocaleFormat';
import {
  REDACTED_SECRET,
  buildS3ConfigJson,
  missingS3Fields,
  parseProviderConfig,
  s3ConfigSummary,
  s3FormFieldsFromConfig,
  type ForcePathStyleSelection,
  isPathStyleForced,
  type S3RequiredField,
} from '@/lib/providerConfig';
import type { ApiEnvelope } from '@/api/types';

const { t } = useI18n();
const { confirmDialog, notifySuccess } = useNotifications();
const { formatNumber, formatDateTime } = useLocaleFormat();

type ProviderType = 's3' | 'remote_fyom' | 'local' | string;

interface Provider {
  id: string;
  type: ProviderType;
  display_name: string;
  config: unknown;
  enabled: boolean;
  created_at?: string;
  updated_at?: string;
  config_valid?: boolean;
  config_error?: string;
  item_count?: number;
  library_count?: number;
}

interface ProviderForm {
  id: string;
  type: ProviderType;
  display_name: string;
  enabled: boolean;
  bucket: string;
  region: string;
  accessKeyId: string;
  secretAccessKey: string;
  endpoint: string;
  sessionToken: string;
  signUrlExpire: string;
  pathPrefix: string;
  cdnBaseUrl: string;
  forcePathStyle: ForcePathStyleSelection;
  configRaw: string;
}

const providers = ref<Provider[]>([]);
const loading = ref(true);
const saving = ref(false);
const error = ref('');
const formError = ref('');
const showForm = ref(false);
const editingId = ref('');
const togglePendingId = ref('');
const deletePendingId = ref('');
const searchQuery = ref('');
const typeFilter = ref('all');
const idInput = ref<HTMLInputElement | null>(null);

const form = reactive<ProviderForm>(createEmptyForm());

// True while editing a provider whose stored secret is only available in
// redacted form; a blank secret field then means "keep the stored secret".
const keepStoredSecret = ref(false);

const hasAdvancedValues = computed(() =>
  Boolean(
    form.endpoint ||
    form.pathPrefix ||
    form.cdnBaseUrl ||
    form.sessionToken ||
    form.signUrlExpire ||
    form.forcePathStyle !== 'auto'
  )
);

const providerStats = computed(() => ({
  total: providers.value.length,
  enabled: providers.value.filter((p) => p.enabled).length,
  s3: providers.value.filter((p) => p.type === 's3').length,
  items: providers.value.reduce((sum, p) => sum + (p.item_count ?? 0), 0),
}));

const filteredProviders = computed(() => {
  const query = searchQuery.value.toLowerCase();
  const matched = providers.value.filter((provider) => {
    if (typeFilter.value !== 'all' && provider.type !== typeFilter.value) return false;
    if (!query) return true;
    const haystack = [provider.display_name, provider.id, ...s3ConfigSummary(provider.config)]
      .join(' ')
      .toLowerCase();
    return haystack.includes(query);
  });

  return [...matched].sort((a, b) => {
    const localFirst = Number(isBuiltin(b)) - Number(isBuiltin(a));
    if (localFirst !== 0) return localFirst;
    const enabledFirst = Number(b.enabled) - Number(a.enabled);
    if (enabledFirst !== 0) return enabledFirst;
    return a.display_name.localeCompare(b.display_name);
  });
});

function createEmptyForm(): ProviderForm {
  return {
    id: '',
    type: 's3',
    display_name: '',
    enabled: true,
    bucket: '',
    region: '',
    accessKeyId: '',
    secretAccessKey: '',
    endpoint: '',
    pathPrefix: '',
    cdnBaseUrl: '',
    forcePathStyle: 'auto',
    sessionToken: '',
    signUrlExpire: '',
    configRaw: '',
  };
}

function resetForm(): void {
  Object.assign(form, createEmptyForm());
  editingId.value = '';
  keepStoredSecret.value = false;
  formError.value = '';
}

function closeForm(): void {
  showForm.value = false;
  resetForm();
}

async function toggleForm(): Promise<void> {
  error.value = '';
  if (showForm.value) {
    closeForm();
    return;
  }
  resetForm();
  showForm.value = true;
  await nextTick();
  idInput.value?.focus();
}

function openEdit(provider: Provider): void {
  if (isBuiltin(provider)) return;

  resetForm();
  editingId.value = provider.id;
  form.id = provider.id;
  form.type = provider.type;
  form.display_name = provider.display_name;
  form.enabled = provider.enabled;

  if (provider.type === 's3') {
    Object.assign(form, s3FormFieldsFromConfig(provider.config));
    keepStoredSecret.value =
      parseProviderConfig(provider.config).secret_access_key === REDACTED_SECRET;
  } else {
    form.configRaw =
      typeof provider.config === 'string'
        ? provider.config
        : JSON.stringify(provider.config ?? {}, null, 2);
  }

  showForm.value = true;
}

function isBuiltin(provider: Provider): boolean {
  return provider.id === 'local';
}

function isProviderBusy(id: string): boolean {
  return togglePendingId.value === id || deletePendingId.value === id || saving.value;
}

function typeLabel(type: ProviderType): string {
  switch (type) {
    case 'local':
      return t('admin.providers.typeLocal');
    case 's3':
      return t('admin.providers.typeS3');
    case 'remote_fyom':
      return t('admin.providers.typeRemote');
    default:
      return type;
  }
}

function providerSummary(provider: Provider): string {
  if (provider.type !== 's3') return '';
  return s3ConfigSummary(provider.config).join(' · ');
}

function formatDate(iso: string): string {
  return formatDateTime(iso, '—');
}

async function fetchProviders(): Promise<void> {
  loading.value = true;
  error.value = '';

  try {
    const res = await authRequest.get<ApiEnvelope<Provider[]>>('/admin/providers', {
      authFailureMode: 'forbidden',
    });
    providers.value = Array.isArray(res.data.data) ? res.data.data : [];
  } catch (err: unknown) {
    if (isUnauthorizedOrForbidden(err)) {
      error.value = t('admin.providers.noPermission');
      return;
    }
    console.error('[providers] fetchProviders failed:', err);
    error.value = t('admin.providers.loadFailed');
  } finally {
    loading.value = false;
  }
}

const MISSING_FIELD_KEYS: Record<S3RequiredField, string> = {
  bucket: 'admin.providers.bucketRequired',
  region: 'admin.providers.regionRequired',
  accessKeyId: 'admin.providers.accessKeyIdRequired',
  secretAccessKey: 'admin.providers.secretAccessKeyRequired',
};

function validateForm(): string {
  if (!editingId.value) {
    if (!form.id) return t('admin.providers.providerIdRequired');
    if (form.id.includes(' ') || form.id.length > 64) return t('admin.providers.idInvalid');
    if (providers.value.some((p) => p.id === form.id)) return t('admin.providers.idDuplicate');
  }

  if (!form.display_name) return t('admin.providers.displayNameRequired');
  if (form.display_name.length > 128) return t('admin.providers.displayNameTooLong');

  if (form.type === 's3') {
    const secretSatisfied = Boolean(editingId.value) && keepStoredSecret.value;
    const missing = missingS3Fields(form, secretSatisfied);
    if (missing[0]) return t(MISSING_FIELD_KEYS[missing[0]]);

    for (const url of [form.endpoint, form.cdnBaseUrl]) {
      if (url && !/^https?:\/\//i.test(url)) return t('admin.providers.endpointInvalid');
    }

    if (form.signUrlExpire && !/^\d+$/.test(form.signUrlExpire)) {
      return t('admin.providers.signUrlExpireInvalid');
    }
    if (form.signUrlExpire && Number(form.signUrlExpire) > 168) {
      return t('admin.providers.signUrlExpireInvalid');
    }
  } else if (editingId.value) {
    if (!form.configRaw.trim()) return t('admin.providers.configRequired');
    try {
      JSON.parse(form.configRaw);
    } catch {
      return t('admin.providers.configInvalidJson');
    }
  }

  return '';
}

async function submitForm(): Promise<void> {
  formError.value = '';

  const validationError = validateForm();
  if (validationError) {
    formError.value = validationError;
    return;
  }

  saving.value = true;

  try {
    if (!editingId.value) {
      await authRequest.post<ApiEnvelope<Provider>>(
        '/admin/providers',
        {
          id: form.id,
          type: form.type,
          display_name: form.display_name,
          config: JSON.parse(buildS3ConfigJson(form, false)) as Record<string, string>,
          enabled: form.enabled,
        },
        { authFailureMode: 'forbidden' }
      );
      notifySuccess(t('admin.providers.createdSuccess'));
    } else {
      const config =
        form.type === 's3'
          ? (JSON.parse(buildS3ConfigJson(form, keepStoredSecret.value)) as Record<string, string>)
          : (JSON.parse(form.configRaw) as Record<string, unknown>);
      await authRequest.put<ApiEnvelope<Provider>>(
        `/admin/providers/${encodeURIComponent(editingId.value)}`,
        {
          display_name: form.display_name,
          config,
          enabled: form.enabled,
        },
        { authFailureMode: 'forbidden' }
      );
      notifySuccess(t('admin.providers.updatedSuccess'));
    }

    closeForm();
    await fetchProviders();
  } catch (err: unknown) {
    if (isUnauthorizedOrForbidden(err)) {
      formError.value = t('admin.providers.noPermission');
      return;
    }
    console.error('[providers] submit provider failed:', err);
    formError.value = getSafeApiErrorMessage(
      err,
      editingId.value ? 'admin.providers.updateFailed' : 'admin.providers.createFailed'
    );
  } finally {
    saving.value = false;
  }
}

async function toggleEnabled(provider: Provider): Promise<void> {
  togglePendingId.value = provider.id;
  error.value = '';

  try {
    await authRequest.put<ApiEnvelope<Provider>>(
      `/admin/providers/${encodeURIComponent(provider.id)}`,
      { enabled: !provider.enabled },
      { authFailureMode: 'forbidden' }
    );
    notifySuccess(
      t(provider.enabled ? 'admin.providers.disabledSuccess' : 'admin.providers.enabledSuccess')
    );
    await fetchProviders();
  } catch (err: unknown) {
    if (isUnauthorizedOrForbidden(err)) {
      error.value = t('admin.providers.noPermission');
      return;
    }
    console.error('[providers] toggleEnabled failed:', err);
    error.value = getSafeApiErrorMessage(err, 'admin.providers.updateFailed');
  } finally {
    togglePendingId.value = '';
  }
}

async function deleteProvider(provider: Provider): Promise<void> {
  if ((provider.item_count ?? 0) > 0) return;

  const message =
    (provider.library_count ?? 0) > 0
      ? t('admin.providers.confirmDeleteWithUsage', {
          name: provider.display_name,
          n: provider.library_count,
        })
      : t('admin.providers.confirmDelete', { name: provider.display_name });
  if (!(await confirmDialog(message))) return;

  deletePendingId.value = provider.id;
  error.value = '';

  try {
    await authRequest.delete<ApiEnvelope<null>>(
      `/admin/providers/${encodeURIComponent(provider.id)}`,
      {
        authFailureMode: 'forbidden',
      }
    );
    notifySuccess(t('admin.providers.deletedSuccess'));
    await fetchProviders();
  } catch (err: unknown) {
    if (isUnauthorizedOrForbidden(err)) {
      error.value = t('admin.providers.noPermission');
      return;
    }
    console.error('[providers] deleteProvider failed:', err);
    error.value = getSafeApiErrorMessage(err, 'admin.providers.deleteFailed');
  } finally {
    deletePendingId.value = '';
  }
}

onMounted(() => {
  void fetchProviders();
});
</script>

<style scoped>
.admin-page {
  width: 100%;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 20px;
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

.header-actions {
  display: flex;
  flex: 0 0 auto;
  gap: 8px;
}

.add-btn,
.submit-btn {
  padding: 9px 16px;
  color: #fff;
  background: #6c63ff;
  border: none;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 700;
  transition:
    background-color 0.15s ease,
    opacity 0.15s ease;
}

.add-btn:hover:not(:disabled),
.submit-btn:hover:not(:disabled) {
  background: #5a52e0;
}

.add-btn:disabled,
.submit-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.ghost-btn {
  padding: 8px 14px;
  color: #aaaacc;
  background: transparent;
  border: 1px solid #2a2a3e;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  transition:
    border-color 0.15s ease,
    color 0.15s ease,
    opacity 0.15s ease;
}

.ghost-btn:hover:not(:disabled) {
  color: #ccccee;
  border-color: #3a3a5e;
}

.ghost-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.error-banner {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  padding: 12px 14px;
  color: #ffb3b3;
  background: #2a1a1a;
  border: 1px solid #5a2a2a;
  border-radius: 10px;
  font-size: 13px;
}

.error-action {
  flex: 0 0 auto;
  padding: 5px 10px;
  color: #fff;
  background: #6c63ff;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
  font-size: 12px;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 12px;
  margin-bottom: 20px;
}

.stat-card {
  padding: 16px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 12px;
}

.stat-value {
  color: #e0e0e0;
  font-size: 28px;
  font-weight: 800;
  line-height: 1;
}

.stat-label {
  margin-top: 8px;
  color: #8888aa;
  font-size: 12px;
  font-weight: 700;
}

.form-card {
  margin-bottom: 20px;
  padding: 20px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 12px;
}

.form-title {
  margin: 0 0 16px;
  color: #e0e0e0;
  font-size: 16px;
  font-weight: 800;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 14px;
}

.field label,
.field-label {
  display: block;
  margin-bottom: 6px;
  color: #777799;
  font-size: 12px;
  font-weight: 700;
}

.field input,
.field select,
.field textarea {
  width: 100%;
  min-height: 38px;
  box-sizing: border-box;
  padding: 8px 10px;
  color: #ccccee;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 6px;
  outline: none;
  font-size: 13px;
}

.field textarea {
  font-family: monospace;
}

.field input:focus,
.field select:focus,
.field textarea:focus {
  border-color: #6c63ff;
}

.field input:disabled,
.field select:disabled,
.field textarea:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.field-hint {
  margin: 6px 0 0;
  color: #555577;
  font-size: 11px;
  line-height: 1.45;
}

.readonly-value {
  display: inline-flex;
  align-items: center;
  min-height: 38px;
  color: #aaaacc;
  font-size: 13px;
  font-family: monospace;
}

.switch-field {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 38px;
  color: #ccccee;
  font-size: 13px;
  cursor: pointer;
}

.switch-field input {
  width: 16px;
  height: 16px;
  accent-color: #6c63ff;
}

.advanced-options {
  margin-top: 16px;
  padding: 12px 14px;
  border: 1px solid #1a1a2e;
  border-radius: 8px;
}

.advanced-options summary {
  color: #8888aa;
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
}

.advanced-options .form-grid {
  margin-top: 14px;
}

.error-text {
  margin: 14px 0 0;
  color: #ff6b6b;
  font-size: 12px;
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 18px;
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 16px;
}

.search-input {
  flex: 1 1 240px;
  min-height: 36px;
  padding: 8px 12px;
  color: #ccccee;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 8px;
  outline: none;
  font-size: 13px;
}

.search-input:focus {
  border-color: #6c63ff;
}

.type-filter {
  min-height: 36px;
  padding: 8px 10px;
  color: #aaaacc;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 8px;
  outline: none;
  font-size: 12px;
}

.type-filter:focus {
  border-color: #6c63ff;
}

.loading,
.empty-text {
  padding: 40px 0;
  color: #555577;
  text-align: center;
  font-size: 14px;
}

.provider-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: 12px;
}

.provider-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 12px;
}

.provider-card.is-disabled {
  opacity: 0.72;
}

.provider-card.is-builtin {
  border-color: rgb(108 99 255 / 45%);
}

.provider-card-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 10px;
}

.provider-title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.provider-name {
  margin: 0;
  color: #e0e0e0;
  font-size: 15px;
  font-weight: 800;
  overflow-wrap: anywhere;
}

.badge {
  padding: 2px 8px;
  color: #aaaacc;
  background: #1a1a2e;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 700;
  white-space: nowrap;
}

.badge-builtin {
  color: #6c63ff;
  border: 1px solid rgb(108 99 255 / 45%);
}

.badge-invalid {
  color: #ff8f8f;
  border: 1px solid rgb(255 107 107 / 40%);
}

.status-pill {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  color: #777799;
  background: #0a0a14;
  border: 1px solid #2a2a3e;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 700;
}

.status-pill.on {
  color: #4caf50;
  border-color: rgb(76 175 80 / 40%);
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: #555577;
}

.status-pill.on .status-dot {
  background: #4caf50;
}

.provider-summary {
  margin: 0;
  color: #8888aa;
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.provider-id {
  color: #ccccee;
  font-family: monospace;
}

.provider-usage {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  margin: 0;
  color: #aaaacc;
  font-size: 12px;
}

.provider-usage .muted {
  color: #555577;
}

.config-error {
  margin: 0;
  color: #ff8f8f;
  font-size: 12px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.provider-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: auto;
  padding-top: 8px;
}

.action-btn {
  padding: 7px 12px;
  color: #8888aa;
  background: transparent;
  border: 1px solid #2a2a3e;
  border-radius: 6px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 700;
  transition:
    border-color 0.15s ease,
    color 0.15s ease,
    opacity 0.15s ease;
}

.action-btn:hover:not(:disabled) {
  color: #ccccee;
  border-color: #3a3a5e;
}

.action-btn.danger {
  color: #ff6b6b;
  border-color: rgb(255 107 107 / 30%);
}

.action-btn.danger:hover:not(:disabled) {
  color: #ff8f8f;
  border-color: rgb(255 107 107 / 55%);
}

.action-btn:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

@media (max-width: 720px) {
  .page-header,
  .error-banner {
    flex-direction: column;
    align-items: stretch;
  }

  .header-actions {
    flex-wrap: wrap;
  }

  .provider-list {
    grid-template-columns: 1fr;
  }
}
</style>
