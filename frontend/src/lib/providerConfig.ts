/**
 * Structured S3 provider configuration handling for the admin UI.
 *
 * The backend stores each provider's config as a JSON string and redacts
 * `secret_access_key`/`session_token` to REDACTED_SECRET in API responses.
 * The structured form edits individual fields; on edit, a blank secret or
 * token field re-sends the sentinel so the backend keeps the stored value.
 */

export const REDACTED_SECRET = '********';

/**
 * Force Path Style selection:
 * - 'auto': omit the config key; backend uses path-style when a custom
 *   endpoint is set (historical default), virtual-host style otherwise.
 * - 'force': force_path_style=true (e.g. MinIO).
 * - 'off': force_path_style=false (virtual-host style even with endpoint).
 */
export type ForcePathStyleSelection = 'auto' | 'force' | 'off';

export interface S3FormFields {
  bucket: string;
  region: string;
  accessKeyId: string;
  secretAccessKey: string;
  sessionToken: string;
  endpoint: string;
  pathPrefix: string;
  cdnBaseUrl: string;
  forcePathStyle: ForcePathStyleSelection;
  /** Hours as text; '' or '0' means the backend default (1h). */
  signUrlExpire: string;
}

export type S3RequiredField = 'bucket' | 'region' | 'accessKeyId' | 'secretAccessKey';

function parseRawConfig(config: unknown): Record<string, unknown> {
  let parsed: unknown = config;
  if (typeof config === 'string') {
    if (!config.trim()) return {};
    try {
      parsed = JSON.parse(config);
    } catch {
      return {};
    }
  }
  if (typeof parsed !== 'object' || parsed === null) return {};
  return parsed as Record<string, unknown>;
}

/** Parses a provider config (JSON string or object) into a string map. */
export function parseProviderConfig(config: unknown): Record<string, string> {
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(parseRawConfig(config))) {
    if (typeof value === 'string') result[key] = value;
  }
  return result;
}

/** True when the config explicitly forces path-style addressing. */
export function isPathStyleForced(config: unknown): boolean {
  return parseRawConfig(config).force_path_style === true;
}

export function s3FormFieldsFromConfig(config: unknown): S3FormFields {
  const parsed = parseProviderConfig(config);
  const raw = parseRawConfig(config);
  const rawForcePathStyle = raw.force_path_style;
  const rawExpire = raw.sign_url_expire;
  return {
    bucket: parsed.bucket ?? '',
    region: parsed.region ?? '',
    accessKeyId: parsed.access_key_id ?? '',
    secretAccessKey: '',
    sessionToken: '',
    endpoint: parsed.endpoint ?? '',
    pathPrefix: parsed.path_prefix ?? '',
    cdnBaseUrl: parsed.cdn_base_url ?? '',
    forcePathStyle:
      rawForcePathStyle === true ? 'force' : rawForcePathStyle === false ? 'off' : 'auto',
    signUrlExpire:
      typeof rawExpire === 'number' && Number.isFinite(rawExpire) && rawExpire > 0
        ? String(rawExpire)
        : '',
  };
}

/**
 * Builds the config JSON string to submit. Empty optional fields are
 * omitted; a blank secret/token re-sends REDACTED_SECRET when `keepSecret`
 * is set (edit flow) and is omitted otherwise (create flow, where
 * validation requires a real secret). `force_path_style` is omitted for
 * 'auto'; `sign_url_expire` only when a positive hour value was entered.
 */
export function buildS3ConfigJson(fields: S3FormFields, keepSecret: boolean): string {
  const config: Record<string, string | number | boolean> = {};
  const secret = fields.secretAccessKey.trim();
  if (secret) config.secret_access_key = secret;
  else if (keepSecret) config.secret_access_key = REDACTED_SECRET;

  const token = fields.sessionToken.trim();
  if (token) config.session_token = token;
  else if (keepSecret) config.session_token = REDACTED_SECRET;

  const optional: Array<[string, string]> = [
    ['bucket', fields.bucket.trim()],
    ['region', fields.region.trim()],
    ['access_key_id', fields.accessKeyId.trim()],
    ['endpoint', fields.endpoint.trim()],
    ['path_prefix', fields.pathPrefix.trim()],
    ['cdn_base_url', fields.cdnBaseUrl.trim()],
  ];
  for (const [key, value] of optional) {
    if (value) config[key] = value;
  }

  if (fields.forcePathStyle === 'force') config.force_path_style = true;
  else if (fields.forcePathStyle === 'off') config.force_path_style = false;

  const expireText = fields.signUrlExpire.trim();
  if (/^\d+$/.test(expireText)) {
    const expire = Number.parseInt(expireText, 10);
    if (expire > 0) config.sign_url_expire = expire;
  }

  return JSON.stringify(config);
}

/** Lists required S3 fields that are still blank (secret may be kept on edit). */
export function missingS3Fields(fields: S3FormFields, secretSatisfied: boolean): S3RequiredField[] {
  const missing: S3RequiredField[] = [];
  if (!fields.bucket.trim()) missing.push('bucket');
  if (!fields.region.trim()) missing.push('region');
  if (!fields.accessKeyId.trim()) missing.push('accessKeyId');
  if (!secretSatisfied && !fields.secretAccessKey.trim()) missing.push('secretAccessKey');
  return missing;
}

/** Short human-readable location summary for provider cards. */
export function s3ConfigSummary(config: unknown): string[] {
  const parsed = parseProviderConfig(config);
  const parts: string[] = [];
  if (parsed.bucket) parts.push(parsed.bucket);
  if (parsed.region) parts.push(parsed.region);
  if (parsed.endpoint) parts.push(parsed.endpoint);
  return parts;
}
