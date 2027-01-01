// 录音容器识别。Audio container detection.

package photo

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/StarTraceDev/HomeMemo/internal/video"
)

// 只读有界文件头，不在主进程解码外部音频。播放能力取决于系统解码器。
func recordingFormat(f *os.File, path string) (string, error) {
	var h [32]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return "", ErrInvalid
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		if string(h[:4]) == "RIFF" && string(h[8:12]) == "WAVE" {
			return "wav", nil
		}
	case ".mp3":
		var offset int64
		if string(h[:3]) == "ID3" {
			for _, b := range h[6:10] {
				if b > 127 {
					return "", ErrInvalid
				}
				offset = offset*128 + int64(b)
			}
			if _, err := f.ReadAt(h[:4], 10+offset); err != nil {
				return "", ErrInvalid
			}
		}
		if h[0] == 255 && h[1]&0xe6 == 0xe2 && h[1]&0x18 != 8 && h[2]&0xf0 != 0xf0 && h[2]&12 != 12 {
			return "mp3", nil
		}
	case ".m4a":
		if string(h[4:8]) == "ftyp" && binary.BigEndian.Uint32(h[:4]) >= 16 {
			switch string(h[8:12]) {
			case "M4A ", "isom", "mp42", "mp41":
				return "m4a", nil
			}
		}
	}
	return "", ErrInvalid
}

// OpenOriginal 只打开数据库指定的原件，校验长度与摘要后交给授权调用方。
func OpenOriginal(ctx context.Context, folder, digest string, size int64) (*os.File, error) {
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != 32 || size < 1 || size > video.MaxBytes {
		return nil, ErrInvalid
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	originals, err := directory(root, "originals")
	if err != nil {
		return nil, err
	}
	defer originals.Close()
	s := Staged{root: originals, Digest: digest, Record: Record{Size: size}}
	return s.openVerified(ctx, digest)
}
