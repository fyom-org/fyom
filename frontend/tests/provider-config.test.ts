import { describe, expect, it } from 'vitest';
import {
  REDACTED_SECRET,
  buildS3ConfigJson,
  missingS3Fields,
  parseProviderConfig,
  s3ConfigSummary,
  s3FormFieldsFromConfig,
  type S3FormFields,
} from '@/lib/providerConfig';

const fullFields = (): S3FormFields => ({
  bucket: ' media ',
  region: 'us-east-1',
  accessKeyId: 'AKIAEXAMPLE',
  secretAccessKey: 's3cr3t',
  sessionToken: '',
  endpoint: 'https://s3.wasabisys.com',
  pathPrefix: 'imports/',
  cdnBaseUrl: '',
  forcePathStyle: 'auto',
  signUrlExpire: '',
});

describe('parseProviderConfig', () => {
  it('parses a JSON string config into string fields', () => {
    expect(parseProviderConfig('{"bucket":"media","region":"us-east-1","n":3}')).toEqual({
      bucket: 'media',
      region: 'us-east-1',
    });
  });

  it('accepts an already-parsed object and ignores non-strings', () => {
    expect(parseProviderConfig({ bucket: 'media', enabled: true })).toEqual({ bucket: 'media' });
  });

  it('returns {} for invalid or empty input', () => {
    expect(parseProviderConfig('not json')).toEqual({});
    expect(parseProviderConfig('')).toEqual({});
    expect(parseProviderConfig(null)).toEqual({});
    expect(parseProviderConfig(undefined)).toEqual({});
  });
});

describe('buildS3ConfigJson', () => {
  it('trims fields, omits empty optionals, and includes the secret', () => {
    const parsed = JSON.parse(buildS3ConfigJson(fullFields(), false)) as Record<string, string>;
    expect(parsed).toEqual({
      bucket: 'media',
      region: 'us-east-1',
      access_key_id: 'AKIAEXAMPLE',
      secret_access_key: 's3cr3t',
      endpoint: 'https://s3.wasabisys.com',
      path_prefix: 'imports/',
    });
  });

  it('re-sends the redaction sentinel when keeping the stored secret', () => {
    const fields = { ...fullFields(), secretAccessKey: '   ' };
    const parsed = JSON.parse(buildS3ConfigJson(fields, true)) as Record<string, string>;
    expect(parsed.secret_access_key).toBe(REDACTED_SECRET);
  });

  it('omits the secret entirely on create when blank', () => {
    const fields = { ...fullFields(), secretAccessKey: '' };
    const parsed = JSON.parse(buildS3ConfigJson(fields, false)) as Record<string, string>;
    expect(parsed).not.toHaveProperty('secret_access_key');
  });

  it('encodes force path style tri-state and omits auto', () => {
    const forced = JSON.parse(
      buildS3ConfigJson({ ...fullFields(), forcePathStyle: 'force' }, false)
    ) as Record<string, unknown>;
    expect(forced.force_path_style).toBe(true);
    const off = JSON.parse(
      buildS3ConfigJson({ ...fullFields(), forcePathStyle: 'off' }, false)
    ) as Record<string, unknown>;
    expect(off.force_path_style).toBe(false);
    const auto = JSON.parse(buildS3ConfigJson(fullFields(), false)) as Record<string, unknown>;
    expect(auto).not.toHaveProperty('force_path_style');
  });

  it('keeps the stored session token via sentinel and encodes expiry hours', () => {
    const kept = JSON.parse(
      buildS3ConfigJson({ ...fullFields(), secretAccessKey: '', signUrlExpire: '4' }, true)
    ) as Record<string, unknown>;
    expect(kept.session_token).toBe(REDACTED_SECRET);
    expect(kept.sign_url_expire).toBe(4);

    const created = JSON.parse(
      buildS3ConfigJson({ ...fullFields(), sessionToken: 'tok123', signUrlExpire: '0' }, false)
    ) as Record<string, unknown>;
    expect(created.session_token).toBe('tok123');
    expect(created).not.toHaveProperty('sign_url_expire');
  });
});

describe('missingS3Fields', () => {
  it('lists every blank required field on create', () => {
    const empty: S3FormFields = {
      bucket: '',
      region: ' ',
      accessKeyId: '',
      secretAccessKey: '',
      sessionToken: '',
      endpoint: '',
      pathPrefix: '',
      cdnBaseUrl: '',
      forcePathStyle: 'auto',
      signUrlExpire: '',
    };
    expect(missingS3Fields(empty, false)).toEqual([
      'bucket',
      'region',
      'accessKeyId',
      'secretAccessKey',
    ]);
  });

  it('does not require a secret that is kept from the stored config', () => {
    expect(missingS3Fields(fullFields(), true)).toEqual([]);
    const blankSecret = { ...fullFields(), secretAccessKey: '' };
    expect(missingS3Fields(blankSecret, true)).toEqual([]);
    expect(missingS3Fields(blankSecret, false)).toEqual(['secretAccessKey']);
  });
});

describe('s3FormFieldsFromConfig / s3ConfigSummary', () => {
  it('round-trips stored fields into the edit form with a blank secret', () => {
    const fields = s3FormFieldsFromConfig(
      JSON.stringify({
        bucket: 'media',
        region: 'eu-west-1',
        access_key_id: 'AKIAEXAMPLE',
        secret_access_key: REDACTED_SECRET,
        endpoint: 'https://s3.wasabisys.com',
      })
    );
    expect(fields.bucket).toBe('media');
    expect(fields.region).toBe('eu-west-1');
    expect(fields.accessKeyId).toBe('AKIAEXAMPLE');
    expect(fields.secretAccessKey).toBe('');
    expect(fields.endpoint).toBe('https://s3.wasabisys.com');
    expect(fields.forcePathStyle).toBe('auto');
    expect(fields.signUrlExpire).toBe('');

    const forced = s3FormFieldsFromConfig(
      JSON.stringify({ bucket: 'b', force_path_style: false, sign_url_expire: 24 })
    );
    expect(forced.forcePathStyle).toBe('off');
    expect(forced.signUrlExpire).toBe('24');
  });

  it('summarizes bucket, region, and endpoint for cards', () => {
    expect(
      s3ConfigSummary('{"bucket":"media","region":"us-east-1","endpoint":"https://x"}')
    ).toEqual(['media', 'us-east-1', 'https://x']);
    expect(s3ConfigSummary('{}')).toEqual([]);
    expect(s3ConfigSummary(null)).toEqual([]);
  });
});
