package main

import (
	"encoding/binary"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"
)

// shellOutput sind die Befehle, die die vorgespielte Shell kennt.
var shellOutput = map[string]string{
	"uptime":                    " 10:24:07 up 12 days,  1:46,  1 user,  load average: 0.42, 0.38, 0.31",
	"df -h /":                   "Filesystem      Size  Used Avail Use% Mounted on\n/dev/nvme0n1p2  234G   88G  146G  38% /",
	"free -h":                   "               total        used        free      shared  buff/cache   available\nMem:            15Gi       6.3Gi       1.1Gi       212Mi       8.1Gi       9.1Gi\nSwap:          4.0Gi          0B       4.0Gi",
	"systemctl is-active nginx": "\x1b[32mactive\x1b[0m",
}

// shell spielt eine Shell vor: sie wiederholt, was getippt wird, und antwortet mit festen Ausgaben.
func shell(ch ssh.Channel, who, dir string) {
	prompt := "\x1b[1;32m" + who + "\x1b[0m:\x1b[1;34m" + dir + "\x1b[0m# "
	io.WriteString(ch, prompt)
	var line []rune
	end := func() {
		io.WriteString(ch, "logout\r\n")
		status := make([]byte, 4)
		binary.BigEndian.PutUint32(status, 0)
		ch.SendRequest("exit-status", false, status)
	}
	buf := make([]byte, 4096)
	for {
		n, err := ch.Read(buf)
		if err != nil {
			return
		}
		for _, r := range string(buf[:n]) {
			switch {
			case r == '\r':
				cmd := strings.TrimSpace(string(line))
				line = nil
				io.WriteString(ch, "\r\n")
				if cmd == "exit" {
					end()
					return
				}
				if cmd == "ask" {
					// Wie viele Programme: nach der Schreibmarke fragen und die Antwort selbst lesen.
					io.WriteString(ch, "asking\x1b[6n\r\n")
					ch.Read(buf)
				} else if out, ok := shellOutput[cmd]; ok {
					io.WriteString(ch, strings.ReplaceAll(out, "\n", "\r\n")+"\r\n")
				} else if cmd != "" {
					io.WriteString(ch, "demo: "+cmd+": not available here\r\n")
				}
				io.WriteString(ch, prompt)
			case r == 4 && len(line) == 0:
				end()
				return
			case r == 3:
				line = nil
				io.WriteString(ch, "^C\r\n"+prompt)
			case r == 127:
				if len(line) > 0 {
					line = line[:len(line)-1]
					io.WriteString(ch, "\b \b")
				}
			case r >= 32:
				line = append(line, r)
				io.WriteString(ch, string(r))
			}
		}
	}
}
