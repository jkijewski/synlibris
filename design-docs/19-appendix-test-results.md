*SynLibris design · Appendix*

# Appendix: test results

Test results gathered while writing this design (2–3 December 2026). The catalogue tests are in [Metadata and cover sources](09-metadata-and-cover-sources.md) and the search test in [C4 level 4](13-c4-l4-code-data-model-and-api.md).

## OCR engine test on synthetic photos

| Engine | ISBNs found (of 6 photos) | False ISBNs | Time per photo (4-core 2.1 GHz Xeon) | Size to ship |
|---|---|---|---|---|
| **PaddleOCR PP-OCRv3 via ONNX Runtime 1.29** | **4** (all clean and phone-like photos, plus one hard one) | 0 | 0.3–0.5 s | Models 2.4 MB detection + about 10 MB recognition, runtime library 28 MB |
| Tesseract 5.3.4 (`pol+eng`) | 2 | 0 | 0.2–0.7 s | 4.6 MB `pol` + 4 MB `eng` data, binary + Leptonica |
| Tesseract with grayscale, 2× upscale and auto-contrast | 1 | 0 | 0.3–1.0 s | same |

Notes on the test:
- Thanks to the check digit, **neither engine produced a wrong ISBN**. A failed read only means the user retakes the photo or types the number.
- PaddleOCR read the ISBN even when it merged words (`ISBN83-08.00012-6`). Tesseract lost more digits on tilted and blurred photos.
- The PaddleOCR recognition model used in the test drops Polish letters (`Kozłowska` became `Koztowska`), while Tesseract `pol` kept them. For title pages SynLibris must use PaddleOCR's **Latin multilingual recognition model**, which covers Polish. That still needs a test with real photos.
- The photos were generated, not real. The M0 spike must repeat the test with 20–30 real phone photos of the maintainer's own books and record labels, and time it on the actual NAS. On an ARM NAS (for example a 4-core Realtek RTD1619B) the time per photo is expected to be 3–5× longer, which is acceptable for single photos (1–2 s).

## Phone vs NAS recognition on real photos

A small probe app was installed on the test phone (OUKITEL WP55, MediaTek MT6855, Android 15) running ML Kit Text Recognition v2 (bundled Latin model) with the same ISBN extraction logic, and PaddleOCR-ONNX ran on the developer's PC (Intel i7-7820HQ) on the same files. Details and raw output: `ocr-test/RESULTS.md`.

| Set | ML Kit on the phone | PaddleOCR-ONNX (NAS engine, on the PC) | Wrong ISBNs |
|---|---|---|---|
| 5 real photos of 4 old Polish books (4000×3000, phone camera) | **5 of 5**, 170–270 ms each | **5 of 5**, 1.2–2.7 s each | none |
| 6 synthetic photos | 4 of 6 (missed both "hard" ones) | **6 of 6**, 0.5–3 s each | none |

**Decision: recognition stays on the NAS.** ML Kit was not better on real photos (no difference), so the rule agreed in advance (switch only if the phone reads about 20% more ISBNs) is not met. ML Kit's real advantage is speed: about 0.2 s on the phone against 1–3 s for PaddleOCR on a laptop CPU. On a NAS CPU this is expected to be several times slower. To keep it at a few seconds, the phone sends a downsized photo (about 2000 px on the long side instead of 4000), and the NAS crops to the text area before recognition. Both still need timing on the real NAS in M0. Tesseract was not part of this test (not installed on the PC). The sample is small and all photos were well lit, so a harder set (glossy covers, small print, blur) is part of the OCR regression set ([Quality: testing and CI](16-quality-testing-and-ci.md)).

---
[Index](README.md) · [← Open questions](18-open-questions.md) · [Sources →](20-sources.md)
