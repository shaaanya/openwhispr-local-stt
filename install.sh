#!/bin/bash
# Install: model + server + watcher + launchd agent. Env overrides:
#   STT_MODEL  path to an existing .gguf (skips download)   STT_PORT  (8080)   WATCH_APP  app name (OpenWhispr)
set -euo pipefail
for c in go ffmpeg swiftc gh; do command -v $c >/dev/null || { echo "missing: $c (brew install go ffmpeg gh; xcode-select --install)"; exit 1; }; done
SRC=$(cd "$(dirname "$0")" && pwd)
DEST=$HOME/.local/share/openwhispr-local-stt
LABEL=dev.openwhispr-local-stt
PLIST=$HOME/Library/LaunchAgents/$LABEL.plist
MODEL=${STT_MODEL:-$DEST/model.gguf}
mkdir -p "$DEST"
NATIVE=transcribe-native-0.6.0-macos-arm64-metal
if [ ! -f "$DEST/libtranscribe.dylib" ]; then  # prebuilt libtranscribe + ggml, pinned to the vendored include/transcribe.h
  T=$(mktemp -d); gh release download v0.6.0 -R handy-computer/transcribe.cpp -p "$NATIVE.tar.gz" -D "$T"
  tar xzf "$T/$NATIVE.tar.gz" -C "$T"; cp "$T"/transcribe-native-macos-arm64-metal/*.dylib "$DEST/"; rm -rf "$T"
fi
(cd "$SRC" && CGO_LDFLAGS="-L$DEST -Wl,-rpath,@executable_path" go build -o "$DEST/stt-server" .)
rm -f "$DEST/server.py"
cp "$SRC/watch.swift" "$DEST/"
swiftc -O "$DEST/watch.swift" -o "$DEST/watch"
if [ ! -f "$MODEL" ]; then
  echo "downloading model (~330 MB)"
  uvx --from huggingface_hub hf download handy-computer/cohere-transcribe-2.0-nano-gguf \
    cohere-transcribe-2.0-nano-Q4_K_M.gguf --revision e964315c3683c5c767418452ccce0819f455ac11 --local-dir "$DEST/dl"
  mv "$DEST/dl/cohere-transcribe-2.0-nano-Q4_K_M.gguf" "$MODEL"; rm -rf "$DEST/dl"
fi
cat > "$PLIST" <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>$LABEL</string>
<key>ProgramArguments</key><array><string>$DEST/watch</string></array>
<key>EnvironmentVariables</key><dict>
 <key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:$HOME/.local/bin:/usr/bin:/bin</string>
 <key>STT_MODEL</key><string>$MODEL</string>
 <key>STT_PORT</key><string>${STT_PORT:-8080}</string>
 <key>WATCH_APP</key><string>${WATCH_APP:-OpenWhispr}</string>
 <key>STT_DIR</key><string>$DEST</string>
</dict>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
<key>StandardErrorPath</key><string>/tmp/$LABEL.log</string>
</dict></plist>
PL
launchctl bootout gui/$(id -u)/$LABEL 2>/dev/null || true
launchctl bootstrap gui/$(id -u) "$PLIST"
echo "installed. Point your app at http://127.0.0.1:${STT_PORT:-8080}/v1  model: cohere-transcribe  key: anything"
