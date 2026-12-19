// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// A small ONNX model runner in plain JavaScript, for the "Hey CoffeeTalk" wake word where ONNX
// Runtime's prebuilt WebAssembly isn't there (the F-Droid edition's on-phone server). It reads the
// same .onnx files and has just the operations the wake word's two models use. It offers the part
// of ONNX Runtime Web's interface that voice.js calls: InferenceSession.create, run, inputNames,
// outputNames and Tensor.
'use strict';
(() => {
  // ------------------------------------------------------------------ reading .onnx (protobuf)
  class Reader {
    constructor(bytes) { this.b = bytes; this.p = 0; this.dv = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength); }
    get done() { return this.p >= this.b.length; }
    varint() {
      const first = this.b[this.p];
      if (first < 0x80) { this.p++; return first; }
      // int64 values, negative ones (-1 in Reshape shapes) included.
      let v = 0n, shift = 0n, byte;
      do { byte = this.b[this.p++]; v |= BigInt(byte & 0x7f) << shift; shift += 7n; } while (byte & 0x80);
      return Number(BigInt.asIntN(64, v));
    }
    key() { const k = this.varint(); return [Math.floor(k / 8), k & 7]; }
    bytes() { const n = this.varint(); const v = this.b.subarray(this.p, this.p + n); this.p += n; return v; }
    string() { return new TextDecoder().decode(this.bytes()); }
    float() { const v = this.dv.getFloat32(this.p, true); this.p += 4; return v; }
    skip(wire) {
      if (wire === 0) this.varint();
      else if (wire === 1) this.p += 8;
      else if (wire === 2) { const n = this.varint(); this.p += n; }
      else if (wire === 5) this.p += 4;
      else throw new Error('Unsupported protobuf field type ' + wire);
    }
    // Repeated numbers can come packed (one length-delimited field) or one per field.
    numbers(wire, out, read) {
      if (wire !== 2) { out.push(read.call(this)); return; }
      const end = this.p + this.varint();
      while (this.p < end) out.push(read.call(this));
    }
  }

  const FLOAT = 1, INT32 = 6, INT64 = 7, DOUBLE = 11;

  function readTensor(bytes) {
    const r = new Reader(bytes);
    const t = { dims: [], type: FLOAT, name: '', floats: [], ints: [], raw: null };
    while (!r.done) {
      const [f, w] = r.key();
      if (f === 1) r.numbers(w, t.dims, r.varint);
      else if (f === 2) t.type = r.varint();
      else if (f === 4) r.numbers(w, t.floats, r.float);
      else if (f === 5 || f === 7) r.numbers(w, t.ints, r.varint);
      else if (f === 8) t.name = r.string();
      else if (f === 9) t.raw = r.bytes();
      else r.skip(w);
    }
    const size = t.dims.reduce((a, d) => a * d, 1);
    let data;
    if (t.type === FLOAT) {
      if (t.raw) {
        const copy = new Uint8Array(t.raw); // copies, so the floats are aligned
        data = new Float32Array(copy.buffer, 0, size);
      } else data = Float32Array.from(t.floats);
    } else if (t.type === INT64 || t.type === INT32) {
      if (t.raw) {
        const dv = new DataView(t.raw.buffer, t.raw.byteOffset, t.raw.byteLength);
        const step = t.type === INT64 ? 8 : 4;
        data = new Float64Array(size);
        for (let i = 0; i < size; i++) data[i] = step === 8 ? Number(dv.getBigInt64(i * 8, true)) : dv.getInt32(i * 4, true);
      } else data = Float64Array.from(t.ints);
    } else if (t.type === DOUBLE && t.raw) {
      data = Float32Array.from(new Float64Array(new Uint8Array(t.raw).buffer, 0, size));
    } else throw new Error('Unsupported tensor type ' + t.type + ' in ' + t.name);
    return { name: t.name, tensor: new Tensor('float32', data, t.dims) };
  }

  function readAttribute(bytes) {
    const r = new Reader(bytes);
    const a = { name: '', f: 0, i: 0, s: null, t: null, floats: [], ints: [] };
    while (!r.done) {
      const [f, w] = r.key();
      if (f === 1) a.name = r.string();
      else if (f === 2) a.f = r.float();
      else if (f === 3) a.i = r.varint();
      else if (f === 4) a.s = new TextDecoder().decode(r.bytes());
      else if (f === 5) a.t = readTensor(r.bytes()).tensor;
      else if (f === 7) r.numbers(w, a.floats, r.float);
      else if (f === 8) r.numbers(w, a.ints, r.varint);
      else r.skip(w);
    }
    return a;
  }

  function readNode(bytes) {
    const r = new Reader(bytes);
    const n = { inputs: [], outputs: [], op: '', attrs: {} };
    while (!r.done) {
      const [f, w] = r.key();
      if (f === 1) n.inputs.push(r.string());
      else if (f === 2) n.outputs.push(r.string());
      else if (f === 4) n.op = r.string();
      else if (f === 5) { const a = readAttribute(r.bytes()); n.attrs[a.name] = a; }
      else r.skip(w);
    }
    return n;
  }

  function valueName(bytes) {
    const r = new Reader(bytes);
    while (!r.done) { const [f, w] = r.key(); if (f === 1) return r.string(); r.skip(w); }
    return '';
  }

  function readModel(bytes) {
    let r = new Reader(bytes);
    let graph = null;
    while (!r.done) { const [f, w] = r.key(); if (f === 7) graph = r.bytes(); else r.skip(w); }
    if (!graph) throw new Error('No graph in this model.');
    r = new Reader(graph);
    const g = { nodes: [], init: new Map(), inputs: [], outputs: [] };
    while (!r.done) {
      const [f, w] = r.key();
      if (f === 1) g.nodes.push(readNode(r.bytes()));
      else if (f === 5) { const t = readTensor(r.bytes()); g.init.set(t.name, t.tensor); }
      else if (f === 11) g.inputs.push(valueName(r.bytes()));
      else if (f === 12) g.outputs.push(valueName(r.bytes()));
      else r.skip(w);
    }
    g.inputs = g.inputs.filter((n) => !g.init.has(n));
    return g;
  }

  // ------------------------------------------------------------------ tensors and operations
  class Tensor {
    constructor(type, data, dims) { this.type = type; this.data = data; this.dims = dims.slice(); }
    get size() { return this.data.length; }
  }
  const size = (dims) => dims.reduce((a, d) => a * d, 1);
  const strides = (dims) => { const s = new Array(dims.length); let k = 1; for (let i = dims.length - 1; i >= 0; i--) { s[i] = k; k *= dims[i]; } return s; };
  const ints = (a, def) => (a ? a.ints : def);

  // Element by element, with NumPy broadcasting.
  function binary(x, y, fn) {
    if (x.size === y.size && x.dims.join() === y.dims.join()) {
      const out = new Float32Array(x.size);
      for (let i = 0; i < out.length; i++) out[i] = fn(x.data[i], y.data[i]);
      return new Tensor('float32', out, x.dims);
    }
    if (y.size === 1) { const b = y.data[0]; const out = new Float32Array(x.size); for (let i = 0; i < out.length; i++) out[i] = fn(x.data[i], b); return new Tensor('float32', out, x.dims); }
    if (x.size === 1) { const a = x.data[0]; const out = new Float32Array(y.size); for (let i = 0; i < out.length; i++) out[i] = fn(a, y.data[i]); return new Tensor('float32', out, y.dims); }
    const rank = Math.max(x.dims.length, y.dims.length);
    const pad = (d) => Array(rank - d.length).fill(1).concat(d);
    const xd = pad(x.dims), yd = pad(y.dims);
    const od = xd.map((d, i) => {
      if (d !== yd[i] && d !== 1 && yd[i] !== 1) throw new Error('Shapes ' + x.dims + ' and ' + y.dims + " don't broadcast");
      return Math.max(d, yd[i]);
    });
    const xs = strides(xd).map((s, i) => (xd[i] === 1 ? 0 : s)), ys = strides(yd).map((s, i) => (yd[i] === 1 ? 0 : s));
    const os = strides(od);
    const out = new Float32Array(size(od));
    for (let i = 0; i < out.length; i++) {
      let xi = 0, yi = 0, rest = i;
      for (let k = 0; k < rank; k++) { const c = Math.floor(rest / os[k]); rest -= c * os[k]; xi += c * xs[k]; yi += c * ys[k]; }
      out[i] = fn(x.data[xi], y.data[yi]);
    }
    return new Tensor('float32', out, od);
  }
  const unary = (x, fn) => { const out = new Float32Array(x.size); for (let i = 0; i < out.length; i++) out[i] = fn(x.data[i]); return new Tensor('float32', out, x.dims); };

  // 2-D convolution, the wake word's hot spot. Works on a padded channels-last copy of the input with
  // the weights rearranged to [kh][kw][c][m] (once per weight tensor), so the innermost loop runs
  // along the output channels through memory in order, which JavaScript engines do quickly.
  // With `old` (this layer's output for the window before) and `shift` (how many rows the window
  // moved), only the rows that are new get computed; the rest are the old ones, moved up.
  function conv2d(x, w, b, a, old, shift) {
    const [N, C, H, W] = x.dims;
    const [M, , KH, KW] = w.dims;
    const [sh, sw] = ints(a.strides, [1, 1]);
    const [dh, dw] = ints(a.dilations, [1, 1]);
    const [pt, pl, pb, pr] = ints(a.pads, [0, 0, 0, 0]);
    const Hp = H + pt + pb, Wp = W + pl + pr;
    const OH = Math.floor((Hp - dh * (KH - 1) - 1) / sh) + 1, OW = Math.floor((Wp - dw * (KW - 1) - 1) / sw) + 1;
    if (!w.mLast) {
      const t = new Float32Array(w.size);
      for (let m = 0; m < M; m++) for (let c = 0; c < C; c++) for (let kh = 0; kh < KH; kh++) for (let kw = 0; kw < KW; kw++)
        t[((kh * KW + kw) * C + c) * M + m] = w.data[((m * C + c) * KH + kh) * KW + kw];
      w.mLast = t;
    }
    const wt = w.mLast, X = x.data;
    const out = new Float32Array(N * M * OH * OW);
    const xh = new Float32Array(Hp * Wp * C), acc = new Float32Array(OH * OW * M);
    for (let n = 0; n < N; n++) {
      xh.fill(0);
      for (let c = 0; c < C; c++) for (let i = 0; i < H; i++) {
        const src = ((n * C + c) * H + i) * W, dst = ((i + pt) * Wp + pl) * C + c;
        for (let j = 0; j < W; j++) xh[dst + j * C] = X[src + j];
      }
      const from = old ? Math.max(0, OH - shift) * OW : 0;
      for (let o = from; o < OH * OW; o++) {
        const ao = o * M;
        if (b) for (let m = 0; m < M; m++) acc[ao + m] = b.data[m];
        else for (let m = 0; m < M; m++) acc[ao + m] = 0;
        const oh = Math.floor(o / OW), ow = o - oh * OW;
        for (let kh = 0; kh < KH; kh++) {
          const ih = oh * sh + kh * dh;
          for (let kw = 0; kw < KW; kw++) {
            const xi = (ih * Wp + ow * sw + kw * dw) * C, wi = (kh * KW + kw) * C * M;
            for (let c = 0; c < C; c++) {
              const xv = xh[xi + c];
              if (xv === 0) continue;
              const wr = wi + c * M;
              for (let m = 0; m < M; m++) acc[ao + m] += xv * wt[wr + m];
            }
          }
        }
      }
      const o0 = n * M * OH * OW;
      for (let o = from; o < OH * OW; o++) for (let m = 0; m < M; m++) out[o0 + m * OH * OW + o] = acc[o * M + m];
      if (from) for (let m = 0; m < M; m++) out.set(old.data.subarray(o0 + m * OH * OW + shift * OW, o0 + m * OH * OW + OH * OW), o0 + m * OH * OW);
    }
    return new Tensor('float32', out, [N, M, OH, OW]);
  }

  // Convolution over 1 or 2 spatial dimensions (N, C, [H,] W), any stride, padding and dilation.
  function conv(x, w, b, a) {
    if (x.dims.length === 4 && (!a.group || a.group.i === 1)) return conv2d(x, w, b, a);
    const one = x.dims.length === 3;
    const [N, C] = x.dims;
    const H = one ? 1 : x.dims[2], W = x.dims[one ? 2 : 3];
    const M = w.dims[0], CG = w.dims[1];
    const KH = one ? 1 : w.dims[2], KW = w.dims[one ? 2 : 3];
    const group = a.group ? a.group.i : 1;
    let [sh, sw] = one ? [1, ...ints(a.strides, [1])] : ints(a.strides, [1, 1]);
    let [dh, dw] = one ? [1, ...ints(a.dilations, [1])] : ints(a.dilations, [1, 1]);
    const p = ints(a.pads, one ? [0, 0] : [0, 0, 0, 0]);
    const [pt, pl, pb, pr] = one ? [0, p[0], 0, p[1]] : p;
    if (a.auto_pad && a.auto_pad.s && a.auto_pad.s !== 'NOTSET') throw new Error('auto_pad ' + a.auto_pad.s + ' is not supported');
    const OH = Math.floor((H + pt + pb - dh * (KH - 1) - 1) / sh) + 1;
    const OW = Math.floor((W + pl + pr - dw * (KW - 1) - 1) / sw) + 1;
    const out = new Float32Array(N * M * OH * OW);
    const X = x.data, Wt = w.data, mPerG = M / group;
    for (let n = 0; n < N; n++) {
      for (let m = 0; m < M; m++) {
        const o0 = ((n * M) + m) * OH * OW;
        if (b) out.fill(b.data[m], o0, o0 + OH * OW);
        const g = Math.floor(m / mPerG);
        for (let cg = 0; cg < CG; cg++) {
          const c = g * CG + cg;
          const x0 = ((n * C) + c) * H * W;
          for (let kh = 0; kh < KH; kh++) {
            for (let kw = 0; kw < KW; kw++) {
              const wv = Wt[(((m * CG) + cg) * KH + kh) * KW + kw];
              if (wv === 0) continue;
              // Output columns whose input column is inside the row.
              const off = kw * dw - pl;
              const owFrom = Math.max(0, Math.ceil(-off / sw)), owTo = Math.min(OW, Math.floor((W - 1 - off) / sw) + 1);
              for (let oh = 0; oh < OH; oh++) {
                const ih = oh * sh + kh * dh - pt;
                if (ih < 0 || ih >= H) continue;
                const xr = x0 + ih * W + off, orow = o0 + oh * OW;
                if (sw === 1) for (let ow = owFrom; ow < owTo; ow++) out[orow + ow] += wv * X[xr + ow];
                else for (let ow = owFrom; ow < owTo; ow++) out[orow + ow] += wv * X[xr + ow * sw];
              }
            }
          }
        }
      }
    }
    return new Tensor('float32', out, one ? [N, M, OW] : [N, M, OH, OW]);
  }

  function maxPool(x, a, old, shift) {
    const [N, C, H, W] = x.dims;
    const [KH, KW] = ints(a.kernel_shape);
    const [sh, sw] = ints(a.strides, [1, 1]);
    const [pt, pl, pb, pr] = ints(a.pads, [0, 0, 0, 0]);
    if (a.ceil_mode && a.ceil_mode.i) throw new Error('MaxPool ceil_mode is not supported');
    const OH = Math.floor((H + pt + pb - KH) / sh) + 1, OW = Math.floor((W + pl + pr - KW) / sw) + 1;
    const out = new Float32Array(N * C * OH * OW);
    const from = old ? Math.max(0, OH - shift) : 0;
    for (let nc = 0; nc < N * C; nc++) {
      const x0 = nc * H * W;
      let o = (nc * OH + from) * OW;
      if (from) out.set(old.data.subarray(nc * OH * OW + shift * OW, (nc + 1) * OH * OW), nc * OH * OW);
      for (let oh = from; oh < OH; oh++) {
        for (let ow = 0; ow < OW; ow++) {
          let best = -Infinity;
          for (let kh = 0; kh < KH; kh++) {
            const ih = oh * sh + kh - pt;
            if (ih < 0 || ih >= H) continue;
            for (let kw = 0; kw < KW; kw++) {
              const iw = ow * sw + kw - pl;
              if (iw < 0 || iw >= W) continue;
              const v = x.data[x0 + ih * W + iw];
              if (v > best) best = v;
            }
          }
          out[o++] = best;
        }
      }
    }
    return new Tensor('float32', out, [N, C, OH, OW]);
  }

  function transpose(x, a) {
    const r = x.dims.length;
    const perm = a.perm ? a.perm.ints : x.dims.map((_, i) => r - 1 - i);
    const od = perm.map((p) => x.dims[p]);
    const is = strides(x.dims), os = strides(od);
    const out = new Float32Array(x.size);
    for (let i = 0; i < out.length; i++) {
      let rest = i, src = 0;
      for (let k = 0; k < r; k++) { const c = Math.floor(rest / os[k]); rest -= c * os[k]; src += c * is[perm[k]]; }
      out[i] = x.data[src];
    }
    return new Tensor('float32', out, od);
  }

  // (..., n, k) × (k, m), or the same batch shape on both sides.
  function matMul(x, y) {
    const k = x.dims[x.dims.length - 1], n = x.dims[x.dims.length - 2];
    const m = y.dims[y.dims.length - 1];
    if (y.dims[y.dims.length - 2] !== k) throw new Error("MatMul shapes don't match");
    const batch = size(x.dims.slice(0, -2));
    const yBatch = y.dims.length > 2 ? size(y.dims.slice(0, -2)) : 1;
    if (yBatch !== 1 && yBatch !== batch) throw new Error('MatMul batch broadcasting is not supported');
    const out = new Float32Array(batch * n * m);
    for (let bi = 0; bi < batch; bi++) {
      const x0 = bi * n * k, y0 = (yBatch === 1 ? 0 : bi) * k * m, o0 = bi * n * m;
      for (let i = 0; i < n; i++) {
        for (let j = 0; j < k; j++) {
          const v = x.data[x0 + i * k + j];
          if (v === 0) continue;
          const yr = y0 + j * m, orow = o0 + i * m;
          for (let l = 0; l < m; l++) out[orow + l] += v * y.data[yr + l];
        }
      }
    }
    return new Tensor('float32', out, x.dims.slice(0, -1).concat([m]));
  }

  function reduceMax(x, a) {
    const r = x.dims.length;
    const axes = (a.axes ? a.axes.ints : x.dims.map((_, i) => i)).map((v) => (v < 0 ? v + r : v));
    const keep = a.keepdims ? a.keepdims.i !== 0 : true;
    const od = x.dims.map((d, i) => (axes.includes(i) ? 1 : d));
    const is = strides(x.dims), os = strides(od);
    const out = new Float32Array(size(od)).fill(-Infinity);
    for (let i = 0; i < x.size; i++) {
      let rest = i, o = 0;
      for (let k = 0; k < r; k++) { const c = Math.floor(rest / is[k]); rest -= c * is[k]; if (!axes.includes(k)) o += c * os[k]; }
      if (x.data[i] > out[o]) out[o] = x.data[i];
    }
    return new Tensor('float32', out, keep ? od : od.filter((_, i) => !axes.includes(i)));
  }

  function reshape(x, shape) {
    const want = Array.from(shape.data, (d, i) => (d === 0 ? x.dims[i] : d));
    const known = want.reduce((p, d) => (d === -1 ? p : p * d), 1);
    return new Tensor('float32', x.data, want.map((d) => (d === -1 ? x.size / known : d)));
  }

  function unsqueeze(x, axes) {
    const r = x.dims.length + axes.length;
    const at = axes.map((v) => (v < 0 ? v + r : v));
    const dims = [];
    for (let i = 0, j = 0; i < r; i++) dims.push(at.includes(i) ? 1 : x.dims[j++]);
    return new Tensor('float32', x.data, dims);
  }

  const OPS = {
    Constant: (n) => [n.attrs.value.t],
    Unsqueeze: (n, [x, axes]) => [unsqueeze(x, axes ? Array.from(axes.data) : ints(n.attrs.axes))],
    Reshape: (n, [x, shape]) => [reshape(x, shape)],
    Conv: (n, [x, w, b]) => [conv(x, w, b, n.attrs)],
    MaxPool: (n, [x]) => [maxPool(x, n.attrs)],
    Transpose: (n, [x]) => [transpose(x, n.attrs)],
    MatMul: (n, [x, y]) => [matMul(x, y)],
    Add: (n, [x, y]) => [binary(x, y, (a, b) => a + b)],
    Sub: (n, [x, y]) => [binary(x, y, (a, b) => a - b)],
    Mul: (n, [x, y]) => [binary(x, y, (a, b) => a * b)],
    Div: (n, [x, y]) => [binary(x, y, (a, b) => a / b)],
    Pow: (n, [x, y]) => [y.size === 1 && y.data[0] === 2 ? unary(x, (v) => v * v) : binary(x, y, Math.pow)],
    Max: (n, xs) => [xs.reduce((acc, t) => binary(acc, t, Math.max))],
    LeakyRelu: (n, [x]) => { const al = n.attrs.alpha ? n.attrs.alpha.f : 0.01; return [unary(x, (v) => (v < 0 ? v * al : v))]; },
    Log: (n, [x]) => [unary(x, Math.log)],
    Clip: (n, [x, lo, hi]) => {
      const a = lo ? lo.data[0] : (n.attrs.min ? n.attrs.min.f : -Infinity);
      const b = hi ? hi.data[0] : (n.attrs.max ? n.attrs.max.f : Infinity);
      return [unary(x, (v) => (v < a ? a : v > b ? b : v))];
    },
    ReduceMax: (n, [x]) => [reduceMax(x, n.attrs)],
    Cast: (n, [x]) => [x], // every value here is held as a float already
  };

  // Sliding windows: the wake word's embedding model looks at the last 76 melspectrogram rows, and
  // each run comes 8 rows after the one before. Its layers only look along time through
  // convolutions and pooling with no padding in time, so most of each layer's rows are the same as
  // last time, a few rows up. A model that is one chain of such layers keeps every layer's output,
  // and later runs work out only the new rows: the same numbers, about eight times faster.
  const SLIDES = { Conv: 1, MaxPool: 1, LeakyRelu: 0, Relu: 0, Max: 0, Add: 0, Mul: 0, Reshape: 0 };
  function slidingChain(g) {
    const n = g.nodes;
    if (n.length < 3 || n[0].op !== 'Reshape' || n[0].inputs[0] !== g.inputs[0] || g.inputs.length !== 1) return false;
    for (let i = 1; i < n.length; i++) {
      const node = n[i];
      if (!(node.op in SLIDES) || node.inputs[0] !== n[i - 1].outputs[0]) return false;
      if (node.inputs.slice(1).some((name) => name && !g.init.has(name))) return false;
      if (node.op === 'Reshape' && i !== n.length - 1) return false;
      if (node.op === 'Conv' || node.op === 'MaxPool') {
        const pads = ints(node.attrs.pads, [0, 0, 0, 0]), st = ints(node.attrs.strides, [1, 1]), dl = ints(node.attrs.dilations, [1, 1]);
        if (pads.length !== 4 || pads[0] || pads[2] || dl[0] !== 1) return false;
        if (node.op === 'Conv' && (st[0] !== 1 || (node.attrs.group && node.attrs.group.i !== 1))) return false;
      }
      if (['Max', 'Add', 'Mul'].includes(node.op) && node.inputs.slice(1).some((name) => g.init.get(name).size !== 1)) return false;
    }
    return n[n.length - 1].outputs[0] === g.outputs[0];
  }

  // How many rows (along the third axis) b moved up from a: b[0 … H-s) equals a[s … H).
  function slide(a, b) {
    if (!a || a.dims.join() !== b.dims.join() || b.dims.length !== 4) return -1;
    const [N, C, H, W] = b.dims;
    next: for (let s = 1; s < H; s++) {
      for (let nc = 0; nc < N * C; nc++) {
        const base = nc * H * W;
        for (let i = 0; i < (H - s) * W; i++) if (a.data[base + s * W + i] !== b.data[base + i]) continue next;
      }
      return s;
    }
    return -1;
  }

  class InferenceSession {
    constructor(graph) {
      this.g = graph;
      this.inputNames = graph.inputs;
      this.outputNames = graph.outputs;
      for (const node of graph.nodes) if (!OPS[node.op]) throw new Error('The wake word model uses ' + node.op + ', which this runner lacks.');
      this.sliding = slidingChain(graph);
      this.last = null; // every layer's output from the last run, for sliding windows
    }
    static async create(url) {
      const r = await fetch(url);
      if (!r.ok) throw new Error('Couldn’t load ' + url);
      return new InferenceSession(readModel(new Uint8Array(await r.arrayBuffer())));
    }
    static fromBytes(bytes) { return new InferenceSession(readModel(bytes)); }
    async run(feeds) {
      const vals = new Map(this.g.init);
      for (const [k, v] of Object.entries(feeds)) vals.set(k, v);
      const nodes = this.g.nodes;
      let shift = -1;
      for (let i = 0; i < nodes.length; i++) {
        const node = nodes[i];
        const ins = node.inputs.map((name) => (name ? vals.get(name) : undefined));
        let outs;
        if (this.sliding && i === 0) {
          outs = OPS[node.op](node, ins);
          shift = slide(this.last && this.last.get(node.outputs[0]), outs[0]);
        } else if (shift > 0 && node.op === 'Conv') {
          outs = [conv2d(ins[0], ins[1], ins[2], node.attrs, this.last.get(node.outputs[0]), shift)];
        } else if (shift > 0 && node.op === 'MaxPool') {
          const sh = ints(node.attrs.strides, [1, 1])[0];
          if (shift % sh) { shift = -1; outs = OPS[node.op](node, ins); }
          else { shift /= sh; outs = [maxPool(ins[0], node.attrs, this.last.get(node.outputs[0]), shift)]; }
        } else {
          outs = OPS[node.op](node, ins);
        }
        node.outputs.forEach((name, k) => vals.set(name, outs[k]));
      }
      if (this.sliding) this.last = vals;
      const res = {};
      for (const name of this.outputNames) res[name] = vals.get(name);
      return res;
    }
  }

  const api = { InferenceSession, Tensor };
  if (typeof window !== 'undefined') window.KPOnnxLite = api;
  if (typeof module !== 'undefined') module.exports = api;
})();
