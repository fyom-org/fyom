import { authRequest } from './request';
import type { ApiEnvelope, LoginData, UpdatePreferencesPayload, User } from './types';

export type { LoginData, UpdatePreferencesPayload, User };

export interface LoginPayload {
  username: string;
  password: string;
}

export interface RegisterPayload {
  username: string;
  password: string;
}

interface ChangePasswordResponse {
  user?: User;
}

type MaybeEnvelope<T> = ApiEnvelope<T> | T;

function unwrapEnvelope<T>(value: MaybeEnvelope<T>): T {
  if (isRecord(value) && 'data' in value) {
    return value.data as T;
  }

  return value as T;
}

function normalizeLoginData(value: unknown): LoginData {
  const data = unwrapUnknownEnvelope(value);

  if (!isRecord(data)) {
    throw new Error('login response is invalid');
  }

  const accessToken = data.access_token;

  if (typeof accessToken !== 'string' || !accessToken.trim()) {
    throw new Error('login response missing access_token');
  }

  return data as unknown as LoginData;
}

function normalizeUser(value: unknown): User {
  const data = unwrapUnknownEnvelope(value);

  if (!isRecord(data)) {
    throw new Error('user response is invalid');
  }

  if (isRecord(data.user)) {
    return data.user as unknown as User;
  }

  return data as unknown as User;
}

function unwrapUnknownEnvelope(value: unknown): unknown {
  if (isRecord(value) && 'data' in value) {
    return value.data;
  }

  return value;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

/**
 * Login using username/password.
 *
 * This request must not trigger global auth invalidation on failure.
 * Login errors are handled by LoginView.
 */
export async function login(payload: LoginPayload): Promise<LoginData> {
  const response = await authRequest.post<MaybeEnvelope<LoginData>>(
    '/auth/login',
    {
      username: payload.username,
      password: payload.password,
    },
    {
      authFailureMode: 'silent',
    }
  );

  return normalizeLoginData(response.data);
}

/**
 * Get current authenticated user.
 *
 * This is an auth truth-source request, but it should not directly clear
 * session in the request layer. The user store decides how to handle failures.
 */
export async function getMe(): Promise<User> {
  const response = await authRequest.get<MaybeEnvelope<User>>('/auth/me', {
    authFailureMode: 'soft',
  });

  return normalizeUser(response.data);
}

/**
 * Register a new user.
 *
 * Registration failures are handled by RegisterView. They should not dispatch
 * global auth events.
 */
export async function register(payload: RegisterPayload): Promise<User> {
  const response = await authRequest.post<MaybeEnvelope<User>>(
    '/auth/register',
    {
      username: payload.username,
      password: payload.password,
    },
    {
      authFailureMode: 'silent',
    }
  );

  return normalizeUser(response.data);
}

export interface OIDCConfig {
  enabled: boolean;
  display_name?: string;
}

/**
 * Probe whether OIDC login is configured (public endpoint).
 * Failures are treated as disabled by callers.
 */
export async function getOIDCConfig(): Promise<OIDCConfig> {
  const response = await authRequest.get<MaybeEnvelope<OIDCConfig>>('/auth/oidc/config', {
    authFailureMode: 'silent',
  });
  const data = unwrapEnvelope(response.data);
  if (!isRecord(data) || data.enabled !== true) {
    return { enabled: false };
  }
  return {
    enabled: true,
    display_name: typeof data.display_name === 'string' ? data.display_name : undefined,
  };
}

/**
 * Redeem a one-time OIDC handoff code for a session.
 */
export async function exchangeOIDCCode(code: string): Promise<LoginData> {
  const response = await authRequest.post<MaybeEnvelope<LoginData>>(
    '/auth/oidc/exchange',
    { code },
    { authFailureMode: 'silent' }
  );
  return normalizeLoginData(response.data);
}

/**
 * Change the current user's password.
 *
 * The backend always requires the current (old) password.
 * 401 responses should ask the store to verify session rather than causing
 * request-layer logout.
 */
export async function changePassword(oldPassword: string, newPassword: string): Promise<User> {
  const response = await authRequest.put<MaybeEnvelope<ChangePasswordResponse | User>>(
    '/auth/me/password',
    {
      old_password: oldPassword,
      new_password: newPassword,
    },
    {
      authFailureMode: 'soft',
    }
  );

  const data = unwrapEnvelope(response.data);

  if (isRecord(data) && isRecord(data.user)) {
    return data.user as unknown as User;
  }

  return normalizeUser(data);
}

/**
 * Update the current user's preferences (currently only preferred_language).
 *
 * Sends the preferred locale code to the backend, which validates it against
 * SUPPORTED_LOCALES and persists it to users.preferred_language.
 *
 * Returns the updated user object so the store can update in-place without
 * a separate GET /auth/me round-trip.
 *
 * Phase 1 i18n: this is called by the LanguageSwitcher when an authenticated
 * user changes locale, so their choice persists across sessions and devices.
 */
export async function updatePreferences(payload: UpdatePreferencesPayload): Promise<User> {
  const response = await authRequest.put<MaybeEnvelope<ChangePasswordResponse | User>>(
    '/auth/me/preferences',
    {
      preferred_language: payload.preferred_language,
      ...(payload.preferred_audio_langs !== undefined
        ? { preferred_audio_langs: payload.preferred_audio_langs }
        : {}),
      ...(payload.preferred_subtitle_langs !== undefined
        ? { preferred_subtitle_langs: payload.preferred_subtitle_langs }
        : {}),
    },
    {
      authFailureMode: 'soft',
    }
  );

  const data = unwrapEnvelope(response.data);

  if (isRecord(data) && isRecord(data.user)) {
    return data.user as unknown as User;
  }

  return normalizeUser(data);
}
