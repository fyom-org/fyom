// Codec-level playback preflight.
//
// probePlaybackCapability (capability.ts) only checks that the
// VideoDecoder/AudioDecoder globals exist. That passes runtimes that
// still reject the actual file (e.g. WebView2 rejecting HEVC Main10
// configs on Windows). This module adds the next tier: given the
// codec names stored at import time (NFO streamdetails), ask the
// runtime's decoders whether representative configs for that codec
// family are supported via isConfigSupported().
//
// Representative configs are used because exact codec strings
// (avc1./hvc1. profile/level/constraints) are built by the demuxer
// from SPS/hvcC extradata, which the frontend does not have at
// detail-page time. Results are therefore plausibility signals for
// UX hints ("may not play in-page"), never hard gates: 'supported'
// does not guarantee decode success and 'unsupported' should only
// steer the user toward the external player / stream URL choices
// that already exist.

export type CodecSupport = 'supported' | 'unsupported' | 'unknown';

export interface CodecDecoderLike {
  isConfigSupported: (
    config: Record<string, unknown>,
  ) => Promise<{ supported: boolean }>;
}

export interface CodecSupportEnv {
  VideoDecoder?: CodecDecoderLike;
  AudioDecoder?: CodecDecoderLike;
}

export interface CodecProbeInput {
  videoCodec?: string;
  audioCodec?: string;
  width?: number;
  height?: number;
  audioChannels?: number;
}

export interface CodecProbeResult {
  video: CodecSupport;
  audio: CodecSupport;
}

function defaultEnv(): CodecSupportEnv {
  const w = globalThis as unknown as Record<string, unknown>;
  return {
    VideoDecoder: w.VideoDecoder as CodecDecoderLike | undefined,
    AudioDecoder: w.AudioDecoder as CodecDecoderLike | undefined,
  };
}

// NFO codec values arrive in many spellings ("AC-3", "DTS-HD",
// "x265", "vp09.00.10.08"). Take the leading token and compact it:
// "AC-3" -> "ac3", "vp09.00..": -> "vp09", "DTS-HD" -> "dtshd".
function normalizeCodec(raw?: string): string {
  if (!raw) return '';
  const match = raw.trim().toLowerCase().match(/^[a-z0-9-]+/);
  if (!match) return '';
  return match[0].replace(/-/g, '');
}

type VideoFamily = 'h264' | 'hevc' | 'vp8' | 'vp9' | 'av1';

// Families the in-page player cannot map at all (its config builders
// throw for anything outside h264/hevc/vp8/vp9/av1).
const VIDEO_UNSUPPORTED: Record<string, true> = {
  mpeg4: true,
  mp4v: true,
  mpeg2: true,
  mpeg1: true,
  wmv: true,
  wmv3: true,
  prores: true,
  dirac: true,
  theora: true,
  mjpeg: true,
  h263: true,
};

function videoFamily(normalized: string): VideoFamily | 'unsupported' | 'unknown' {
  switch (normalized) {
    case 'h264':
    case 'avc':
    case 'avc1':
    case 'x264':
      return 'h264';
    case 'hevc':
    case 'h265':
    case 'x265':
    case 'hvc1':
      return 'hevc';
    case 'vp8':
    case 'vp08':
      return 'vp8';
    case 'vp9':
    case 'vp09':
      return 'vp9';
    case 'av1':
    case 'av01':
      return 'av1';
    default:
      return VIDEO_UNSUPPORTED[normalized] === true ? 'unsupported' : 'unknown';
  }
}

const AUDIO_CODEC_STRINGS: Record<string, string> = {
  aac: 'mp4a.40.2',
  mp4a: 'mp4a.40.2',
  mp3: 'mp3',
  opus: 'opus',
  flac: 'flac',
  alac: 'alac',
  vorbis: 'vorbis',
  ogg: 'vorbis',
};

// Audio families with no mapping in the in-page player. DTS variants
// (dts, dtshd, dts-hd-*) are caught by prefix below.
const AUDIO_UNSUPPORTED: Record<string, true> = {
  ac3: true,
  eac3: true,
  ec3: true,
  truehd: true,
  mlp: true,
  pcm: true,
  lpcm: true,
  wma: true,
};

function videoConfigs(
  family: VideoFamily,
  width?: number,
  height?: number,
): Array<Record<string, unknown>> {
  const w = width && width > 0 ? width : 1920;
  const h = height && height > 0 ? height : 1080;
  const big = w >= 3840 || h >= 2160;
  const base = { codedWidth: w, codedHeight: h };
  switch (family) {
    case 'h264':
      return [{ ...base, codec: big ? 'avc1.640034' : 'avc1.640028' }];
    case 'hevc': {
      // Probe Main and Main10: stored metadata rarely says which.
      const level = big ? '150' : '120';
      return [
        { ...base, codec: `hvc1.1.6.L${level}` },
        { ...base, codec: `hvc1.2.4.L${level}` },
      ];
    }
    case 'vp8':
      return [{ ...base, codec: 'vp8' }];
    case 'vp9':
      return [{ ...base, codec: 'vp09.00.10.08' }];
    case 'av1':
      return big
        ? [
            { ...base, codec: 'av01.0.12M.08' },
            { ...base, codec: 'av01.0.12M.10' },
          ]
        : [
            { ...base, codec: 'av01.0.04M.08' },
            { ...base, codec: 'av01.0.04M.10' },
          ];
  }
}

async function probeWith(
  decoder: CodecDecoderLike | undefined,
  configs: Array<Record<string, unknown>>,
): Promise<CodecSupport> {
  if (!decoder) return 'unknown';
  let sawResult = false;
  for (const config of configs) {
    try {
      const result = await decoder.isConfigSupported(config);
      sawResult = true;
      if (result?.supported) return 'supported';
    } catch {
      // A throwing config check is not evidence either way; try the
      // next representative config.
    }
  }
  return sawResult ? 'unsupported' : 'unknown';
}

export async function probeCodecSupport(
  input: CodecProbeInput,
  env: CodecSupportEnv = defaultEnv(),
): Promise<CodecProbeResult> {
  const videoNormalized = normalizeCodec(input.videoCodec);
  const audioNormalized = normalizeCodec(input.audioCodec);

  const family = videoNormalized ? videoFamily(videoNormalized) : 'unknown';
  let video: CodecSupport = 'unknown';
  if (family === 'unsupported') {
    video = 'unsupported';
  } else if (family !== 'unknown') {
    video = await probeWith(
      env.VideoDecoder,
      videoConfigs(family, input.width, input.height),
    );
  }

  const audioCodecString = AUDIO_CODEC_STRINGS[audioNormalized];
  const audioUnsupported =
    AUDIO_UNSUPPORTED[audioNormalized] === true || audioNormalized.startsWith('dts');
  let audio: CodecSupport = 'unknown';
  if (audioUnsupported) {
    audio = 'unsupported';
  } else if (audioCodecString) {
    audio = await probeWith(env.AudioDecoder, [
      {
        codec: audioCodecString,
        sampleRate: 48000,
        numberOfChannels:
          input.audioChannels && input.audioChannels > 0 ? input.audioChannels : 2,
      },
    ]);
  }

  return { video, audio };
}
