// 资料受众与授权名单。Access lists and sharing rules.

// Package audience 按资料主人和已核实关系计算只读名单，与管理角色无关。
package audience

import (
	"errors"
	"slices"
)

// ErrRule 表示策略、资料归属或预览名单无效。
var ErrRule = errors.New("invalid audience")

// Link 仅由服务端提供已确认的关系。亲子方向为父母到子女。
type Link struct{ From, To, Kind string }

// Rule 描述本次预览范围。明确排除优先于额外加入。
type Rule struct {
	Mode string   `json:"mode"`
	Root string   `json:"root"`
	Add  []string `json:"add"`
	Deny []string `json:"deny"`
}

// Selection 关联单项资料与用户核对过的名单和策略版本。
type Selection struct {
	ProfileRevision int      `json:"profileRevision,omitempty"`
	HomeRevision    int      `json:"homeRevision,omitempty"`
	Kind            string   `json:"kind"`
	ID              string   `json:"id"`
	Rule            Rule     `json:"rule"`
	Revision        int      `json:"revision"`
	Approved        []string `json:"approved"`
}

// Member 是管理员已核验的只读账号。恢复后须重新设置登录材料才会启用。
type Member struct {
	Person string `json:"person"`
	Login  string `json:"login"`
	Active bool   `json:"active"`
}

// Directory 提供归属、成员和已保存的逐项授权。
type Directory struct {
	Managers []Manager   `json:"managers"`
	Events   []Event     `json:"events"`
	Owner    string      `json:"owner"`
	Members  []Member    `json:"members"`
	Rules    []Selection `json:"rules"`
}

// Resolve 计算除主人外的实际受众，不推断共父母、配偶或养育关系，后者须手动加入。
func Resolve(owner string, r Rule, verified []string, links []Link) ([]string, error) {
	if owner == "" || r.Mode != "branch" && r.Root != "" {
		return nil, ErrRule
	}
	eligible := map[string]bool{}
	for _, id := range verified {
		if id != "" && id != owner {
			eligible[id] = true
		}
	}
	selected := map[string]bool{}
	children := map[string][]string{}
	for _, l := range links {
		switch l.Kind {
		case "biological", "parent":
			children[l.From] = append(children[l.From], l.To)
		case "sibling":
			if r.Mode != "close" {
				continue
			}
		default:
			continue
		}
		if r.Mode == "close" {
			if l.From == owner {
				selected[l.To] = true
			}
			if l.To == owner {
				selected[l.From] = true
			}
		}
	}
	switch r.Mode {
	case "private":
		if len(r.Add)+len(r.Deny) != 0 {
			return nil, ErrRule
		}
	case "people", "close":
	case "descendants", "branch":
		root := owner
		if r.Mode == "branch" {
			if !eligible[r.Root] && r.Root != owner {
				return nil, ErrRule
			}
			root = r.Root
		}
		queue := []string{root}
		selected[root] = true
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, child := range children[id] {
				if !selected[child] {
					queue = append(queue, child)
					selected[child] = true
				}
			}
		}
	default:
		return nil, ErrRule
	}
	for _, id := range r.Add {
		if !eligible[id] {
			return nil, ErrRule
		}
		selected[id] = true
	}
	for _, id := range r.Deny {
		if !eligible[id] {
			return nil, ErrRule
		}
		delete(selected, id)
	}
	out := []string{}
	for id := range selected {
		if eligible[id] {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Manager 将管理职责限定于一个支系。
type Manager struct {
	Root    string `json:"root"`
	Manager string `json:"manager"`
}

// Event 仅保留成功操作的必要标识，不记录日期内容或人物资料。
type Event struct {
	Position int    `json:"position"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Root     string `json:"root"`
	Target   string `json:"target"`
	Created  string `json:"created"`
}

// BranchLink 是分支管理员可以维护起止时间的关系摘要。
type BranchLink struct {
	Root     string `json:"root"`
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Parent   string `json:"parent"`
	Child    string `json:"child"`
	Start    string `json:"start"`
	End      string `json:"end"`
}

// Loss 描述关系变更将撤销的单项授权或支系职责，不含资料正文。
type Loss struct {
	Person string `json:"person"`
	Kind   string `json:"kind"`
	ID     string `json:"id"`
}

// Review 表示候选变更已回滚，须先核对受影响的成员。
type Review struct{ Losses []Loss }

func (r *Review) Error() string { return "review revoked permissions" }
