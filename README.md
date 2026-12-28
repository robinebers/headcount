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

## Linux daemon

With Go 1.25 or newer on Linux, run:

```sh
cd daemon
CGO_ENABLED=0 go build -o headcountd .
./headcountd
```

Or run `./daemon/install.sh` from the repository root to build and start the systemd service. It reads optional settings from `/etc/headcountd.env` (keep it root-only and restart `headcountd` after changes).

Every 5 seconds the daemon exchanges readings over UDP 7979 on the LAN and with online macOS and Linux peers if the Tailscale CLI is available. Anyone on the LAN can read or send packets. Use `--no-udp` to disable discovery. Peers go stale at 16 seconds and disappear at 24 hours. Only live readings raise alerts.

CPU and GPU utilization are fractions, sizes are bytes and temperatures are °C. CPU temperature is omitted when unavailable. Memory pressure means at least 10% stall time (Linux PSI `some avg10`). When available, `nvidia-smi` adds `reading.gpus`. GPU alerts use 70%/90% for utilization and VRAM and 90/100 °C for temperature. Macs ignore GPU data.

### HTTP and MCP

The default listener is `127.0.0.1:7980` (override with `--listen`). Set `HEADCOUNT_AUTH_TOKEN` to require `Authorization: Bearer <token>` for all of these endpoints:

- `GET /health`, `GET /machines` and `GET /alerts` return JSON.
- `GET /events` streams the machine list as SSE immediately and every 5 seconds.
- Connect a Streamable HTTP MCP client to `http://127.0.0.1:7980/mcp` for `list_machines`, `get_machine` (pass `id`) and `list_alerts`. For standalone stdio, launch `headcountd --stdio` instead of the service. Only one instance can bind UDP 7979.

### Cloudflare Tunnel

Set a strong `HEADCOUNT_AUTH_TOKEN` before exposing the listener. Set a separate `HEADCOUNT_INGEST_TOKEN` to enable `POST /ingest`. It accepts one Headcount hello with that bearer token. Point the tunnel at `http://127.0.0.1:7980` and set the [HTTP Host Header](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/origin-parameters/#httphostheader) to `localhost:7980` for MCP.

On a sender without UDP connectivity, set `HEADCOUNT_PUSH_URL=https://your-host.example/ingest` and `HEADCOUNT_PUSH_TOKEN` to the receiver's ingest token. The sender posts only its own reading every 5 seconds. The equivalent flags are `--push-url` and `--push-token`. Prefer the environment to keep tokens out of process arguments.

## Remove

```bash
launchctl bootout gui/$UID/com.robinebers.headcount; rm -r /Applications/Headcount.app ~/Library/LaunchAgents/com.robinebers.headcount.plist
```

## Thanks

[Stats](https://github.com/exelban/stats) and [macmon](https://github.com/vladkens/macmon) showed how to read the temperature of Apple silicon.

## License

[MIT](LICENSE)
