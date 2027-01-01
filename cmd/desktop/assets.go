// 内嵌界面资源。Embedded interface assets.

package main

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"

	"golang.org/x/net/html"
)

var localAsset = regexp.MustCompile(`^/(homememo\.svg|assets/[A-Za-z0-9_-]+\.(js|css))$`)

// 校验首页实际引用的带哈希文件，避免构建目录中残留的旧文件掩盖资源缺失。
func validateAssets(files fs.FS) error {
	index, err := files.Open("index.html")
	if err != nil {
		return err
	}
	defer index.Close()

	tokens := html.NewTokenizer(index)
	var script, style, icon bool
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if err := tokens.Err(); err != io.EOF {
				return fmt.Errorf("index.html: %w", err)
			}
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tokens.Token()
		for _, attr := range tag.Attr {
			if attr.Key != "src" && attr.Key != "href" {
				continue
			}
			if !localAsset.MatchString(attr.Val) {
				return fmt.Errorf("index.html: 不支持的资源路径 %q", attr.Val)
			}
			name := attr.Val[1:]
			info, err := fs.Stat(files, name)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("%s: 资源为空或不可用", name)
			}
			switch {
			case tag.Data == "script" && attr.Key == "src" && path.Ext(name) == ".js":
				script = true
			case tag.Data == "link" && attr.Key == "href" && path.Ext(name) == ".css":
				style = true
			case tag.Data == "link" && attr.Key == "href" && name == "homememo.svg":
				icon = true
			}
		}
	}
	if !script || !style || !icon {
		return fmt.Errorf("index.html: 缺少启动脚本、样式或图标引用")
	}
	return nil
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
