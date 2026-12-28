"""
Closed-loop post-render audio offset & beat-sync verification (`sound-design.md` §4.6 + `music-beat-sync.md` §5).
Measures:
1. True output audio track offset (Remotion 4.0.484 + AAC 48kHz MP4) via normalized cross-correlation
   across 3 sharp physical SFX probes in `out/promo-nobgm.mp4` + BGM cross-correlation in `out/promo.mp4`.
2. Per-probe residual after `sfxFrom(targetPeakF, src)` dual compensation (target <= 0.5f).
3. Beat-grid re-fit on the rendered `out/promo.mp4` audio track (`music-beat-sync.md` §5b), checking
   every shot boundary & flash-cut frame error against rendered beats (threshold <= 3.0f).
4. Peak & RMS levels (anti-clipping & cue audibility check A6) and dual-version frame parity (A8).
"""

import json
import os
import subprocess
import tempfile
import librosa
import numpy as np
from scipy.signal import correlate

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, ".."))
PROMO_MP4 = os.path.join(ROOT, "out", "promo.mp4")
NOBGM_MP4 = os.path.join(ROOT, "out", "promo-nobgm.mp4")
BGM_SRC = os.path.join(ROOT, "public", "audio", "bgm.mp3")
SFX_DIR = os.path.join(ROOT, "public", "audio", "sfx")
BEAT_JSON = os.path.join(ROOT, "analysis", "beat_data.json")
OUT_REPORT = os.path.join(ROOT, "analysis", "audio_sync_report.json")

FPS = 30.0
SR = 48000

def decode_mono(path, sr=SR, duration=None):
    with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tmp:
        wav_path = tmp.name
    try:
        cmd = [
            "ffmpeg", "-y", "-v", "error", "-i", path, "-vn",
            "-af", "pan=mono|c0=0.5*c0+0.5*c1",
            "-ar", str(sr),
        ]
        if duration:
            cmd += ["-t", str(duration)]
        cmd += ["-acodec", "pcm_f32le", wav_path]
        subprocess.check_call(cmd)
        y, _ = librosa.load(wav_path, sr=sr, mono=True)
        return y
    finally:
        if os.path.exists(wav_path):
            os.remove(wav_path)

def decode_stereo_raw(path, sr=SR):
    raw = subprocess.check_output([
        "ffmpeg", "-v", "error", "-i", path, "-vn",
        "-f", "f32le", "-ac", "2", "-ar", str(sr), "-"
    ])
    return np.frombuffer(raw, dtype=np.float32).reshape(-1, 2)

def norm_xcorr_lag_samples(render_sig, probe_sig, expected_start_sample, search_radius_samples):
    lo = max(0, expected_start_sample - search_radius_samples)
    hi = min(len(render_sig), expected_start_sample + len(probe_sig) + search_radius_samples)
    seg = render_sig[lo:hi]
    c = correlate(seg, probe_sig, mode="valid", method="fft")
    idx = int(np.argmax(c))
    # Normalized correlation score at best lag
    win = seg[idx : idx + len(probe_sig)]
    denom = float(np.linalg.norm(win) * np.linalg.norm(probe_sig) + 1e-12)
    score = float(c[idx] / denom)
    actual_start = lo + idx
    return actual_start, score

def main():
    beat_meta = json.load(open(BEAT_JSON, encoding="utf-8"))
    source_beat0 = float(beat_meta["t0"])
    beat_int = float(beat_meta["T"])

    y_promo = decode_mono(PROMO_MP4)
    y_nobgm = decode_mono(NOBGM_MP4)
    y_bgm = decode_mono(BGM_SRC, duration=46.0)

    # 1. Measure BGM encoder/muxing lag directly by cross-correlating first 12s of BGM against promo.mp4
    bgm_probe = y_bgm[: SR * 12]
    bgm_start_sample, bgm_corr = norm_xcorr_lag_samples(y_promo, bgm_probe, 0, int(0.25 * SR))
    bgm_lag_sec = bgm_start_sample / SR
    bgm_lag_frames = bgm_lag_sec * FPS

    # 2. Measure 3 sharp isolated SFX probes in promo-nobgm.mp4
    # Must match `src/lanbeam/sfx.ts` + `timeline.ts`
    CURRENT_OFFSET_SEC = 0.04267
    CURRENT_OFFSET_F = CURRENT_OFFSET_SEC * FPS
    def beat_f(n):
        return round((source_beat0 + CURRENT_OFFSET_SEC + n * beat_int) * FPS)

    probes_cfg = [
        {
            "id": "s2-lamp-switch",
            "file": "fs-278204.mp3",
            "target_peak_f": beat_f(6) + 3,
            "peak_lag_s": 0.035,
        },
        {
            "id": "s6-result-click",
            "file": "fs-270435.mp3",
            "target_peak_f": beat_f(39) + 50,
            "peak_lag_s": 0.085,
        },
        {
            "id": "s9-lan-ready",
            "file": "fs-878247.mp3",
            "target_peak_f": beat_f(62) + 175,
            "peak_lag_s": 0.005,
        },
    ]

    probe_results = []
    for p in probes_cfg:
        y_sfx = decode_mono(os.path.join(SFX_DIR, p["file"]))
        peak_lag_f = p["peak_lag_s"] * FPS
        seq_from_f = max(0, round(p["target_peak_f"] - peak_lag_f - CURRENT_OFFSET_F))
        expected_sample = int(round((seq_from_f / FPS) * SR))
        actual_start_sample, score = norm_xcorr_lag_samples(
            y_nobgm, y_sfx, expected_sample, int(0.30 * SR)
        )
        raw_pipeline_lag_samples = actual_start_sample - expected_sample
        raw_pipeline_lag_f = (raw_pipeline_lag_samples / SR) * FPS
        actual_peak_f = (actual_start_sample / SR + p["peak_lag_s"]) * FPS
        peak_residual_f = actual_peak_f - p["target_peak_f"]
        probe_results.append({
            "id": p["id"],
            "file": p["file"],
            "target_peak_f": p["target_peak_f"],
            "seq_from_f": seq_from_f,
            "measured_pipeline_lag_samples": raw_pipeline_lag_samples,
            "measured_pipeline_lag_frames": round(raw_pipeline_lag_f, 3),
            "actual_rendered_peak_f": round(actual_peak_f, 3),
            "residual_frames": round(peak_residual_f, 3),
            "xcorr_score": round(score, 4),
        })

    # 3. Re-run librosa beat-grid fit directly on the rendered promo.mp4 audio (`music-beat-sync.md` §5b)
    _, y_perc = librosa.effects.hpss(y_promo)
    _, beats_rendered = librosa.beat.beat_track(y=y_perc, sr=SR, tightness=400, units="time")
    idx = np.arange(len(beats_rendered))
    A = np.vstack([idx, np.ones_like(idx)]).T
    (T_rend, t0_fit_rend), *_ = np.linalg.lstsq(A, beats_rendered, rcond=None)
    k_back = int(np.floor(t0_fit_rend / T_rend))
    t0_rend = float(t0_fit_rend - k_back * T_rend)
    rendered_grid_sec = t0_rend + np.arange(95) * T_rend

    # Actual shot boundaries & beat-pinned impact accents (frame 0 is video start, not a music beat cut)
    cut_beats = [6, 18, 22, 29, 39, 43, 48, 52, 62, 76, 79, 86]
    cut_errors = []
    for b in cut_beats:
        design_f = 0 if b == 0 else beat_f(b)
        design_sec = design_f / FPS
        # Rendered true beat time (source beat + actual measured bgm lag)
        true_beat_sec = source_beat0 + bgm_lag_sec + b * beat_int
        true_beat_f = true_beat_sec * FPS
        nearest_fit_sec = float(rendered_grid_sec[np.argmin(np.abs(rendered_grid_sec - design_sec))])
        err_vs_true_f = design_f - true_beat_f
        err_vs_fit_f = design_f - nearest_fit_sec * FPS
        quant_err_ms = (design_sec - (source_beat0 + CURRENT_OFFSET_SEC + b * beat_int)) * 1000.0
        cut_errors.append({
            "beat": b,
            "design_frame": design_f,
            "true_rendered_beat_frame": round(true_beat_f, 3),
            "error_vs_true_frames": round(err_vs_true_f, 3),
            "error_vs_refit_grid_frames": round(err_vs_fit_f, 3),
            "quantization_error_ms": round(quant_err_ms, 2),
        })

    # 4. True stereo sample peak & RMS levels + typing cue audibility + dual-version parity check
    st_promo = decode_stereo_raw(PROMO_MP4)
    st_nobgm = decode_stereo_raw(NOBGM_MP4)
    promo_peak_db = float(20 * np.log10(np.max(np.abs(st_promo)) + 1e-12))
    promo_rms_db = float(20 * np.log10(np.sqrt(np.mean(st_promo ** 2)) + 1e-12))
    nobgm_peak_db = float(20 * np.log10(np.max(np.abs(st_nobgm)) + 1e-12))
    nobgm_rms_db = float(20 * np.log10(np.sqrt(np.mean(st_nobgm ** 2)) + 1e-12))

    def win_stats(st, f0, f1):
        seg = st[int(f0 / FPS * SR) : int(f1 / FPS * SR)]
        return {
            "sample_peak_dbfs": round(float(20 * np.log10(np.max(np.abs(seg)) + 1e-12)), 3),
            "rms_dbfs": round(float(20 * np.log10(np.sqrt(np.mean(seg ** 2)) + 1e-12)), 3),
        }

    typing_audibility = {
        "s6_search_typing_nobgm": win_stats(st_nobgm, 583, 604),
        "s9_type1_nobgm": win_stats(st_nobgm, 922, 938),
        "s9_type2_nobgm": win_stats(st_nobgm, 996, 1013),
        "s9_type3_nobgm": win_stats(st_nobgm, 1073, 1083),
    }

    def probe_video_frames(mp4):
        out = subprocess.check_output([
            "ffprobe", "-v", "error", "-select_streams", "v:0",
            "-show_entries", "stream=nb_frames,width,height,r_frame_rate",
            "-of", "json", mp4
        ])
        return json.loads(out)["streams"][0]

    v_promo = probe_video_frames(PROMO_MP4)
    v_nobgm = probe_video_frames(NOBGM_MP4)

    report = {
        "pipeline": {
            "remotion_version": "4.0.484",
            "audio_codec": "aac",
            "sample_rate": SR,
            "container": "mp4",
            "measured_at": "2026-12-27",
        },
        "bgm_xcorr": {
            "lag_samples": bgm_start_sample,
            "lag_seconds": round(bgm_lag_sec, 6),
            "lag_frames": round(bgm_lag_frames, 3),
            "xcorr_score": round(bgm_corr, 4),
        },
        "sfx_probes": probe_results,
        "rendered_beat_refit": {
            "bpm": round(float(60.0 / T_rend), 3),
            "t0_sec": round(t0_rend, 5),
            "T_sec": round(float(T_rend), 6),
            "max_abs_cut_error_vs_true_frames": round(max(abs(c["error_vs_true_frames"]) for c in cut_errors), 3),
            "max_abs_cut_error_vs_refit_frames": round(max(abs(c["error_vs_refit_grid_frames"]) for c in cut_errors), 3),
            "cuts": cut_errors,
        },
        "levels": {
            "promo_sample_peak_dbfs": round(promo_peak_db, 3),
            "promo_rms_dbfs": round(promo_rms_db, 3),
            "nobgm_sample_peak_dbfs": round(nobgm_peak_db, 3),
            "nobgm_rms_dbfs": round(nobgm_rms_db, 3),
            "typing_audibility": typing_audibility,
        },
        "dual_version_video_streams": {
            "promo": v_promo,
            "promo_nobgm": v_nobgm,
            "frame_count_identical": v_promo.get("nb_frames") == v_nobgm.get("nb_frames"),
        },
    }

    with open(OUT_REPORT, "w", encoding="utf-8") as f:
        json.dump(report, f, indent=2, ensure_ascii=False)
    print(json.dumps(report, indent=2, ensure_ascii=False))

if __name__ == "__main__":
    main()
