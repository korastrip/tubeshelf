package main

import (
	"bytes"
	"encoding/binary"
	"time"
)

// The Mac puts its sound output to sleep a few seconds after a video is
// paused, and waking it breaks up the sound, with Bluetooth headphones most.
// The player plays silence along with the video, and a while after a pause.

// lingering tells whether the sound output is to stay on.
type lingering struct{ last time.Time }

func (l *lingering) on(playing bool, now time.Time) bool {
	if playing {
		l.last = now
	}
	return !l.last.IsZero() && now.Sub(l.last) < soundLinger
}

// silence is a second of it, as a WAV file: 48 kHz, 16 bits, stereo.
func silence() []byte {
	const rate, frame = 48000, 4
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+rate*frame))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Size              uint32
		Format, Channels  uint16
		Rate, ByteRate    uint32
		BlockAlign, Depth uint16
	}{16, 1, 2, rate, rate * frame, frame, 16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(rate*frame))
	b.Write(make([]byte, rate*frame))
	return b.Bytes()
}
