/**
 * Runtime environment detection and API base URL resolution.
 *
 * In desktop mode (MyGo), the Go backend serves /api/v1/* directly via
 * the in-process "mygo" protocol handler — no TCP port needed.
 * In browser mode, requests go to the same origin.
 */

export type RuntimeEnv = 'desktop' | 'browser'

/**
 * Detect the current runtime environment.
 *
 * MyGo injects `window.mygo` into every page it hosts.
 */
export function detectRuntimeEnv(): RuntimeEnv {
  const isDesktop =
    typeof window !== 'undefined' &&
    ('mygo' in window)
  return isDesktop ? 'desktop' : 'browser'
}

/**
 * Resolve the API base URL.
 *
 * Desktop mode: /api/v1 (same origin, served by the MyGo protocol handler)
 * Browser mode: /api/v1 (same origin)
 */
export function resolveApiBaseUrl(): string {
  return '/api/v1'
}

/**
 * Get the API base URL (alias for resolveApiBaseUrl).
 */
export function getApiBaseUrl(): string {
  return resolveApiBaseUrl();
}

/**
 * Check if running in desktop mode.
 */
export function isDesktopMode(): boolean {
  return detectRuntimeEnv() === 'desktop'
}

/**
 * Check if running in browser mode.
 */
export function isBrowserMode(): boolean {
  return detectRuntimeEnv() === 'browser'
}
