<h1 align="center">家忆空间 · HomeMemo</h1>
<p align="center"><strong>整理亲属关系，珍藏老照片，听见家人的声音。</strong></p>
<p align="center">简体中文 · <a href="README.en.md">English</a> · 桌面开发预览 0.1.9 · <a href="LICENSE">MIT</a></p>
<p align="center">
  <img alt="React 19" src="https://img.shields.io/badge/React_19-20232A?style=flat-square&amp;logo=react&amp;logoColor=61DAFB">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-3178C6?style=flat-square&amp;logo=typescript&amp;logoColor=white">
  <img alt="Wails" src="https://img.shields.io/badge/Wails-B23B37?style=flat-square&amp;logo=wails&amp;logoColor=white">
  <img alt="Go" src="https://img.shields.io/badge/Go-007D9C?style=flat-square&amp;logo=go&amp;logoColor=white">
  <img alt="SQLite" src="https://img.shields.io/badge/SQLite-003B57?style=flat-square&amp;logo=sqlite&amp;logoColor=white">
</p>

一张老照片背面只写着「约 1990 年，老家厨房」。谁站在灶台边？那天煮了什么？家里或许还有人记得，甚至能用乡音把那顿饭讲一遍。

**家忆空间**是一款本地优先的家庭档案桌面应用。你可以先给家人建档，理清亲属关系，把照片和录音保存在自己选择的目录里。日常整理和回听可以断网进行，无需云账号。界面默认使用简体中文，支持英文和明暗主题。

> **开发预览** · 档案、数据库快照和预览缓存尚未加密。请用虚构资料试用，保留独立备份。登录密码用于锁定应用，无法阻止能直接读取磁盘的人访问文件。

## 用一张照片和一段录音试一试

1. **选择档案目录**。首次启动时选一个支持硬链接的本地目录，设置管理员密码。Mac 也可在安装时选择位置。同一档案一次只允许一个应用实例写入。
2. **建立人物档案**。给两位家人起名，添加亲属关系。即使同名也能用编号区分。拿不准的关系可以先标为「存疑」，以后再修改。
3. **打开照片档案**。选择一张照片，点缩略图查看大图，按 Esc 返回。单张预览失败可以单独重试。
4. **打开录音档案**。选择一段录音，播放、暂停或拖动进度条。已保存的录音即使无法解码，原件也会保留。

| 媒体 | 支持的文件 | 当前限制 |
| --- | --- | --- |
| 照片 | JPEG、PNG | 单张不超过 64 MiB、5000 万像素 |
| 录音 | WAV、MP3、M4A | 单个不超过 64 MiB，播放取决于系统解码器 |

导入时，应用复制并校验原件，源文件保持不变。内容相同的文件共用一份原件，每次导入保留独立记录。两个列表各显示最近 20 条。

## 从源码启动

需要 Git、Go 1.26 或更高版本、Node.js 24 和 npm。首次安装依赖需要联网或准备好本地缓存。

```sh
git clone https://github.com/StarTraceDev/HomeMemo.git
cd HomeMemo
npm ci --prefix web --ignore-scripts
npm run build --prefix web
```

**体验桌面功能**还需启用 CGO 并安装本机编译工具。macOS 使用 Xcode 命令行工具，Windows 使用 MinGW-w64 和 WebView2，Ubuntu 24.04 使用 GCC、`libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`。

```sh
go run -tags "sqlite_fts5,production,wv2runtime.error,webkit2_41" ./cmd/desktop
```

**只看起始页**可运行 `go run ./cmd/homememo`，打开 [127.0.0.1:8787](http://127.0.0.1:8787)。浏览器预览可切换语言和主题，档案功能在桌面窗口中使用。

[打包脚本](scripts/package_desktop.py)支持 macOS、Windows 和 Linux 构建。Mac 通用包已在 Apple Silicon 和 Rosetta 下试运行，使用临时签名，未经公证。各平台的全新安装尚未全部验证。

## 桌面应用架构

桌面窗口加载内嵌的界面资源。人物、关系和媒体操作由 Go 核心校验当前会话。录音播放器通过窗口内的资源服务分段读取文件，每次请求都核对录音归属，无需开放网络端口。

```mermaid
flowchart TB
    UI["React 19 · TypeScript"] -->|桌面调用| Bridge["Wails · cmd/desktop"]
    UI -->|录音分段请求| Stream["内嵌媒体服务"]
    Bridge --> Auth["会话与权限 · internal/auth"]
    Stream --> Auth
    Auth --> DB["档案读写 · internal/database"]
    DB --> SQL[("SQLite · 人物、关系与媒体索引")]
    DB --> Media["文件校验与预览 · internal/photo"]
    Media --> Originals["originals/ · 照片和录音原件"]
    Media --> Worker["独立图片处理进程"]
    Worker -->|返回预览图| Media
    Media --> Cache["renditions/ · 可重建的预览缓存"]
```

[桌面入口](cmd/desktop/) · [界面组件](web/src/) · [会话管理](internal/auth/) · [档案读写](internal/database/) · [媒体处理](internal/photo/) · [数据库迁移](migrations/)

## 参与开发

欢迎用中文或其他语言[提出问题](https://github.com/StarTraceDev/HomeMemo/issues)。请注明系统版本、复现步骤和预期结果。只使用虚构资料，切勿上传真实家庭档案、密码或私人日志。安全问题请通过私密渠道报告。

提交前请查看[自动检查流程](.github/workflows/verify.yml)，运行下列基础检查。阅读并接受 [DCO 1.1](https://developercertificate.org/) 后，由贡献者本人使用 `git commit -s` 签署，并在 PR 中说明测试结果和未验证项。

```sh
python3 scripts/check_repo.py
python3 -m unittest discover -s tests
go test -tags sqlite_fts5 ./...
npm test --prefix web
```

## 许可证

项目自有代码与随附文档采用 [MIT 许可证](LICENSE)。第三方依赖遵循各自的许可。你的家庭照片、录音与其他私人资料不在项目授权范围内。

## Star 趋势

<!-- stars:start -->
<p align="center">
  <a href="https://github.com/StarTraceDev/HomeMemo/stargazers"><img alt="GitHub Stars" src="https://img.shields.io/github/stars/StarTraceDev/HomeMemo?style=social"></a>
</p>
<p align="center">
  <a href="https://www.star-history.com/#StarTraceDev/HomeMemo&amp;Date"><img width="720" alt="GitHub Star History" src="https://api.star-history.com/image?repos=StarTraceDev/HomeMemo&amp;type=Date"></a>
</p>
<!-- stars:end -->
