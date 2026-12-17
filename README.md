# openwhispr-local-stt

Local speech-to-text server for [OpenWhispr](https://openwhispr.com) using Cohere Transcribe 2 Nano. Starts when the app opens, stops when it quits. macOS, English only.

## Install

    brew install uv ffmpeg
    ./install.sh

## Use

In the app's custom endpoint settings:

- URL: `http://127.0.0.1:8080/v1`
- Model: `cohere-transcribe`
- Key: anything

## Remove

    ./uninstall.sh
