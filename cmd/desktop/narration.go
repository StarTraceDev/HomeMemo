// 讲述录音分块暂存，不接受磁盘路径。Stage narration chunks without accepting a filesystem path.
package main

import (
	"context"
	"encoding/base64"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// Narration 仅限音频，保存故事时才登记媒体。Audio-only staging, published with the story.
func (a *Access) Narration(token, id string, info database.UploadInfo, offset int64, encoded string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		kind, err := photo.UploadKind(info.Name, info.Size)
		if err != nil || kind != "audio" || len(encoded) > base64.StdEncoding.EncodedLen(database.ChunkSize) {
			return Reply{Code: "invalidRecording"}
		}
		action := "begin"
		var data []byte
		if id != "" {
			action = "append"
			status, err := s.Upload(ctx, token, "status", id, info, 0, nil)
			if err != nil {
				return failure(err)
			}
			if status.Info != info {
				return Reply{Code: "invalidRecording"}
			}
			data, err = base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return Reply{Code: "invalidRecording"}
			}
		}
		u, err := s.Upload(ctx, token, action, id, info, offset, data)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Upload: &u}
	})
}
