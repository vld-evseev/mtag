package id3v2

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type pictureGuard struct {
	io.ReaderAt
	start, end int64
	t          *testing.T
}

func (r pictureGuard) ReadAt(p []byte, offset int64) (int, error) {
	if offset < r.end && offset+int64(len(p)) > r.start {
		r.t.Errorf("read [%d,%d) overlaps picture payload [%d,%d)", offset, offset+int64(len(p)), r.start, r.end)
		return 0, errors.New("picture payload read")
	}
	return r.ReaderAt.ReadAt(p, offset)
}

func TestReadBoundedPictureSummariesSkipsPayload(t *testing.T) {
	for _, version := range []byte{3, 4} {
		tag := NewTag(version)
		data := bytes.Repeat([]byte{0xff, 0x11, 0x42}, 32768)
		tag.Frames = []Frame{
			&PictureFrame{MIME: "image/png", Description: "Обложка", PictureType: 3, Data: data},
			&TextFrame{FrameID: FrameTitle, Values: []string{"После обложки"}},
			&PictureFrame{MIME: "image/jpeg", Description: "Back", PictureType: 4, Data: []byte{1, 2, 3}},
		}
		raw, err := tag.Encode(5)
		if err != nil {
			t.Fatal(err)
		}
		start := bytes.Index(raw, data)
		if start < 0 {
			t.Fatal("fixture did not preserve the picture payload")
		}
		r := pictureGuard{ReaderAt: bytes.NewReader(raw), start: int64(start), end: int64(start + len(data)), t: t}
		got, err := ReadBoundedPictureSummaries(r, 0, int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		pictures := got.FindAll(FramePicture)
		if len(pictures) != 2 || got.Text(FrameTitle) != "После обложки" {
			t.Fatalf("unexpected frames: %+v", got.Frames)
		}
		front := pictures[0].(*PictureFrame)
		back := pictures[1].(*PictureFrame)
		if front.Description != "Обложка" || front.MIME != "image/png" || front.PictureType != 3 ||
			front.PayloadSize() != len(data) || len(front.Data) != 0 || back.PayloadSize() != 3 || len(back.Data) != 0 {
			t.Fatalf("unexpected picture summaries: %+v, %+v", front, back)
		}
	}
}

func TestReadBoundedPictureSummariesFallsBackForUnsupportedFrame(t *testing.T) {
	tag := NewTag(3)
	payload := []byte{1, 2, 3, 4}
	tag.Frames = []Frame{&PictureFrame{MIME: "image/png", Data: payload}}
	raw, err := tag.Encode(0)
	if err != nil {
		t.Fatal(err)
	}
	raw[HeaderSize+8] = 0x20 // Read-only status flag requires full parsing.
	got, err := ReadBoundedPictureSummaries(bytes.NewReader(raw), 0, int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	picture, ok := got.Find(FramePicture).(*PictureFrame)
	if !ok || !bytes.Equal(picture.Data, payload) {
		t.Fatalf("full reader did not preserve picture: %+v", picture)
	}
}
