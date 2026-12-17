#!/bin/bash
LABEL=dev.openwhispr-local-stt
launchctl bootout gui/$(id -u)/$LABEL 2>/dev/null
rm -f ~/Library/LaunchAgents/$LABEL.plist
rm -rf ~/.local/share/openwhispr-local-stt
echo removed
