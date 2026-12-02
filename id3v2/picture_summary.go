package id3v2

import "io"

// A nil result delegates unsupported or malformed tags to the regular parser.
func readPictureSummaryTag(body *io.SectionReader, hdr Header, total int64) *Tag {
	tag := &Tag{Version: hdr.Major, Revision: hdr.Revision, OriginalSize: total}
	var header [10]byte
	for frames, remaining := 0, body.Size(); remaining > 0; frames++ {
		if frames == 4096 {
			return nil
		}
		n := min(remaining, int64(len(header)))
		if _, err := io.ReadFull(body, header[:n]); err != nil {
			return nil
		}
		if header[0] == 0 {
			tag.Padding = clampPadding(int(remaining))
			break
		}
		if n < int64(len(header)) {
			return nil
		}
		size := DecodeUint32BE(header[4:8])
		if hdr.Major == 4 {
			for _, b := range header[4:8] {
				if b >= 128 {
					return nil
				}
			}
			size = DecodeSynchsafe(header[4:8])
		}
		if int64(size) > remaining-n {
			return nil
		}
		var frame Frame
		switch string(header[:4]) {
		case "APIC":
			if header[8] != 0 || header[9] != 0 {
				return nil
			}
			picture := readPictureSummary(body, int(size))
			if picture == nil {
				return nil
			}
			frame = picture
		case "PIC ", "PIC\x00":
			return nil
		default:
			data := make([]byte, len(header)+int(size))
			copy(data, header[:])
			if _, err := io.ReadFull(body, data[len(header):]); err != nil {
				return nil
			}
			var err error
			frame, _, err = readOneFrame(hdr.Major, data)
			if err != nil {
				return nil
			}
		}
		if frame != nil {
			tag.Frames = append(tag.Frames, frame)
		}
		remaining -= n + int64(size)
	}
	tag.resolveEncryptedFrameRegistrations()
	return tag
}

func readPictureSummary(body *io.SectionReader, size int) *PictureFrame {
	// A bounded prefix preserves the encoding, MIME type and description.
	// Read just through the terminators so image bytes never enter this buffer.
	var prefix [512]byte
	n := 0
	read := func(width int) bool {
		if n+width > min(size, len(prefix)) {
			return false
		}
		if _, err := io.ReadFull(body, prefix[n:n+width]); err != nil {
			return false
		}
		n += width
		return true
	}
	if !read(1) || !Encoding(prefix[0]).Valid() {
		return nil
	}
	for {
		if !read(1) {
			return nil
		}
		if prefix[n-1] == 0 {
			break
		}
	}
	if !read(1) {
		return nil
	}
	width := 1
	if prefix[0] == 1 || prefix[0] == 2 {
		width = 2
	}
	for {
		if !read(width) {
			return nil
		}
		if prefix[n-1] == 0 && (width == 1 || prefix[n-2] == 0) {
			break
		}
	}
	parsed, err := parsePicture(prefix[:n], FrameFlags{})
	if err != nil {
		return nil
	}
	picture := parsed.(*PictureFrame)
	picture.summarySize = size - n
	if _, err := body.Seek(int64(picture.summarySize), io.SeekCurrent); err != nil {
		return nil
	}
	return picture
}
