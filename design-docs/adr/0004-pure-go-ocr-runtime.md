# ADR 0004: Run the OCR models in a small pure-Go interpreter instead of ONNX Runtime

- **Date**: 2026-12-05
- **Status**: Accepted (decided 2026-12-08)
- **Decided by**: the maintainer (proposed by Claude during implementation)
- **Specs affected**: ADD-070, ADD-080, NFR-010 (no telemetry), NFR-060 (SPK, no system dependencies), NFR-080 (memory), NFR-090 (speed)

## Context

Design chapters 12, 14 and 15 planned PaddleOCR models run by ONNX Runtime built from source with `--no_telemetry`, loaded through cgo. That needs a C++ build per architecture that matches DSM 7.2's glibc 2.26, a cgo build of `synlibrisd` (everything else is pure Go, `CGO_ENABLED=0`), and a telemetry check on every ONNX Runtime update.

The two models SynLibris uses (PP-OCRv5 mobile text detection, opset 11, and Latin PP-OCRv5 mobile recognition, opset 7) need only 27 operators: convolutions, batch normalisation, pooling, resize, element-wise maths, reshape/slice/concat, MatMul and Softmax.

## Decision

`backend/internal/ocr` contains a minimal ONNX reader and an interpreter for exactly those operators, written in Go. Matrix multiplication uses `gonum.org/v1/gonum` (BSD-3, pure Go with SIMD assembly, no cgo). Unsupported operators are refused when a model loads. Each operator is checked against ONNX Runtime's outputs on the same input (max difference 2.7e-5 for detection, 1.4e-6 for recognition; `ops_ref_test.go`).

The models are fetched when the SPK is built (`ocr/fetch-models.sh`: Hugging Face `PaddlePaddle/*_onnx`, pinned commit, SHA-256 checked), shipped in `models/` inside the package, and never downloaded by the NAS. They are not in git.

## Alternatives considered

| Option | Why not |
|---|---|
| ONNX Runtime built with `--no_telemetry` (design 1.0) | C++ cross-build per architecture against glibc 2.26, cgo for the whole binary, about 28 MB library, telemetry review per update |
| Tesseract built statically | Weaker on phone photos in the spike (chapter 19), also a C++ build |
| ML Kit on the phone | Google SDK, rejected by the privacy rule (no vendor SDKs) |

## Consequences

- `synlibrisd` stays one static pure-Go binary; the SPK grows by about 13 MB (models) instead of about 45 MB.
- Slower than ONNX Runtime: about 2.5 s per cover photo and 3.5 s per copyright page on 4 PC cores (5–10 s expected on a DS220+), against 0.3–0.5 s for ONNX Runtime. NFR-090's 5 s photo target is likely missed for text photos (barcodes are unaffected); the phone waits up to 60 s for a photo result and shows "Reading the photo…".
- Peak memory during a run is about 180 MB with a 160 MiB soft heap limit; models load on first use and unload after 10 idle minutes, and buffers are returned to DSM after each run. NFR-080's 150 MB target is close but not met yet.
- New PaddleOCR models that use other operators need those operators added and checked against ONNX Runtime.
- Design chapters 11, 12, 14, 15 and 17 updated in design 1.2.
