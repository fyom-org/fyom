export type MissingCapability =
  | 'secure_context'
  | 'video_decoder'
  | 'audio_decoder'
  | 'offscreen_canvas'
  | 'webgl2'
  | 'web_audio';

export interface PlaybackCapability {
  ok: boolean;
  missing: MissingCapability[];
}

export interface CapabilityEnv {
  isSecureContext: boolean;
  VideoDecoder?: unknown;
  AudioDecoder?: unknown;
  OffscreenCanvas?: unknown;
  AudioContext?: unknown;
  webkitAudioContext?: unknown;
  createWebGL2Context?: () => boolean;
}

function defaultEnv(): CapabilityEnv {
  if (typeof window === 'undefined') {
    return { isSecureContext: false };
  }
  const w = window as unknown as Record<string, unknown>;
  return {
    isSecureContext: window.isSecureContext === true,
    VideoDecoder: w.VideoDecoder,
    AudioDecoder: w.AudioDecoder,
    OffscreenCanvas: w.OffscreenCanvas,
    AudioContext: w.AudioContext,
    webkitAudioContext: w.webkitAudioContext,
    createWebGL2Context: function () {
      try {
        if (typeof OffscreenCanvas !== 'undefined') {
          return !!new OffscreenCanvas(2, 2).getContext('webgl2');
        }
        return !!document.createElement('canvas').getContext('webgl2');
      } catch {
        return false;
      }
    },
  };
}

// probePlaybackCapability reports whether the current runtime can
// plausibly run the in-page Liberika player. It is diagnostic only:
// it feeds the fallback card copy, never an automatic path switch.
export function probePlaybackCapability(env: CapabilityEnv = defaultEnv()): PlaybackCapability {
  const missing: MissingCapability[] = [];
  if (!env.isSecureContext) missing.push('secure_context');
  if (!env.VideoDecoder) missing.push('video_decoder');
  if (!env.AudioDecoder) missing.push('audio_decoder');
  if (!env.OffscreenCanvas) missing.push('offscreen_canvas');
  if (!env.createWebGL2Context) missing.push('webgl2');
  if (env.createWebGL2Context) {
    if (!env.createWebGL2Context()) missing.push('webgl2');
  }
  if (!env.AudioContext) {
    if (!env.webkitAudioContext) missing.push('web_audio');
  }
  return { ok: missing.length === 0, missing };
}

// probeWebGL2InWorker runs the same OffscreenCanvas WebGL2 context
// creation Liberika performs inside its worker. Main-thread checks
// pass on WebKitGTK where the worker check fails, so this is the
// discriminating probe for the desktop shell. Resolves false on any
// worker failure or after a 3s timeout.
export function probeWebGL2InWorker(): Promise<boolean> {
  return new Promise<boolean>(function (resolve) {
    let settled = false;
    let worker: Worker | null = null;
    let objectUrl = '';
    const finish = function (value: boolean) {
      if (settled) return;
      settled = true;
      if (worker) worker.terminate();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
      resolve(value);
    };
    try {
      const code =
        "self.onmessage = function () { var ok = false; try { var c = new OffscreenCanvas(2, 2); ok = !!c.getContext('webgl2'); } catch (e) { ok = false; } self.postMessage(ok); };";
      objectUrl = URL.createObjectURL(new Blob([code], { type: 'text/javascript' }));
      worker = new Worker(objectUrl);
      const timer = setTimeout(function () {
        finish(false);
      }, 3000);
      worker.onmessage = function (event) {
        clearTimeout(timer);
        finish(event.data === true);
      };
      worker.onerror = function () {
        clearTimeout(timer);
        finish(false);
      };
      worker.postMessage(null);
    } catch {
      finish(false);
    }
  });
}
