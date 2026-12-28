// CoffeeTalk: opening recordings. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// Speech recognition wants plain sound (16 kHz, one channel). The browser turns a recording into
// that, as it can read nearly every kind and the speech engine can't. But it only opens whole files,
// and an hour of sound takes over a gigabyte that way. So the kinds long recordings come in (M4A,
// MP4 and MOV, MP3, AAC, WAV) are cut here, without decoding them, into a couple of minutes at a
// time, each a small file of its own. Other kinds are opened whole, up to a length that's safe.
'use strict';
(() => {
  const RATE = 16000;
  const SLICE = 120;        // seconds opened at once
  const PIECE = 120;        // seconds sent at once, cut where it's quiet
  const WHOLE = 45 * 60;    // seconds a file that can't be cut may last
  const WHOLE_BYTES = 40e6; // and its size, when it doesn't say how long it is
  const EXT = 'm4a mp3 wav aac ogg oga opus flac webm weba mp4 m4v mov 3gp amr m4b mka'.split(' ');

  const isRecording = (file) => /^(audio|video)\//.test(file.type) && !/mpegurl|midi/.test(file.type)
    || EXT.includes((file.name.split('.').pop() || '').toLowerCase());

  class TooLong extends Error {}
  const bytes = async (file, from, to) => new Uint8Array(await file.slice(from, to).arrayBuffer());
  const view = (b) => new DataView(b.buffer, b.byteOffset, b.byteLength);
  const text = (b, at, n) => String.fromCharCode(...b.subarray(at, at + n));

  // Each reader gives { seconds, slices }: slices are { start, lead, data() }, where data() is a small
  // file the browser can open, start is the second it begins at, and lead is how many seconds at its
  // beginning repeat the end of the slice before (decoders need a run-up).

  // ---------------------------------------------------------------- WAV
  async function readWav(file) {
    const head = await bytes(file, 0, 12);
    if (head.length < 12 || text(head, 0, 4) !== 'RIFF' || text(head, 8, 4) !== 'WAVE') return null;
    let fmt = null;
    for (let at = 12; at + 8 <= file.size;) {
      const h = await bytes(file, at, at + 8);
      const id = text(h, 0, 4), size = view(h).getUint32(4, true);
      if (id === 'fmt ') fmt = await bytes(file, at + 8, at + 8 + size);
      if (id === 'data') {
        if (!fmt) return null;
        const perSecond = view(fmt).getUint32(8, true), block = view(fmt).getUint16(12, true);
        if (!perSecond || !block) return null;
        const from = at + 8;
        // A recorder that was cut off leaves the size at 0 or at its largest.
        const end = size && from + size <= file.size ? from + size : file.size;
        const step = Math.floor(perSecond * SLICE / block) * block;
        const slices = [];
        for (let o = from; o < end; o += step) {
          const to = Math.min(end, o + step);
          slices.push({ start: (o - from) / perSecond, lead: 0, data: async () => {
            const h2 = new Uint8Array(28 + fmt.length);
            const v = view(h2), put = (p, s) => { for (let i = 0; i < 4; i++) h2[p + i] = s.charCodeAt(i); };
            put(0, 'RIFF'); v.setUint32(4, 20 + fmt.length + to - o, true); put(8, 'WAVE'); put(12, 'fmt ');
            v.setUint32(16, fmt.length, true); h2.set(fmt, 20);
            put(20 + fmt.length, 'data'); v.setUint32(24 + fmt.length, to - o, true);
            return new Blob([h2, file.slice(o, to)]).arrayBuffer();
          } });
        }
        return { seconds: (end - from) / perSecond, slices };
      }
      at += 8 + size + (size & 1);
    }
    return null;
  }

  // ---------------------------------------------------------------- MP3 and AAC: one frame after another
  const BITRATES = {
    1: [0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320], // MPEG 1, layer 3
    2: [0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160],     // MPEG 2 and 2.5
  };
  const AAC_RATES = [96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350];
  // The size in bytes and length in seconds of the frame at i, or null if there isn't one there.
  function mp3Frame(b, i) {
    if (b[i] !== 0xff || (b[i + 1] & 0xe0) !== 0xe0) return null;
    const version = (b[i + 1] >> 3) & 3, layer = (b[i + 1] >> 1) & 3, rate = b[i + 2] >> 4, freq = (b[i + 2] >> 2) & 3;
    if (version === 1 || layer !== 1 || rate === 0 || rate === 15 || freq === 3) return null;
    const hz = [44100, 48000, 32000][freq] / (version === 3 ? 1 : version === 2 ? 2 : 4);
    const kbps = BITRATES[version === 3 ? 1 : 2][rate];
    const samples = version === 3 ? 1152 : 576;
    return { size: Math.floor(samples / 8 * kbps * 1000 / hz) + ((b[i + 2] >> 1) & 1), seconds: samples / hz };
  }
  function adtsFrame(b, i) {
    if (b[i] !== 0xff || (b[i + 1] & 0xf6) !== 0xf0) return null;
    const hz = AAC_RATES[(b[i + 2] >> 2) & 15];
    const size = ((b[i + 3] & 3) << 11) | (b[i + 4] << 3) | (b[i + 5] >> 5);
    return hz && size > 7 ? { size, seconds: 1024 * ((b[i + 6] & 3) + 1) / hz } : null;
  }
  async function readFrames(file, frame) {
    let at = 0;
    const id3 = await bytes(file, 0, 10);
    if (id3.length < 10 || ['OggS', 'fLaC', '\x1aE\xdf\xa3'].includes(text(id3, 0, 4))) return null;
    if (text(id3, 0, 3) === 'ID3') at = 10 + ((id3[6] & 127) << 21 | (id3[7] & 127) << 14 | (id3[8] & 127) << 7 | (id3[9] & 127));
    const WINDOW = 1 << 22;
    const cuts = []; // { at, time, lead: where its run-up starts, leadTime }
    let b = await bytes(file, at, at + WINDOW), base = at, time = 0, found = 0, lost = 0;
    const recent = []; // the last few frames
    for (;;) {
      let i = at - base;
      if (i + 8 > b.length) {
        if (base + b.length >= file.size) break;
        base = at; b = await bytes(file, at, at + WINDOW); i = 0;
        if (b.length < 8) break;
      }
      const f = frame(b, i);
      // Two in a row, unless we're already following them: other bytes can look like the start of one.
      const next = f && (lost || !found) && i + f.size + 8 <= b.length ? frame(b, i + f.size) : f;
      if (!f || !next) {
        at++;
        if (++lost > 200000 && !found) return null;
        continue;
      }
      lost = 0;
      if (!cuts.length || time - cuts[cuts.length - 1].time >= SLICE) {
        const from = recent[0] || { at, time };
        cuts.push({ at, time, lead: from.at, leadTime: from.time });
      }
      recent.push({ at, time });
      if (recent.length > 10) recent.shift();
      at += f.size; time += f.seconds; found++;
    }
    if (found < 3) return null;
    return { seconds: time, slices: cuts.map((c, n) => ({ start: c.time, lead: c.time - c.leadTime,
      data: () => file.slice(c.lead, n + 1 < cuts.length ? cuts[n + 1].at : at).arrayBuffer() })) };
  }

  // ---------------------------------------------------------------- MP4, M4A, MOV
  // The index at the start or end of the file says where each AAC frame is. Those are put one after
  // another with a header each (ADTS), which makes a file of just the sound. A video stays unread.
  async function readMp4(file) {
    const first = await bytes(file, 0, 8);
    if (first.length < 8 || !['ftyp', 'moov', 'mdat', 'wide', 'free', 'skip'].includes(text(first, 4, 4))) return null;
    let moov = null;
    for (let at = 0; at + 8 <= file.size && !moov;) {
      const h = await bytes(file, at, at + 16);
      let size = view(h).getUint32(0), head = 8;
      if (size === 1 && h.length === 16) { size = Number(view(h).getBigUint64(8)); head = 16; }
      if (size === 0) size = file.size - at;
      if (size < head) return null;
      if (text(h, 4, 4) === 'moov') moov = await bytes(file, at + head, at + size);
      at += size;
    }
    if (!moov) return null;
    const boxes = (b) => {
      const out = [];
      for (let i = 0; i + 8 <= b.length;) {
        const size = view(b).getUint32(i) || b.length - i;
        if (size < 8) break;
        out.push([text(b, i + 4, 4), b.subarray(i + 8, i + size)]);
        i += size;
      }
      return out;
    };
    const inside = (b, ...path) => path.reduce((x, name) => x && (boxes(x).find(([n]) => n === name) || [])[1], b);
    for (const [name, trak] of boxes(moov)) {
      if (name !== 'trak') continue;
      const mdia = inside(trak, 'mdia'), hdlr = mdia && inside(mdia, 'hdlr'), mdhd = mdia && inside(mdia, 'mdhd');
      const stbl = mdia && inside(mdia, 'minf', 'stbl');
      if (!hdlr || text(hdlr, 8, 4) !== 'soun' || !mdhd || !stbl) continue;
      const scale = view(mdhd).getUint32(mdhd[0] === 1 ? 20 : 12);
      const [stsd, stts, stsc, stsz] = ['stsd', 'stts', 'stsc', 'stsz'].map((n) => inside(stbl, n));
      const stco = inside(stbl, 'stco'), co64 = inside(stbl, 'co64');
      if (!scale || !stsd || !stts || !stsc || !stsz || !(stco || co64) || text(stsd, 12, 4) !== 'mp4a') return null;
      const config = aacConfig(stsd);
      if (!config) return null;
      // Where each frame is, how big, and when.
      const sv = view(stsz), same = sv.getUint32(4), n = sv.getUint32(8);
      if (!n) return null; // the index is spread through the file (a recording made for streaming)
      const at = new Float64Array(n), when = new Float64Array(n + 1);
      const size = (i) => same || sv.getUint32(12 + 4 * i);
      const cv = view(stsc), runs = cv.getUint32(4), ov = view(stco || co64), chunks = ov.getUint32(4);
      let i = 0;
      for (let c = 0, r = 0; c < chunks && i < n; c++) {
        while (r + 1 < runs && cv.getUint32(8 + 12 * (r + 1)) <= c + 1) r++;
        let o = stco ? ov.getUint32(8 + 4 * c) : Number(ov.getBigUint64(8 + 8 * c));
        for (let k = cv.getUint32(12 + 12 * r); k > 0 && i < n; k--) { at[i] = o; o += size(i); i++; }
      }
      const count = i, tv = view(stts);
      i = 0;
      for (let e = 0, t = 0; e < tv.getUint32(4); e++) {
        for (let k = tv.getUint32(8 + 8 * e), d = tv.getUint32(12 + 8 * e); k > 0 && i < count; k--) { when[i++] = t / scale; t += d; }
        when[i] = t / scale;
      }
      const slices = [];
      for (let a = 0; a < count;) {
        let z = a;
        while (z < count && when[z] - when[a] < SLICE) z++;
        const from = Math.max(0, a - 4), to = z;
        slices.push({ start: when[a], lead: when[a] - when[from], data: () => adts(file, config, at, size, from, to) });
        a = z;
      }
      return { seconds: when[count], slices };
    }
    return null;
  }
  // The kind of AAC, from the esds box: the parts of it an ADTS header repeats.
  function aacConfig(stsd) {
    let i = -1;
    for (let k = 16; k + 4 < stsd.length; k++) if (text(stsd, k, 4) === 'esds') { i = k + 8; break; }
    if (i < 0) return null;
    const length = () => { let n = 0, c; do { c = stsd[i++]; n = n << 7 | (c & 127); } while (c & 128); return n; };
    while (i < stsd.length) {
      const tag = stsd[i++];
      const n = length();
      if (tag === 3) { const flags = stsd[i + 2]; i += 3 + (flags & 128 ? 2 : 0) + (flags & 64 ? 1 + stsd[i + 3] : 0) + (flags & 32 ? 2 : 0); }
      else if (tag === 4) { if (stsd[i] !== 0x40) return null; i += 13; } // 0x40: AAC, not MP3 or something else in an MP4
      else if (tag === 5) {
        let bit = i * 8;
        const read = (k) => { let v = 0; while (k--) { v = v << 1 | (stsd[bit >> 3] >> (7 - (bit & 7)) & 1); bit++; } return v; };
        let type = read(5);
        const freq = read(4), channels = read(4);
        if (freq > 12) return null;
        // "HE" AAC adds high notes to ordinary AAC of half the rate; decoders find them by themselves.
        if (type === 5 || type === 29) { if (read(4) === 15) read(24); type = read(5); }
        return type >= 1 && type <= 4 && channels >= 1 && channels <= 7 ? { type, freq, channels } : null;
      } else i += n;
    }
    return null;
  }
  async function adts(file, c, at, size, from, to) {
    // Sound and picture take turns in a video, so read each stretch of sound by itself.
    const parts = [];
    for (let i = from; i < to;) {
      let z = i + 1;
      while (z < to && at[z] === at[z - 1] + size(z - 1)) z++;
      parts.push(file.slice(at[i], at[z - 1] + size(z - 1)));
      i = z;
    }
    const raw = new Uint8Array(await new Blob(parts).arrayBuffer());
    const out = new Uint8Array(raw.length + 7 * (to - from));
    let o = 0, r = 0;
    for (let i = from; i < to; i++) {
      const n = size(i), full = n + 7;
      out.set([0xff, 0xf1, (c.type - 1) << 6 | c.freq << 2 | c.channels >> 2, (c.channels & 3) << 6 | full >> 11, full >> 3 & 255, (full & 7) << 5 | 0x1f, 0xfc], o);
      out.set(raw.subarray(r, r + n), o + 7);
      o += full; r += n;
    }
    return out.buffer;
  }

  // ---------------------------------------------------------------- everything else
  async function readWhole(file) {
    const head = await bytes(file, 0, 64);
    let seconds = 0;
    if (text(head, 0, 4) === 'OggS') {
      // The last page says how much sound came before it.
      const tail = await bytes(file, Math.max(0, file.size - 70000), file.size);
      const hz = text(head, 28, 8) === 'OpusHead' ? 48000 : text(head, 29, 6) === 'vorbis' ? view(head).getUint32(40, true) : 0;
      for (let i = tail.length - 14; i >= 0 && hz && !seconds; i--) if (text(tail, i, 4) === 'OggS') seconds = Number(view(tail).getBigInt64(i + 6, true)) / hz;
    } else if (text(head, 0, 4) === 'fLaC') {
      const hz = head[18] << 12 | head[19] << 4 | head[20] >> 4;
      seconds = hz ? ((head[21] & 15) * 2 ** 32 + view(head).getUint32(22)) / hz : 0;
    }
    if (seconds > WHOLE || (!seconds && file.size > WHOLE_BYTES)) throw new TooLong();
    return { seconds: seconds > 0 ? seconds : 0, slices: [{ start: 0, lead: 0, data: () => file.arrayBuffer() }] };
  }

  // Plain sound from a small file.
  async function decode(data) {
    const buf = await new OfflineAudioContext(1, 1, RATE).decodeAudioData(data);
    const out = new Float32Array(buf.length);
    for (let c = 0; c < buf.numberOfChannels; c++) {
      const ch = buf.getChannelData(c);
      for (let i = 0; i < out.length; i++) out[i] += ch[i] / buf.numberOfChannels;
    }
    return out;
  }

  // The quietest moment in the last part of some sound, so a cut there doesn't split a word.
  function quietSpot(s, from, to) {
    const step = RATE / 20, wide = 4; // 50 ms steps, 200 ms at a time
    const loud = [];
    for (let i = from; i + step <= to; i += step) { let e = 0; for (let k = i; k < i + step; k++) e += s[k] * s[k]; loud.push(e); }
    let best = Infinity, at = to;
    for (let i = 0; i + wide <= loud.length; i++) {
      let e = 0;
      for (let k = 0; k < wide; k++) e += loud[i + k];
      if (e <= best) { best = e; at = from + (i + wide / 2) * step; }
    }
    return at;
  }

  const CANT = 'CoffeeTalk can’t open this kind of recording. Save it as MP3, M4A, MP4 or WAV and try again.';

  // Opens a recording: { seconds, pieces() }. pieces() goes through it, giving { start, sound } for each
  // couple of minutes, as 16 kHz samples. The first part is opened straight away, so a file that
  // can't be read says so before anything else happens.
  async function open(file) {
    let rec = null;
    for (const read of [readWav, readMp4, (f) => readFrames(f, mp3Frame), (f) => readFrames(f, adtsFrame)]) {
      try { rec = await read(file); } catch (_) { rec = null; }
      if (rec && rec.slices.length) {
        try { rec.first = await decode(await rec.slices[0].data()); break; } catch (_) { rec = null; }
      } else rec = null;
    }
    if (!rec) {
      try {
        rec = await readWhole(file);
        rec.first = await decode(await rec.slices[0].data());
      } catch (e) {
        throw new Error(e instanceof TooLong ? 'CoffeeTalk can only open a recording this long as MP3, M4A, MP4 or WAV. Save it as one of those and try again.' : CANT);
      }
      rec.seconds = rec.first.length / RATE;
    }
    if (!rec.first.length) throw new Error('This recording is empty.');

    async function* pieces() {
      let kept = new Float32Array(0), start = 0; // sound not sent yet, and when it begins
      for (let n = 0; n < rec.slices.length; n++) {
        const sl = rec.slices[n];
        let s = n ? await decode(await sl.data()) : rec.first;
        rec.first = null;
        if (sl.lead) s = s.subarray(Math.min(s.length, Math.round(sl.lead * RATE)));
        const all = new Float32Array(kept.length + s.length);
        all.set(kept); all.set(s, kept.length);
        start = sl.start - kept.length / RATE; // by the file's own clock, so small errors don't add up
        kept = all;
        const last = n === rec.slices.length - 1;
        while (kept.length > PIECE * RATE * (last ? 1.25 : 1)) {
          const cut = quietSpot(kept, (PIECE - 20) * RATE, PIECE * RATE);
          yield { start, sound: kept.subarray(0, cut) };
          kept = kept.slice(cut); start += cut / RATE;
        }
      }
      if (kept.length > RATE / 4) yield { start, sound: kept };
    }
    return { seconds: rec.seconds, pieces };
  }

  const loudest = (s) => { let top = 0; for (let i = 0; i < s.length; i++) { const a = Math.abs(s[i]); if (a > top) top = a; } return top; };

  window.KPRecording = { isRecording, open, loudest, types: 'audio/*,video/*,' + EXT.map((x) => '.' + x).join(',') };
})();
