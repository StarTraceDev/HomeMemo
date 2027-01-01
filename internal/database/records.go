// 档案交换格式与字段映射。Archive format and field mappings.

package database

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const batchSize = 64

// 只导出明确列举的业务字段。账号保留归属与角色，不含登录凭据。
const currentFormat = 8

type entity struct{ table, columns string }

var legacyEntities = []entity{
	{"archive", "id,created_version,created_at"},
	{"account", "id,archive_id,role,created_at"},
	{"person", "id,archive_id,revision,name,aliases,birth,death,bio,notes,created_at,updated_at"},
	{"person_place", "id,person_id,kind,name"},
	{"relationship", "id,archive_id,from_id,to_id,kind,status,started,ended,revision,created_at,updated_at"},
	{"blob", "digest,size,format,width,height"},
	{"asset", "id,owner_id,digest,original_name,imported_at"},
	{"story", "id,owner_id,revision,created_at"},
	{"story_revision", "story_id,revision,author_id,title,body,occurred,place_id,place,narrator_id,created_at"},
	{"story_person", "story_id,revision,position,person_id"},
	{"story_asset", "story_id,revision,position,asset_id"},
}

var audienceEntities = append(slices.Clone(legacyEntities),
	entity{"owner_binding", "owner_id,person_id"},
	entity{"viewer", "person_id,login"},
	entity{"visibility", "owner_id,kind,item_id,revision,rule,approved"},
)

var branchEntities = append(slices.Clone(audienceEntities),
	entity{"branch_manager", "root,manager"},
	entity{"branch_scope", "root,link"},
	entity{"branch_event", "position,actor,action,root,target,created_at,digest"},
)

var portraitEntities = append(slices.Clone(branchEntities), entity{"portrait", "person_id,stage,asset_id"})

var residenceEntities = append(slices.Clone(portraitEntities), entity{"residence", "id,person_id,name,period,address,photo"})

var entities = append(slices.Clone(residenceEntities),
	entity{"tag", "id,owner_id,name"},
	entity{"story_tag", "story_id,tag_id"},
)

// 格式 7 起原件记录包含视频时长；旧格式仍按原字段导出，预检时按原格式重建清单。
var videoEntities = func() []entity {
	list := slices.Clone(entities)
	for i := range list {
		if list[i].table == "blob" {
			list[i].columns = "digest,size,format,width,height,duration_ms"
		}
	}
	return list
}()

func recordTables(format int) []entity {
	if format == 8 {
		return append(slices.Clone(videoEntities), entity{"trash", "kind,item_id,owner_id,deleted_at"})
	}
	if format == 7 {
		return videoEntities
	}
	if format == 5 {
		return residenceEntities
	}
	if format == 4 {
		return portraitEntities
	}
	if format == 3 {
		return branchEntities
	}
	if format == 1 {
		return legacyEntities
	}
	if format == 2 {
		return audienceEntities
	}
	return entities
}
func records(ctx context.Context, db *sql.DB, format int, write func(string, []byte) error) (map[string]int, error) {
	counts := map[string]int{}
	for _, e := range recordTables(format) {
		schema, err := recordSchema(e.table, e.columns)
		if err != nil {
			return nil, err
		}
		if err := write("schema/"+e.table+".json", schema); err != nil {
			return nil, err
		}
		rows, err := db.QueryContext(ctx, "SELECT "+e.columns+" FROM "+e.table+" ORDER BY rowid")
		if err != nil {
			return nil, err
		}
		n, err := writeRows(rows, e.table, strings.Split(e.columns, ","), write)
		if err != nil {
			return nil, err
		}
		counts[e.table] = n
	}
	rows, err := db.QueryContext(ctx, "SELECT a.id,a.original_name,b.digest,b.format,a.imported_at FROM asset a JOIN blob b USING(digest) ORDER BY a.rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var index strings.Builder
	csvOut := csv.NewWriter(&index)
	if err := csvOut.Write([]string{"id", "original_name", "path", "imported_at", "precision"}); err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, name, when string
		var o original
		if err := rows.Scan(&id, &name, &o.digest, &o.format, &when); err != nil {
			return nil, err
		}
		// CSV 供表格软件浏览，精确原名仍保留在 JSON 中。
		if trimmed := strings.TrimSpace(name); len(trimmed) > 0 && strings.ContainsRune("=+-@", rune(trimmed[0])) {
			name = "'" + name
		}
		if err := csvOut.Write([]string{id, name, o.path(), when, "second"}); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	csvOut.Flush()
	if err := csvOut.Error(); err != nil {
		return nil, err
	}
	return counts, write("index/media.csv", []byte(index.String()))
}

func writeRows(rows *sql.Rows, table string, columns []string, write func(string, []byte) error) (int, error) {
	defer rows.Close()
	batch := make([]map[string]any, 0, batchSize)
	count, part := 0, 0
	flush := func() error {
		name := "records/" + table + ".json"
		if part > 0 {
			name = fmt.Sprintf("records/%s-%06d.json", table, part)
		}
		data, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		batch = batch[:0]
		part++
		return write(name, data)
	}
	for rows.Next() {
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return 0, err
			}
		}
		values := make([]any, len(columns))
		args := make([]any, len(columns))
		for i := range values {
			args[i] = &values[i]
		}
		if err := rows.Scan(args...); err != nil {
			return 0, err
		}
		row := map[string]any{}
		for i, key := range columns {
			switch key {
			case "rule", "approved", "aliases", "birth", "death", "occurred", "started", "ended":
				if s, ok := values[i].(string); ok {
					values[i] = json.RawMessage(s)
				}
			}
			row[key] = values[i]
		}
		count++
		batch = append(batch, row)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return count, flush()
}

// 交换层使用 JSON 对象表达日期，保留未知时间与缺失字段的区别。
func recordSchema(table, columns string) ([]byte, error) {
	keys := strings.Split(columns, ",")
	fields := map[string]any{}
	for _, key := range keys {
		var kind any = "string"
		switch key {
		case "revision", "created_version", "position", "size", "width", "height", "duration_ms", "deleted_at":
			kind = "integer"
		case "aliases", "approved":
			kind = "array"
		case "occurred", "rule":
			kind = "object"
		case "started", "ended", "birth", "death":
			kind = []string{"object", "null"}
		case "narrator_id", "place_id":
			kind = []string{"string", "null"}
		}
		fields[key] = map[string]any{"type": kind}
	}
	return json.Marshal(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"title":   table, "type": "array", "maxItems": batchSize,
		"items": map[string]any{"type": "object", "properties": fields, "required": keys, "additionalProperties": false},
	})
}
