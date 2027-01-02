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

  // Standard fetch passthrough.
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

interface ApiErrorResponse {
  status: number;
  statusText: string;
  data: unknown;
  _data: unknown;
}

export class ApiRequestError extends Error {
  readonly status: number;
  readonly statusText: string;
  readonly data: unknown;
  readonly response: ApiErrorResponse;

  constructor(method: string, url: string, status: number, statusText: string, data: unknown) {
    super(`[${method}] ${JSON.stringify(url)}: ${status} ${statusText}`);
    this.name = 'ApiRequestError';
    this.status = status;
    this.statusText = statusText;
    this.data = data;
    this.response = {
      status,
      statusText,
      data,
      _data: data,
    };
  }
}

const DEFAULT_TIMEOUT_MS = 10000;
const apiBaseUrl = getApiBaseUrl();
const PAYLOAD_METHODS = new Set(['PATCH', 'POST', 'PUT', 'DELETE']);
const NULL_BODY_STATUSES = new Set([101, 204, 205, 304]);
const JSON_CONTENT_TYPE = /^application\/(?:[\w!#$%&*.^`~-]*\+)?json(?:;.+)?$/i;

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

function joinUrl(baseURL: string, path: string): string {
  if (/^https?:\/\//i.test(path)) {
    return path;
  }

  const base = baseURL.endsWith('/') ? baseURL.slice(0, -1) : baseURL;
  const suffix = path.startsWith('/') ? path : `/${path}`;
  return `${base}${suffix}`;
}

function appendQuery(url: string, query?: Record<string, unknown>): string {
  if (!query) {
    return url;
  }

  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) {
      continue;
    }

    if (Array.isArray(value)) {
      for (const item of value) {
        if (item === undefined || item === null) {
          continue;
        }
        params.append(key, String(item));
      }
      continue;
    }

    params.set(key, String(value));
  }

  const encoded = params.toString();
  if (!encoded) {
    return url;
  }

  return url.includes('?') ? `${url}&${encoded}` : `${url}?${encoded}`;
}

function isJsonBody(value: unknown): boolean {
  if (value === undefined || value === null) {
    return false;
  }

  if (typeof value !== 'object') {
    return false;
  }

  if (Array.isArray(value)) {
    return true;
  }

  if (
    value instanceof FormData ||
    value instanceof URLSearchParams ||
    value instanceof Blob ||
    value instanceof ArrayBuffer ||
    ArrayBuffer.isView(value)
  ) {
    return false;
  }

  return true;
}

function encodeBody(
  method: string,
  body: FyomRequestConfig['body'],
  headers: Record<string, string>
): BodyInit | undefined {
  if (body === undefined || body === null || !PAYLOAD_METHODS.has(method)) {
    return undefined;
  }

  if (!isJsonBody(body)) {
    return body as BodyInit;
  }

  const hasContentType = Object.keys(headers).some((key) => key.toLowerCase() === 'content-type');
  if (!hasContentType) {
    headers['Content-Type'] = 'application/json';
  }

  const hasAccept = Object.keys(headers).some((key) => key.toLowerCase() === 'accept');
  if (!hasAccept) {
    headers.Accept = 'application/json';
  }

  return typeof body === 'string' ? body : JSON.stringify(body);
}

function detectResponseKind(contentType: string): 'json' | 'text' | 'blob' {
  if (!contentType) {
    return 'json';
  }

  const mediaType = contentType.split(';')[0]?.trim() ?? '';
  if (JSON_CONTENT_TYPE.test(mediaType) || JSON_CONTENT_TYPE.test(contentType)) {
    return 'json';
  }

  if (mediaType.startsWith('text/')) {
    return 'text';
  }

  return 'blob';
}

async function parseResponseBody(response: Response, method: string): Promise<unknown> {
  if (NULL_BODY_STATUSES.has(response.status) || method === 'HEAD') {
    return undefined;
  }

  const kind = detectResponseKind(response.headers.get('content-type') ?? '');
  if (kind === 'blob') {
    return response.blob();
  }

  const text = await response.text();
  if (kind === 'text') {
    return text;
  }

  if (!text) {
    return text;
  }

  try {
    return JSON.parse(text) as unknown;
  } catch {
    return text;
  }
}

function createTimeoutSignal(
  timeoutMs: number,
  external?: AbortSignal
): { signal: AbortSignal; cleanup: () => void } {
  const controller = new AbortController();
  const timer = setTimeout(() => {
    controller.abort(new DOMException('The operation was aborted due to timeout', 'TimeoutError'));
  }, timeoutMs);

  const onExternalAbort = () => {
    controller.abort(external?.reason);
  };

  if (external) {
    if (external.aborted) {
      controller.abort(external.reason);
    } else {
      external.addEventListener('abort', onExternalAbort, { once: true });
    }
  }

  return {
    signal: controller.signal,
    cleanup: () => {
      clearTimeout(timer);
      external?.removeEventListener('abort', onExternalAbort);
    },
  };
}

async function http<T>(
  baseURL: string,
  url: string,
  options: FyomRequestConfig = {},
  attachAuth = false
): Promise<HttpClientResponse<T>> {
  const method = (options.method ?? 'GET').toUpperCase();
  const headers = buildRequestHeaders(options, attachAuth);
  const requestUrl = appendQuery(joinUrl(baseURL, url), options.query);
  const body = encodeBody(method, options.body, headers);
  const timeout = createTimeoutSignal(options.timeout ?? DEFAULT_TIMEOUT_MS, options.signal);

  try {
    const response = await fetch(requestUrl, {
      method,
      headers,
      body,
      signal: timeout.signal,
      credentials: options.credentials,
    });
    const data = await parseResponseBody(response, method);

    if (response.status >= 400 && response.status < 600) {
      throw new ApiRequestError(method, requestUrl, response.status, response.statusText, data);
    }

    return {
      data: data as T,
      status: response.status,
      statusText: response.statusText,
    };
  } catch (error: unknown) {
    handleAuthFailure(error, { ...options, method }, url);
    throw error;
  } finally {
    timeout.cleanup();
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
function handleAuthFailure(
  error: unknown,
  config: FyomRequestConfig | undefined,
  url: string
): void {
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
