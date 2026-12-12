package main

import (
	"encoding/gob"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

// counters sind Zählerstände, die mit der Zeit wachsen: rund 18 Prozent Auslastung, 2 MB/s.
func counters() string {
	t := float64(time.Now().UnixMilli()) / 1000
	return fmt.Sprintf("cpustat=%.0f|%.0f\nnet=eno1|%.0f|%.0f\n", t*400, t*328, t*2.1e6, t*640e3)
}

// Aufbau der Dateien wie in plugins/linux/history.go (gob vergleicht nur die Feldnamen).
type column struct {
	Avg []float32
	N   []uint16
}

type level struct {
	Times []int64
	Cols  map[string]*column
}

type file struct{ Levels []level }

// writeHistory erfindet die Messwerte eines Jahres für zwei Server.
func writeHistory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for i, name := range []string{"nas", "pve1"} {
		f := file{}
		for _, spec := range []struct{ step, keep int64 }{{60, 1500}, {900, 3000}, {21600, 1500}} {
			l := level{Cols: map[string]*column{}}
			now := time.Now().Unix() / spec.step * spec.step
			for t := now - spec.step*(spec.keep-1); t <= now; t += spec.step {
				l.Times = append(l.Times, t)
				for k, v := range invented(float64(t), float64(time.Now().Unix()), float64(i)) {
					c := l.Cols[k]
					if c == nil {
						c = &column{}
						l.Cols[k] = c
					}
					c.Avg, c.N = append(c.Avg, float32(v)), append(c.N, 1)
				}
			}
			f.Levels = append(f.Levels, l)
		}
		w, err := os.Create(filepath.Join(dir, name+".gob"))
		if err != nil {
			return err
		}
		err = gob.NewEncoder(w).Encode(f)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// invented: Tagesgang mit nächtlicher Sicherung, langsam voller werdende Platte.
func invented(t, now, seed float64) map[string]float64 {
	day := math.Mod(t/3600+1, 24)
	wave := (1 + math.Sin((day-9)/24*2*math.Pi)) / 2
	noise := func(f float64) float64 { return (math.Sin(t/f+seed) + math.Sin(t/(f*0.37)+2*seed)) / 2 }
	backup := math.Exp(-math.Pow((day-3)/0.7, 2))
	age := (now - t) / 86400
	return map[string]float64{
		"cpu":            math.Max(1, 8+18*wave+6*noise(700)+45*backup),
		"mem":            36 + 5*wave + 2*noise(5000) + seed*12,
		"load":           math.Max(0.02, 0.2+0.5*wave+0.2*noise(900)+2.4*backup),
		"rx":             math.Max(2e4, 1.5e6*wave+6e5*noise(1100)+4e5),
		"tx":             math.Max(1e4, 6e5*wave+2e5*noise(800)+2.1e7*backup),
		"disk:/":         37 + 1.2*noise(90000),
		"disk:/srv/data": math.Max(20, 92-age*0.11+0.4*noise(70000)),
	}
}
