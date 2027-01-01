// 媒体格式与尺寸探测。Media format and dimension checks.

package video

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"time"
)

// Meta 是隔离探测进程返回的视频元数据，用于展示、时长限制和输出校验。
type Meta struct {
	Container  string
	DurationMs int64
	Width      int
	Height     int
	VideoCodec string
	AudioCodec string
}

// 探测只读取容器与流信息，超时后终止子进程，不继承任何联网能力。
const probeTimeout = 30 * time.Second

// Probe 通过独立的 FFprobe 进程读取视频时长、画面尺寸和编码。
// 缺少工具返回 ErrToolMissing，文件不是可读视频返回 ErrInvalid，超长返回 ErrTooLong。
func Probe(ctx context.Context, path string) (Meta, error) {
	ffprobe, err := tool("HOMEMEMO_FFPROBE", "ffprobe")
	if err != nil {
		return Meta{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	// 只读取本机路径；容器类型已由 Detect 限定，ffprobe 不解析网络清单。
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return Meta{}, ctx.Err()
		}
		return Meta{}, ErrInvalid
	}
	var info struct {
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType   string `json:"codec_type"`
			CodecName   string `json:"codec_name"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			Duration    string `json:"duration"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if json.Unmarshal(out, &info) != nil {
		return Meta{}, ErrInvalid
	}
	meta := Meta{Container: info.Format.FormatName}
	for _, stream := range info.Streams {
		switch stream.CodecType {
		case "video":
			// 封面图也是视频流，不能当作画面。
			if meta.VideoCodec != "" || stream.Disposition.AttachedPic == 1 {
				continue
			}
			meta.VideoCodec, meta.Width, meta.Height = stream.CodecName, stream.Width, stream.Height
			if meta.DurationMs == 0 {
				meta.DurationMs = milliseconds(stream.Duration)
			}
		case "audio":
			if meta.AudioCodec == "" {
				meta.AudioCodec = stream.CodecName
			}
		}
	}
	if meta.DurationMs == 0 {
		meta.DurationMs = milliseconds(info.Format.Duration)
	}
	if meta.VideoCodec == "" || meta.Width < 1 || meta.Height < 1 || meta.Width > 16384 || meta.Height > 16384 || meta.Width*meta.Height > 7680*4320 {
		return Meta{}, ErrInvalid
	}
	if meta.DurationMs < 1 {
		return Meta{}, ErrInvalid
	}
	if time.Duration(meta.DurationMs)*time.Millisecond > MaxDuration {
		return Meta{}, ErrTooLong
	}
	return meta, nil
}

func milliseconds(text string) int64 {
	seconds, err := strconv.ParseFloat(text, 64)
	if err != nil || seconds <= 0 || seconds > MaxDuration.Seconds()+1 {
		return 0
	}
	ms := int64(seconds * 1000)
	if ms < 1 {
		return 1
	}
	return ms
}
