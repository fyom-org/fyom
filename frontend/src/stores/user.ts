import { defineStore } from 'pinia';
import { parseAudioLangPrefs } from '@/lib/player/audioTrack';
import { computed, ref } from 'vue';
import {
  login,
  exchangeOIDCCode,
  getMe,
  changePassword,
  updatePreferences,
  type User,
} from '@/api/auth';
import { setGlobalLocale, isSupportedLocale } from '@/composables/useLocale';

export type AuthStatus =
  'unknown' | 'rehydrating' | 'authenticated' | 'guest' | 'anonymous' | 'error';

export type SessionEndReason = 'expired' | 'guest_unavailable';

const LAST_USERNAME_KEY = 'last_username';

function readPersistedToken(): string | null {
  if (!isBrowser()) return null;

  return window.localStorage.getItem('token');
}

function persistToken(value: string): void {
  if (!isBrowser()) return;

  window.localStorage.setItem('token', value);
}

function clearPersistedToken(): void {
  if (!isBrowser()) return;

  window.localStorage.removeItem('token');
}

function readPersistedUsername(): string {
  if (!isBrowser()) return '';

  return window.localStorage.getItem(LAST_USERNAME_KEY) ?? '';
}

function persistUsername(value: string): void {
  if (!isBrowser() || !value) return;

  window.localStorage.setItem(LAST_USERNAME_KEY, value);
}

function isBrowser(): boolean {
  return typeof window !== 'undefined' && typeof window.localStorage !== 'undefined';
}

function getHttpStatus(error: unknown): number | undefined {
  if (!isRecord(error)) return undefined;

  const response = error.response;

  if (!isRecord(response)) return undefined;

  const status = response.status;

  return typeof status === 'number' ? status : undefined;
}

function isAuthInvalidStatus(status: number | undefined): boolean {
  return status === 401 || status === 403;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

export const useUserStore = defineStore('user', () => {
  const status = ref<AuthStatus>('unknown');
  const token = ref<string | null>(readPersistedToken());
  const user = ref<User | null>(null);
  const lastAuthError = ref<string>('');
  const sessionEndReason = ref<SessionEndReason | ''>('');
  const lastUsername = ref<string>(readPersistedUsername());

  const isAuthenticated = computed(() => {
    return status.value === 'authenticated' && Boolean(token.value && user.value);
  });

  const isAuthReady = computed(() => {
    return (
      status.value === 'authenticated' ||
      status.value === 'guest' ||
      status.value === 'anonymous' ||
      status.value === 'error'
    );
  });

  const isAdmin = computed(() => {
    if (status.value !== 'authenticated') return false;

    const role = user.value?.role?.toLowerCase();

    return role === 'admin' || role === 'owner';
  });

  const isGuest = computed(() => {
    return status.value === 'guest' && user.value?.role?.toLowerCase() === 'guest';
  });

  let rehydrationPromise: Promise<void> | null = null;
  let verificationPromise: Promise<boolean> | null = null;

  function rememberUsername(nextUser: User | null): void {
    const username = nextUser?.username?.trim();
    if (!username || nextUser?.role?.toLowerCase() === 'guest') return;

    lastUsername.value = username;
    persistUsername(username);
  }

  function setAuthenticatedSession(nextToken: string, nextUser: User): void {
    token.value = nextToken;
    user.value = nextUser;
    status.value = 'authenticated';
    lastAuthError.value = '';
    sessionEndReason.value = '';
    persistToken(nextToken);
    rememberUsername(nextUser);
    applyUserPreferredLanguage(nextUser);
  }

  function setAuthenticatedUser(nextUser: User): void {
    const persisted = readPersistedToken();

    token.value = persisted;
    user.value = nextUser;
    status.value = 'authenticated';
    lastAuthError.value = '';
    sessionEndReason.value = '';
    rememberUsername(nextUser);
    applyUserPreferredLanguage(nextUser);
  }

  /**
   * Apply the user's preferred_language to the global i18n locale.
   *
   * Resolution: users.preferred_language → DEFAULT_LOCALE.
   * (system_settings.default_locale is consulted separately by the system
   * store for anonymous users; for authenticated users the user preference
   * always wins.)
   *
   * If preferred_language is empty or invalid, we keep the current locale
   * (which may have been set by the browser-detection path for anonymous
   * users). This avoids clobbering a good locale with a bad DB value.
   */
  function applyUserPreferredLanguage(nextUser: User): void {
    const preferred = (nextUser as User & { preferred_language?: string }).preferred_language;

    if (preferred && isSupportedLocale(preferred)) {
      setGlobalLocale(preferred);
    }
    // If preferred is empty/invalid, fall through: the browser-detected locale
    // from applyInitialLocale() remains active. Phase 1 will extend this to
    // consult systemStore.defaultLocale as a middle-tier fallback.
  }

  /**
   * Update the current user's preferred language both server-side and in the
   * local store. Called by the LanguageSwitcher when an authenticated user
   * changes locale.
   *
   * On success, the global i18n locale is also updated (hot-swap, no refresh).
   * On failure, the locale is NOT changed — the user sees an error and can retry.
   */
  const preferredAudioLangs = computed(() =>
    parseAudioLangPrefs(user.value?.preferred_audio_langs)
  );

  const preferredSubtitleLangs = computed(() =>
    parseAudioLangPrefs(user.value?.preferred_subtitle_langs)
  );

  async function updatePreferredAudioLangs(raw: string): Promise<void> {
    if (!user.value) {
      throw new Error('Cannot update preferences: no authenticated user.');
    }
    const updatedUser = await updatePreferences({
      preferred_language: user.value.preferred_language ?? '',
      preferred_audio_langs: raw,
    });
    user.value = updatedUser;
  }

  async function updatePreferredSubtitleLangs(raw: string): Promise<void> {
    if (!user.value) {
      throw new Error('Cannot update preferences: no authenticated user.');
    }
    const updatedUser = await updatePreferences({
      preferred_language: user.value.preferred_language ?? '',
      preferred_subtitle_langs: raw,
    });
    user.value = updatedUser;
  }

  async function updatePreferredLanguage(language: string): Promise<void> {
    if (!user.value) {
      throw new Error('Cannot update preferences: no authenticated user.');
    }

    const updatedUser = await updatePreferences({ preferred_language: language });

    user.value = updatedUser;

    if (isSupportedLocale(language)) {
      setGlobalLocale(language);
    }
  }

  function setAnonymous(): void {
    token.value = null;
    user.value = null;
    status.value = 'anonymous';
    lastAuthError.value = '';
    sessionEndReason.value = '';
    clearPersistedToken();
  }

  function setGuestSession(guestUser: User): void {
    token.value = null;
    user.value = guestUser;
    status.value = 'guest';
    lastAuthError.value = '';
    sessionEndReason.value = '';
  }

  /**
   * Probe for the anonymous guest session: GET /auth/me without a
   * token returns the guest account when guest browsing is enabled.
   */
  async function probeGuestSession(): Promise<boolean> {
    try {
      const me = await getMe();
      if (me.role?.toLowerCase() === 'guest') {
        setGuestSession(me);
        return true;
      }
    } catch {
      // Guest browsing disabled or backend unavailable: anonymous.
    }
    return false;
  }

  function clearStaleSession(): void {
    token.value = null;
    user.value = null;
    status.value = 'anonymous';
    lastAuthError.value = '';
    sessionEndReason.value = '';
    clearPersistedToken();
  }

  /**
   * End the current authenticated/guest session because the server rejected
   * it. Idempotent: concurrent 401 responses result in a single transition.
   */
  function expireSession(reason: SessionEndReason = 'expired'): void {
    if (status.value === 'anonymous') return;
    if (!token.value && !user.value && status.value !== 'rehydrating') return;

    rememberUsername(user.value);
    token.value = null;
    user.value = null;
    status.value = 'anonymous';
    lastAuthError.value = '';
    clearPersistedToken();
    sessionEndReason.value = reason;
  }

  function markAuthError(message = 'Unable to verify session.'): void {
    status.value = 'error';
    lastAuthError.value = message;
  }

  /**
   * Rehydrate session from a persisted token.
   *
   * This is the canonical startup session check.
   * Only this flow, explicit verifySession(), or user logout should clear token.
   */
  async function rehydrateSession(): Promise<void> {
    if (status.value === 'authenticated' && token.value && user.value) {
      return;
    }

    if (rehydrationPromise) {
      return rehydrationPromise;
    }

    rehydrationPromise = (async () => {
      const persisted = readPersistedToken();

      if (!persisted) {
        if (await probeGuestSession()) {
          return;
        }
        setAnonymous();
        return;
      }

      token.value = persisted;
      status.value = 'rehydrating';
      lastAuthError.value = '';

      try {
        const me = await getMe();

        token.value = persisted;
        user.value = me;
        status.value = 'authenticated';
        lastAuthError.value = '';
      } catch (error: unknown) {
        const httpStatus = getHttpStatus(error);

        if (isAuthInvalidStatus(httpStatus)) {
          if (httpStatus === 401) {
            expireSession('expired');
          } else {
            clearStaleSession();
          }
          return;
        }

        // Network / backend failure (not 401/403): keep the token for a
        // future retry and STAY in 'rehydrating' status. Transitioning to
        // 'error' here would make isAuthReady=true, causing the router
        // guard to treat the session as terminally failed. Keeping
        // 'rehydrating' means the guard continues to wait, and the app
        // can retry rehydration when connectivity returns.
        token.value = persisted;
        user.value = null;
        lastAuthError.value = 'Unable to verify session. Please try again.';
        // Intentionally do NOT call markAuthError() — that would set
        // status='error'. We leave status='rehydrating' so isAuthReady
        // stays false and the router guard keeps waiting.
      }
    })().finally(() => {
      rehydrationPromise = null;
    });

    return rehydrationPromise;
  }

  /**
   * Verify the current session without assuming that a random business request
   * failure means logout.
   *
   * Returns true only when /auth/me succeeds or the user is already verified.
   * Returns false when the token is missing, invalid, or verification cannot
   * currently prove the session.
   */
  async function verifySession(): Promise<boolean> {
    if (verificationPromise) {
      return verificationPromise;
    }

    verificationPromise = (async () => {
      const persisted = readPersistedToken();

      if (!persisted) {
        if (await probeGuestSession()) {
          return false;
        }
        clearStaleSession();
        return false;
      }

      token.value = persisted;

      try {
        const me = await getMe();

        token.value = persisted;
        user.value = me;
        status.value = 'authenticated';
        lastAuthError.value = '';

        return true;
      } catch (error: unknown) {
        const httpStatus = getHttpStatus(error);

        if (isAuthInvalidStatus(httpStatus)) {
          if (httpStatus === 401) {
            expireSession('expired');
          } else {
            clearStaleSession();
          }
          return false;
        }

        // Temporary verification failures should not destroy a persisted token.
        if (user.value && token.value) {
          status.value = 'authenticated';
          lastAuthError.value = '';
          return true;
        }

        markAuthError('Unable to verify session. Please try again.');
        return false;
      }
    })().finally(() => {
      verificationPromise = null;
    });

    return verificationPromise;
  }

  /**
   * Login using username/password and persist the resulting session.
   *
   * Navigation is intentionally not handled here. The caller should decide
   * where to redirect after login.
   */
  async function persistLoginData(data: Awaited<ReturnType<typeof login>>): Promise<void> {
    const accessToken = data.access_token;

    if (!accessToken) {
      throw new Error('login response missing access_token');
    }

    if (data.user) {
      setAuthenticatedSession(accessToken, data.user);
      return;
    }

    persistToken(accessToken);
    token.value = accessToken;

    try {
      const me = await getMe();
      setAuthenticatedUser(me);
    } catch (error: unknown) {
      const httpStatus = getHttpStatus(error);

      if (isAuthInvalidStatus(httpStatus)) {
        clearStaleSession();
        throw error instanceof Error
          ? new Error('Unable to load authenticated user.', { cause: error })
          : new Error('Unable to load authenticated user.');
      }

      markAuthError('Signed in, but failed to load user profile.');
      throw error instanceof Error
        ? new Error('Failed to load user profile after sign-in.', { cause: error })
        : new Error('Failed to load user profile after sign-in.');
    }
  }

  async function doLogin(username: string, password: string): Promise<void> {
    const data = await login({
      username,
      password,
    });

    await persistLoginData(data);
  }

  /**
   * Complete an OIDC login by redeeming the one-time handoff code
   * and persisting the resulting session (same flow as doLogin).
   * Navigation is left to the caller.
   */
  async function completeOIDCLogin(code: string): Promise<void> {
    const data = await exchangeOIDCCode(code);

    await persistLoginData(data);
  }

  /**
   * Update the current user's password and refresh the in-memory user.
   * The backend always requires the current (old) password.
   */
  async function updatePassword(oldPassword: string, newPassword: string): Promise<void> {
    const updatedUser = await changePassword(oldPassword, newPassword);

    user.value = updatedUser;

    if (token.value) {
      status.value = 'authenticated';
      lastAuthError.value = '';
    }
  }

  function logout(): void {
    clearStaleSession();
  }

  function handleSessionExpiredEvent(event: Event): void {
    if (!event) return;

    let detail: unknown;
    if ('detail' in event) {
      detail = event.detail;
    }

    let httpStatus: unknown;
    let errorCode: unknown;
    if (typeof detail === 'object' && detail !== null) {
      if ('status' in detail) {
        httpStatus = detail.status;
      }
      if ('errorCode' in detail) {
        errorCode = detail.errorCode;
      }
    }

    if (typeof httpStatus === 'number' && httpStatus !== 401) return;
    if (errorCode === 'invalid_credentials') return;

    // The login page and startup rehydration handle their own 401s.
    if (status.value !== 'authenticated' && status.value !== 'guest') return;

    expireSession(status.value === 'guest' ? 'guest_unavailable' : 'expired');
  }

  if (typeof window !== 'undefined') {
    window.addEventListener('auth:session-expired', handleSessionExpiredEvent);
  }

  return {
    status,
    token,
    user,
    lastAuthError,
    sessionEndReason,
    lastUsername,
    isAuthenticated,
    isAuthReady,
    isAdmin,
    isGuest,
    probeGuestSession,
    rehydrateSession,
    verifySession,
    setAuthenticatedSession,
    setAuthenticatedUser,
    setAnonymous,
    clearStaleSession,
    expireSession,
    markAuthError,
    doLogin,
    completeOIDCLogin,
    updatePassword,
    updatePreferredLanguage,
    preferredAudioLangs,
    updatePreferredAudioLangs,
    preferredSubtitleLangs,
    updatePreferredSubtitleLangs,
    logout,
  };
});
