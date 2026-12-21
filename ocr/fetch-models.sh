#!/bin/sh
# Downloads the PaddleOCR PP-OCRv5 mobile models (Apache 2.0, PaddlePaddle on
# Hugging Face) used for text recognition on the NAS, pinned by commit and
# checked by SHA-256. Usage: ocr/fetch-models.sh [dir]  (default: ocr/models)
# When Hugging Face does not answer, the same files come from the project's
# own copy, the GitHub release "ocr-models-1" (SYNLIBRIS_MODELS_MIRROR to use
# another); the checksums are the same either way.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIR=${1:-$ROOT/ocr/models}
HF=https://huggingface.co/PaddlePaddle
MIRROR=${SYNLIBRIS_MODELS_MIRROR:-https://github.com/jkijewski/synlibris/releases/download/ocr-models-1}

fetch() { # repo revision file sha256 target-dir
	mkdir -p "$DIR/$5"
	out="$DIR/$5/$3"
	if [ -f "$out" ] && echo "$4  $out" | sha256sum -c --status; then return; fi
	curl -fsSL --retry 2 -o "$out.part" "$HF/$1/resolve/$2/$3" ||
		{ echo "Hugging Face did not answer, using $MIRROR" >&2; curl -fsSL --retry 2 -o "$out.part" "$MIRROR/$5-$3"; }
	echo "$4  $out.part" | sha256sum -c --status || { echo "checksum mismatch: $1/$3" >&2; rm -f "$out.part"; exit 1; }
	mv "$out.part" "$out"
	sleep 1 # gentle on the host
}

fetch PP-OCRv5_mobile_det_onnx e6f4fa85f00e168c862bc462aebca69eef9b3d3d inference.onnx \
	a431985659dc921974177a95adcfbb90fd9e51989a5e04d70d0b75f597b6e61d PP-OCRv5_mobile_det
fetch PP-OCRv5_mobile_det_onnx e6f4fa85f00e168c862bc462aebca69eef9b3d3d inference.yml \
	98069072e1b6b37d727fd9d9f11725faa46d6ea0de012f2ed26caea011c37699 PP-OCRv5_mobile_det
fetch latin_PP-OCRv5_mobile_rec_onnx 89d3a50e2c27e2e7cceeab0e944c25c807d5db4f inference.onnx \
	7888113072263cb471b93f66dd5e2ad70548dc526fa1ace760d0d973dd121498 latin_PP-OCRv5_mobile_rec
fetch latin_PP-OCRv5_mobile_rec_onnx 89d3a50e2c27e2e7cceeab0e944c25c807d5db4f inference.yml \
	0bbe984570f597af3638e50bdf2e8276f3ab26a61966096538b3b0d1849f5c84 latin_PP-OCRv5_mobile_rec
echo "$DIR"
