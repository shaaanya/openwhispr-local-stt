// OpenAI-compatible /v1/audio/transcriptions over local Cohere Transcribe 2 Nano (transcribe.cpp, via cgo).
// Run: STT_MODEL=/path/model.gguf ./stt-server   Client: http://127.0.0.1:8080/v1, model "cohere-transcribe", any key.
// English only. Model stays loaded; one request at a time.
package main

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo LDFLAGS: -ltranscribe
#include <stdlib.h>
#include "transcribe.h"
*/
import "C"

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const minSamples = 1600 // <0.1 s: runtime rejects it

var (
	lock    sync.Mutex // ponytail: one session, serialise; pool sessions if concurrency matters
	session *C.struct_transcribe_session
)

func statusErr(what string, st C.transcribe_status) error {
	return fmt.Errorf("%s: %s", what, C.GoString(C.transcribe_status_string(C.int(st))))
}

func load(path string) error {
	exe, _ := os.Executable()
	dir := C.CString(filepath.Dir(exe))
	defer C.free(unsafe.Pointer(dir))
	if st := C.transcribe_init_backends(dir); st != C.TRANSCRIBE_OK {
		return statusErr("init_backends", st)
	}
	var mp C.struct_transcribe_model_load_params
	C.transcribe_model_load_params_init(&mp)
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var model *C.struct_transcribe_model
	if st := C.transcribe_model_load_file(cpath, &mp, &model); st != C.TRANSCRIBE_OK {
		return statusErr("model_load", st)
	}
	if st := C.transcribe_session_init(model, nil, &session); st != C.TRANSCRIBE_OK {
		return statusErr("session_init", st)
	}
	return nil
}

// decode: any container ffmpeg reads -> 16 kHz mono float samples (exact zeros dithered).
func decode(raw []byte) ([]float32, error) {
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", "pipe:0", "-f", "s16le", "-ac", "1", "-ar", "16000", "pipe:1")
	cmd.Stdin = bytes.NewReader(raw)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	rng := rand.New(rand.NewSource(0))
	pcm := make([]float32, len(out)/2)
	for i := range pcm {
		x := int16(uint16(out[2*i]) | uint16(out[2*i+1])<<8)
		if x == 0 {
			x = int16(rng.Intn(3) - 1)
		}
		pcm[i] = float32(x) / 32768
	}
	return pcm, nil
}

func transcribe(pcm []float32) (string, error) {
	if len(pcm) < minSamples {
		return "", nil
	}
	lang := C.CString("en")
	defer C.free(unsafe.Pointer(lang))
	var rp C.struct_transcribe_run_params
	C.transcribe_run_params_init(&rp)
	rp.language = lang
	lock.Lock()
	defer lock.Unlock()
	st := C.transcribe_run(session, (*C.float)(unsafe.Pointer(&pcm[0])), C.int(len(pcm)), &rp)
	// truncated / repetition stops keep a readable partial transcript
	if st != C.TRANSCRIBE_OK && st != C.TRANSCRIBE_ERR_OUTPUT_TRUNCATED && st != C.TRANSCRIBE_ERR_OUTPUT_REPETITION {
		return "", statusErr("run", st)
	}
	return strings.TrimSpace(C.GoString(C.transcribe_full_text(session))), nil
}

func send(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, code int, msg string) {
	send(w, code, map[string]any{"error": map[string]string{"message": msg}})
}

func audioPart(r *http.Request) ([]byte, error) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	for {
		p, err := mr.NextPart()
		if err != nil {
			return nil, nil // no file part
		}
		if p.FormName() == "file" {
			return io.ReadAll(p)
		}
	}
}

func chatReply(body map[string]any) map[string]any {
	var content string
	msgs, _ := body["messages"].([]any)
	for i := len(msgs) - 1; i >= 0; i-- {
		m, _ := msgs[i].(map[string]any)
		if m["role"] != "user" {
			continue
		}
		switch c := m["content"].(type) {
		case string:
			content = c
		case []any: // OpenAI content parts
			var parts []string
			for _, p := range c {
				if pm, ok := p.(map[string]any); ok {
					t, _ := pm["text"].(string)
					parts = append(parts, t)
				}
			}
			content = strings.Join(parts, " ")
		}
		break
	}
	model, _ := body["model"].(string)
	if model == "" {
		model = "cohere-transcribe"
	}
	return map[string]any{
		"id": "chatcmpl-local", "object": "chat.completion", "created": time.Now().Unix(), "model": model,
		"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
			"message": map[string]string{"role": "assistant", "content": clean(content)}}},
	}
}

func handle(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimRight(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodGet:
		send(w, 200, map[string]any{"data": []any{map[string]string{"id": "cohere-transcribe", "object": "model"}}})
	case strings.HasSuffix(path, "/chat/completions"):
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		send(w, 200, chatReply(body))
	case strings.HasSuffix(path, "/audio/transcriptions"):
		raw, err := audioPart(r)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		pcm, err := decode(raw)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		text, err := transcribe(pcm)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		send(w, 200, map[string]string{"text": text})
	default:
		fail(w, 404, "not found")
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	home, _ := os.UserHomeDir()
	model := env("STT_MODEL", filepath.Join(home, ".local/share/openwhispr-local-stt/model.gguf"))
	if err := load(model); err != nil {
		log.Fatal(err)
	}
	addr := "127.0.0.1:" + env("STT_PORT", "8080")
	fmt.Printf("listening on http://%s/v1\n", addr)
	log.Fatal(http.ListenAndServe(addr, http.HandlerFunc(handle)))
}
