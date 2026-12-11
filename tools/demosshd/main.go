// demosshd ist ein SSH-Server nur für Demos, Screenshots und Ende-zu-Ende-Tests: er spielt
// erfundene Linux-Server vor (je Server ein Port) und beantwortet die Abfrage des Plugins
// "linux" und dessen Aktionen mit festen Ausgaben. Er führt nie einen Befehl aus.
//
//	demosshd -keys <authorized_keys> -ports <datei> [-listen 127.0.0.1]
//
// Angemeldet werden nur Schlüssel aus der Datei -keys (bei jeder Anmeldung neu gelesen, darf
// anfangs fehlen). In die Datei -ports schreibt er je Server "name port".
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// persona ist ein vorgespielter Server.
type persona struct {
	name    string
	probe   string
	refresh string
	upgrade string
}

func disk(mount string, totalGB, usedGB int64) string {
	g := int64(1) << 30
	return fmt.Sprintf("disk=%s|%d|%d|%d\n", mount, totalGB*g, usedGB*g, (totalGB-usedGB)*g)
}

var personas = []persona{
	{
		name: "nas",
		probe: "kernel=6.8.0-49-generic\narch=x86_64\nhostname=nas\nos=Ubuntu 24.04.1 LTS\nosid=ubuntu\nuptime=1043200.12\nload=0.42 0.38 0.31\ncpus=4\n" +
			"memtotal=16624107520\nmemavail=9814706176\nswaptotal=4294963200\nswapfree=4294963200\n" +
			disk("/", 234, 88) + disk("/srv/data", 7452, 6903) +
			"pkg=apt\nupdates=12\nsecurity=3\nreboot=1\nfailed=\ndocker=1\nsudo=1\n",
		refresh: "Hit:1 http://archive.ubuntu.com/ubuntu noble InRelease\nGet:2 http://security.ubuntu.com/ubuntu noble-security InRelease [126 kB]\nGet:3 http://archive.ubuntu.com/ubuntu noble-updates InRelease [126 kB]\nFetched 252 kB in 1s (310 kB/s)\nReading package lists... Done\n",
		upgrade: "Reading package lists... Done\nBuilding dependency tree... Done\nCalculating upgrade... Done\nThe following packages will be upgraded:\n  libssl3t64 linux-firmware openssl python3-urllib3 tzdata\n12 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\nSetting up tzdata (2024b-0ubuntu0.24.04) ...\nSetting up openssl (3.0.13-0ubuntu3.4) ...\nProcessing triggers for libc-bin (2.39-0ubuntu8.3) ...\n",
	},
	{
		name: "pve1",
		probe: "kernel=6.8.12-4-pve\narch=x86_64\nhostname=pve1\nos=Debian GNU/Linux 12 (bookworm)\nosid=debian\nuptime=2683411.90\nload=1.12 0.97 0.88\ncpus=16\n" +
			"memtotal=67430203392\nmemavail=31205036032\nswaptotal=8589930496\nswapfree=8589930496\n" +
			disk("/", 94, 31) + disk("/boot/efi", 1, 0) +
			"pkg=apt\nupdates=0\nsecurity=0\nfailed=\ndocker=0\nsudo=1\n",
		refresh: "Hit:1 http://deb.debian.org/debian bookworm InRelease\nHit:2 http://download.proxmox.com/debian/pve bookworm InRelease\nReading package lists... Done\n",
		upgrade: "Reading package lists... Done\n0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n",
	},
	{
		name: "webserver",
		probe: "kernel=6.4.0-150600.23.25-default\narch=x86_64\nhostname=webserver\nos=openSUSE Leap 15.6\nosid=opensuse-leap\nuptime=488102.33\nload=0.08 0.05 0.01\ncpus=2\n" +
			"memtotal=4113256448\nmemavail=2211262464\nswaptotal=2147479552\nswapfree=2101342208\n" +
			disk("/", 40, 17) +
			"pkg=zypper\nupdates=4\nsecurity=1\nfailed=\ndocker=1\nsudo=1\n",
		refresh: "Retrieving repository 'Main Update Repository' metadata ........[done]\nBuilding repository 'Main Update Repository' cache .............[done]\nAll repositories have been refreshed.\n",
		upgrade: "Loading repository data...\nReading installed packages...\nThe following 4 packages are going to be upgraded:\n  curl libcurl4 openssl-3 timezone\n4 packages to upgrade.\n(1/4) Installing: timezone-2024b-150000.75.31.1.x86_64 ...[done]\n(4/4) Installing: curl-8.6.0-150600.4.12.1.x86_64 ...[done]\n",
	},
	{
		name: "desktop",
		probe: "kernel=6.12.4-2-cachyos\narch=x86_64\nhostname=desktop\nos=CachyOS\nosid=cachyos\nuptime=19803.71\nload=0.74 0.70 0.84\ncpus=24\n" +
			"memtotal=50164031488\nmemavail=31735475200\nswaptotal=0\nswapfree=0\n" +
			disk("/", 1859, 1210) + disk("/boot", 4, 0) +
			"pkg=pacman\nupdates=37\nfailed=\ndocker=1\nsudo=1\n",
		refresh: "nothing to refresh\n",
		upgrade: ":: Synchronizing package databases...\n:: Starting full system upgrade...\nresolving dependencies...\nPackages (37) firefox-133.0.3-1 mesa-1:24.3.1-1 ...\n:: Processing package changes...\n(37/37) upgrading firefox  [######################] 100%\n",
	},
}

func main() {
	keysPath := flag.String("keys", "", "authorized_keys file")
	portsPath := flag.String("ports", "", "file to write \"name port\" lines to")
	listen := flag.String("listen", "127.0.0.1", "address to listen on")
	flag.Parse()
	if *keysPath == "" || *portsPath == "" {
		log.Fatal("usage: demosshd -keys <authorized_keys> -ports <file>")
	}
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(hk)
	if err != nil {
		log.Fatal(err)
	}
	var lines []string
	for _, p := range personas {
		cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if allowed(*keysPath, k) {
				return nil, nil
			}
			return nil, errors.New("denied")
		}}
		cfg.AddHostKey(signer)
		ln, err := net.Listen("tcp", net.JoinHostPort(*listen, "0"))
		if err != nil {
			log.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%s %d", p.name, ln.Addr().(*net.TCPAddr).Port))
		go serve(ln, cfg, p)
	}
	if err := os.WriteFile(*portsPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		log.Fatal(err)
	}
	log.Printf("demosshd: %s", strings.Join(lines, ", "))
	select {}
}

func allowed(path string, k ssh.PublicKey) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ak, _, _, _, err := ssh.ParseAuthorizedKey(sc.Bytes())
		if err == nil && string(ak.Marshal()) == string(k.Marshal()) {
			return true
		}
	}
	return false
}

func serve(ln net.Listener, cfg *ssh.ServerConfig, p persona) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			_, chans, reqs, err := ssh.NewServerConn(c, cfg)
			if err != nil {
				c.Close()
				return
			}
			go ssh.DiscardRequests(reqs)
			for nc := range chans {
				ch, creqs, err := nc.Accept()
				if err != nil {
					continue
				}
				go session(ch, creqs, p)
			}
		}()
	}
}

func session(ch ssh.Channel, reqs <-chan *ssh.Request, p persona) {
	defer ch.Close()
	for r := range reqs {
		if r.Type != "exec" || len(r.Payload) < 4 {
			r.Reply(false, nil)
			continue
		}
		n := binary.BigEndian.Uint32(r.Payload[:4])
		cmd := string(r.Payload[4 : 4+n])
		r.Reply(true, nil)
		out := ""
		switch {
		case cmd == "sh -s":
			io.Copy(io.Discard, ch)
			out = p.probe
		case strings.Contains(cmd, "reboot") || strings.Contains(cmd, "shutdown"):
			out = ""
		case strings.Contains(cmd, "upgrade") || strings.Contains(cmd, "update --auto") || strings.Contains(cmd, "-Syu"):
			out = p.upgrade
		case strings.Contains(cmd, "update") || strings.Contains(cmd, "refresh") || strings.Contains(cmd, "makecache"):
			out = p.refresh
		}
		for _, line := range strings.SplitAfter(out, "\n") {
			ch.Write([]byte(line))
			if len(out) > 300 {
				time.Sleep(60 * time.Millisecond)
			}
		}
		status := make([]byte, 4)
		ch.SendRequest("exit-status", false, status)
		return
	}
}
