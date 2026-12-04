# avi-go

A RIFF/AVI container parser and builder written from scratch in Go — no `ffmpeg`, no third-party muxing/demuxing libraries. Built to actually understand the AVI format and H.264 bitstream (NAL units, Exp-Golomb SPS parsing, Annex B ↔ length-prefixed conversion) rather than just calling a library.

## What it does

Single binary, two directions, picked automatically by input file extension:

- **`.avi` → demux**: extracts raw H.264 video (`out.h264`) and AAC audio (`out.aac`) from an AVI container.
- **`.h264` → mux**: wraps a raw H.264 Annex B elementary stream into a playable `.avi` container (`mout.avi`).

## Usage

```bash
go run . source.avi    # demux → out.h264, out.aac
go run . source.h264   # mux   → mout.avi
```

If no file or an unsupported extension is passed, it prints usage and exits — only `.avi` and `.h264` are accepted.

## How the muxer works (raw → AVI)

1. Scans the raw H.264 stream for start codes (3-byte `00 00 01` and 4-byte `00 00 00 01`) to split it into NAL units.
2. Classifies each NAL by type (SPS, PPS, IDR slice, non-IDR slice, etc.).
3. Strips emulation-prevention bytes (`00 00 03` → `00 00`) and bit-parses the SPS (Exp-Golomb) to pull out profile, level, width, height, and framerate (via VUI timing info).
4. Builds an `AVCDecoderConfigurationRecord` from the SPS/PPS.
5. Hand-writes the RIFF/AVI container: `avih` (main header), `strl` → `strh` + `strf` (stream header + format, carrying the AVC config), `movi` (frame data, Annex B converted to length-prefixed NALs), and `idx1` (frame index for seeking).

## How the demuxer works (AVI → raw)

Parses the RIFF structure (`LIST`/`hdrl`/`strl`/`movi`), walks `00dc` (video) and `01wb` (audio) chunks, converts AVCC-style length-prefixed H.264 back to Annex B, and reconstructs ADTS headers for the extracted AAC so it's playable standalone.

## Status / limitations

- Video: H.264 only. Audio: AAC only.
- Assumes a single SPS/PPS (first one found) — doesn't handle mid-stream SPS/PPS changes.
- No `frame_cropping` handling in SPS parsing yet (fine for 16-aligned resolutions like 1280x720; off by a few pixels otherwise).
- No audio muxing yet (h264 → avi is video-only for now).

## Why

Built as a learning project to understand container formats and H.264 bitstream structure at the byte/bit level instead of treating them as a black box behind `ffmpeg`.