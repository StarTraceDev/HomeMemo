// 离线阅读页模板。Offline reading page templates.

package reader

import (
	"bytes"
	"html/template"
)

type words struct {
	Lang, Heading, Stories, People, Years, Narrator, Photo, Audio, Open, Prev, Next, Notice, Instructions string
}

var zh = words{"zh-Hans", "家庭故事", "故事目录", "人物索引", "年份与日期", "讲述人", "照片", "录音", "无法播放时，用本机播放器打开", "上一篇", "下一篇", "此阅读包未加密。持有者可以复制，分享后无法撤回。", "请完整复制整个文件夹，双击 index.html 阅读。无需联网或安装 HomeMemo。\n照片和录音为预览，不能用此包恢复完整档案。录音无法播放时，请用本机播放器打开对应的 WAV 文件。\nSHA256SUMS 列出每个文件的 SHA-256。在本目录运行 shasum -a 256 -c SHA256SUMS 或 sha256sum -c SHA256SUMS 核对文件。"}
var en = words{"en", "Family stories", "Contents", "People", "Years and dates", "Narrator", "Photo", "Recording", "If playback fails, open this file in a local player", "Previous", "Next", "This copy is unencrypted. Anyone with it can copy it. Sharing cannot be revoked.", "Copy the entire folder and open index.html. No network connection or HomeMemo installation is needed.\nPhotos and recordings are previews. This copy cannot restore an archive. If playback fails, open the linked WAV file in a local player.\nSHA256SUMS lists the SHA-256 digest of each file. Run shasum -a 256 -c SHA256SUMS or sha256sum -c SHA256SUMS in this directory to verify the files."}

var layout = template.Must(template.New("reader").Parse(`<!doctype html>
<html lang="{{.W.Lang}}"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src file:; media-src file:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{if .Page}}{{.Page.Title}} · {{end}}{{.W.Heading}} · HomeMemo</title>
<style>
*{box-sizing:border-box}body{font:17px/1.8 system-ui,sans-serif;margin:0 auto;padding:1.2rem;max-width:48rem;background:#faf8f2;color:#263a34;overflow-wrap:anywhere}
header,nav{display:flex;gap:1em;justify-content:space-between;flex-wrap:wrap;border-bottom:1px solid #cecfc4;padding:1em 0}
header strong{letter-spacing:.09em}a{color:#206054;text-underline-offset:4px}h1,h2{font-family:Georgia,serif;line-height:1.35}h1{margin-top:1.5em}p,small{color:#57645e}
section{margin:2em 0}details{border-top:1px solid #cecfc4;padding:.7em 0}summary{cursor:pointer}ol{padding-left:1.6em}li{margin:.65em 0}
article{white-space:pre-wrap;margin:2em 0;font:1.18rem/2 Georgia,serif}img,audio{display:block;max-width:100%;margin:auto;border-radius:10px}audio{width:100%}
figure{margin:1.6em 0}footer{margin-top:3em;font-size:.85em;color:#57645e}a:focus-visible{outline:3px solid #ba6730}
</style></head><body>
<header><strong>HomeMemo</strong><a href="index.html">{{.W.Heading}}</a></header>
<main>{{if .Page}}{{with .Page}}<h1>{{.Title}}</h1>
<p>{{.Date}}{{if and .Place .Date}} · {{end}}{{.Place}}</p>
{{if .Narrator}}<p>{{$.W.Narrator}} · {{.Narrator}}</p>{{end}}
{{if .Names}}<p>{{$.W.People}}{{range .Names}} · {{.}}{{end}}</p>{{end}}
<article>{{.Body}}</article>
{{range .Files}}<figure>{{if .Photo}}<img alt="{{$.W.Photo}}" src="{{.Path}}">{{else}}
<audio controls preload="metadata" aria-label="{{$.W.Audio}}" src="{{.Path}}"></audio>
<figcaption><small>{{$.W.Open}} · <a href="{{.Path}}">{{.Path}}</a></small></figcaption>{{end}}</figure>{{end}}
<nav>{{if .Previous}}<a href="{{.Previous}}">{{$.W.Prev}}</a>{{end}}<a href="index.html">{{$.W.Stories}}</a>{{if .Next}}<a href="{{.Next}}">{{$.W.Next}}</a>{{end}}</nav>
{{end}}{{else}}
<h1>{{.W.Heading}}</h1>
<nav><a href="#stories">{{.W.Stories}}</a>{{if .Book.People}}<a href="#people">{{.W.People}}</a>{{end}}<a href="#years">{{.W.Years}}</a></nav>
<section id="stories"><h2>{{.W.Stories}}</h2><ol>{{range .Book.Pages}}<li><a href="{{.Path}}">{{.Title}}</a> <small>{{.Date}} {{.Place}}</small></li>{{end}}</ol></section>
{{if .Book.People}}<section id="people"><h2>{{.W.People}}</h2>{{template "groups" .Book.People}}</section>{{end}}
<section id="years"><h2>{{.W.Years}}</h2>{{template "groups" .Book.Years}}</section>
{{end}}</main><footer>{{.W.Notice}}</footer></body></html>
{{define "groups"}}{{range .}}<details><summary>{{.Name}} · {{len .Links}}</summary><ul>{{range .Links}}<li><a href="{{.Path}}">{{.Title}}</a></li>{{end}}</ul></details>{{end}}{{end}}`))

func render(b Book, write func(string, []byte) error) error {
	w := zh
	if b.English {
		w = en
	}
	if err := write("README.txt", []byte(w.Notice+"\n\n"+w.Instructions+"\n")); err != nil {
		return err
	}
	html := func(name string, p *page) error {
		var body bytes.Buffer
		if err := layout.Execute(&body, struct {
			W    words
			Book Book
			Page *page
		}{w, b, p}); err != nil {
			return err
		}
		return write(name, body.Bytes())
	}
	for i := range b.Pages {
		if err := html(b.Pages[i].Path, &b.Pages[i]); err != nil {
			return err
		}
	}
	return html("index.html", nil)
}
