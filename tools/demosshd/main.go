// demosshd ist ein SSH-Server nur für Demos, Screenshots und Ende-zu-Ende-Tests: er spielt
// erfundene Linux-Server vor (je Server ein Port) und beantwortet die Abfrage des Plugins
// "linux" und dessen Aktionen mit festen Ausgaben. Er führt nie einen Befehl aus.
//
//	demosshd -keys <authorized_keys> -ports <datei> [-listen 127.0.0.1] [-history <ordner>]
//
// Angemeldet werden nur Schlüssel aus der Datei -keys (bei jeder Anmeldung neu gelesen, darf
// anfangs fehlen). In die Datei -ports schreibt er je Server "name port". Mit -history legt er
// erfundene Verläufe an (history/ im Datenordner des Plugins, vor dessen Start).
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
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
	// parts sind die Antworten auf die übrigen Abfragen, nach der Marke des Skripts ("hardware",
	// "processes", ...) bzw. "docker", "guests", "proxmox", "snapshots", "dsmroot".
	parts map[string]string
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
			"raid=md0|raid5|UUUU\npkg=apt\nupdates=12\nsecurity=3\nremovable=linux-image-6.8.0-45-generic linux-modules-6.8.0-45-generic libllvm17t64\nreboot=1\nfailed=smartd.service\ndocker=1\ndockersock=1\nsudo=1\n" + nasContainers,
		parts:   nasParts,
		refresh: "Hit:1 http://archive.ubuntu.com/ubuntu noble InRelease\nGet:2 http://security.ubuntu.com/ubuntu noble-security InRelease [126 kB]\nGet:3 http://archive.ubuntu.com/ubuntu noble-updates InRelease [126 kB]\nFetched 252 kB in 1s (310 kB/s)\nReading package lists... Done\n",
		upgrade: "Reading package lists... Done\nBuilding dependency tree... Done\nCalculating upgrade... Done\nThe following packages will be upgraded:\n  libssl3t64 linux-firmware openssl python3-urllib3 tzdata\n12 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\nSetting up tzdata (2024b-0ubuntu0.24.04) ...\nSetting up openssl (3.0.13-0ubuntu3.4) ...\nProcessing triggers for libc-bin (2.39-0ubuntu8.3) ...\n",
	},
	{
		name: "pve1",
		probe: "kernel=6.8.12-4-pve\narch=x86_64\nhostname=pve1\nos=Debian GNU/Linux 12 (bookworm)\nosid=debian\nuptime=2683411.90\nload=1.12 0.97 0.88\ncpus=16\n" +
			"memtotal=67430203392\nmemavail=31205036032\nswaptotal=8589930496\nswapfree=8589930496\n" +
			disk("/", 94, 31) + disk("/boot/efi", 1, 0) +
			"zpool=rpool|1992864825344|892864825344|ONLINE\npve=8.3.2\npkg=apt\nupdates=0\nsecurity=0\nfailed=\ndocker=0\nsudo=1\n",
		parts:   pveParts,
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

var diskstation = persona{
	name: "diskstation",
	probe: "kernel=4.4.302+\narch=x86_64\nhostname=diskstation\ndsm=7.2.2-72806\nos=Synology DSM 7.2.2-72806\nosid=dsm\nuptime=3110400.10\nload=0.61 0.55 0.49\ncpus=4\n" +
		"memtotal=8201367552\nmemavail=5101367552\nswaptotal=5368709120\nswapfree=5100273664\n" +
		disk("/volume1", 14300, 9870) + "raid=md2|raid5|UUUU\npkg=dsm\nfailed=\ndocker=1\nsudo=1\n",
	refresh: "", upgrade: "",
	parts: map[string]string{
		"dsm":         "pkg|ContainerManager|Container Manager|24.0.2-1535|1\npkg|HyperBackup|Hyper Backup|4.1.2-4036|1\npkg|SnapshotReplication|Snapshot Replication|7.4.6-3921|1\npkg|SynologyPhotos|Synology Photos|1.7.2-10620|\n",
		"dsmroot":     "@@updates\n[{\"id\":\"HyperBackup\",\"version\":\"4.1.2-4040\"}]\n@@dsm\nAvailable update: DSM 7.2.2-72806 Update 2, patch type: smallupdate\n@@shares\nShare Enum Arguments: [0xF0F] ALL\n4 Listed:\ndocker\nhomes\nphoto\nprivate\n@@shareinfo\n" + dsmShares + "\n@@proxy\n" + dsmProxy + "\n",
		"proxylist":   dsmProxy + "\n",
		"snaproot":    "@@ok\n/41ed|0|1764576000|./Family/\n/41ed|0|1762502400|./Garden 2026/\n/41ed|0|1755849600|./Summer holiday/\n/81a4|18432|1764662400|./index.xlsx/\n/81a4|4812|1751356800|./notes.txt/\n",
		"snapdir":     "@@ok\n/41ed|0|1755849600|./Videos/\n/81a4|5242880|1754035200|./beach-01.jpg/\n/81a4|4928307|1754038800|./beach-02.jpg/\n/81a4|6101504|1754121600|./harbour.jpg/\n/81a4|5872025|1754208000|./lighthouse.jpg/\n/81a4|7340032|1754294400|./sunset.jpg/\n",
		"snapcheck":   "@@ok 0 2 0\n",
		"snaptar":     "@@ok\n" + demoTar(),
		"snaprestore": "restoring to /volume1/photo/Restored 2026-12-12\n2 files restored\n",
		"sharesnaps":  "@@snapshots\n" + `{"data":{"snapshots":[{"time":"GMT+01-2026.12.12-03.00.02","desc":"","lock":false,"schedule_snapshot":true},{"time":"GMT+01-2026.12.11-18.20.11","desc":"FerrumTix: before sorting","lock":false,"schedule_snapshot":false},{"time":"GMT+01-2026.12.11-03.00.02","desc":"","lock":false,"schedule_snapshot":true}],"total":3},"success":true}` + "\n@@replicas\n" + dsmPlans + "\n",
		"replicas":    dsmPlans + "\n",
		"webapiok":    `{"success":true}` + "\n",
	},
}

// nasContainers ist der Zustand der Container, wie ihn die Abfrage nennt.
const nasContainers = "ctok=1\nct=/home-assistant|running|0|0||unless-stopped|home|ghcr.io/home-assistant/home-assistant:2024.12\n" +
	"ct=/mosquitto|running|0|0|healthy|unless-stopped|home|eclipse-mosquitto:2\n" +
	"ct=/ferrumnix|running|0|0||unless-stopped|ferrumnix|ghcr.io/bitpainter75/ferrumnix:latest\n" +
	"ct=/old-test|exited|0|0||no||alpine:3.19\n"

// dsmShares, dsmProxy und dsmSnapshots sind Antworten von synowebapi.
const (
	dsmShares = `{"data":{"shares":[{"name":"docker","vol_path":"/volume1","desc":"","encryption":0,"enable_recycle_bin":false,"support_snapshot":true},{"name":"homes","vol_path":"/volume1","desc":"user home","encryption":0,"enable_recycle_bin":true,"support_snapshot":true},{"name":"photo","vol_path":"/volume1","desc":"Family photos","encryption":0,"enable_recycle_bin":true,"quota_value":2097152,"share_quota_used":1468006,"support_snapshot":true},{"name":"private","vol_path":"/volume1","desc":"","encryption":1,"enable_recycle_bin":false,"support_snapshot":true}],"total":4},"success":true}`
	dsmPlans  = `{"data":{"plans":[{"plan_id":"0c1f5a52-7d3e-4c55-9a51-0d6b1f0c1a01","role":1,"target_id":"docker","target_type":2,"additional":{"can_do":{"can_sync":true},"main_site_info":{"hostname":"diskstation","node_id":"diskstation","target_name":"docker"},"dr_site_info":{"hostname":"backup-nas","node_id":"backup-nas","target_name":"docker"},"op_info":{"op_progress":{"percentage":-1}},"sync_policy":{"enabled":true,"is_send_encrypted":true,"next_trigger_time":1797127200},"sync_report":{"recent_records":[{"begin_time":1797041100,"finish_time":1797041340,"is_done":true,"is_success":true,"sync_size_byte":734003200,"snapshot_version":""}],"syncing_record":null}}},{"plan_id":"0c1f5a52-7d3e-4c55-9a51-0d6b1f0c1a02","role":1,"target_id":"photo","target_type":2,"additional":{"can_do":{"can_sync":true},"main_site_info":{"hostname":"diskstation","node_id":"diskstation","target_name":"photo"},"dr_site_info":{"hostname":"backup-nas","node_id":"backup-nas","target_name":"photo"},"op_info":{"op_progress":{"percentage":-1}},"sync_policy":{"enabled":true,"is_send_encrypted":true,"next_trigger_time":1797127200},"sync_report":{"recent_records":[{"begin_time":1797040802,"finish_time":1797041042,"is_done":true,"is_success":true,"sync_size_byte":5261334937,"snapshot_version":"GMT+01-2026.12.12-03.00.02"}],"syncing_record":null}}},{"plan_id":"0c1f5a52-7d3e-4c55-9a51-0d6b1f0c1a03","role":2,"target_id":"office","target_type":2,"additional":{"can_do":{"can_sync":true},"main_site_info":{"hostname":"branch-nas","node_id":"branch-nas","target_name":"office"},"dr_site_info":{"hostname":"diskstation","node_id":"diskstation","target_name":"office"},"op_info":{"op_progress":{"percentage":-1}},"sync_policy":{"enabled":true,"is_send_encrypted":true,"next_trigger_time":1797127200},"sync_report":{"recent_records":[{"begin_time":1797037200,"finish_time":1797037440,"is_done":true,"is_success":true,"sync_size_byte":48234496,"snapshot_version":""}],"syncing_record":null}}}]},"success":true}`
	dsmProxy  = `{"data":{"entries":[{"UUID":"5f1c0a52-7d3e-4c55-9a51-0d6b1f0c1a01","description":"Cloud","frontend":{"acl":null,"fqdn":"cloud.example.org","port":443,"protocol":1,"https":{"hsts":true}},"backend":{"fqdn":"localhost","port":8080,"protocol":0},"customize_headers":[{"name":"Upgrade","value":"$http_upgrade"},{"name":"Connection","value":"$connection_upgrade"}],"proxy_connect_timeout":60,"proxy_read_timeout":600,"proxy_send_timeout":600,"proxy_http_version":1,"proxy_intercept_errors":false},{"UUID":"5f1c0a52-7d3e-4c55-9a51-0d6b1f0c1a02","description":"Home","frontend":{"acl":"a1","fqdn":"home.example.org","port":443,"protocol":1,"https":{"hsts":false}},"backend":{"fqdn":"192.168.1.10","port":8123,"protocol":0},"customize_headers":[],"proxy_connect_timeout":60,"proxy_read_timeout":60,"proxy_send_timeout":60,"proxy_http_version":1,"proxy_intercept_errors":false}]},"success":true}`
)

// nasParts und pveParts sind die erfundenen Einzelheiten zweier Server.
var nasParts = map[string]string{
	"health": "@@smart nvme0n1\nModel Number: Samsung SSD 970 EVO Plus 250GB\nSerial Number: S4EUNX0M123456\nSMART overall-health self-assessment test result: PASSED\nCritical Warning: 0x00\nTemperature: 38 Celsius\nPercentage Used: 4%\nPower On Hours: 21,904\nMedia and Data Integrity Errors: 0\n" +
		"@@smart sda\nDevice Model: WDC WD40EFRX-68N\nSerial Number: WD-WCC7K1234567\nSMART overall-health self-assessment test result: PASSED\n  9 Power_On_Hours 0x0032 048 048 000 Old_age Always - 38311\n194 Temperature_Celsius 0x0022 114 101 000 Old_age Always - 34\n" +
		"@@smart sdb\nDevice Model: WDC WD40EFRX-68N\nSerial Number: WD-WCC7K7654321\nSMART overall-health self-assessment test result: PASSED\n  5 Reallocated_Sector_Ct 0x0033 200 200 140 Pre-fail Always - 0\n  9 Power_On_Hours 0x0032 048 048 000 Old_age Always - 38309\n194 Temperature_Celsius 0x0022 114 101 000 Old_age Always - 35\n197 Current_Pending_Sector 0x0032 200 200 000 Old_age Always - 8\n",
	"hardware": "@@dmi\nsys_vendor=ASRockRack\nproduct_name=X570D4U\nboard_vendor=ASRockRack\nboard_name=X570D4U\nbios_vendor=American Megatrends Inc.\nbios_version=P1.40\nbios_date=05/19/2023\nvirt=none\n" +
		"@@cpu\nModel name: AMD Ryzen 5 PRO 4650G\nCPU(s): 12\nSocket(s): 1\nCore(s) per socket: 6\nCPU max MHz: 4308.0000\n@@mem\n16624107520\n" +
		"@@disks\nNAME=\"nvme0n1\" SIZE=\"250059350016\" ROTA=\"0\" TYPE=\"disk\" TRAN=\"nvme\" MODEL=\"Samsung SSD 970 EVO Plus 250GB\"\nNAME=\"sda\" SIZE=\"4000787030016\" ROTA=\"1\" TYPE=\"disk\" TRAN=\"sata\" MODEL=\"WDC WD40EFRX-68N\"\nNAME=\"sdb\" SIZE=\"4000787030016\" ROTA=\"1\" TYPE=\"disk\" TRAN=\"sata\" MODEL=\"WDC WD40EFRX-68N\"\n" +
		"@@pci\n01:00.0 Non-Volatile memory controller: Samsung Electronics NVMe SSD Controller SM981\n03:00.0 Ethernet controller: Intel Corporation I210 Gigabit Network Connection\n" +
		"@@net\neno1|inet|192.168.1.10/24\n@@mac\neno1|02:00:00:00:00:10|1000|up|1\neno2|02:00:00:00:00:11||down|1\n@@temp\nk10temp|Tctl|41250\nnvme|Composite|38850\n",
	"processes": "@@hz\n100\n@@stat1\n1000.0 1\n812 (mariadbd) S 1 1 1 0 -1 4 0 0 0 0 100 0 0 0\n913 (python3) S 1 1 1 0 -1 4 0 0 0 0 100 0 0 0\n655 (dockerd) S 1 1 1 0 -1 4 0 0 0 0 100 0 0 0\n1 (systemd) S 1 1 1 0 -1 4 0 0 0 0 100 0 0 0\n" +
		"@@stat2\n1001.0 1\n812 (mariadbd) S 1 1 1 0 -1 4 0 0 0 0 107 0 0 0\n913 (python3) S 1 1 1 0 -1 4 0 0 0 0 138 0 0 0\n655 (dockerd) S 1 1 1 0 -1 4 0 0 0 0 102 0 0 0\n1 (systemd) S 1 1 1 0 -1 4 0 0 0 0 100 0 0 0\n" +
		"@@ps\n913 media 734003 93210 /usr/bin/python3 /opt/media/server.py --library /srv/data\n812 mysql 512400 1043100 /usr/sbin/mariadbd\n655 root 98400 1043150 /usr/bin/dockerd -H fd:// --containerd=/run/containerd/containerd.sock\n1 root 13200 1043200 /usr/lib/systemd/systemd --system\n",
	"services": "@@versions\nDocker|active|Docker version 27.3.1, build ce12230\nDocker Compose||Docker Compose version v2.29.7\nnginx|active|nginx version: nginx/1.24.0 (Ubuntu)\nPHP||PHP 8.3.6 (cli)\nPHP-FPM|active|PHP 8.3.6 (fpm-fcgi)\nMariaDB|active|mariadbd  Ver 10.11.8-MariaDB-0ubuntu0.24.04.1\nRedis|inactive|Redis server v=7.0.15\nPython||Python 3.12.3\nOpenSSH|active|OpenSSH_9.6p1 Ubuntu-3ubuntu13.5\nSamba|active|Version 4.19.5-Ubuntu\n" +
		"@@units\nsmartd.service|failed|Self Monitoring and Reporting Technology (SMART) Daemon\ncron.service|running|Regular background program processing daemon\ndocker.service|running|Docker Application Container Engine\nmariadb.service|running|MariaDB 10.11.8 database server\nnginx.service|running|A high performance web server and a reverse proxy server\nphp8.3-fpm.service|running|The PHP 8.3 FastCGI Process Manager\nsmbd.service|running|Samba SMB Daemon\nssh.service|running|OpenBSD Secure Shell server\n",
	"docker": "@@version\n27.3.1\n@@ps\n" +
		`{"ID":"0123456789ab","Names":"home-assistant","Image":"ghcr.io/home-assistant/home-assistant:2024.12","State":"running","Status":"Up 12 days","Ports":"","Labels":"com.docker.compose.project=home"}` + "\n" +
		`{"ID":"1123456789ab","Names":"mosquitto","Image":"eclipse-mosquitto:2","State":"running","Status":"Up 12 days (healthy)","Ports":"0.0.0.0:1883->1883/tcp","Labels":"com.docker.compose.project=home"}` + "\n" +
		`{"ID":"2123456789ab","Names":"ferrumnix","Image":"ghcr.io/bitpainter75/ferrumnix:latest","State":"running","Status":"Up 3 days","Ports":"0.0.0.0:8080->8080/tcp","Labels":"com.docker.compose.project=ferrumnix"}` + "\n" +
		`{"ID":"3123456789ab","Names":"old-test","Image":"alpine:3.19","State":"exited","Status":"Exited (0) 5 weeks ago","Ports":"","Labels":""}` + "\n" +
		"@@projects\n" + `[{"Name":"ferrumnix","Status":"running(1)","ConfigFiles":"/srv/docker/ferrumnix/docker-compose.yml"},{"Name":"home","Status":"running(2)","ConfigFiles":"/srv/docker/home/docker-compose.yml"}]` + "\n@@df\nImages|9|1.84GB (32%)\n",
	"unit": "@@status\n× smartd.service - Self Monitoring and Reporting Technology (SMART) Daemon\n     Loaded: loaded (/usr/lib/systemd/system/smartd.service; enabled; preset: enabled)\n     Active: failed (Result: exit-code) since Sat 2026-12-12 06:12:09 CET; 3h 4min ago\n   Main PID: 1284 (code=exited, status=17)\n        CPU: 41ms\n" +
		"@@log\n2026-12-12T06:12:08+01:00 nas systemd[1]: Starting smartd.service - Self Monitoring and Reporting Technology (SMART) Daemon...\n2026-12-12T06:12:08+01:00 nas smartd[1284]: Opened configuration file /etc/smartd.conf\n2026-12-12T06:12:09+01:00 nas smartd[1284]: Device: /dev/sdc, No such device, open() failed\n2026-12-12T06:12:09+01:00 nas smartd[1284]: Unable to register device /dev/sdc (no Directive -d removable). Exiting.\n2026-12-12T06:12:09+01:00 nas systemd[1]: smartd.service: Main process exited, code=exited, status=17/n/a\n2026-12-12T06:12:09+01:00 nas systemd[1]: smartd.service: Failed with result 'exit-code'.\n",
	"stats": `{"Name":"home-assistant","CPUPerc":"3.42%","MemUsage":"612.4MiB / 15.48GiB","NetIO":"1.2GB / 480MB","PIDs":"68"}` + "\n" +
		`{"Name":"mosquitto","CPUPerc":"0.05%","MemUsage":"6.1MiB / 15.48GiB","NetIO":"84MB / 91MB","PIDs":"1"}` + "\n" +
		`{"Name":"ferrumnix","CPUPerc":"1.18%","MemUsage":"284.7MiB / 15.48GiB","NetIO":"12.4GB / 33.1GB","PIDs":"22"}` + "\n",
	"volumes":    "@@volumes\nmosquitto_data|local\nold-blog_db|local\n@@used\nmosquitto_data|/mosquitto\n@@sizes\n" + `[{"Name":"mosquitto_data","Size":"14.2MB"},{"Name":"old-blog_db","Size":"318.6MB"}]` + "\n",
	"info":       `[{"Created":"2026-11-30T09:12:44Z","Image":"sha256:9b1c22d0e4f5a6b7c8d9","RestartCount":0,"State":{"ExitCode":0,"StartedAt":"2026-11-30T09:12:45Z","FinishedAt":"0001-01-01T00:00:00Z","Health":{"Status":"healthy","Log":[{"Output":"$SYS/broker/uptime 1043100 seconds"}]}},"Config":{"Image":"eclipse-mosquitto:2","User":"1883"},"HostConfig":{"RestartPolicy":{"Name":"unless-stopped"},"Memory":134217728},"Mounts":[{"Type":"bind","Source":"/srv/docker/home/mosquitto","Destination":"/mosquitto","RW":true},{"Type":"volume","Name":"mosquitto_data","Source":"/var/lib/docker/volumes/mosquitto_data/_data","Destination":"/mosquitto/data","RW":true},{"Type":"bind","Source":"/etc/localtime","Destination":"/etc/localtime","RW":false}],"NetworkSettings":{"Networks":{"home_default":{"IPAddress":"172.19.0.3"}}}}]` + "\n",
	"create":     "@@created\n",
	"compose-up": " Network books_default  Creating\n Network books_default  Created\n Container books  Creating\n Container books  Created\n Container books  Starting\n Container books  Started\n",
	"projects":   `[{"Name":"ferrumnix","Status":"running(1)","ConfigFiles":"/srv/docker/ferrumnix/docker-compose.yml"},{"Name":"home","Status":"running(2)","ConfigFiles":"/srv/docker/home/docker-compose.yml"}]` + "\n",
	"compose":    "ok\nservices:\n  home-assistant:\n    image: ghcr.io/home-assistant/home-assistant:2024.12\n    container_name: home-assistant\n    restart: unless-stopped\n    network_mode: host\n    volumes:\n      - ./config:/config\n\n  mosquitto:\n    image: eclipse-mosquitto:2\n    container_name: mosquitto\n    restart: unless-stopped\n    ports:\n      - \"1883:1883\"\n    volumes:\n      - ./mosquitto:/mosquitto\n",
	"env":        "none\n",
	"save":       "saved\n",
	"logs":       "2026-12-12T08:00:01Z starting up\n2026-12-12T08:00:02Z configuration loaded\n2026-12-12T08:00:03Z ready\n",
}

const pveGuests = `[{"type":"qemu","vmid":100,"name":"diskstation","node":"pve1","status":"running","cpu":0.062,"maxcpu":4,"mem":5368709120,"maxmem":8589934592,"maxdisk":34359738368,"uptime":2683000},{"type":"lxc","vmid":101,"name":"dns","node":"pve1","status":"running","cpu":0.004,"maxcpu":1,"mem":92274688,"maxmem":536870912,"uptime":2683000},{"type":"lxc","vmid":102,"name":"media","node":"pve1","status":"running","cpu":0.21,"maxcpu":6,"mem":2147483648,"maxmem":4294967296,"uptime":190800},{"type":"qemu","vmid":103,"name":"webserver","node":"pve1","status":"running","cpu":0.031,"maxcpu":2,"mem":1901994240,"maxmem":4294967296,"uptime":488102},{"type":"qemu","vmid":110,"name":"testing","node":"pve1","status":"stopped","maxcpu":2,"maxmem":4294967296},{"type":"qemu","vmid":9000,"name":"ubuntu-template","node":"pve1","status":"stopped","maxcpu":2,"maxmem":2147483648,"template":1}]` + "\n"

var pveParts = map[string]string{
	"guests": pveGuests,
	"proxmox": "@@node\npve1\n@@version\n8.3.2\n@@guests\n" + pveGuests +
		"@@storage\n" + `[{"storage":"local","type":"dir","content":"iso,vztmpl,backup","used":33285996544,"total":100861726720,"active":1},{"storage":"local-zfs","type":"zfspool","content":"images,rootdir","used":892864825344,"total":1992864825344,"active":1},{"storage":"nas","type":"nfs","content":"backup","used":5497558138880,"total":8001563222016,"active":1}]` +
		"\n@@tasks\n" + `[{"starttime":1796958000,"endtime":1796958840,"status":"OK","id":"100","user":"root@pam"},{"starttime":1796957400,"endtime":1796957610,"status":"OK","id":"102","user":"root@pam"}]` + "\n",
	"nextid": "\"111\"\n",
	"config": "@@config\n" + `{"name":"webserver","cores":2,"sockets":1,"memory":"4096","balloon":2048,"onboot":1,"startup":"order=3,up=30","digest":"4f2b1c0d9e8a7766554433221100ffeeddccbbaa"}` +
		"\n@@pending\n" + `[{"key":"memory","value":"4096"}]` + "\n",
	"clone":     "create full clone of drive scsi0 (local-zfs:vm-103-disk-0)\ntransferred 0.0 B of 32.0 GiB (0.00%)\ntransferred 16.0 GiB of 32.0 GiB (50.00%)\ntransferred 32.0 GiB of 32.0 GiB (100.00%)\nupdate VM 111: -onboot 0\n",
	"snapshots": `[{"name":"before_update","snaptime":1796853600,"description":"FerrumNix"},{"name":"current","description":"You are here!"}]` + "\n",
}

// partOf erkennt an der Marke oder am Befehl, welche Antwort gemeint ist.
func partOf(cmd, stdin string) string {
	if m, ok := strings.CutPrefix(stdin, "# ferrumtix:"); ok {
		m, _, _ = strings.Cut(m, "\n")
		return m
	}
	switch {
	case strings.Contains(cmd, "synopkg checkupdateall"):
		return "dsmroot"
	case strings.Contains(cmd, "/cluster/nextid"):
		return "nextid"
	case strings.Contains(cmd, "@@pending"):
		return "config"
	case strings.Contains(cmd, " clone "):
		return "clone"
	case strings.Contains(cmd, "/snapshot --output"):
		return "snapshots"
	case strings.Contains(cmd, "@@tasks"):
		return "proxmox"
	case strings.Contains(cmd, "pvesh get /cluster"):
		return "guests"
	case strings.Contains(cmd, "smartctl"):
		return "health"
	case strings.Contains(cmd, "ferrumtix:images"):
		return "images"
	case strings.Contains(cmd, "systemctl status"):
		return "unit"
	case strings.Contains(cmd, "ferrumtix:stats"):
		return "stats"
	case strings.Contains(cmd, "ferrumtix:volumes"):
		return "volumes"
	case strings.Contains(cmd, "docker container inspect"):
		return "info"
	case strings.Contains(cmd, "@sharesnap"):
		// Ein Snapshot: Wiederherstellen, ein Ordner darin oder seine Wurzel.
		switch {
		case strings.Contains(cmd, "restoring to"):
			return "snaprestore"
		case strings.Contains(cmd, "exec tar "):
			return "snaptar"
		case strings.Contains(cmd, "@@ok $d $f $l"):
			return "snapcheck"
		case strings.Contains(strings.ReplaceAll(cmd, `'\''`, "'"), "enter ''"):
			return "snaproot"
		}
		return "snapdir"
	case strings.Contains(cmd, "Share.Snapshot method=list"):
		return "sharesnaps"
	case strings.Contains(cmd, "SYNO.DR.Plan method=list"):
		return "replicas"
	case strings.Contains(cmd, "ReverseProxy method=list"):
		return "proxylist"
	case strings.Contains(cmd, "synowebapi"):
		return "webapiok"
	case strings.Contains(cmd, "@@created"):
		return "create"
	case strings.Contains(cmd, " up -d"):
		return "compose-up"
	case strings.Contains(cmd, "@@ferrumtix-content"):
		return "save"
	case strings.Contains(cmd, "echo denied"):
		if strings.Contains(cmd, ".env") {
			return "env"
		}
		return "compose"
	case strings.Contains(cmd, "compose ls") && !strings.Contains(cmd, "docker ps"):
		return "projects"
	case strings.Contains(cmd, "docker logs"):
		return "logs"
	case strings.Contains(cmd, "docker ps"):
		return "docker"
	}
	return ""
}

// demoTar ist der Inhalt jedes Downloads aus einem Snapshot.
func demoTar() string {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for name, text := range map[string]string{"notes.txt": "Demo\n", "Summer holiday/beach-01.jpg": "Demo\n"} {
		w.WriteHeader(&tar.Header{Name: "./" + name, Mode: 0o644, Size: int64(len(text)), ModTime: time.Unix(1754035200, 0)})
		w.Write([]byte(text))
	}
	w.Close()
	return b.String()
}

func main() {
	personas = append(personas, diskstation)
	keysPath := flag.String("keys", "", "authorized_keys file")
	portsPath := flag.String("ports", "", "file to write \"name port\" lines to")
	listen := flag.String("listen", "127.0.0.1", "address to listen on")
	history := flag.String("history", "", "directory to write invented measurements to")
	flag.Parse()
	if *keysPath == "" || *portsPath == "" {
		log.Fatal("usage: demosshd -keys <authorized_keys> -ports <file>")
	}
	if *history != "" {
		if err := writeHistory(*history); err != nil {
			log.Fatal(err)
		}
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
		switch r.Type {
		case "pty-req", "window-change":
			r.Reply(true, nil)
			continue
		case "shell":
			r.Reply(true, nil)
			go ssh.DiscardRequests(reqs)
			shell(ch, "root@"+p.name, "~")
			return
		}
		if r.Type != "exec" || len(r.Payload) < 4 {
			r.Reply(false, nil)
			continue
		}
		n := binary.BigEndian.Uint32(r.Payload[:4])
		cmd := string(r.Payload[4 : 4+n])
		r.Reply(true, nil)
		if strings.Contains(cmd, "docker exec -it") || strings.Contains(cmd, "pct enter") {
			go ssh.DiscardRequests(reqs)
			name := "0123456789ab"
			if strings.Contains(cmd, "pct enter 101") {
				name = "dns"
			}
			shell(ch, "root@"+name, "/")
			return
		}
		out := ""
		switch {
		case cmd == "sh -s":
			in, _ := io.ReadAll(ch)
			if part := partOf(cmd, string(in)); part == "status" || part == "updates" {
				out = p.probe + counters()
			} else {
				out = p.parts[part]
			}
		case partOf(cmd, "") != "":
			out = p.parts[partOf(cmd, "")]
		case strings.Contains(cmd, "reboot") || strings.Contains(cmd, "shutdown") || strings.Contains(cmd, "poweroff"):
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
