#!/bin/bash
# Builds Headcount and installs it on this Mac, or on other Macs over SSH: ./install.sh [host ...]
set -euo pipefail
cd "$(dirname "$0")"

app=build/Headcount.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp Info.plist "$app/Contents/"
# Compiled from Icon/AppIcon.icon, because that needs all of Xcode:
# xcrun actool Icon/AppIcon.icon --compile Icon --app-icon AppIcon --platform macosx --target-device mac --minimum-deployment-target 26.0 --output-partial-info-plist /dev/null
cp Icon/Assets.car Icon/AppIcon.icns "$app/Contents/Resources/"
swiftc -O -swift-version 6 -target arm64-apple-macos26 Sources/*.swift -o "$app/Contents/MacOS/Headcount"
codesign --force --sign - "$app"

# Runs on the Mac being installed, with the app coming in as a tar file. launchd opens it at login and after a crash.
setup='
set -euo pipefail
label=com.robinebers.headcount
agent=~/Library/LaunchAgents/$label.plist
new=$(mktemp -d)
tar -xf - -C "$new"
launchctl bootout "gui/$UID/$label" 2>/dev/null || true
pkill -x -U "$UID" Headcount || true # A copy opened by hand would keep the port.
while launchctl print "gui/$UID/$label" >/dev/null 2>&1; do sleep 0.2; done
rm -rf /Applications/Headcount.app
mv "$new/Headcount.app" /Applications/
rmdir "$new"
mkdir -p ~/Library/LaunchAgents
cat > "$agent" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>$label</string>
<key>ProgramArguments</key><array><string>/Applications/Headcount.app/Contents/MacOS/Headcount</string></array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
</dict></plist>
PLIST
launchctl bootstrap "gui/$UID" "$agent"
echo "Headcount is running on $(hostname -s)"
'

if [ $# = 0 ]; then
    tar -cf - -C build Headcount.app | bash -c "$setup"
else
    for host in "$@"; do tar -cf - -C build Headcount.app | ssh "$host" "bash -c $(printf %q "$setup")"; done
fi
