# FerrumTix

A server wants an update, a disk is filling up, a container has stopped, and of course you are on the sofa with nothing but your phone. FerrumTix is a plugin for [FerrumNix](https://github.com/Bitpainter75/FerrumNix) that looks after your servers, NAS and containers from the same place where your files, documents and calendar live.

It connects over SSH, to machines at home as well as to a rented server on the internet. Nothing is installed on them. FerrumTix recognizes by itself whether a machine runs Docker, Proxmox VE or Synology DSM and shows the matching areas.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-servers.png" alt="All servers with state, waiting updates and usage" width="900"></p>

## What it feels like

**One look and you know.** Every server shows whether it can be reached, how long it has been up, its load, memory and disks, waiting updates and whether it needs a restart. Green is fine, yellow wants attention, red is a problem. Tags sort your machines, and every server can have its own tile in the overview of FerrumNix.

**Updates without a round trip.** Install them by hand, on several servers one after the other, or automatically in a time window at night. If the server is a guest on Proxmox, FerrumTix can take a snapshot first. An update that has started finishes even if the connection breaks.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-batch.png" alt="Updates on several servers in a row" width="900"></p>

**You see what happened while you were away.** CPU, memory, load, network and disks are kept for up to a year. FerrumTix also checks the health of your drives and arrays, and tells you when a server goes down, a service fails, a disk is almost full or a drive reports errors. You set the thresholds for each server.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-history.png" alt="History of CPU, memory, load, network and disks" width="900"></p>

**Docker, close at hand.** Containers and compose projects with start, stop, restart and live logs. You see what each container uses right now and get a message when one stops unexpectedly, is not healthy or keeps restarting. Create a new project from a compose file, or edit an existing one right in the browser: it is checked before it is saved, and the old version stays next to it. Projects can update themselves at night, FerrumNix and FerrumTix included.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-docker.png" alt="Containers and compose projects of a server" width="900"></p>

**Proxmox guests.** Start, stop, back up and snapshot virtual machines and containers, change their cores and memory, or clone them.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-proxmox.png" alt="Guests of a Proxmox node with snapshots" width="900"></p>

**A terminal, wherever you are.** Open a shell on a server, inside a Docker container or an LXC, right in the browser, with a bar of special keys on the phone. If the connection drops, the session waits for you for ten minutes.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-terminal.png" alt="A terminal in the browser" width="900"></p>

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/phone-linux.png" alt="Servers on the phone" width="250">&nbsp;&nbsp;<img src="https://ferrumpix.app/cloud/en/images/phone-linux-history.png" alt="History on the phone" width="250">&nbsp;&nbsp;<img src="https://ferrumpix.app/cloud/en/images/phone-linux-terminal.png" alt="Terminal on the phone" width="250"></p>

**Your Synology too.** Packages, shared folders with their snapshots, from which you can bring back single files, replication to another NAS at the push of a button, and the rules of the reverse proxy, which you can add and change without opening DSM.

<p align="center"><img src="https://ferrumpix.app/cloud/en/images/linux-proxy.png" alt="A new rule for the reverse proxy of a Synology" width="900"></p>

There is more: hardware, processes and versions of installed services, cleaning up unused volumes, images and packages. The [manual](https://ferrumpix.app/cloud/en/17-ferrumtix.html) describes all of it, in English and German.

## How it fits together

FerrumTix is a small program in its own container next to FerrumNix and has no port of its own to the outside. FerrumNix signs you in, checks every request and passes it on; FerrumTix never sees your session. Passwords and SSH keys are stored encrypted in FerrumNix, and only FerrumTix can read them. It is for administrators only, and by default only usable from your home network or VPN.

## Installing

Add the service to the `docker-compose.yml` of FerrumNix (same network, no port of its own to the outside), see `docker-compose.ferrumtix.yml` in the FerrumNix repository (start it together with your compose file) or `deploy/docker-compose.plugins.yml`:

```yaml
  ferrumtix:
    image: ghcr.io/bitpainter75/ferrumtix:latest
    container_name: ferrumtix
    restart: unless-stopped
    volumes:
      - ./data/plugins/ferrumtix:/data
    environment:
      PUID: "1000"
      PGID: "1000"
      FERRUMNIX_URL: "http://ferrumnix:8080"
```

The plugin data lives in a subfolder of the FerrumNix data folder, so every backup of that folder includes it; use the same `PUID` and `PGID` as for FerrumNix. If the folder is ever lost, use **Pair again** in FerrumNix: the credentials are kept.

Then `docker compose up -d ferrumtix`, read the pairing code with `docker compose logs ferrumtix` and pair the plugin in FerrumNix under **Settings**, **Plugins** with the address `http://ferrumtix:8080`. The [FerrumNix manual](https://ferrumpix.app/cloud/en/16-plugins.html) covers installing, updating, backing up and troubleshooting, and everything FerrumTix can do.

To build the image yourself: `make image-linux`.

Further plugins for FerrumNix will get names of their own. If you want to write one, the interface is described in [docs/plugin-api.md](docs/plugin-api.md).

To be transparent: yes, I use AI to support my development workflow, as in FerrumPix, FerrumKix and FerrumNix.

## Third-party components

- [xterm.js](https://github.com/xtermjs/xterm.js) 6.0.0 with the fit addon 0.11.0 (MIT), unchanged under `plugins/linux/ui/vendor`
- [coder/websocket](https://github.com/coder/websocket) (ISC)
- [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) and x/sys (BSD-3-Clause)

## License

AGPL-3.0, see [LICENSE](LICENSE). If you run a changed version of FerrumTix for others, you have to offer them its source code.
