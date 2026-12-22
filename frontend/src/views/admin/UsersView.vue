<template>
  <div class="admin-page">
    <header class="page-header">
      <div>
        <h1>{{ $t('admin.users.title') }}</h1>
        <p class="page-subtitle">{{ $t('admin.users.subtitle') }}</p>
      </div>
      <div class="header-actions">
        <button type="button" class="ghost-btn" :disabled="loading" @click="loadUsers">
          {{ loading ? $t('common.loading') : $t('common.refresh') }}
        </button>
        <button
          type="button"
          class="primary-btn"
          :disabled="saving || formMode !== '' || resetTarget !== null"
          @click="openCreate"
        >
          {{ $t('admin.users.newUser') }}
        </button>
      </div>
    </header>

    <div v-if="error" class="error-banner" role="alert">
      <span>{{ error }}</span>
      <button type="button" class="error-action" @click="error = ''">
        {{ $t('common.dismiss') }}
      </button>
    </div>

    <section v-if="!loading && users.length > 0" class="stats-row" :aria-label="$t('admin.users.title')">
      <span class="stat-chip"><strong>{{ accountCount }}</strong> {{ $t('admin.users.total') }}</span>
      <span class="stat-chip"><strong>{{ adminCount }}</strong> {{ $t('admin.users.admins') }}</span>
      <span class="stat-chip" :class="{ warn: disabledCount > 0 }">
        <strong>{{ disabledCount }}</strong> {{ $t('admin.users.disabled') }}
      </span>
    </section>

    <section v-if="formMode" class="form-card" :aria-labelledby="formTitleId">
      <div class="form-header">
        <h2 :id="formTitleId">{{ formTitle }}</h2>
        <button type="button" class="icon-btn" :disabled="saving" :aria-label="$t('common.close')" @click="closeForm">
          &times;
        </button>
      </div>

      <form @submit.prevent="submitForm">
        <div class="form-grid">
          <div class="field">
            <label for="user-username">{{ $t('admin.users.username') }}</label>
            <input
              id="user-username"
              v-model.trim="form.username"
              type="text"
              autocomplete="off"
              :disabled="saving || formMode === 'edit'"
              :placeholder="$t('admin.users.usernamePlaceholder')"
              required
            />
            <span v-if="formMode === 'create'" class="field-hint">
              {{ $t('admin.users.usernameHint') }}
            </span>
          </div>

          <div class="field">
            <label for="user-role">{{ $t('admin.users.role') }}</label>
            <select id="user-role" v-model="form.role" :disabled="saving">
              <option value="user">{{ $t('admin.users.roleUser') }}</option>
              <option value="admin">{{ $t('admin.users.roleAdmin') }}</option>
            </select>
          </div>

          <div v-if="formMode === 'create'" class="field">
            <label for="user-password">{{ $t('admin.users.password') }}</label>
            <input
              id="user-password"
              v-model="form.password"
              type="password"
              autocomplete="new-password"
              :disabled="saving"
              required
            />
            <span class="field-hint">{{ $t('admin.users.passwordHint') }}</span>
          </div>

          <label v-else class="switch-field">
            <input v-model="form.disabled" type="checkbox" :disabled="saving" />
            <span>{{ form.disabled ? $t('common.disabled') : $t('common.enabled') }}</span>
          </label>
        </div>

        <p v-if="formError" class="form-error" role="alert">{{ formError }}</p>

        <div class="form-actions">
          <button type="button" class="ghost-btn" :disabled="saving" @click="closeForm">
            {{ $t('common.cancel') }}
          </button>
          <button type="submit" class="primary-btn" :disabled="saving">
            {{ saving ? $t('common.saving') : formSubmitLabel }}
          </button>
        </div>
      </form>
    </section>

    <section v-if="resetTarget" class="form-card reset-card" aria-labelledby="reset-title">
      <div class="form-header">
        <h2 id="reset-title">{{ $t('admin.users.resetTitle', { name: resetTarget.username }) }}</h2>
        <button type="button" class="icon-btn" :disabled="saving" :aria-label="$t('common.close')" @click="closeReset">
          &times;
        </button>
      </div>
      <form @submit.prevent="submitReset">
        <div class="form-grid single">
          <div class="field">
            <label for="reset-password">{{ $t('admin.users.newPassword') }}</label>
            <input
              id="reset-password"
              v-model="resetPassword"
              type="password"
              autocomplete="new-password"
              :disabled="saving"
              required
            />
            <span class="field-hint">{{ $t('admin.users.passwordHint') }}</span>
          </div>
        </div>
        <p v-if="resetError" class="form-error" role="alert">{{ resetError }}</p>
        <div class="form-actions">
          <button type="button" class="ghost-btn" :disabled="saving" @click="closeReset">
            {{ $t('common.cancel') }}
          </button>
          <button type="submit" class="primary-btn" :disabled="saving">
            {{ saving ? $t('common.saving') : $t('admin.users.resetPassword') }}
          </button>
        </div>
      </form>
    </section>

    <div v-if="users.length > 0" class="toolbar">
      <label class="sr-only" for="admin-user-search">{{ $t('admin.users.searchPlaceholder') }}</label>
      <input
        id="admin-user-search"
        v-model.trim="search"
        type="search"
        class="search-input"
        :placeholder="$t('admin.users.searchPlaceholder')"
      />
      <label class="sr-only" for="admin-user-role">{{ $t('admin.users.allRoles') }}</label>
      <select id="admin-user-role" v-model="roleFilter" class="filter-select">
        <option value="">{{ $t('admin.users.allRoles') }}</option>
        <option value="admin">{{ $t('admin.users.roleAdmin') }}</option>
        <option value="user">{{ $t('admin.users.roleUser') }}</option>
        <option value="guest">{{ $t('admin.users.roleGuest') }}</option>
      </select>
      <label class="sr-only" for="admin-user-status">{{ $t('admin.users.allStatuses') }}</label>
      <select id="admin-user-status" v-model="statusFilter" class="filter-select">
        <option value="">{{ $t('admin.users.allStatuses') }}</option>
        <option value="active">{{ $t('common.enabled') }}</option>
        <option value="disabled">{{ $t('common.disabled') }}</option>
      </select>
    </div>

    <div v-if="loading" class="loading-text">{{ $t('admin.users.loading') }}</div>
    <div v-else-if="users.length === 0" class="empty-text">{{ $t('admin.users.empty') }}</div>
    <div v-else-if="filteredUsers.length === 0" class="empty-text">{{ $t('admin.users.noFilterMatch') }}</div>

    <div v-else class="table-wrap">
      <table class="users-table">
        <thead>
          <tr>
            <th>{{ $t('admin.users.username') }}</th>
            <th>{{ $t('admin.users.role') }}</th>
            <th>{{ $t('common.status') }}</th>
            <th>{{ $t('admin.users.source') }}</th>
            <th>{{ $t('admin.users.created') }}</th>
            <th>{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="user in filteredUsers" :key="user.id" :class="{ 'current-row': user.current }">
            <td class="user-cell">
              <div class="user-main">
                <span class="avatar" aria-hidden="true">{{ avatarInitial(user.username) }}</span>
                <div class="user-text">
                  <div class="user-name-row">
                    <span class="user-name" :title="user.username">{{ user.username }}</span>
                    <span v-if="user.current" class="you-badge">{{ $t('admin.users.you') }}</span>
                  </div>
                  <span class="user-meta">{{ user.id }}</span>
                </div>
              </div>
            </td>
            <td>
              <span :class="['role-badge', `role-${user.role}`]">{{ roleLabel(user.role) }}</span>
            </td>
            <td>
              <span :class="['status-badge', user.disabled ? 'status-disabled' : 'status-active']">
                {{ user.disabled ? $t('common.disabled') : $t('common.enabled') }}
              </span>
            </td>
            <td>
              <span class="source-label">
                {{ user.role === 'guest' ? $t('admin.users.sourceGuest') : user.oidc ? $t('admin.users.sourceOIDC') : $t('admin.users.sourceLocal') }}
              </span>
            </td>
            <td class="muted-cell">{{ formatDate(user.created_at) }}</td>
            <td>
              <div class="row-actions">
                <button
                  type="button"
                  class="small-btn"
                  :disabled="user.role === 'guest' || user.current || saving"
                  @click="openEdit(user)"
                >
                  {{ $t('common.edit') }}
                </button>
                <button
                  v-if="user.role !== 'guest' && !user.oidc"
                  type="button"
                  class="small-btn"
                  :disabled="saving || user.current"
                  @click="openReset(user)"
                >
                  {{ $t('admin.users.resetPassword') }}
                </button>
                <button
                  type="button"
                  class="small-btn danger"
                  :disabled="user.role === 'guest' || user.current || saving"
                  @click="removeUser(user)"
                >
                  {{ $t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  createAdminUser,
  deleteAdminUser,
  listAdminUsers,
  resetAdminUserPassword,
  updateAdminUser,
  type AdminUser,
} from '@/api/adminUsers';
import { getSafeApiErrorMessage } from '@/lib/api/errors';
import { useNotifications } from '@/composables/useNotifications';
import { useLocaleFormat } from '@/composables/useLocaleFormat';

type FormMode = 'create' | 'edit' | '';

const { t } = useI18n();
const { confirmDialog, notifyError, notifySuccess } = useNotifications();
const { formatDate: formatDateForLocale } = useLocaleFormat();

const users = ref<AdminUser[]>([]);
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const search = ref('');
const roleFilter = ref('');
const statusFilter = ref('');

const formMode = ref<FormMode>('');
const formTitleId = 'user-form-title';
const formError = ref('');
const form = ref({ username: '', password: '', role: 'user', disabled: false });
const editingId = ref('');

const resetTarget = ref<AdminUser | null>(null);
const resetPassword = ref('');
const resetError = ref('');

const filteredUsers = computed(() => {
  const q = search.value.toLowerCase();
  return users.value.filter((user) => {
    if (q && !user.username.toLowerCase().includes(q)) return false;
    if (roleFilter.value && user.role !== roleFilter.value) return false;
    if (statusFilter.value === 'active' && user.disabled) return false;
    if (statusFilter.value === 'disabled' && !user.disabled) return false;
    return true;
  });
});

const accountCount = computed(
  () => users.value.filter((u) => u.role !== 'guest').length
);
const adminCount = computed(() => users.value.filter((u) => u.role === 'admin').length);
const disabledCount = computed(
  () => users.value.filter((u) => u.role !== 'guest' && u.disabled).length
);

const formTitle = computed(() => {
  if (formMode.value === 'create') return t('admin.users.createTitle');
  return t('admin.users.editTitle', { name: form.value.username });
});

const formSubmitLabel = computed(() => {
  if (formMode.value === 'create') return t('admin.users.createUser');
  return t('admin.users.saveChanges');
});

async function loadUsers(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    users.value = await listAdminUsers();
  } catch (err) {
    error.value = getSafeApiErrorMessage(err, 'admin.users.loadFailed');
  } finally {
    loading.value = false;
  }
}

function openCreate(): void {
  resetTarget.value = null;
  formMode.value = 'create';
  editingId.value = '';
  form.value = { username: '', password: '', role: 'user', disabled: false };
  formError.value = '';
}

function openEdit(user: AdminUser): void {
  resetTarget.value = null;
  formMode.value = 'edit';
  editingId.value = user.id;
  form.value = { username: user.username, password: '', role: user.role, disabled: user.disabled };
  formError.value = '';
}

function closeForm(): void {
  if (saving.value) return;
  formMode.value = '';
  formError.value = '';
}

async function submitForm(): Promise<void> {
  if (saving.value) return;
  formError.value = '';
  if (formMode.value === 'create') {
    if (form.value.username.trim().length < 3) {
      formError.value = t('admin.users.usernameInvalid');
      return;
    }
    if (form.value.password.length < 8 || form.value.password.length > 72) {
      formError.value = t('admin.users.passwordInvalid');
      return;
    }
  }

  saving.value = true;
  try {
    if (formMode.value === 'create') {
      await createAdminUser({
        username: form.value.username.trim(),
        password: form.value.password,
        role: form.value.role === 'admin' ? 'admin' : 'user',
      });
      notifySuccess(t('admin.users.createdNotice'));
    } else {
      await updateAdminUser(editingId.value, {
        role: form.value.role === 'admin' ? 'admin' : 'user',
        disabled: form.value.disabled,
      });
      notifySuccess(t('admin.users.updated'));
    }
    formMode.value = '';
    await loadUsers();
  } catch (err) {
    formError.value = getSafeApiErrorMessage(err, 'admin.users.saveFailed');
    notifyError(formError.value);
  } finally {
    saving.value = false;
  }
}

function openReset(user: AdminUser): void {
  formMode.value = '';
  resetTarget.value = user;
  resetPassword.value = '';
  resetError.value = '';
}

function closeReset(): void {
  if (saving.value) return;
  resetTarget.value = null;
  resetError.value = '';
}

async function submitReset(): Promise<void> {
  if (saving.value || !resetTarget.value) return;
  if (resetPassword.value.length < 8 || resetPassword.value.length > 72) {
    resetError.value = t('admin.users.passwordInvalid');
    return;
  }
  saving.value = true;
  resetError.value = '';
  try {
    await resetAdminUserPassword(resetTarget.value.id, resetPassword.value);
    notifySuccess(t('admin.users.passwordReset'));
    resetTarget.value = null;
  } catch (err) {
    resetError.value = getSafeApiErrorMessage(err, 'admin.users.resetFailed');
    notifyError(resetError.value);
  } finally {
    saving.value = false;
  }
}

async function removeUser(user: AdminUser): Promise<void> {
  if (saving.value) return;
  const ok = await confirmDialog(
    t('admin.users.confirmDelete', { name: user.username }),
    {
      title: t('admin.users.deleteTitle'),
      confirmLabel: t('common.delete'),
      variant: 'danger',
    }
  );
  if (!ok) return;

  saving.value = true;
  try {
    await deleteAdminUser(user.id);
    notifySuccess(t('admin.users.deleted'));
    await loadUsers();
  } catch (err) {
    const message = getSafeApiErrorMessage(err, 'admin.users.deleteFailed');
    error.value = message;
    notifyError(message);
  } finally {
    saving.value = false;
  }
}

function avatarInitial(username: string): string {
  return username.trim().charAt(0).toUpperCase() || '?';
}

function roleLabel(role: string): string {
  if (role === 'admin') return t('admin.users.roleAdmin');
  if (role === 'guest') return t('admin.users.roleGuest');
  return t('admin.users.roleUser');
}

function formatDate(iso: string): string {
  return formatDateForLocale(iso, '—');
}

onMounted(loadUsers);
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

.page-subtitle {
  margin: 6px 0 0;
  color: var(--text-secondary);
}

.header-actions,
.form-actions,
.row-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.ghost-btn,
.primary-btn,
.small-btn {
  min-height: 36px;
  padding: 8px 14px;
  border-radius: var(--radius-md);
  cursor: pointer;
  font-size: 13px;
}

.ghost-btn,
.small-btn {
  color: var(--text-primary);
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
}

.primary-btn {
  color: #fff;
  background: var(--accent-primary);
  border: 1px solid var(--accent-primary);
}

.ghost-btn:hover,
.small-btn:hover {
  background: var(--bg-hover);
}

.primary-btn:hover {
  background: var(--accent-hover);
}

button:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.small-btn {
  min-height: 30px;
  padding: 5px 10px;
  font-size: 12px;
  white-space: nowrap;
}

.small-btn.danger {
  color: var(--error-text);
  border-color: var(--error-border);
}

.error-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  margin-bottom: 16px;
  color: var(--error-text);
  background: var(--error-bg);
  border: 1px solid var(--error-border);
  border-radius: var(--radius-md);
}

.error-action {
  color: inherit;
  background: none;
  border: 0;
  cursor: pointer;
}

.stats-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 16px;
}

.stat-chip {
  padding: 6px 10px;
  color: var(--text-secondary);
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  border-radius: 999px;
  font-size: 12px;
}

.stat-chip strong {
  color: var(--text-primary);
}

.stat-chip.warn {
  color: var(--warning-text);
  border-color: var(--warning-border);
}

.form-card {
  padding: 18px;
  margin-bottom: 16px;
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
}

.form-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.form-header h2 {
  margin: 0;
  font-size: 17px;
}

.icon-btn {
  width: 32px;
  height: 32px;
  color: var(--text-secondary);
  background: transparent;
  border: 0;
  border-radius: var(--radius-md);
  cursor: pointer;
  font-size: 22px;
}

.icon-btn:hover {
  background: var(--bg-hover);
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  align-items: end;
}

.form-grid.single {
  grid-template-columns: minmax(0, 420px);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.field label {
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 600;
}

.field input,
.field select,
.filter-select,
.search-input {
  width: 100%;
  min-height: 38px;
  padding: 8px 10px;
  color: var(--text-primary);
  background: var(--bg-primary);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md);
  font-size: 14px;
}

.field input:focus,
.field select:focus,
.filter-select:focus,
.search-input:focus {
  border-color: var(--accent-primary);
  outline: 2px solid var(--accent-primary);
  outline-offset: 1px;
}

.field-hint {
  color: var(--text-muted);
  font-size: 11px;
}

.switch-field {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 38px;
  font-size: 14px;
}

.form-error {
  margin: 12px 0 0;
  color: var(--error-text);
  font-size: 13px;
}

.form-actions {
  justify-content: flex-end;
  margin-top: 16px;
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 16px;
}

.search-input {
  flex: 1 1 240px;
}

.filter-select {
  width: auto;
  min-width: 140px;
}

.loading-text,
.empty-text {
  padding: 32px 0;
  color: var(--text-secondary);
  text-align: center;
}

.table-wrap {
  overflow-x: auto;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
}

.users-table {
  width: 100%;
  min-width: 900px;
  border-collapse: collapse;
}

.users-table th,
.users-table td {
  padding: 12px 14px;
  text-align: left;
  vertical-align: middle;
  border-bottom: 1px solid var(--border-color);
}

.users-table th {
  color: var(--text-secondary);
  background: var(--bg-secondary);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.users-table tbody tr:last-child td {
  border-bottom: 0;
}

.users-table tbody tr:hover {
  background: var(--bg-hover);
}

.current-row {
  background: var(--bg-tertiary);
}

.user-main {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.avatar {
  display: grid;
  flex: 0 0 auto;
  width: 34px;
  height: 34px;
  place-items: center;
  color: var(--accent-primary);
  background: var(--bg-tertiary);
  border-radius: 50%;
  font-weight: 700;
}

.user-text {
  min-width: 0;
}

.user-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.user-name {
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-meta {
  display: block;
  max-width: 180px;
  overflow: hidden;
  color: var(--text-muted);
  font-family: var(--font-mono);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.you-badge,
.role-badge,
.status-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.you-badge {
  color: var(--accent-primary);
  background: var(--bg-tertiary);
}

.role-admin {
  color: var(--accent-primary);
  background: var(--bg-tertiary);
}

.role-user {
  color: var(--text-secondary);
  background: var(--bg-tertiary);
}

.role-guest {
  color: var(--text-muted);
  background: var(--bg-tertiary);
}

.status-active {
  color: var(--success-text);
  background: var(--success-bg);
}

.status-disabled {
  color: var(--text-muted);
  background: var(--bg-tertiary);
}

.source-label,
.muted-cell {
  color: var(--text-secondary);
  font-size: 13px;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (max-width: 768px) {
  .page-header {
    flex-direction: column;
  }

  .header-actions {
    width: 100%;
  }

  .header-actions > button {
    flex: 1;
  }

  .form-grid {
    grid-template-columns: 1fr;
  }

  .form-grid.single {
    grid-template-columns: 1fr;
  }

  .filter-select {
    flex: 1 1 140px;
  }
}
</style>