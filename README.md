# openwhispr-local-stt

Local speech-to-text server for [OpenWhispr](https://openwhispr.com) using Cohere Transcribe 2 Nano. It starts when the app opens and stops when it quits. macOS on Apple silicon, English only.

The server is a single Go binary (`stt-server`) that calls the `transcribe.cpp` native library through cgo. It runs no Python and no second model. It listens on `127.0.0.1:8080` and serves two endpoints:

- `POST /v1/audio/transcriptions` transcribes audio. `ffmpeg` decodes whatever format the app sends.
- `POST /v1/chat/completions` is a stand-in for the app's AI cleanup step. See "Cleanup" below.

## Install

    brew install go ffmpeg gh
    xcode-select --install   # if swiftc is missing
    ./install.sh

The installer downloads the model (about 330 MB) and the prebuilt `libtranscribe` and ggml libraries (v0.6.0, Metal). It builds `stt-server` and a small Swift watcher into `~/.local/share/openwhispr-local-stt/`, then registers a launch agent. Run it again to rebuild after changing the code.

## Use

In the app's custom endpoint settings:

- URL: `http://127.0.0.1:8080/v1`
- Model: `cohere-transcribe`
- Key: anything

To use the cleanup step, point the app's cleanup server at the same URL.

## Cleanup

Cohere Transcribe only converts speech to text. It cannot follow instructions or rewrite text. The cleanup endpoint therefore does not use a language model. It applies fixed rules to the last user message and returns the result:

- removes the fillers um, uh, er, erm and hmm
- collapses immediately repeated words ("the the" becomes "the")
- fixes spacing before punctuation
- capitalizes the start of each sentence and the word "I"

It does not fix grammar, reword sentences or follow the app's cleanup prompt. Streaming requests are not supported. For real rewriting, point the cleanup setting at an LLM server instead.

## Develop

    CGO_LDFLAGS="-L$HOME/.local/share/openwhispr-local-stt -Wl,-rpath,$HOME/.local/share/openwhispr-local-stt" go test ./...

Environment variables: `STT_MODEL` (path to the `.gguf`), `STT_PORT` (default 8080).

## Remove

    ./uninstall.sh
