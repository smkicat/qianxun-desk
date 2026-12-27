//go:build windows || (darwin && !ios)

package main

import (
	"context"
	"embed"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"math"
	"time"
)

var vault = mygo.Secrets.Service("com.qianxunjuhe.desk")

//go:embed sounds/*.wav
var voices embed.FS
var lastSound time.Time

func loadToken(_ context.Context) (string, error) {
	b, err := vault.Get("session")
	return string(b), err
}
func saveToken(_ context.Context, v string) error { return vault.Set("session", []byte(v)) }
func clearToken(_ context.Context) error          { return vault.Delete("session") }
func (d *desk) play(kind string) {
	lastSound = time.Now()
	freq := 740.0
	if kind == "message" {
		freq = 540
	}
	if kind == "timeout" || kind == "supervisor" {
		kind = "timeout"
		freq = 920
	}
	var sound *audio.Sound
	if d.prefs.Voice {
		b, err := voices.ReadFile("sounds/" + kind + ".wav")
		if err == nil {
			sound, _ = audio.DecodeSound(b)
		}
	}
	if sound == nil {
		const rate = 24000
		data := make([]float32, rate/2)
		for i := range data {
			t := float64(i) / rate
			if t > .16 {
				t -= .16
				data[i] = float32(math.Sin(2*math.Pi*freq*1.25*t) * math.Exp(-10*t) * .38)
			} else {
				data[i] = float32(math.Sin(2*math.Pi*freq*t) * math.Exp(-18*t) * .38)
			}
		}
		sound = audio.NewSound(rate, 1, data)
	}
	sound.NewPlayer().SetVolume(float64(d.prefs.Volume) / 100).Play()
}
func (d *desk) preview() { d.play("new") }
