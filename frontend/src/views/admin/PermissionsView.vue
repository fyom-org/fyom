<template>
  <main class="admin-page">
    <header class="page-header">
      <div>
        <h1>{{ $t('admin.permissions.title') }}</h1>
        <p class="hint">
          {{ $t('admin.permissions.subtitle') }}
        </p>
      </div>

      <button type="button" class="reload-btn" :disabled="loading" @click="loadPermissionsData">
        {{ loading ? $t('admin.permissions.loading') : $t('admin.permissions.reload') }}
      </button>
    </header>

    <div v-if="error" class="error-banner" role="alert">
      <span>{{ error }}</span>
      <button type="button" class="error-action" @click="clearError">{{ $t('common.dismiss') }}</button>
    </div>

    <div v-if="loading" class="loading">{{ $t('admin.permissions.loadingPermissions') }}</div>

    <template v-else-if="users.length > 0 && libraries.length > 0">
      <div class="stats-row">
        <span class="stat-chip">
          <strong>{{ users.length }}</strong> {{ $t('admin.permissions.userCount', users.length) }}
        </span>
        <span class="stat-chip">
          <strong>{{ libraries.length }}</strong> {{ $t('admin.permissions.libraryCount', libraries.length) }}
        </span>
        <span class="stat-chip">
          <strong>{{ usersWithAccessCount }}</strong> {{ $t('admin.permissions.usersWithAccess') }}
        </span>
        <span class="stat-chip" :class="{ warn: usersWithoutAccessCount > 0 }">
          <strong>{{ usersWithoutAccessCount }}</strong> {{ $t('admin.permissions.usersWithoutAccess') }}
        </span>
      </div>

      <div class="toolbar">
        <input
          v-model.trim="userSearch"
          type="search"
          class="search-input"
          :placeholder="$t('admin.permissions.searchUsers')"
          :aria-label="$t('admin.permissions.searchUsers')"
        />
        <input
          v-model.trim="librarySearch"
          type="search"
          class="search-input"
          :placeholder="$t('admin.permissions.searchLibraries')"
          :aria-label="$t('admin.permissions.searchLibraries')"
        />
        <select v-model="roleFilter" class="role-select" :aria-label="$t('admin.permissions.roleAll')">
          <option value="all">{{ $t('admin.permissions.roleAll') }}</option>
          <option value="admin">{{ $t('admin.permissions.roleAdmins') }}</option>
          <option value="regular">{{ $t('admin.permissions.roleRegular') }}</option>
        </select>
        <button v-if="filtersActive" type="button" class="ghost-btn" @click="clearFilters">
          {{ $t('admin.permissions.clearFilters') }}
        </button>
      </div>

      <div v-if="filteredUsers.length > 0 && filteredLibraries.length > 0" class="permissions-matrix">
        <table>
          <thead>
            <tr>
              <th class="user-header">
                {{ $t('admin.permissions.userHeader') }}
                <span class="header-count">{{ filteredUsers.length }}/{{ users.length }}</span>
              </th>
              <th
                v-for="library in filteredLibraries"
                :key="library.id"
                class="lib-header"
              >
                <div class="lib-name" :title="library.name">{{ library.name }}</div>
                <div class="lib-meta">
                  <span class="type-badge">{{ libraryTypeLabel(library.type) }}</span>
                  <span>{{ $t('admin.permissions.libraryAccessSummary', { granted: libraryGrantCount(library.id), total: regularUsers.length }) }}</span>
                </div>
                <div class="lib-actions">
                  <button
                    type="button"
                    class="bulk-btn"
                    :disabled="bulkBusy || regularUsers.length === 0"
                    :aria-label="$t('admin.permissions.ariaGrantAllUsers', { library: library.name })"
                    :title="$t('admin.permissions.ariaGrantAllUsers', { library: library.name })"
                    @click="grantLibraryToAll(library)"
                  >
                    {{ $t('admin.permissions.grantAll') }}
                  </button>
                  <button
                    type="button"
                    class="bulk-btn danger"
                    :disabled="bulkBusy || regularUsers.length === 0"
                    :aria-label="$t('admin.permissions.ariaRevokeLibraryAll', { library: library.name })"
                    :title="$t('admin.permissions.ariaRevokeLibraryAll', { library: library.name })"
                    @click="revokeLibraryFromAll(library)"
                  >
                    {{ $t('admin.permissions.revokeAll') }}
                  </button>
                </div>
              </th>
            </tr>
          </thead>

          <tbody>
            <tr v-for="user in filteredUsers" :key="user.id">
              <td class="user-cell">
                <div class="user-main">
                  <span class="avatar" aria-hidden="true">{{ avatarInitial(user.username) }}</span>
                  <div class="user-text">
                    <div class="user-name-row">
                      <span class="user-name" :title="user.username">{{ user.username }}</span>
                      <span v-if="isPrivilegedUser(user)" class="role-badge">
                        {{ user.role }}
                      </span>
                      <span v-if="isSelf(user)" class="you-badge">{{ $t('admin.permissions.you') }}</span>
                    </div>
                    <div class="access-meter" role="img" :aria-label="accessibleLabel(user)">
                      <span class="access-bar" aria-hidden="true">
                        <span class="access-fill" :style="{ width: `${accessPercent(user)}%` }"></span>
                      </span>
                      <span class="access-text">{{ accessibleLabel(user) }}</span>
                    </div>
                  </div>
                </div>
                <div v-if="!isPrivilegedUser(user)" class="user-actions">
                  <button
                    type="button"
                    class="bulk-btn"
                    :disabled="bulkBusy"
                    :aria-label="$t('admin.permissions.ariaGrantAllUser', { username: user.username })"
                    :title="$t('admin.permissions.ariaGrantAllUser', { username: user.username })"
                    @click="grantUserAll(user)"
                  >
                    {{ $t('admin.permissions.grantAll') }}
                  </button>
                  <button
                    type="button"
                    class="bulk-btn danger"
                    :disabled="bulkBusy"
                    :aria-label="$t('admin.permissions.ariaRevokeAllUser', { username: user.username })"
                    :title="$t('admin.permissions.ariaRevokeAllUser', { username: user.username })"
                    @click="revokeUserAll(user)"
                  >
                    {{ $t('admin.permissions.revokeAll') }}
                  </button>
                </div>
              </td>

              <td v-for="library in filteredLibraries" :key="library.id" class="perm-cell">
                <button
                  type="button"
                  class="perm-toggle"
                  :class="{
                    active: canView(user.id, library.id) || isPrivilegedUser(user),
                    locked: isPrivilegedUser(user),
                  }"
                  :disabled="isToggleDisabled(user, library.id)"
                  :aria-pressed="isPrivilegedUser(user) ? true : canView(user.id, library.id)"
                  :aria-label="permissionAriaLabel(user, library)"
                  @click="togglePermission(user, library)"
                >
                  <span v-if="isPending(user.id, library.id)">...</span>
                  <span v-else-if="isPrivilegedUser(user)">{{ $t('admin.permissions.all') }}</span>
                  <span v-else-if="canView(user.id, library.id)">✓</span>
                  <span v-else>—</span>
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <section v-else class="empty">
        <p>{{ $t('admin.permissions.noFilterMatch') }}</p>
        <button type="button" class="reload-btn" @click="clearFilters">
          {{ $t('admin.permissions.clearFilters') }}
        </button>
      </section>

      <p v-if="statusMessage" class="status-message" role="status">
        {{ statusMessage }}
      </p>
    </template>

    <section v-else-if="libraries.length === 0" class="empty">
      <p>{{ $t('admin.permissions.noLibraries') }}</p>
      <button type="button" class="reload-btn" @click="loadPermissionsData">{{ $t('admin.permissions.reload') }}</button>
    </section>

    <section v-else class="empty">
      <p>{{ $t('admin.permissions.noUsers') }}</p>
      <button type="button" class="reload-btn" @click="loadPermissionsData">{{ $t('admin.permissions.reload') }}</button>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { authRequest } from '@/api/request';
import {
  getSafeApiErrorMessage,
  isUnauthorizedOrForbidden,
  isRecord,
} from '@/lib/api/errors';
import type { ApiEnvelope } from '@/api/types';
import { useNotifications } from '@/composables/useNotifications';
import { useUserStore } from '@/stores/user';

const { t } = useI18n();
const { confirmDialog } = useNotifications();
const userStore = useUserStore();

interface PermissionEntry {
  user_id: string;
  username: string;
  role?: string;
  library_id: string;
  library_name?: string;
  can_view: boolean;
}

interface Library {
  id: string;
  name: string;
  type?: string;
}

interface MatrixUser {
  id: string;
  username: string;
  role?: string;
}

interface PermissionUpdatePayload {
  user_id: string;
  library_id: string;
  can_view: boolean;
}

type RoleFilter = 'all' | 'admin' | 'regular';

const permissions = ref<PermissionEntry[]>([]);
const libraries = ref<Library[]>([]);
const loading = ref(true);
const error = ref('');
const statusMessage = ref('');
const pendingKeys = ref<Set<string>>(new Set());
const bulkBusy = ref(false);
const userSearch = ref('');
const librarySearch = ref('');
const roleFilter = ref<RoleFilter>('all');

const users = computed<MatrixUser[]>(() => {
  const userMap = new Map<string, MatrixUser>();

  for (const entry of permissions.value) {
    if (!entry.user_id) continue;

    if (!userMap.has(entry.user_id)) {
      userMap.set(entry.user_id, {
        id: entry.user_id,
        username: entry.username || t('admin.permissions.unknownUser'),
        role: entry.role,
      });
    }
  }

  return Array.from(userMap.values()).sort((a, b) => {
    return a.username.localeCompare(b.username);
  });
});

const permissionMap = computed<Record<string, boolean>>(() => {
  const map: Record<string, boolean> = {};

  for (const entry of permissions.value) {
    map[makePermissionKey(entry.user_id, entry.library_id)] = entry.can_view === true;
  }

  return map;
});

const regularUsers = computed(() => users.value.filter((user) => !isPrivilegedUser(user)));

const accessCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {};
  for (const entry of permissions.value) {
    if (entry.can_view === true) {
      counts[entry.user_id] = (counts[entry.user_id] ?? 0) + 1;
    }
  }
  return counts;
});

const libraryGrantCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {};
  const regularIds = new Set(regularUsers.value.map((user) => user.id));
  for (const entry of permissions.value) {
    if (entry.can_view === true && regularIds.has(entry.user_id)) {
      counts[entry.library_id] = (counts[entry.library_id] ?? 0) + 1;
    }
  }
  return counts;
});

const usersWithAccessCount = computed(() =>
  regularUsers.value.filter((user) => accessCount(user.id) > 0).length
);
const usersWithoutAccessCount = computed(() =>
  regularUsers.value.filter((user) => accessCount(user.id) === 0).length
);

const currentUserId = computed(() => userStore.user?.id ?? '');

const filteredUsers = computed(() => {
  const query = userSearch.value.trim().toLowerCase();
  return users.value.filter((user) => {
    if (roleFilter.value === 'admin' && !isPrivilegedUser(user)) return false;
    if (roleFilter.value === 'regular' && isPrivilegedUser(user)) return false;
    return !query || user.username.toLowerCase().includes(query);
  });
});

const filteredLibraries = computed(() => {
  const query = librarySearch.value.trim().toLowerCase();
  if (!query) return libraries.value;
  return libraries.value.filter((library) => library.name.toLowerCase().includes(query));
});

const filtersActive = computed(
  () => userSearch.value.trim() !== '' || librarySearch.value.trim() !== '' || roleFilter.value !== 'all'
);

onMounted(() => {
  void loadPermissionsData();
});

function makePermissionKey(userId: string, libraryId: string): string {
  return `${userId}::${libraryId}`;
}

function canView(userId: string, libraryId: string): boolean {
  return permissionMap.value[makePermissionKey(userId, libraryId)] === true;
}

function isPending(userId: string, libraryId: string): boolean {
  return pendingKeys.value.has(makePermissionKey(userId, libraryId));
}

function isPrivilegedUser(user: MatrixUser): boolean {
  const role = user.role?.toLowerCase();

  return role === 'admin' || role === 'owner';
}

function isSelf(user: MatrixUser): boolean {
  return currentUserId.value !== '' && user.id === currentUserId.value;
}

function isToggleDisabled(user: MatrixUser, libraryId: string): boolean {
  return bulkBusy.value || isPrivilegedUser(user) || isPending(user.id, libraryId);
}

function accessCount(userId: string): number {
  return accessCounts.value[userId] ?? 0;
}

function accessPercent(user: MatrixUser): number {
  if (isPrivilegedUser(user) || libraries.value.length === 0) {
    return isPrivilegedUser(user) ? 100 : 0;
  }
  return Math.round((accessCount(user.id) / libraries.value.length) * 100);
}

function accessibleLabel(user: MatrixUser): string {
  return t('admin.permissions.accessibleCount', {
    granted: isPrivilegedUser(user) ? libraries.value.length : accessCount(user.id),
    total: libraries.value.length,
  });
}

function libraryGrantCount(libraryId: string): number {
  return libraryGrantCounts.value[libraryId] ?? 0;
}

function libraryTypeLabel(type: string | undefined): string {
  switch (type?.toLowerCase()) {
    case 'movie':
      return t('admin.libraries.typeMovies');
    case 'show':
      return t('admin.libraries.typeShows');
    default:
      return t('admin.libraries.typeMixed');
  }
}

function avatarInitial(username: string): string {
  const initial = username.trim().charAt(0);
  return initial ? initial.toUpperCase() : '?';
}

function clearFilters(): void {
  userSearch.value = '';
  librarySearch.value = '';
  roleFilter.value = 'all';
}

function permissionAriaLabel(user: MatrixUser, library: Library): string {
  if (isPrivilegedUser(user)) {
    return t('admin.permissions.ariaHasAccess', {
      username: user.username,
      role: user.role || 'admin',
      library: library.name,
    });
  }

  return canView(user.id, library.id)
    ? t('admin.permissions.ariaRevoke', { username: user.username, library: library.name })
    : t('admin.permissions.ariaGrant', { username: user.username, library: library.name });
}

function clearError(): void {
  error.value = '';
}

async function loadPermissionsData(): Promise<void> {
  loading.value = true;
  error.value = '';
  statusMessage.value = '';
  pendingKeys.value = new Set();
  bulkBusy.value = false;

  try {
    const [permissionResponse, libraryResponse] = await Promise.all([
      authRequest.get<ApiEnvelope<PermissionEntry[]>>('/admin/permissions', {
        authFailureMode: 'forbidden',
      }),
      authRequest.get<ApiEnvelope<Library[]>>('/admin/libraries', {
        authFailureMode: 'forbidden',
      }),
    ]);

    permissions.value = normalizePermissions(permissionResponse.data);
    libraries.value = normalizeLibraries(libraryResponse.data);
  } catch (unknownError) {
    if (isUnauthorizedOrForbidden(unknownError)) {
      error.value = t('admin.permissions.noPermission');
      return;
    }

    console.error('[fyom] load permissions failed:', unknownError);
    error.value = getSafeApiErrorMessage(unknownError, 'admin.permissions.loadFailed');
  } finally {
    loading.value = false;
  }
}

async function togglePermission(user: MatrixUser, library: Library): Promise<void> {
  if (isPrivilegedUser(user) || bulkBusy.value) return;

  const key = makePermissionKey(user.id, library.id);

  if (pendingKeys.value.has(key)) return;

  const current = canView(user.id, library.id);
  const next = !current;
  const previousPermissions = permissions.value.slice();

  statusMessage.value = '';
  error.value = '';
  addPendingKey(key);

  applyPermissionLocally(user, library, next);

  try {
    await updatePermission({
      user_id: user.id,
      library_id: library.id,
      can_view: next,
    });

    statusMessage.value = next
      ? t('admin.permissions.granted', { username: user.username, library: library.name })
      : t('admin.permissions.revoked', { username: user.username, library: library.name });
  } catch (unknownError) {
    permissions.value = previousPermissions;

    if (isUnauthorizedOrForbidden(unknownError)) {
      error.value = t('admin.permissions.updateNoPermission');
      return;
    }

    console.error('[fyom] update permission failed:', unknownError);
    error.value = getSafeApiErrorMessage(unknownError, 'admin.permissions.updateFailed');
  } finally {
    removePendingKey(key);
  }
}

async function updatePermission(payload: PermissionUpdatePayload): Promise<void> {
  await authRequest.put<ApiEnvelope<null>>('/admin/permissions', payload, {
    authFailureMode: 'forbidden',
  });
}

function buildUserUpdates(user: MatrixUser, canViewNext: boolean): PermissionUpdatePayload[] {
  return libraries.value
    .filter((library) => canView(user.id, library.id) !== canViewNext)
    .map((library) => ({ user_id: user.id, library_id: library.id, can_view: canViewNext }));
}

function buildLibraryUpdates(library: Library, canViewNext: boolean): PermissionUpdatePayload[] {
  return regularUsers.value
    .filter((user) => canView(user.id, library.id) !== canViewNext)
    .map((user) => ({ user_id: user.id, library_id: library.id, can_view: canViewNext }));
}

async function grantUserAll(user: MatrixUser): Promise<void> {
  if (isPrivilegedUser(user)) return;
  const updates = buildUserUpdates(user, true);
  await applyBulkUpdates(updates);
}

async function revokeUserAll(user: MatrixUser): Promise<void> {
  if (isPrivilegedUser(user)) return;
  const updates = buildUserUpdates(user, false);
  if (updates.length === 0) return;
  if (!(await confirmDialog(t('admin.permissions.confirmRevokeUser', { username: user.username })))) return;
  await applyBulkUpdates(updates);
}

async function grantLibraryToAll(library: Library): Promise<void> {
  await applyBulkUpdates(buildLibraryUpdates(library, true));
}

async function revokeLibraryFromAll(library: Library): Promise<void> {
  const updates = buildLibraryUpdates(library, false);
  if (updates.length === 0) return;
  if (!(await confirmDialog(t('admin.permissions.confirmRevokeLibrary', { library: library.name })))) return;
  await applyBulkUpdates(updates);
}

async function applyBulkUpdates(updates: PermissionUpdatePayload[]): Promise<void> {
  if (updates.length === 0 || bulkBusy.value) return;

  const previousPermissions = permissions.value.slice();
  const userById = new Map(users.value.map((user) => [user.id, user]));
  const libraryById = new Map(libraries.value.map((library) => [library.id, library]));

  statusMessage.value = '';
  error.value = '';
  bulkBusy.value = true;

  for (const update of updates) {
    const user = userById.get(update.user_id);
    const library = libraryById.get(update.library_id);
    if (user && library) applyPermissionLocally(user, library, update.can_view);
  }

  try {
    await authRequest.put<ApiEnvelope<null>>('/admin/permissions/batch', { updates }, {
      authFailureMode: 'forbidden',
    });
    statusMessage.value = t('admin.permissions.bulkUpdated', { count: updates.length });
  } catch (unknownError) {
    permissions.value = previousPermissions;

    if (isUnauthorizedOrForbidden(unknownError)) {
      error.value = t('admin.permissions.updateNoPermission');
      return;
    }

    console.error('[fyom] bulk update permissions failed:', unknownError);
    error.value = getSafeApiErrorMessage(unknownError, 'admin.permissions.updateFailed');
  } finally {
    bulkBusy.value = false;
  }
}

function applyPermissionLocally(user: MatrixUser, library: Library, canViewNext: boolean): void {
  const index = permissions.value.findIndex((entry) => {
    return entry.user_id === user.id && entry.library_id === library.id;
  });

  if (index >= 0) {
    const nextPermissions = permissions.value.slice();

    nextPermissions[index] = {
      ...nextPermissions[index],
      can_view: canViewNext,
    };

    permissions.value = nextPermissions;
    return;
  }

  permissions.value = [
    ...permissions.value,
    {
      user_id: user.id,
      username: user.username,
      role: user.role,
      library_id: library.id,
      library_name: library.name,
      can_view: canViewNext,
    },
  ];
}

function addPendingKey(key: string): void {
  const next = new Set(pendingKeys.value);

  next.add(key);
  pendingKeys.value = next;
}

function removePendingKey(key: string): void {
  const next = new Set(pendingKeys.value);

  next.delete(key);
  pendingKeys.value = next;
}

function normalizePermissions(
  value: ApiEnvelope<PermissionEntry[]> | PermissionEntry[] | unknown
): PermissionEntry[] {
  const data = unwrapUnknownEnvelope(value);

  if (!Array.isArray(data)) return [];

  return data
    .filter(isRecord)
    .map(
      (entry): PermissionEntry => ({
        user_id: toStringValue(entry.user_id),
        username: toStringValue(entry.username) || t('admin.permissions.unknownUser'),
        role: typeof entry.role === 'string' ? entry.role : undefined,
        library_id: toStringValue(entry.library_id),
        library_name: typeof entry.library_name === 'string' ? entry.library_name : undefined,
        can_view: entry.can_view === true,
      })
    )
    .filter((entry) => entry.user_id && entry.library_id);
}

function normalizeLibraries(value: ApiEnvelope<Library[]> | Library[] | unknown): Library[] {
  const data = unwrapUnknownEnvelope(value);

  if (!Array.isArray(data)) return [];

  return data
    .filter(isRecord)
    .map(
      (entry): Library => ({
        id: toStringValue(entry.id),
        name: toStringValue(entry.name) || t('admin.permissions.untitledLibrary'),
        type: typeof entry.type === 'string' ? entry.type : undefined,
      })
    )
    .filter((library) => library.id)
    .sort((a, b) => a.name.localeCompare(b.name));
}

function unwrapUnknownEnvelope(value: unknown): unknown {
  if (isRecord(value) && 'data' in value) {
    return value.data;
  }

  return value;
}

function toStringValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}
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
  margin: 0 0 8px;
  color: #e0e0e0;
  font-size: 24px;
  font-weight: 800;
}

h2 {
  margin: 0 0 8px;
  color: #dadaf0;
  font-size: 15px;
  font-weight: 800;
}

.hint {
  max-width: 720px;
  margin: 0;
  color: #666688;
  font-size: 13px;
  line-height: 1.5;
}

.reload-btn,
.error-action {
  min-height: 34px;
  padding: 7px 12px;
  color: #fff;
  background: #6c63ff;
  border: 0;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 800;
}

.reload-btn:hover:not(:disabled),
.error-action:hover {
  background: #5a52e0;
}

.reload-btn:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.ghost-btn {
  min-height: 34px;
  padding: 7px 12px;
  color: #b9b9d9;
  background: transparent;
  border: 1px solid #2a2a3e;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 700;
}

.ghost-btn:hover {
  color: #e0e0f5;
  border-color: #3d3d5c;
}

.loading {
  padding: 40px 0;
  color: #555577;
  text-align: center;
  font-size: 14px;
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

.stats-row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 14px;
}

.stat-chip {
  padding: 8px 12px;
  color: #8888aa;
  background: #10101b;
  border: 1px solid #1a1a2e;
  border-radius: 999px;
  font-size: 12px;
}

.stat-chip strong {
  color: #e0e0f5;
  font-size: 13px;
}

.stat-chip.warn {
  color: #f0c98a;
  border-color: #4a3a22;
}

.stat-chip.warn strong {
  color: #f5d9a8;
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  margin-bottom: 14px;
}

.search-input,
.role-select {
  min-height: 36px;
  padding: 7px 12px;
  color: #ddddef;
  background: #10101b;
  border: 1px solid #23233a;
  border-radius: 8px;
  font-size: 13px;
}

.search-input {
  width: 220px;
}

.search-input:focus,
.role-select:focus {
  border-color: #6c63ff;
  outline: none;
}

.permissions-matrix {
  max-height: calc(100vh - 330px);
  overflow: auto;
  background: #10101b;
  border: 1px solid #1a1a2e;
  border-radius: 12px;
}

table {
  width: 100%;
  min-width: 640px;
  border-collapse: separate;
  border-spacing: 0;
}

th {
  padding: 11px 12px;
  color: #777799;
  border-bottom: 1px solid #1a1a2e;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.06em;
  text-align: left;
  text-transform: uppercase;
}

thead th {
  position: sticky;
  top: 0;
  z-index: 3;
  background: #10101b;
}

.user-header {
  min-width: 220px;
}

thead .user-header {
  z-index: 4;
}

.header-count {
  color: #555577;
  font-weight: 600;
}

.lib-header {
  min-width: 132px;
  max-width: 190px;
  text-align: center;
  vertical-align: top;
}

.lib-name {
  overflow: hidden;
  color: #c9c9e8;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lib-meta {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: center;
  margin-top: 5px;
  color: #666688;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0;
  text-transform: none;
}

.type-badge {
  padding: 1px 7px;
  color: #9fd8ff;
  background: rgb(80 160 255 / 12%);
  border: 1px solid rgb(80 160 255 / 25%);
  border-radius: 999px;
  font-size: 10px;
  font-weight: 800;
}

.lib-actions {
  display: flex;
  gap: 6px;
  justify-content: center;
  margin-top: 8px;
}

td {
  padding: 9px 12px;
  border-bottom: 1px solid #0e0e1a;
}

tbody tr:last-child td {
  border-bottom: 0;
}

tbody tr:hover td {
  background: #12121f;
}

.user-cell {
  position: sticky;
  left: 0;
  z-index: 2;
  color: #ccccee;
  background: #10101b;
  font-size: 14px;
  white-space: nowrap;
}

tbody tr:hover .user-cell {
  background: #141424;
}

.user-main {
  display: flex;
  align-items: center;
  gap: 10px;
}

.avatar {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  color: #b9b4ff;
  background: rgb(108 99 255 / 14%);
  border: 1px solid rgb(108 99 255 / 28%);
  border-radius: 50%;
  font-size: 13px;
  font-weight: 800;
  text-transform: uppercase;
}

.user-text {
  min-width: 0;
}

.user-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.user-name {
  overflow: hidden;
  text-overflow: ellipsis;
}

.role-badge {
  flex: 0 0 auto;
  padding: 2px 7px;
  color: #8f89ff;
  background: rgb(108 99 255 / 12%);
  border: 1px solid rgb(108 99 255 / 22%);
  border-radius: 999px;
  font-size: 11px;
  font-weight: 800;
  text-transform: capitalize;
}

.you-badge {
  flex: 0 0 auto;
  padding: 2px 7px;
  color: #7bd88f;
  background: #142515;
  border: 1px solid #2a4a2a;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 800;
}

.access-meter {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 5px;
}

.access-bar {
  display: inline-block;
  width: 84px;
  height: 5px;
  overflow: hidden;
  background: #1a1a2e;
  border-radius: 999px;
}

.access-fill {
  display: block;
  height: 100%;
  background: #6c63ff;
  border-radius: 999px;
  transition: width 0.2s ease;
}

.access-text {
  color: #666688;
  font-size: 11px;
}

.user-actions {
  display: flex;
  gap: 6px;
  margin-top: 8px;
  margin-left: 44px;
}

.bulk-btn {
  min-height: 26px;
  padding: 3px 9px;
  color: #9fd8ff;
  background: rgb(80 160 255 / 10%);
  border: 1px solid rgb(80 160 255 / 25%);
  border-radius: 6px;
  cursor: pointer;
  font-size: 11px;
  font-weight: 700;
}

.bulk-btn:hover:not(:disabled) {
  background: rgb(80 160 255 / 20%);
}

.bulk-btn.danger {
  color: #ffb3b3;
  background: rgb(255 90 90 / 8%);
  border-color: rgb(255 90 90 / 25%);
}

.bulk-btn.danger:hover:not(:disabled) {
  background: rgb(255 90 90 / 18%);
}

.bulk-btn:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.perm-cell {
  text-align: center;
}

.perm-toggle {
  min-width: 46px;
  height: 34px;
  padding: 0 9px;
  color: #8888aa;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 7px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 800;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease,
    opacity 0.15s ease;
}

.perm-toggle.active {
  color: #7bd88f;
  background: #142515;
  border-color: #2a4a2a;
}

.perm-toggle.locked {
  color: #8f89ff;
  background: rgb(108 99 255 / 10%);
  border-color: rgb(108 99 255 / 22%);
  cursor: not-allowed;
}

.perm-toggle:hover:not(:disabled) {
  color: #ccccee;
  border-color: #2a2a3e;
}

.perm-toggle.active:hover:not(:disabled) {
  color: #9ff0ad;
  border-color: #3b6a3b;
}

.perm-toggle:focus-visible,
.bulk-btn:focus-visible,
.search-input:focus-visible,
.role-select:focus-visible {
  outline: 2px solid #6c63ff;
  outline-offset: 1px;
}

.perm-toggle:disabled {
  cursor: wait;
  opacity: 0.65;
}

.perm-toggle.locked:disabled {
  cursor: not-allowed;
}

.status-message {
  margin: 12px 0 0;
  color: #7bd88f;
  font-size: 13px;
}

.empty {
  padding: 42px 0;
  color: #555577;
  text-align: center;
  font-size: 14px;
}

@media (max-width: 720px) {
  .page-header,
  .error-banner,
  .toolbar {
    flex-direction: column;
    align-items: stretch;
  }

  .search-input,
  .role-select {
    width: 100%;
  }

  .reload-btn,
  .error-action {
    width: 100%;
  }

  .permissions-matrix {
    max-height: calc(100vh - 420px);
  }
}
</style>
