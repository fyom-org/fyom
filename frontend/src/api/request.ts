import { ofetch } from 'ofetch';
import { getApiBaseUrl } from '@/lib/runtime/desktop';
import { getCurrentLocale } from '@/composables/useLocale';

export type AuthFailureMode =
  /**
   * Default behavior.
   * Reject the request error so the caller can show its own error, while a
   * 401 still signals global session expiration.
   */
  | 'soft'

  /**
   * For optional/background requests (progress, polling, telemetry, ...).
   * A 401 never signals session expiration.
   */
  | 'silent';

export interface FyomRequestConfig {
  authFailureMode?: AuthFailureMode;

  // Standard fetch/ofetch passthrough.
  method?: string;
  body?: BodyInit | Record<string, unknown> | unknown[] | null;
  query?: Record<string, unknown>;
  headers?: HeadersInit;
  timeout?: number;
  signal?: AbortSignal;
  credentials?: RequestCredentials;
}

interface AuthEventDetail {
  status: number;
  mode: AuthFailureMode;
  errorCode?: string;
  method?: string;
  url?: string;
}

interface HttpClientResponse<T> {
  data: T;
  status: number;
  statusText: string;
}

const DEFAULT_TIMEOUT_MS = 10000;
const apiBaseUrl = getApiBaseUrl();

/**
 * Read the persisted access token.
 */
function readToken(): string | null {
  if (!isBrowser()) {
    return null;
  }

  return window.localStorage.getItem('token');
}

/**
 * Convert HeadersInit into a mutable plain object.
 *
 * Important:
 * - Do not use Headers.entries() here.
 * - Some TS configs lack "DOM.Iterable", which makes entries() unavailable
 *   at type level even though it exists at runtime.
 */
function normalizeHeaders(input?: HeadersInit): Record<string, string> {
  const normalized: Record<string, string> = {};

  if (!input) {
    return normalized;
  }

  if (input instanceof Headers) {
    input.forEach((value, key) => {
      normalized[key] = value;
    });

    return normalized;
  }

  if (Array.isArray(input)) {
    for (const [key, value] of input) {
      normalized[key] = value;
    }

    return normalized;
  }

  for (const [key, value] of Object.entries(input)) {
    normalized[key] = value;
  }

  return normalized;
}

function buildRequestHeaders(
  options: FyomRequestConfig,
  attachAuth: boolean
): Record<string, string> {
  const headers: Record<string, string> = {};

  const locale = getCurrentLocale();
  if (locale) {
    headers['Accept-Language'] = locale;
  }

  const token = attachAuth ? readToken() : null;
  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  Object.assign(headers, normalizeHeaders(options.headers));

  return headers;
}

async function http<T>(
  baseURL: string,
  url: string,
  options: FyomRequestConfig = {},
  attachAuth = false
): Promise<HttpClientResponse<T>> {
  const headers = buildRequestHeaders(options, attachAuth);

  try {
    const response = await ofetch.raw<T>(url, {
      baseURL,
      method: options.method,
      body: options.body,
      query: options.query,
      headers,
      timeout: options.timeout ?? DEFAULT_TIMEOUT_MS,
      signal: options.signal,
      credentials: options.credentials,
    });

    return {
      data: response._data as T,
      status: response.status,
      statusText: response.statusText,
    };
  } catch (error: unknown) {
    handleAuthFailure(error, options, url);
    throw error;
  }
}

function createHttpClient(attachAuth: boolean) {
  return {
    async get<T>(url: string, options?: FyomRequestConfig): Promise<HttpClientResponse<T>> {
      return http<T>(
        apiBaseUrl,
        url,
        {
          ...options,
          method: 'GET',
        },
        attachAuth
      );
    },

    async post<T>(
      url: string,
      body?: unknown,
      options?: FyomRequestConfig
    ): Promise<HttpClientResponse<T>> {
      return http<T>(
        apiBaseUrl,
        url,
        {
          ...options,
          method: 'POST',
          body: body as FyomRequestConfig['body'],
        },
        attachAuth
      );
    },

    async put<T>(
      url: string,
      body?: unknown,
      options?: FyomRequestConfig
    ): Promise<HttpClientResponse<T>> {
      return http<T>(
        apiBaseUrl,
        url,
        {
          ...options,
          method: 'PUT',
          body: body as FyomRequestConfig['body'],
        },
        attachAuth
      );
    },

    async patch<T>(
      url: string,
      body?: unknown,
      options?: FyomRequestConfig
    ): Promise<HttpClientResponse<T>> {
      return http<T>(
        apiBaseUrl,
        url,
        {
          ...options,
          method: 'PATCH',
          body: body as FyomRequestConfig['body'],
        },
        attachAuth
      );
    },

    async delete<T>(url: string, options?: FyomRequestConfig): Promise<HttpClientResponse<T>> {
      return http<T>(
        apiBaseUrl,
        url,
        {
          ...options,
          method: 'DELETE',
        },
        attachAuth
      );
    },
  };
}

/**
 * Auth failure policy handler.
 *
 * The request layer never clears the session or navigates. It only emits a
 * semantic signal when an authenticated request is rejected with 401; the
 * user store decides whether the session actually ended, and the router
 * remains the only place that navigates.
 *
 * Important rules:
 * - 403 means "forbidden", not "logged out": never signals.
 * - 401 with authFailureMode: 'silent' never signals (background requests).
 * - Any other 401 dispatches auth:session-expired.
 */
function handleAuthFailure(error: unknown, config: FyomRequestConfig | undefined, url: string): void {
  const status = getErrorStatus(error);

  if (status !== 401) {
    return;
  }

  const mode = resolveAuthFailureMode(config);

  if (mode === 'silent') {
    return;
  }

  dispatchAuthEvent('auth:session-expired', {
    status,
    mode,
    errorCode: getErrorCode(error),
    method: config?.method,
    url,
  });
}

function getErrorStatus(error: unknown): number | undefined {
  if (typeof error === 'object' && error !== null) {
    const err = error as { response?: { status?: number }; status?: number };

    if (err.response?.status !== undefined) {
      return err.response.status;
    }

    if (typeof err.status === 'number') {
      return err.status;
    }
  }

  return undefined;
}

function getErrorCode(error: unknown): string | undefined {
  if (typeof error !== 'object' || error === null) {
    return undefined;
  }

  const candidates: unknown[] = [];
  if ('data' in error) {
    candidates.push(error.data);
  }
  if ('response' in error && typeof error.response === 'object' && error.response !== null) {
    if ('data' in error.response) {
      candidates.push(error.response.data);
    }
    if ('_data' in error.response) {
      candidates.push(error.response._data);
    }
  }

  for (const candidate of candidates) {
    if (typeof candidate !== 'object' || candidate === null || !('error_code' in candidate)) {
      continue;
    }

    const code = candidate.error_code;
    if (typeof code === 'string' && code.trim()) {
      return code.trim();
    }
  }

  return undefined;
}

function resolveAuthFailureMode(config?: FyomRequestConfig): AuthFailureMode {
  return config?.authFailureMode ?? 'soft';
}

function dispatchAuthEvent(eventName: string, detail: AuthEventDetail): void {
  if (!isBrowser()) {
    return;
  }

  window.dispatchEvent(
    new CustomEvent<AuthEventDetail>(eventName, {
      detail,
    })
  );
}

function isBrowser(): boolean {
  return typeof window !== 'undefined' && typeof window.localStorage !== 'undefined';
}

const apiRequest = createHttpClient(false);
const authRequest = createHttpClient(true);

export { apiRequest, authRequest };
