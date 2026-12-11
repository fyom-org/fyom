<template>
  <div class="layout">
    <div class="body">
      <aside
        class="sidebar"
        :class="{
          'sidebar-mobile': isMobile,
          'sidebar-hidden': !sidebarOpen,
        }"
        :aria-label="$t('nav.mainNavigation')"
      >
        <div class="sidebar-content">
          <router-link to="/" class="brand-link" @click="handleNavClick">
            <span class="brand-word">fyom</span><span class="brand-dot">.</span>
          </router-link>

          <router-link
            to="/"
            class="nav-link"
            exact-active-class="router-link-active"
            @click="handleNavClick"
          >
            {{ $t('nav.home') }}
          </router-link>

          <router-link to="/library" class="nav-link" @click="handleNavClick">
            {{ $t('nav.library') }}
          </router-link>

          <router-link to="/profile" class="nav-link" @click="handleNavClick">
            {{ $t('nav.profile') }}
          </router-link>

          <router-link
            v-if="isAdmin"
            to="/admin/libraries"
            class="nav-link admin-link"
            @click="handleNavClick"
          >
            {{ $t('nav.admin') }}
          </router-link>

          <div v-if="libraries.length >= 2" class="library-section">
            <div class="section-label">{{ $t('nav.libraries') }}</div>

            <router-link
              v-for="library in libraries"
              :key="library.id"
              :to="`/library/${library.id}`"
              class="nav-link library-link"
              @click="handleNavClick"
            >
              <span class="library-icon" aria-hidden="true">
                {{ libraryIcon(library.type) }}
              </span>
              <span class="library-name">
                {{ library.name }}
              </span>
            </router-link>
          </div>
        </div>
      <div v-if="username" class="sidebar-footer">
        <div class="user-summary">
          <span class="username" :title="username">{{ username }}</span>
          <span v-if="roleLabel" class="role">{{ roleLabel }}</span>
        </div>
        <button type="button" class="logout-btn" :disabled="loggingOut" @click="handleLogout">
          {{ loggingOut ? $t('nav.signingOut') : $t('nav.logout') }}
        </button>
      </div>
      </aside>

      <div
        v-if="isMobile && sidebarOpen"
        class="sidebar-overlay"
        aria-hidden="true"
        @click="closeSidebar"
      ></div>

      <button
        v-if="isMobile || !sidebarOpen"
        type="button"
        class="floating-sidebar-toggle"
        :aria-expanded="sidebarOpen"
        :aria-label="$t('nav.toggleNavigation')"
        @click="toggleSidebar"
      >
        ☰
      </button>

      <main class="content">
        <router-view />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { getLibraries, type Library } from '@/api/library';
import { useUserStore } from '@/stores/user';

const MOBILE_BREAKPOINT = 768;

const userStore = useUserStore();

const libraries = ref<Library[]>([]);
const isMobile = ref(getInitialIsMobile());
const sidebarOpen = ref(!isMobile.value);

const isAdmin = computed(() => userStore.isAdmin);

const router = useRouter();
const loggingOut = ref(false);

const username = computed(() => userStore.user?.username?.trim() || '');
const roleLabel = computed(() => userStore.user?.role || '');

async function handleLogout(): Promise<void> {
  if (loggingOut.value) return;
  loggingOut.value = true;
  try {
    userStore.logout();
    await router.replace({ path: '/login' });
  } finally {
    loggingOut.value = false;
  }
}

onMounted(() => {
  window.addEventListener('resize', handleResize);

  void loadLibraries();
});

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize);
});

function getInitialIsMobile(): boolean {
  if (typeof window === 'undefined') return false;

  return window.innerWidth <= MOBILE_BREAKPOINT;
}

function toggleSidebar(): void {
  sidebarOpen.value = !sidebarOpen.value;
}

function closeSidebar(): void {
  sidebarOpen.value = false;
}

function handleNavClick(): void {
  if (isMobile.value) {
    closeSidebar();
  }
}

function handleResize(): void {
  const nextIsMobile = window.innerWidth <= MOBILE_BREAKPOINT;
  const changedMode = nextIsMobile !== isMobile.value;

  isMobile.value = nextIsMobile;

  if (changedMode) {
    sidebarOpen.value = !nextIsMobile;
  }
}

async function loadLibraries(): Promise<void> {
  try {
    libraries.value = await getLibraries();
  } catch {
    // Library switcher is optional. Main layout should not block navigation.
    libraries.value = [];
  }
}

function libraryIcon(type: string): string {
  switch (type) {
    case 'movie':
      return '🎬';
    case 'show':
      return '📺';
    default:
      return '📁';
  }
}
</script>

<style scoped>
.layout {
  height: 100vh;
  display: flex;
  flex-direction: column;
  color: var(--color-text);
  background: var(--color-bg);
}

.body {
  position: relative;
  flex: 1;
  display: flex;
  min-height: 0;
  overflow: hidden;
}

.sidebar {
  width: var(--sidebar-w);
  min-width: var(--sidebar-w);
  z-index: 100;
  display: flex;
  flex-shrink: 0;
  flex-direction: column;
  background: var(--color-bg-elevated);
  border-right: 1px solid var(--color-border-soft);
  transition:
    width 0.2s ease,
    min-width 0.2s ease,
    transform 0.2s ease;
}

.sidebar-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: var(--spacing-sm);
}

.nav-link {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  box-sizing: border-box;
  padding: var(--spacing-xs) var(--spacing-sm);
  color: #8888aa;
  border-left: 2px solid transparent;
  border-radius: 8px;
  text-decoration: none;
  font-size: var(--font-size-sm);
  line-height: 1.35;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease;
}

.nav-link:hover {
  color: var(--color-text);
  background: var(--color-surface-hover);
}

.nav-link.router-link-active,
.nav-link.router-link-exact-active {
  color: #fff;
  background: var(--color-accent-soft);
  border-left-color: rgb(108 99 255 / 65%);
}

.admin-link {
  color: var(--color-primary);
}

.brand-link {
  display: block;
  padding: 10px 12px 14px;
  color: var(--color-text);
  font-size: 20px;
  font-weight: 900;
  letter-spacing: 0.04em;
  text-decoration: none;
}

.brand-dot {
  color: var(--color-accent);
}

.logout-btn {
  width: 100%;
  padding: 6px var(--spacing-sm);
  color: var(--color-muted);
  background: transparent;
  border: 0;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: var(--font-size-sm);
  font-weight: 700;
  text-align: left;
  transition:
    color 0.15s ease,
    background-color 0.15s ease;
}

.logout-btn:hover:not(:disabled) {
  color: var(--color-danger);
  background: var(--color-surface-hover);
}

.logout-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}
.library-section {
  margin-top: var(--spacing-sm);
  padding-top: var(--spacing-sm);
  border-top: 1px solid var(--color-border-soft);
}

.section-label {
  margin-bottom: var(--spacing-xs);
  padding: 0 var(--spacing-sm);
  color: var(--color-faint);
  font-size: 0.72rem;
  font-weight: 800;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.library-link {
  min-width: 0;
}

.library-icon {
  flex: 0 0 auto;
  font-size: var(--font-size-sm);
}

.library-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar-footer {
  padding: 12px var(--spacing-sm);
  border-top: 1px solid var(--color-border-soft);
}

.user-summary {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-bottom: 8px;
  padding: 0 var(--spacing-sm);
}

.username {
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.role {
  color: var(--color-faint);
  font-size: 11px;
  text-transform: capitalize;
}

.floating-sidebar-toggle {
  position: fixed;
  left: 0;
  bottom: 0;
  z-index: 101;
  width: 42px;
  height: 42px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text);
  background: var(--color-bg-elevated);
  border: 1px solid rgb(255 255 255 / 7%);
  border-left: 0;
  border-bottom: 0;
  border-radius: 0 6px 0 0;
  box-shadow: 2px 0 8px rgb(0 0 0 / 24%);
  cursor: pointer;
  font-size: 1.35rem;
  transition:
    background-color 0.15s ease,
    color 0.15s ease;
}

.floating-sidebar-toggle:hover {
  color: #fff;
  background: rgb(108 99 255 / 88%);
}

.content {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  padding: var(--spacing-lg);
}

@media (min-width: 769px) {
  .sidebar.sidebar-hidden {
    width: 0;
    min-width: 0;
    overflow: hidden;
    border-right: 0;
  }
}

.sidebar-mobile {
  position: fixed;
  top: 0;
  left: 0;
  width: min(260px, 82vw);
  height: 100%;
  transform: translateX(-100%);
}

.sidebar-mobile:not(.sidebar-hidden) {
  transform: translateX(0);
}

.sidebar-overlay {
  position: fixed;
  inset: 0;
  z-index: 99;
  background: rgb(0 0 0 / 55%);
}

@media (max-width: 768px) {
  .content {
    padding: var(--spacing-sm);
  }
}

@media (prefers-reduced-motion: reduce) {
  .sidebar,
  .nav-link,
  .floating-sidebar-toggle {
    transition: none;
  }
}
</style>
