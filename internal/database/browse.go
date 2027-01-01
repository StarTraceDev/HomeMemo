// 备份浏览页。Backup browsing pages.

package database

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"html/template"
)

type listing struct{ Title, Path string }

var browseTemplate = template.Must(template.New("archive").Parse(`<!doctype html>
<html lang="zh-Hans"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline'">
<title>HomeMemo · {{.Title}}</title>
<style>body{max-width:42rem;margin:auto;padding:1.5rem;line-height:1.8;font:1.1rem/1.85 system-ui;overflow-wrap:anywhere;color:#203b35;background:#fffdf7}article{white-space:pre-wrap}a{color:#25644a}</style>
<main>{{if .Body}}<a href="../index.html">家庭故事 · Family stories</a>{{end}}
<h1>{{.Title}}</h1><p>{{.Date}} {{.Place}}</p><article>{{.Body}}</article>
{{range .Links}}<p><a href="{{.Path}}">{{.Title}}</a></p>{{end}}</main></html>`))

func browse(ctx context.Context, db *sql.DB, write func(string, []byte) error) error {
	rows, err := db.QueryContext(ctx, `SELECT title,body,coalesce(json_extract(occurred,'$.original'),''),place
 FROM visible_story story JOIN story_revision ON story.id=story_revision.story_id AND story.revision=story_revision.revision ORDER BY story.rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type page struct {
		Title, Body, Date, Place string
		Links                    []listing
	}
	render := func(name string, p page) error {
		var out bytes.Buffer
		if err := browseTemplate.Execute(&out, p); err != nil {
			return err
		}
		return write(name, out.Bytes())
	}
	index := page{Title: "家庭故事 · Family stories"}
	for rows.Next() {
		var p page
		if err := rows.Scan(&p.Title, &p.Body, &p.Date, &p.Place); err != nil {
			return err
		}
		path := fmt.Sprintf("browse/story-%d.html", len(index.Links)+1)
		if err := render(path, p); err != nil {
			return err
		}
		index.Links = append(index.Links, listing{p.Title, path})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return render("index.html", index)
}
