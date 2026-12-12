# FerrumTix

Plugins for [FerrumNix](https://github.com/Bitpainter75/FerrumNix): look after your servers, NAS and containers from the same place where your files, documents and calendar live, on the desktop and on the phone.

Each plugin is a small program in its own container next to FerrumNix. You only install what you need. FerrumNix signs you in, checks every request and passes it on; a plugin never sees your session. Credentials are stored encrypted in FerrumNix and only the plugin they belong to can read them.

## Plugins

| Plugin | What it does |
|---|---|
| **Linux servers** (`linux`) | Checks Linux machines over SSH, at home or on the internet: reachable, uptime, load, memory, disks, RAID and ZFS, waiting updates, restart needed, failed services, health of the drives. Keeps a history of CPU, memory, load, network and disks for up to a year. Shows hardware, processes and the versions of installed services. Installs updates by hand, on several servers in a row or in a time window, on request with a Proxmox snapshot first; removes unneeded packages, restarts. Tags sort the servers. Opens a **terminal** in the browser, also inside Docker containers and LXC; a session survives a lost connection. Recognizes **Docker** (containers, compose projects and their files, live logs, new images in the registry), **Proxmox VE** (guests: start, stop, change, clone; snapshots, backups) and **Synology DSM** (packages, shared folders, updates) on a server and shows the matching areas. Notifies when a server goes down, a service fails, a disk is almost full or reports errors, an array is degraded, CPU or memory stay high; thresholds per server. One configurable tile per server for the overview. Nothing is installed on the servers. |

More are planned (availability checks, an own NAS on Proxmox). The interface for plugins is described in `docs/plugin-api.md`.

## Installing the Linux plugin

Add the service to the `docker-compose.yml` of FerrumNix (same network, no port of its own to the outside), see `docker-compose.ferrumtix.yml` in the FerrumNix repository (start it together with your compose file) or `deploy/docker-compose.plugins.yml`:

```yaml
  ferrumtix-linux:
    image: ghcr.io/bitpainter75/ferrumtix-linux:latest
    container_name: ferrumtix-linux
    restart: unless-stopped
    volumes:
      - ./data/plugins/linux:/data
    environment:
      PUID: "1000"
      PGID: "1000"
      FERRUMNIX_URL: "http://ferrumnix:8080"
```

The plugin data lives in a subfolder of the FerrumNix data folder, so every backup of that folder includes it; use the same `PUID` and `PGID` as for FerrumNix. If the folder is ever lost, use **Pair again** in FerrumNix: the credentials are kept.

Then `docker compose up -d ferrumtix-linux`, read the pairing code with `docker compose logs ferrumtix-linux` and pair the plugin in FerrumNix under **Settings**, **Plugins** with the address `http://ferrumtix-linux:8080`. The FerrumNix manual has a chapter on the plugin.

To build the image yourself: `make image-linux`.

To be transparent: yes, I use AI to support my development workflow, as in FerrumPix, FerrumKix and FerrumNix.

## Third-party components

- [xterm.js](https://github.com/xtermjs/xterm.js) 6.0.0 with the fit addon 0.11.0 (MIT), unchanged under `plugins/linux/ui/vendor`
- [coder/websocket](https://github.com/coder/websocket) (ISC)
- [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) and x/sys (BSD-3-Clause)

## License

AGPL-3.0, see [LICENSE](LICENSE). If you run a changed version of a FerrumTix plugin for others, you have to offer them its source code.
