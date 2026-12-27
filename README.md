# Headcount

![The Headcount menu, showing the readings of three Macs](screenshot.jpg)

A tiny Mac menu bar app that shows the temperature, CPU, memory and free disk space of all your Macs, on each of them.

Open it on two Macs and they find each other. No account, no server, no settings.

The badge on the menu bar icon counts the readings that are high on any of them, the ones that are orange or red in the menu.

## Install

Needs macOS 26, Apple silicon and Xcode or its command line tools.

```bash
git clone https://github.com/robinebers/headcount.git
cd headcount
./install.sh
```

This builds the app, puts it in `/Applications` and opens it at every login. Add SSH hosts to install on other Macs instead: `./install.sh other-mac.local`.

macOS asks once whether Headcount may find devices on your local network. Without that, Macs find each other only over Tailscale.

## How it works

Every 5 seconds, each Mac sends its name and readings to UDP port 7979 of:

- everyone on the local network, as a broadcast
- every Mac that is online in your [Tailscale](https://tailscale.com) network, if you use it

Every Mac lists the ones it hears. A Mac that goes quiet is marked as outdated, and disappears after a day.

**Anyone on the same network can read this**, and it is not encrypted outside Tailscale. It contains the Mac's name, a hash of its hardware ID and the numbers you see in the menu, nothing else. Keep that in mind on public Wi-Fi.

"Open Screen" opens Screen Sharing, which must be turned on on the other Mac.

## Remove

```bash
launchctl bootout gui/$UID/com.robinebers.headcount; rm -r /Applications/Headcount.app ~/Library/LaunchAgents/com.robinebers.headcount.plist
```

## Thanks

[Stats](https://github.com/exelban/stats) and [macmon](https://github.com/vladkens/macmon) showed how to read the temperature of Apple silicon.

## License

[MIT](LICENSE)
