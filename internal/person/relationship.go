// 亲属关系与生效日期。Family links and effective dates.

package person

import (
	"errors"
	"strings"
)

var (
	// ErrSelf 表示两端指向同一人物。
	ErrSelf = errors.New("self relationship")
	// ErrReference 表示本档案内找不到指定人物。
	ErrReference = errors.New("missing person")
	// ErrRelationship 表示关系类型或确认状态无效。
	ErrRelationship = errors.New("invalid relationship")
	// ErrPeriod 表示起止日期无效。
	ErrPeriod = errors.New("invalid relationship period")
	// ErrCycle 表示该亲子关系会形成祖先环。
	ErrCycle = errors.New("ancestry cycle")
	// ErrDuplicate 表示关系已经存在。
	ErrDuplicate = errors.New("duplicate relationship")
)

// Relationship 的亲子方向固定为家长到子女。确认状态只描述资料可信度，不表示授权。
type Relationship struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	FromID   string `json:"fromId"`
	ToID     string `json:"toId"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Start    string `json:"start"`
	End      string `json:"end"`
}

// Normalize 统一对称关系的存储方向，保留亲子方向。未知起止时间留空。
func (r *Relationship) Normalize() (Date, Date, error) {
	if r.FromID == "" || r.ToID == "" {
		return Date{}, Date{}, ErrReference
	}
	if r.FromID == r.ToID {
		return Date{}, Date{}, ErrSelf
	}
	if r.Status != "confirmed" && r.Status != "uncertain" {
		return Date{}, Date{}, ErrRelationship
	}
	switch r.Kind {
	case "parent", "biological", "adoptive", "step", "foster":
	case "spouse", "formerSpouse", "sibling", "halfSibling", "unknown":
		if r.FromID > r.ToID {
			r.FromID, r.ToID = r.ToID, r.FromID
		}
	default:
		return Date{}, Date{}, ErrRelationship
	}
	r.Start, r.End = strings.TrimSpace(r.Start), strings.TrimSpace(r.End)
	start, end, err := datePair(r.Start, r.End)
	if err != nil {
		return Date{}, Date{}, ErrPeriod
	}
	return start, end, nil
}
