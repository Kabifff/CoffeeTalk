#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
"""
Trains CoffeeTalk's "Hey CoffeeTalk" wake word.

How it works (the openWakeWord method):
  1. Turn audio into 96-number "speech embeddings" every 80 ms, using two fixed models:
     a melspectrogram and Google's speech_embedding network (both Apache-2.0).
  2. Train a small classifier that looks at the last 16 embeddings (about 1.3 s) and
     answers "was that 'Hey CoffeeTalk'?".

Training data, all with licenses that allow sharing the result:
  - "Hey CoffeeTalk" spoken by ~1,100 synthetic voices (Piper TTS; voices trained on
    LibriTTS-R, VCTK, ARCTIC and others), with noise, echo and other speech mixed in.
  - Look-alike phrases ("hey coffee", "coffee talk", "hey Google" ...) as things NOT to answer.
  - Hours of real people talking (LibriSpeech, CC BY 4.0) as things NOT to answer.

Usage:
  pip install piper-tts onnxruntime soundfile pyarrow scipy numpy
  python train.py --voices VOICES_DIR --speech LIBRISPEECH_PARQUET_DIR --features FEATURE_MODELS_DIR --out OUT_DIR

The result is OUT_DIR/hey_coffeetalk.json, which the CoffeeTalk interface loads.
"""
import argparse
import base64
import glob
import io
import json
import math
import os
import random
import sys
import time
import warnings
from multiprocessing import Pool

import numpy as np

warnings.filterwarnings("ignore")
SR = 16000
CLIP = 3 * SR          # each training example is 3 s of audio
N_EMB = 16             # the classifier sees the last 16 embeddings (~1.3 s)

POSITIVE_TEXTS = [
    "hey coffeetalk", "hey coffee talk", "hey coffee talk", "hey, coffee talk",
    "hey coffee-talk!", "hey coffee talk!", "hey kawfee talk", "hey caw fee tawk", "hey coffee tok",
]
# The Norwegian voices say it too, for an accent the English voices don't have.
POSITIVE_TEXTS_NO = ["hey coffee talk", "hei coffee talk", "hey, coffee talk"]
ADVERSARIAL_TEXTS = [
    "hey coffee", "coffee talk", "let's talk coffee", "hey coffee pot", "hey coffee shop", "hey coffee table",
    "hey cafe", "hey talk", "talk to me", "hey copy that", "copy talk", "hey cough", "coffee break",
    "hey caffeine", "a coffee to go", "hey costa", "hey jarvis", "hey google", "okay google", "hey siri", "alexa",
    "hey kathy", "hey there", "hey everybody", "hey hockey", "hockey talk", "hey toffee", "hey coffee cup",
    "hey Tuck", "hey Doc", "have a coffee, Tom", "hey buddy", "hey grandpa", "small talk", "pillow talk",
    "hey, what's up", "hey, coffee's hot", "coffee time", "hey Cody", "hey Connie", "hey Tom", "hey hawk",
    "can I have a coffee please", "hey there coffee pot", "hey chris", "hey Courtney", "hey coughing",
    "hey office talk", "hey, golf talk", "hey, Fox talk",
]
HOLDOUT_VOICES = {"en_US-l2arctic-medium", "en_GB-alba-medium", "en_US-ryan-high", "no_NO-nvcc-medium"}


# ---------------------------------------------------------------- features

class Features:
    def __init__(self, folder, threads=1):
        import onnxruntime as ort
        so = ort.SessionOptions()
        so.intra_op_num_threads = threads
        so.inter_op_num_threads = 1
        self.mel = ort.InferenceSession(os.path.join(folder, "melspectrogram.onnx"), so)
        self.emb = ort.InferenceSession(os.path.join(folder, "embedding_model.onnx"), so)

    def melspec(self, x):
        """x: float32 array (n,) in int16 scale. Returns (frames, 32)."""
        m = self.mel.run(None, {"input": x[None, :].astype(np.float32)})[0]
        return np.squeeze(m) / 10 + 2

    def embeddings(self, x, last=None):
        """All embeddings (one per 80 ms) for a clip, or only the last `last` of them."""
        m = self.melspec(x)
        starts = list(range(0, m.shape[0] - 76 + 1, 8))
        if last:
            starts = starts[-last:]
        if not starts:
            return np.zeros((0, 96), np.float32)
        w = np.stack([m[s:s + 76] for s in starts])[..., None].astype(np.float32)
        out = []
        for i in range(0, len(w), 256):
            out.append(self.emb.run(None, {"input_1": w[i:i + 256]})[0].reshape(-1, 96))
        return np.concatenate(out)


# ---------------------------------------------------------------- audio helpers

def resample(x, sr):
    from scipy.signal import resample_poly
    if sr == SR:
        return x
    g = math.gcd(sr, SR)
    return resample_poly(x, SR // g, sr // g).astype(np.float32)


def trim(x, thresh=0.01):
    a = np.abs(x)
    idx = np.where(a > thresh * a.max())[0] if a.max() > 0 else []
    if len(idx) == 0:
        return x
    return x[max(0, idx[0] - 800): idx[-1] + 800]


def colored_noise(n, kind):
    w = np.random.randn(n).astype(np.float32)
    if kind == "white":
        return w
    f = np.fft.rfft(w)
    freqs = np.arange(len(f)) + 1.0
    f = f / (np.sqrt(freqs) if kind == "pink" else freqs)
    y = np.fft.irfft(f, n).astype(np.float32)
    return y / (np.std(y) + 1e-9)


def hum(n):
    t = np.arange(n) / SR
    base = random.choice([50, 60])
    return sum(np.sin(2 * np.pi * base * k * t + random.random() * 6) / k for k in range(1, 5)).astype(np.float32)


def rir():
    rt60 = random.uniform(0.15, 0.7)
    n = int(rt60 * SR)
    t = np.arange(n) / SR
    h = np.random.randn(n) * np.exp(-6.9 * t / rt60)
    h[0] = 1.0
    return (h / np.sqrt(np.sum(h ** 2))).astype(np.float32)


def bandlimit(x):
    from scipy.signal import butter, sosfilt
    lo = random.choice([80, 150, 300])
    hi = random.choice([3400, 5000, 7000])
    sos = butter(4, [lo, hi], btype="band", fs=SR, output="sos")
    return sosfilt(sos, x).astype(np.float32)


def rms(x):
    return float(np.sqrt(np.mean(x ** 2)) + 1e-9)


def make_clip(phrase, babble):
    """Builds one 3 s example with `phrase` ending near the end, plus noise/other speech."""
    p = phrase.copy()
    if random.random() < 0.5:
        p = np.convolve(p, rir())[: len(p) + SR // 4]
    if random.random() < 0.3:
        p = bandlimit(p)
    p = p / rms(p)
    clip = np.zeros(CLIP, np.float32)
    end = CLIP - int(random.uniform(0.03, 0.3) * SR)
    start = max(0, end - len(p))
    seg = p[-(end - start):]
    clip[start:end] += seg
    # Someone talking before the wake word
    if babble and random.random() < 0.3:
        b = random.choice(babble)
        gap = int(random.uniform(0.15, 0.6) * SR)
        bend = max(0, start - gap)
        if bend > SR // 4:
            piece = b[:bend] if len(b) >= bend else np.pad(b, (bend - len(b), 0))
            clip[:bend] += piece[-bend:] / rms(piece[-bend:] + 1e-9) * random.uniform(0.4, 1.2)
    # Background noise
    r = random.random()
    if r < 0.45:
        n = colored_noise(CLIP, random.choice(["white", "pink", "brown"]))
    elif r < 0.6:
        n = hum(CLIP) + 0.3 * colored_noise(CLIP, "pink")
    elif r < 0.85 and babble:
        b = random.choice(babble)
        n = np.resize(b, CLIP)
    else:
        n = colored_noise(CLIP, "white") * 0.02
    snr = random.uniform(3, 30)
    clip += n / rms(n) * (1.0 / (10 ** (snr / 20)))
    peak = np.max(np.abs(clip)) + 1e-9
    level = 10 ** (random.uniform(-28, -3) / 20) * 32767
    return (clip / peak * level).astype(np.float32)


# ---------------------------------------------------------------- synthesis

def voice_list(folder):
    out = []
    for f in sorted(glob.glob(os.path.join(folder, "*.onnx"))):
        name = os.path.basename(f)[:-5]
        cfg = json.load(open(f + ".json"))
        out.append((name, f, cfg.get("num_speakers", 1), cfg.get("language", {}).get("code", name[:5])))
    return out


def synth_job(args):
    voice_path, texts, speakers, seed = args
    random.seed(seed)
    np.random.seed(seed % (2 ** 32))
    from piper_tts import PiperVoice, SynthesisConfig
    v = PiperVoice.load(voice_path)
    out = []
    for text in texts:
        cfg = SynthesisConfig(speaker_id=random.choice(speakers) if speakers else None,
                              length_scale=random.uniform(0.75, 1.35), noise_scale=random.uniform(0.5, 0.9),
                              noise_w_scale=random.uniform(0.6, 1.0))
        chunks = list(v.synthesize(text, cfg))
        if not chunks:
            continue
        a = np.concatenate([c.audio_float_array for c in chunks]).astype(np.float32)
        out.append(trim(resample(a, chunks[0].sample_rate)))
    return out


def synthesize(voices, texts_en, texts_no, total, seed, procs):
    jobs = []
    per_voice = max(1, total // max(1, len(voices)))
    for i, (name, path, nspk, lang) in enumerate(voices):
        texts = texts_no if lang.startswith("no") else texts_en
        if not texts:
            continue
        n = per_voice * (4 if nspk > 50 else 1)  # many-speaker voices get more lines
        lines = [random.choice(texts) for _ in range(n)]
        spk = list(range(nspk)) if nspk > 1 else []
        for k in range(0, n, 40):
            jobs.append((path, lines[k:k + 40], spk, seed + i * 1000 + k))
    with Pool(procs) as pool:
        res = pool.map(synth_job, jobs)
    return [a for r in res for a in r]


# ---------------------------------------------------------------- speech data

def read_speech(parquet_files, max_seconds):
    import pyarrow.parquet as pq
    import soundfile as sf
    total = 0.0
    for f in parquet_files:
        pf = pq.ParquetFile(f)
        for rg in range(pf.num_row_groups):
            for row in pf.read_row_group(rg, columns=["audio"]).to_pylist():
                x, sr = sf.read(io.BytesIO(row["audio"]["bytes"]), dtype="float32")
                if x.ndim > 1:
                    x = x.mean(axis=1)
                x = resample(x, sr)
                total += len(x) / SR
                yield x
                if total >= max_seconds:
                    return


def speech_emb_job(args):
    feat_dir, clips, seed = args
    rng = random.Random(seed)
    fx = Features(feat_dir)
    out = []
    for x in clips:
        level = 10 ** (rng.uniform(-26, -4) / 20) * 32767
        x = x / (np.max(np.abs(x)) + 1e-9) * level
        e = fx.embeddings(x.astype(np.float32))
        out.append(e.astype(np.float16))
    return out


def speech_embeddings(files, max_seconds, feat_dir, procs):
    """Embeddings for real speech, a few batches at a time so hours of audio never sit in memory at once."""
    out, batches, clips = [], [], []
    with Pool(procs) as pool:
        def flush():
            for r in pool.map(speech_emb_job, batches):
                out.extend(r)
            batches.clear()

        for x in read_speech(files, max_seconds):
            clips.append(x)
            if len(clips) == 50:
                batches.append((feat_dir, clips, len(out) + len(batches)))
                clips = []
                if len(batches) >= procs * 2:
                    flush()
        if clips:
            batches.append((feat_dir, clips, len(out) + len(batches)))
        if batches:
            flush()
    return out


def clip_emb_job(args):
    feat_dir, clips, last = args
    fx = Features(feat_dir)
    return [fx.embeddings(c, last=last).astype(np.float16) for c in clips]


def clip_embeddings(phrases, babble, copies, feat_dir, procs, seed, last=N_EMB):
    random.seed(seed)
    np.random.seed(seed)
    clips = [make_clip(p, babble) for p in phrases for _ in range(copies)]
    batches = [(feat_dir, clips[i:i + 64], last) for i in range(0, len(clips), 64)]
    with Pool(procs) as pool:
        res = pool.map(clip_emb_job, batches)
    out = np.array([e for r in res for e in r if e.shape[0] == last], dtype=np.float16)
    return out


def sliding(e):
    """Every 16-embedding window of one recording, as rows of 1536 numbers."""
    v = np.lib.stride_tricks.sliding_window_view(e, (N_EMB, e.shape[1]))[:, 0]
    return v.reshape(len(v), N_EMB * e.shape[1])


def triggers(scores, threshold, patience, refractory=25):
    """How many times the app would wake up: `patience` scores in a row at or above the threshold."""
    n = run = i = 0
    while i < len(scores):
        if scores[i] >= threshold:
            run += 1
            if run >= patience:
                n += 1
                run = 0
                i += refractory
                continue
        else:
            run = 0
        i += 1
    return n


def streaming_recall(scores, threshold, patience):
    """scores: (clips, positions) for the last few 80 ms steps of each wake word clip."""
    hit = scores >= threshold
    if patience == 1:
        return float(hit.any(axis=1).mean())
    run = np.zeros(len(hit), int)
    best = np.zeros(len(hit), int)
    for j in range(hit.shape[1]):
        run = np.where(hit[:, j], run + 1, 0)
        best = np.maximum(best, run)
    return float((best >= patience).mean())


# ---------------------------------------------------------------- the classifier (plain numpy)

class MLP:
    def __init__(self, d_in, hidden):
        rng = np.random.default_rng(0)
        self.W1 = (rng.standard_normal((d_in, hidden)) * np.sqrt(2 / d_in)).astype(np.float32)
        self.b1 = np.zeros(hidden, np.float32)
        self.W2 = (rng.standard_normal((hidden, hidden)) * np.sqrt(2 / hidden)).astype(np.float32)
        self.b2 = np.zeros(hidden, np.float32)
        self.W3 = (rng.standard_normal((hidden, 1)) * np.sqrt(1 / hidden)).astype(np.float32)
        self.b3 = np.zeros(1, np.float32)
        self.params = ["W1", "b1", "W2", "b2", "W3", "b3"]
        self.m = {k: np.zeros_like(getattr(self, k)) for k in self.params}
        self.v = {k: np.zeros_like(getattr(self, k)) for k in self.params}
        self.t = 0

    def forward(self, x, keep=1.0):
        h1 = np.maximum(0, x @ self.W1 + self.b1)
        d1 = (np.random.rand(*h1.shape) < keep) / keep if keep < 1 else 1.0
        h1d = h1 * d1
        h2 = np.maximum(0, h1d @ self.W2 + self.b2)
        z = (h2 @ self.W3 + self.b3)[:, 0]
        return z, (x, h1, h1d, d1, h2)

    def predict(self, x, batch=8192):
        out = []
        for i in range(0, len(x), batch):
            z, _ = self.forward(x[i:i + batch].astype(np.float32))
            out.append(1 / (1 + np.exp(-np.clip(z, -30, 30))))
        return np.concatenate(out) if out else np.zeros(0)

    def step(self, x, y, w, lr, l2=1e-5):
        z, (x, h1, h1d, d1, h2) = self.forward(x, keep=0.8)
        p = 1 / (1 + np.exp(-np.clip(z, -30, 30)))
        dz = (p - y) * w / w.sum()
        g = {"W3": h2.T @ dz[:, None], "b3": np.array([dz.sum()], np.float32)}
        dh2 = (dz[:, None] @ self.W3.T) * (h2 > 0)
        g["W2"], g["b2"] = h1d.T @ dh2, dh2.sum(0)
        dh1 = (dh2 @ self.W2.T) * d1 * (h1 > 0)
        g["W1"], g["b1"] = x.T @ dh1, dh1.sum(0)
        self.t += 1
        for k in self.params:
            gk = g[k].astype(np.float32) + (l2 * getattr(self, k) if k.startswith("W") else 0)
            self.m[k] = 0.9 * self.m[k] + 0.1 * gk
            self.v[k] = 0.999 * self.v[k] + 0.001 * gk * gk
            mh = self.m[k] / (1 - 0.9 ** self.t)
            vh = self.v[k] / (1 - 0.999 ** self.t)
            setattr(self, k, (getattr(self, k) - lr * mh / (np.sqrt(vh) + 1e-8)).astype(np.float32))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--voices", required=True)
    ap.add_argument("--speech", required=True)
    ap.add_argument("--features", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--cache", default=None)
    ap.add_argument("--positives", type=int, default=3000)
    ap.add_argument("--adversarial", type=int, default=3000)
    ap.add_argument("--train-hours", type=float, default=12)
    ap.add_argument("--extra-hours", type=float, default=12, help="more real speech, from another LibriSpeech file")
    ap.add_argument("--eval-hours", type=float, default=8)
    ap.add_argument("--procs", type=int, default=os.cpu_count() or 2)
    ap.add_argument("--hidden", type=int, default=96)
    ap.add_argument("--epochs", type=int, default=15)
    ap.add_argument("--pos-share", type=float, default=0.15, help="weight of all wake words, as a share of everything else")
    ap.add_argument("--hard", type=int, default=20000, help="hard negatives added per mining round")
    ap.add_argument("--target-fa", type=float, default=0.5, help="allowed false wake-ups per hour of speech")
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    cache = a.cache or os.path.join(a.out, "cache")
    os.makedirs(cache, exist_ok=True)
    t0 = time.time()
    log = lambda *m: print(f"[{time.time() - t0:7.0f}s]", *m, flush=True)

    voices = voice_list(a.voices)
    train_v = [v for v in voices if v[0] not in HOLDOUT_VOICES]
    hold_v = [v for v in voices if v[0] in HOLDOUT_VOICES]
    log(f"{len(train_v)} training voices, {len(hold_v)} held-out voices")

    speech_files = sorted(glob.glob(os.path.join(a.speech, "*.parquet")))
    train_files = [f for f in speech_files if "train" in os.path.basename(f)]
    eval_files = [f for f in speech_files if "test" in os.path.basename(f)]

    def cached(name, fn):
        p = os.path.join(cache, name + ".npz")
        if os.path.exists(p):
            d = np.load(p, allow_pickle=True)
            return d["x"] if "x" in d else list(d["l"])
        v = fn()
        if isinstance(v, list):
            np.savez(p, l=np.array(v, dtype=object))
        else:
            np.savez(p, x=v)
        return v

    log("collecting background speech for mixing")
    babble = [x for _, x in zip(range(400), read_speech(train_files[-1:], 1800))]

    def have(*names):
        return all(os.path.exists(os.path.join(cache, n + ".npz")) for n in names)

    pos_train = pos_hold = adv = []
    if not have("pos"):
        log("synthesizing 'Hey CoffeeTalk'")
        pos_train = synthesize(train_v, POSITIVE_TEXTS, POSITIVE_TEXTS_NO, a.positives, 1, a.procs)
        pos_hold = synthesize(hold_v, POSITIVE_TEXTS, POSITIVE_TEXTS_NO, 400, 2, a.procs)
        log(f"{len(pos_train)} training and {len(pos_hold)} held-out wake words")
    if not have("adv"):
        log("synthesizing look-alike phrases")
        adv = synthesize(train_v, ADVERSARIAL_TEXTS, ["hei", "kaffe", "hei kaffe", "god morgen", "takk for kaffen", "coffee"], a.adversarial, 3, a.procs)

    log("computing features for wake words")
    Xp = cached("pos", lambda: clip_embeddings(pos_train, babble, 2, a.features, a.procs, 11))
    log("computing features for look-alikes")
    Xa = cached("adv", lambda: clip_embeddings(adv, babble, 2, a.features, a.procs, 13))
    log(f"computing features for {a.train_hours} h of real speech")
    sp_train = cached("speech_train", lambda: speech_embeddings(train_files[:1], a.train_hours * 3600, a.features, a.procs))
    if a.extra_hours > 0 and len(train_files) > 1:
        log(f"computing features for {a.extra_hours} h more real speech")
        sp_train = sp_train + cached(f"speech_extra_{a.extra_hours:g}", lambda: speech_embeddings(train_files[1:2], a.extra_hours * 3600, a.features, a.procs))
    log(f"computing features for {a.eval_hours} h of held-out speech")
    sp_eval = cached("speech_eval", lambda: speech_embeddings(eval_files, a.eval_hours * 3600, a.features, a.procs))
    eval_hours = sum(len(e) for e in sp_eval) * 0.08 / 3600
    # Held-out voices, with a few extra steps after the wake word, to measure what the app really does:
    # score every 80 ms and wake when enough scores in a row are high.
    TAIL = 7
    if not have("pos_hold_seq"):
        log("synthesizing held-out wake words for the streaming test")
        pos_hold = synthesize(hold_v, POSITIVE_TEXTS, POSITIVE_TEXTS_NO, 400, 2, a.procs)
    Xhs = cached("pos_hold_seq", lambda: clip_embeddings(pos_hold, babble, 3, a.features, a.procs, 12, last=N_EMB + TAIL - 1))

    sp_train = [e for e in sp_train if len(e) >= N_EMB]
    seq_ids = np.concatenate([np.full(len(e) - N_EMB + 1, i, np.int32) for i, e in enumerate(sp_train)])
    seq_ends = np.concatenate([np.arange(N_EMB, len(e) + 1, dtype=np.int32) for e in sp_train])
    train_hours = len(seq_ids) * 0.08 / 3600
    log(f"{len(Xp)} wake words, {len(Xa)} look-alikes, {train_hours:.1f} h of other speech ({len(seq_ids)} windows)")

    def gather(ids, ends):
        out = np.empty((len(ids), N_EMB * 96), np.float32)
        for k, (i, e) in enumerate(zip(ids, ends)):
            out[k] = sp_train[i][e - N_EMB:e].reshape(-1)
        return out

    def hold_scores(model):
        n, L = Xhs.shape[0], Xhs.shape[1]
        cols = [model.predict(Xhs[:, j - N_EMB:j].reshape(n, -1)) for j in range(N_EMB, L + 1)]
        return np.stack(cols, axis=1)

    Xp2 = Xp.reshape(len(Xp), -1)
    Xa2 = Xa.reshape(len(Xa), -1)
    hard_ids = np.zeros(0, np.int32)
    hard_ends = np.zeros(0, np.int32)
    model = MLP(N_EMB * 96, a.hidden)
    per_epoch = min(len(seq_ids), 400_000)
    rng = np.random.default_rng(5)
    for ep in range(a.epochs):
        lr = 1e-3 * (0.5 ** (ep // 6))
        # Each epoch: every wake word and look-alike, a fresh sample of ordinary speech, and the
        # speech the model got most wrong so far ("hard negatives").
        pick = rng.integers(0, len(seq_ids), per_epoch)
        n_neg = per_epoch + len(hard_ids)
        parts = [("p", len(Xp2)), ("a", len(Xa2)), ("s", per_epoch), ("h", len(hard_ids))]
        order = rng.permutation(sum(n for _, n in parts))
        bounds = np.cumsum([0] + [n for _, n in parts])
        neg_weight = per_epoch * 1.0 + len(Xa2) * 3.0 + len(hard_ids) * 3.0
        wp = neg_weight * a.pos_share / max(1, len(Xp2))
        for i in range(0, len(order), 512):
            b = order[i:i + 512]
            xs, ys, ws = [], [], []
            for k, (name, _) in enumerate(parts):
                sel = b[(b >= bounds[k]) & (b < bounds[k + 1])] - bounds[k]
                if len(sel) == 0:
                    continue
                if name == "p":
                    xs.append(Xp2[sel].astype(np.float32)); ys.append(np.ones(len(sel))); ws.append(np.full(len(sel), wp))
                elif name == "a":
                    xs.append(Xa2[sel].astype(np.float32)); ys.append(np.zeros(len(sel))); ws.append(np.full(len(sel), 3.0))
                elif name == "s":
                    xs.append(gather(seq_ids[pick[sel]], seq_ends[pick[sel]])); ys.append(np.zeros(len(sel))); ws.append(np.ones(len(sel)))
                else:
                    xs.append(gather(hard_ids[sel], hard_ends[sel])); ys.append(np.zeros(len(sel))); ws.append(np.full(len(sel), 3.0))
            model.step(np.concatenate(xs), np.concatenate(ys).astype(np.float32), np.concatenate(ws).astype(np.float32), lr)
        hs = hold_scores(model)
        log(f"epoch {ep + 1}: held-out voices recall at 0.5 = {streaming_recall(hs, 0.5, 1):.3f}, hard negatives {len(hard_ids)}")
        if ep + 1 in (3, 6, 9, 12):
            # Find the ordinary speech that most looks like the wake word, to practise on next.
            all_scores = np.concatenate([model.predict(sliding(e)) for e in sp_train])
            top = np.argsort(all_scores)[-a.hard:]
            top = top[all_scores[top] > 0.05]
            key = set(zip(hard_ids.tolist(), hard_ends.tolist()))
            new = [(seq_ids[t], seq_ends[t]) for t in top if (int(seq_ids[t]), int(seq_ends[t])) not in key]
            if new:
                hard_ids = np.concatenate([hard_ids, np.array([n[0] for n in new], np.int32)])
                hard_ends = np.concatenate([hard_ends, np.array([n[1] for n in new], np.int32)])
            log(f"  {int((all_scores >= 0.5).sum())} speech windows still score 0.5 or more; {len(new)} added as hard negatives")

    # Measure on unseen speech and unseen voices exactly as the app listens, and pick the setting that
    # finds the most wake words while staying under the target number of false wake-ups.
    hs = hold_scores(model)
    eval_scores = [model.predict(sliding(e)) for e in sp_eval if len(e) >= N_EMB]
    results = []
    for patience in (1, 2, 3):
        for th in [0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.85, 0.9, 0.95, 0.97, 0.99]:
            fa = sum(triggers(sc, th, patience) for sc in eval_scores) / max(eval_hours, 1e-6)
            r = {"threshold": th, "patience": patience, "recall": round(streaming_recall(hs, th, patience), 4),
                 "falseAcceptsPerHour": round(fa, 3)}
            results.append(r)
            log(f"threshold {th}, {patience} in a row: recall {r['recall']:.3f}, false wake-ups {fa:.2f}/hour")
    ok = [r for r in results if r["falseAcceptsPerHour"] <= a.target_fa]
    best = max(ok, key=lambda r: (r["recall"], -r["falseAcceptsPerHour"])) if ok else min(results, key=lambda r: r["falseAcceptsPerHour"])
    log(f"chosen setting {best}")

    def b64(arr):
        return base64.b64encode(np.ascontiguousarray(arr, dtype=np.float32).tobytes()).decode()

    out = {
        "name": "hey_coffeetalk",
        "phrase": "Hey CoffeeTalk",
        "version": 1,
        "license": "CC-BY-4.0 (trained by the CoffeeTalk contributors on LibriSpeech and Piper/LibriTTS-R synthetic speech)",
        "frames": N_EMB, "features": 96, "hidden": a.hidden,
        "threshold": best["threshold"],
        "patience": best["patience"],
        "evaluation": {"heldOutSpeechHours": round(eval_hours, 2), "results": results},
        "layers": [
            {"w": b64(model.W1), "b": b64(model.b1), "in": N_EMB * 96, "out": a.hidden},
            {"w": b64(model.W2), "b": b64(model.b2), "in": a.hidden, "out": a.hidden},
            {"w": b64(model.W3), "b": b64(model.b3), "in": a.hidden, "out": 1},
        ],
    }
    path = os.path.join(a.out, "hey_coffeetalk.json")
    json.dump(out, open(path, "w"))
    log(f"saved {path} ({os.path.getsize(path) // 1024} KB)")


if __name__ == "__main__":
    main()
