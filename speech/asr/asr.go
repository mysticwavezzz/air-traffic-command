// speech/asr/asr.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

// Package asr recognizes speech with models in the ONNX format, using the
// sherpa-onnx library that also speaks.
package asr

/*
#cgo CFLAGS: -I${SRCDIR}/../../sherpa-onnx/sherpa-onnx/c-api
#include <c-api.h>
#include <stdlib.h>
#include <string.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	_ "github.com/mmp/vice/speech/tts" // links the library, and checks that it is the right one
	"github.com/mmp/vice/util"
)

// Rate is the sample rate of the audio.
const Rate = 16000

// Kind is a family of models.
type Kind int

const (
	Transducer Kind = iota // NVIDIA's Parakeet TDT
	Whisper
)

// Model is a loaded model. It recognizes one thing at a time.
type Model struct {
	mu sync.Mutex
	p  *C.SherpaOnnxOfflineRecognizer
}

// Load loads the model in a folder, as the sherpa-onnx project publishes it.
func Load(dir string, kind Kind, threads int) (*Model, error) {
	var free []unsafe.Pointer
	defer func() {
		for _, p := range free {
			C.free(p)
		}
	}()
	str := func(s string) *C.char {
		p := C.CString(s)
		free = append(free, unsafe.Pointer(p))
		return p
	}
	one := func(pattern string) (*C.char, error) {
		m, _ := filepath.Glob(filepath.Join(dir, pattern))
		if len(m) != 1 {
			return nil, fmt.Errorf("%s: %d files are called %s", dir, len(m), pattern)
		}
		return str(util.CPath(m[0])), nil
	}
	var c C.SherpaOnnxOfflineRecognizerConfig
	C.memset(unsafe.Pointer(&c), 0, C.sizeof_SherpaOnnxOfflineRecognizerConfig)
	c.feat_config.sample_rate, c.feat_config.feature_dim = Rate, 80
	c.model_config.num_threads = C.int32_t(threads)
	c.model_config.provider = str("cpu")
	c.decoding_method = str("greedy_search")
	files := map[string]**C.char{"*tokens.txt": &c.model_config.tokens}
	if kind == Whisper {
		files["*encoder.int8.onnx"], files["*decoder.int8.onnx"] = &c.model_config.whisper.encoder, &c.model_config.whisper.decoder
		c.model_config.whisper.language, c.model_config.whisper.task = str("en"), str("transcribe")
	} else {
		files["encoder.int8.onnx"], files["decoder.int8.onnx"], files["joiner.int8.onnx"] =
			&c.model_config.transducer.encoder, &c.model_config.transducer.decoder, &c.model_config.transducer.joiner
		c.model_config.model_type = str("nemo_transducer")
	}
	for pattern, to := range files {
		f, err := one(pattern)
		if err != nil {
			return nil, err
		}
		*to = f
	}
	p := C.SherpaOnnxCreateOfflineRecognizer(&c)
	if p == nil {
		return nil, fmt.Errorf("%s: the speech recognition model cannot be loaded", dir)
	}
	return &Model{p: p}, nil
}

// Recognize returns what is said and how likely the model holds its least
// likely word to be, from 0 to 1; 1 if it does not tell.
func (m *Model) Recognize(audio []float32) (string, float64, error) {
	if len(audio) == 0 {
		return "", 0, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.p == nil {
		return "", 0, errors.New("the speech recognition model is closed")
	}
	s := C.SherpaOnnxCreateOfflineStream(m.p)
	if s == nil {
		return "", 0, errors.New("speech recognition failed")
	}
	defer C.SherpaOnnxDestroyOfflineStream(s)
	C.SherpaOnnxAcceptWaveformOffline(s, Rate, (*C.float)(unsafe.Pointer(&audio[0])), C.int32_t(len(audio)))
	C.SherpaOnnxDecodeOfflineStream(m.p, s)
	r := C.SherpaOnnxGetOfflineStreamResult(s)
	if r == nil {
		return "", 0, errors.New("speech recognition failed")
	}
	defer C.SherpaOnnxDestroyOfflineRecognizerResult(r)
	least := 1.0
	if r.ys_log_probs != nil && r.count > 0 {
		for _, l := range unsafe.Slice((*float32)(unsafe.Pointer(r.ys_log_probs)), int(r.count)) {
			least = min(least, math.Exp(float64(l)))
		}
	}
	return strings.TrimSpace(C.GoString(r.text)), least, nil
}

// Close frees the model.
func (m *Model) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.p != nil {
		C.SherpaOnnxDestroyOfflineRecognizer(m.p)
		m.p = nil
	}
}
