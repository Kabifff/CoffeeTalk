// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// onnx-lite.js runs the wake word's two models the way ONNX Runtime does. The expected numbers below
// came from ONNX Runtime (Python, onnxruntime) for the same inputs. Run: node web/tests/onnx-lite.test.js
'use strict';
const fs = require('fs');
const path = require('path');
const assert = require('assert');
const { InferenceSession, Tensor } = require('../static/onnx-lite.js');

const wake = (f) => new Uint8Array(fs.readFileSync(path.join(__dirname, '..', 'static', 'wake', f)));
function lcg(seed) {
  let s = seed >>> 0;
  return () => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return (s >>> 8) / 16777216; };
}
function close(got, want, tol, what) {
  assert.strictEqual(got.length, want.length, what + ': length');
  for (let i = 0; i < want.length; i++) {
    if (Math.abs(got[i] - want[i]) > tol) assert.fail(what + '[' + i + '] = ' + got[i] + ', want ' + want[i]);
  }
}

const MEL = [84.6611, 83.0512, 76.3683, 74.4528, 91.1872, 92.5168, 79.6889, 75.6795, 79.9909, 79.4487, 74.9538, 68.6551, 70.2458, 79.3063, 83.0387, 81.3474, 80.1871, 78.7845, 74.3091, 78.4203, 78.6771, 77.9454, 77.125, 79.081, 78.1856, 79.6014, 81.3857, 75.1681, 74.9648, 79.3104, 80.4379, 80.7295, 76.8883, 75.5259, 75.1788, 75.4298, 91.1528, 92.8525, 80.3809, 78.0287, 75.7686, 75.4177, 73.7714, 78.5815, 78.1244, 79.7924, 84.7392, 83.9001, 73.9129, 79.3824, 76.217, 82.2815, 81.8158, 79.5568, 79.3497, 77.1475, 78.6026, 80.1324, 79.9682, 72.9976, 71.4179, 80.1382, 80.7422, 81.3775, 79.208, 78.4626, 77.4295, 74.2238, 88.6443, 90.2221, 75.2384, 77.8621, 81.8856, 75.35, 76.8016, 74.633, 81.5086, 83.6202, 81.8675, 76.9345, 75.2841, 74.7609, 80.0664, 82.5924, 79.0997, 79.9323, 84.5876, 82.8968, 76.1102, 76.6181, 80.7143, 77.1768, 78.0684, 78.2929, 78.3132, 80.7261, 84.4989, 82.9126, 81.9897, 79.5109, 90.1972, 93.0053, 80.682, 78.0967, 79.5818, 72.8968, 79.9043, 80.5958, 77.4851, 71.7794, 79.1722, 77.8956, 76.0792, 82.5289, 81.8753, 83.003, 82.7124, 81.4635, 80.2194, 82.0813, 76.4106, 76.3352, 72.7406, 79.5591, 76.5961, 77.6971, 78.8543, 79.4726, 83.7262, 81.2536, 80.8507, 78.1978, 92.5203, 93.0954, 79.8313, 80.4463, 82.9422, 79.0173, 75.7012, 80.035, 82.1858, 77.3676, 74.928, 80.7644, 79.1995, 85.8057, 81.9729, 78.6072, 77.4593, 80.4358, 81.3824, 84.5466, 79.714, 79.5865, 78.7633, 76.5068, 79.5456, 82.3182, 81.7151, 82.9546, 79.659, 75.4591, 77.8025, 78.8179, 92.4915, 93.8476, 81.9946, 75.0491, 77.107, 75.4556, 77.7297, 82.7519, 81.2215, 73.213, 75.939, 72.6881, 76.0784, 80.9932, 77.1361, 77.1556, 75.5368, 74.5947, 78.8929, 80.7021, 77.4387, 79.1168, 80.9462, 79.3988, 77.9821, 79.9795, 80.1249, 81.7957, 79.2609, 78.0508, 72.0925, 69.2813, 90.7061, 92.9579, 81.3015, 77.8134, 75.8275, 79.401, 82.0179, 77.734, 78.9459, 77.5298, 76.5674, 74.2768, 74.0559, 78.8482, 74.995, 77.87, 82.6128, 80.8894, 77.8982, 79.0356, 73.675, 76.7147, 81.4192, 85.3252, 80.4116, 81.1375, 81.5877, 79.8805, 78.9604, 78.235, 76.9962, 77.9932, 90.0387, 91.2193, 80.4739, 74.0989, 76.2931, 73.7623, 78.1644, 80.4057, 75.6828, 80.7005, 77.2121, 78.6484, 76.355, 75.9398, 77.759, 78.3638, 83.0955, 82.4621, 78.4597, 83.6, 79.9746, 78.4193, 80.5803, 81.927, 84.4354, 83.0696, 79.5179, 80.2399];
const EMB = [-2.0411, 16.3123, 1.4824, -8.5649, 13.2328, 18.9981, 13.4804, -11.4555, -4.7543, 13.3282, -32.6614, -6.2289, 2.5938, -5.5078, -0.0261, -2.1883, 4.8268, -1.7989, 5.929, -12.8564, 2.0659, 19.6459, -13.4661, -1.683, -10.5412, 12.4389, -25.0683, 2.1007, 4.0981, 0.6291, -6.288, 18.4654, -21.1037, -2.6933, -18.0906, -1.7958, 36.0798, 34.4779, -2.3512, 39.2678, -8.0139, -1.1697, 53.0595, -14.4536, -22.0146, -9.9541, -13.7804, 6.5041, 2.06, 1.011, -16.9792, 9.3861, 12.9092, 7.243, -8.4588, -15.2895, -13.021, 25.9203, -26.4325, 2.3293, 9.6524, 3.689, 3.6787, -5.8231, 28.3082, 13.5548, 8.7878, -14.1204, -0.4866, -11.8609, -8.5175, 25.8994, 19.1973, -16.1767, 18.9684, 5.1938, 0.3842, 6.425, -21.6099, -40.1007, 8.1383, 12.4773, 7.9524, -9.1553, 8.4619, 1.2066, 3.7421, -14.0884, 4.8567, 42.362, 5.7004, 17.7963, 22.5173, -33.9039, 3.9862, 32.5885];

(async () => {
  // The melspectrogram of 110 ms of a tone in noise.
  let r = lcg(12345);
  const audio = new Float32Array(1760);
  for (let i = 0; i < audio.length; i++) audio[i] = (r() * 2 - 1) * 8000 + 3000 * Math.sin(2 * Math.PI * 440 * i / 16000);
  const mel = InferenceSession.fromBytes(wake('melspectrogram.onnx'));
  const m = (await mel.run({ input: new Tensor('float32', audio, [1, 1760]) }))[mel.outputNames[0]];
  assert.deepStrictEqual(m.dims, [1, 1, 8, 32]);
  close(m.data, MEL, 2e-3, 'melspectrogram');

  // The speech embedding of one window.
  r = lcg(777);
  const win = new Float32Array(76 * 32);
  for (let i = 0; i < win.length; i++) win[i] = r() * 6 - 2;
  const emb = InferenceSession.fromBytes(wake('embedding_model.onnx'));
  assert.ok(emb.sliding, 'the embedding model should take the sliding-window path');
  const e = (await emb.run({ input_1: new Tensor('float32', win, [1, 76, 32, 1]) }))[emb.outputNames[0]];
  assert.deepStrictEqual(e.dims, [1, 1, 1, 96]);
  close(e.data, EMB, 2e-3, 'embedding');

  // Windows 8 rows apart, as the wake word sends them, give the same embeddings as starting afresh.
  r = lcg(4242);
  const rows = Array.from({ length: 76 + 8 * 6 }, () => Float32Array.from({ length: 32 }, () => r() * 6 - 2));
  const sliding = InferenceSession.fromBytes(wake('embedding_model.onnx'));
  for (let k = 0; k + 76 <= rows.length; k += 8) {
    const w = new Float32Array(76 * 32);
    for (let i = 0; i < 76; i++) w.set(rows[k + i], i * 32);
    const feed = () => ({ input_1: new Tensor('float32', w, [1, 76, 32, 1]) });
    const got = (await sliding.run(feed()))[sliding.outputNames[0]].data;
    const fresh = InferenceSession.fromBytes(wake('embedding_model.onnx'));
    const want = (await fresh.run(feed()))[fresh.outputNames[0]].data;
    close(got, want, 1e-4, 'window at row ' + k);
  }
  console.log('onnx-lite: ok');
})().catch((e) => { console.error(e); process.exit(1); });
