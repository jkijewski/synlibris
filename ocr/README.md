# OCR models

Text recognition on the NAS (ADD-070, ADD-080) uses the PaddleOCR **PP-OCRv5
mobile** models published by PaddlePaddle on Hugging Face under the Apache
License 2.0:

- `PP-OCRv5_mobile_det` – text detection (DB)
- `latin_PP-OCRv5_mobile_rec` – recognition of Latin-script text, Polish and
  other diacritics included

`fetch-models.sh` downloads them, pinned by commit and checked by SHA-256, into
`ocr/models/` (not committed). `spk/build.sh` runs it and puts the files in the
package under `models/`. The backend runs them with its own pure-Go ONNX
interpreter (`backend/internal/ocr`): no native library, no telemetry.
Tests in `backend/internal/ocr` use them from `SYNLIBRIS_MODELS` and are
skipped without them.
