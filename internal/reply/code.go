// 跨入口业务错误码。Shared application error codes.

// Package reply 提供跨入口一致的业务错误码。
package reply

import (
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
	"github.com/StarTraceDev/HomeMemo/internal/video"
)

// Code 将业务错误映射到桌面和 HTTP 共用的稳定错误码。
func Code(err error) string {
	switch {
	case errors.Is(err, database.ErrTrashPending):
		return "trashPending"
	case errors.Is(err, story.ErrText):
		return "badStory"
	case errors.Is(err, story.ErrDate):
		return "badStoryDate"
	case errors.Is(err, story.ErrReference):
		return "storyReference"
	case errors.Is(err, story.ErrConflict):
		return "conflict"
	case errors.Is(err, timeline.ErrQuery):
		return "badQuery"
	case errors.Is(err, photo.ErrCancelled):
		return "cancelled"
	case errors.Is(err, photo.ErrInvalid):
		return "invalidPhoto"
	case errors.Is(err, photo.ErrLimit):
		return "largePhoto"
	case errors.Is(err, photo.ErrDamaged):
		return "damagedPhoto"
	case errors.Is(err, video.ErrInvalid):
		return "invalidVideo"
	case errors.Is(err, video.ErrLimit):
		return "largeVideo"
	case errors.Is(err, video.ErrDamaged):
		return "damagedVideo"
	case errors.Is(err, video.ErrTooLong):
		return "videoTooLong"
	case errors.Is(err, video.ErrToolMissing):
		return "toolMissing"
	case errors.Is(err, video.ErrOutputLimit):
		return "previewTooLarge"
	case errors.Is(err, video.ErrDecode):
		return "decodeFailed"
	case errors.Is(err, video.ErrPending):
		return "previewPending"
	case database.StorageFull(err):
		return "noSpace"
	case errors.Is(err, person.ErrSelf):
		return "selfLink"
	case errors.Is(err, person.ErrReference):
		return "missingPerson"
	case errors.Is(err, person.ErrRelationship):
		return "badRelationship"
	case errors.Is(err, person.ErrCycle):
		return "ancestorCycle"
	case errors.Is(err, person.ErrDuplicate):
		return "duplicateLink"
	case errors.Is(err, person.ErrPeriod):
		return "badPeriod"
	case errors.Is(err, person.ErrName):
		return "badName"
	case errors.Is(err, person.ErrFields):
		return "badFields"
	case errors.Is(err, person.ErrDate):
		return "badDate"
	case errors.Is(err, person.ErrConflict):
		return "conflict"
	case errors.Is(err, auth.ErrPassword):
		return "invalid"
	case errors.Is(err, auth.ErrMismatch):
		return "mismatch"
	case errors.Is(err, auth.ErrExists):
		return "exists"
	case errors.Is(err, audience.ErrRule):
		return "audienceInvalid"
	case errors.Is(err, auth.ErrDenied):
		return "denied"
	case errors.Is(err, auth.ErrWait):
		return "wait"
	case errors.Is(err, auth.ErrLocked):
		return "locked"
	default:
		return "unavailable"
	}
}
