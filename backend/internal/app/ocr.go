package app

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/ocr"
	"github.com/jkijewski/synlibris/backend/internal/recognition"
)

// ModelsDir is where the OCR models are: SYNLIBRIS_MODELS, or the package's
// models folder next to bin/ (spk/build.sh puts them there).
func ModelsDir() string {
	if d := os.Getenv("SYNLIBRIS_MODELS"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err != nil {
		return "models"
	}
	return filepath.Join(filepath.Dir(exe), "..", "models")
}

// ocrEngine adapts ocr.Engine to recognition.TextRecognizer. The models load
// on first use (CLI commands never pay for them) and are dropped after 10
// idle minutes (NFR: memory); one photo is read at a time, because a run
// already uses every core.
type ocrEngine struct {
	dir  string
	log  *slog.Logger
	sem  chan struct{} // holds the engine; one run at a time
	eng  *ocr.Engine
	idle *time.Timer
}

const ocrIdle = 10 * time.Minute

// newOCR returns nil when the model files are missing.
func newOCR(dir string, log *slog.Logger) recognition.TextRecognizer {
	for _, f := range []string{ocr.DetFile, ocr.RecFile, ocr.DictFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			log.Warn("OCR models not found; text recognition is off", "dir", dir)
			return nil
		}
	}
	return &ocrEngine{dir: dir, log: log, sem: make(chan struct{}, 1)}
}

func (o *ocrEngine) Recognize(ctx context.Context, img image.Image) ([]recognition.Line, error) {
	select {
	case o.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() {
		// hand the run's buffers back to DSM, and unload when idle
		debug.FreeOSMemory()
		if o.idle != nil {
			o.idle.Stop()
		}
		o.idle = time.AfterFunc(ocrIdle, o.unload)
		<-o.sem
	}()
	if o.eng == nil {
		start := time.Now()
		eng, err := ocr.Load(o.dir)
		if err != nil {
			o.log.Error("OCR models failed to load", "err", err)
			return nil, fmt.Errorf("OCR unavailable: %w", err)
		}
		o.eng = eng
		o.log.Info("OCR models loaded", "took", time.Since(start).Round(time.Millisecond))
		diag.Add(ctx, "ocr_load_models", time.Since(start), "first photo after 10 idle minutes")
	}
	start := time.Now()
	lines, err := o.eng.Recognize(ctx, img)
	diag.Add(ctx, "ocr_engine", time.Since(start), fmt.Sprintf("%dx%d px", img.Bounds().Dx(), img.Bounds().Dy()))
	if err != nil {
		return nil, err
	}
	o.log.Info("OCR read a photo", "lines", len(lines), "took", time.Since(start).Round(time.Millisecond))
	out := make([]recognition.Line, len(lines))
	for i, l := range lines {
		out[i] = recognition.Line{Text: l.Text, Box: recognition.Box{X: l.X, Y: l.Y, W: l.W, H: l.H}}
	}
	return out, nil
}

func (o *ocrEngine) unload() {
	select {
	case o.sem <- struct{}{}: // not while a photo is being read
	default:
		return // a run is on; it sets a new timer
	}
	o.eng = nil
	<-o.sem
	debug.FreeOSMemory()
}
