// CoffeeTalk microphone capture: turns the browser's audio into 16 kHz mono chunks of 1280 samples (80 ms).
// SPDX-License-Identifier: AGPL-3.0-or-later
class KaffepratCapture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.ratio = sampleRate / 16000; // sampleRate is the AudioContext's rate (often 48000)
    this.pos = 0;                    // fractional read position for resampling
    this.prev = 0;
    this.out = new Float32Array(1280);
    this.n = 0;
  }

  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (!ch) return true;
    // Linear resampling to 16 kHz. Fine for speech; the browser's own filters already removed noise.
    let pos = this.pos;
    while (pos < ch.length) {
      const i = Math.floor(pos);
      const frac = pos - i;
      const a = i === 0 ? this.prev : ch[i - 1];
      const b = ch[i];
      this.out[this.n++] = a + (b - a) * frac;
      if (this.n === 1280) {
        this.port.postMessage(this.out.slice(0));
        this.n = 0;
      }
      pos += this.ratio;
    }
    this.pos = pos - ch.length;
    this.prev = ch[ch.length - 1];
    return true;
  }
}
registerProcessor('kp-capture', KaffepratCapture);
