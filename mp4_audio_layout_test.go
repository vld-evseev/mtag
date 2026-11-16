package mtag

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestMP4AudioLayout(t *testing.T) {
	box := func(kind string, body []byte) []byte {
		data := make([]byte, 8, 8+len(body))
		binary.BigEndian.PutUint32(data, uint32(8+len(body)))
		copy(data[4:], kind)
		return append(data, body...)
	}
	track := func(entries ...string) []byte {
		handler := make([]byte, 24)
		copy(handler[8:], "soun")
		stsd := make([]byte, 8)
		binary.BigEndian.PutUint32(stsd[4:], uint32(len(entries)))
		for _, entry := range entries {
			stsd = append(stsd, box(entry, make([]byte, 28))...)
		}
		table := box("minf", box("stbl", box("stsd", stsd)))
		return box("trak", box("mdia", append(box("hdlr", handler), table...)))
	}
	for _, tc := range []struct {
		name, codec string
		tracks      []byte
		layout      MP4AudioLayout
	}{
		{"AAC", "aac", track("mp4a"), MP4AudioSingleEntry},
		{"ALAC", "alac", track("alac"), MP4AudioSingleEntry},
		{"protected entry", "enca", track("enca"), MP4AudioProtected},
		{"secondary protected entry", "aac", track("mp4a", "drms"), MP4AudioProtected},
		{"multiple audio tracks", "aac", append(track("mp4a"), track("alac")...), MP4AudioAmbiguous},
		{"unknown entry", "????", track("????"), MP4AudioUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := box("moov", tc.tracks)
			f := &File{}
			f.attachReadOnlySource(bytes.NewReader(data), int64(len(data)))
			got := f.readMP4Audio()
			if got.Codec != tc.codec || got.MP4Layout != tc.layout {
				t.Fatalf("codec/layout = %q/%v, want %q/%v", got.Codec, got.MP4Layout, tc.codec, tc.layout)
			}
		})
	}
}
