<h1 align="center">HomeMemo · 家忆空间</h1>
<p align="center"><strong>Keep family relationships, photographs and voices in one local archive.</strong></p>
<p align="center"><a href="README.md">简体中文</a> · English · Desktop preview 0.1.9 · <a href="LICENSE">MIT</a></p>
<p align="center">
  <img alt="React 19" src="https://img.shields.io/badge/React_19-20232A?style=flat-square&amp;logo=react&amp;logoColor=61DAFB">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-3178C6?style=flat-square&amp;logo=typescript&amp;logoColor=white">
  <img alt="Wails" src="https://img.shields.io/badge/Wails-B23B37?style=flat-square&amp;logo=wails&amp;logoColor=white">
  <img alt="Go" src="https://img.shields.io/badge/Go-007D9C?style=flat-square&amp;logo=go&amp;logoColor=white">
  <img alt="SQLite" src="https://img.shields.io/badge/SQLite-003B57?style=flat-square&amp;logo=sqlite&amp;logoColor=white">
</p>

The back of a photo reads “Around 1990, in the kitchen at home.” Who was standing by the stove? What was cooking? Someone in the family might still remember and tell the story in the dialect they grew up speaking.

**HomeMemo** is a local-first desktop archive for families. Create profiles, record relationships, and keep photos and recordings in a folder you choose. You can work offline without a cloud account. The interface defaults to Simplified Chinese and supports English, light mode and dark mode.

> **Development preview** · Archive files, database snapshots and cached previews are unencrypted. Use synthetic samples and keep independent backups. The password locks the app. Anyone who can read the files on disk can still access their contents.

## Try a photo and a recording

1. **Choose an archive folder** on a local volume that supports hard links. Set an administrator password on first launch. On Mac, you can also choose the folder during installation. Only one app instance can write to an archive at a time.
2. **Create two profiles** and add a relationship. IDs distinguish people with the same name. Mark uncertain relationships for later review.
3. **Open Photos** and import a picture. Select its thumbnail to enlarge it and press Esc to return. Retry individual previews if they fail.
4. **Open Recordings** and import a clip. Play, pause or drag the seek bar. If the system cannot decode a saved recording, the archive keeps the original.

| Media | Formats | Current limits |
| --- | --- | --- |
| Photos | JPEG, PNG | 64 MiB and 50 megapixels per image |
| Recordings | WAV, MP3, M4A | 64 MiB per file, subject to local codec support |

HomeMemo copies and verifies each original without changing the source. Identical files share one stored copy while each import keeps its own entry. Each list shows the 20 most recent imports.

## Run from source

Install Git, Go 1.26 or later, Node.js 24 and npm. The initial dependency setup requires a network connection or a populated local cache.

```sh
git clone https://github.com/StarTraceDev/HomeMemo.git
cd HomeMemo
npm ci --prefix web --ignore-scripts
npm run build --prefix web
```

**For desktop features**, enable CGO and install the native build tools. Use Xcode Command Line Tools on macOS, MinGW-w64 and WebView2 on Windows, or GCC, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Ubuntu 24.04.

```sh
go run -tags "sqlite_fts5,production,wv2runtime.error,webkit2_41" ./cmd/desktop
```

**For the start page only**, run `go run ./cmd/homememo` and open [127.0.0.1:8787](http://127.0.0.1:8787). Try languages and themes in the browser. Use the desktop window for archive features.

The [packaging script](scripts/package_desktop.py) targets macOS, Windows and Linux. The universal Mac build has run on Apple Silicon and under Rosetta. It is ad hoc signed and has not been notarized. Clean installations have not been verified on all platforms.

## Desktop architecture

The desktop window loads the bundled interface. The Go core checks the session for profile, relationship and media operations. The audio player requests byte ranges through the embedded resource handler. Each request checks recording ownership without opening a network port.

```mermaid
flowchart TB
    UI["React 19 · TypeScript"] -->|Desktop calls| Bridge["Wails · cmd/desktop"]
    UI -->|Audio byte ranges| Stream["Embedded media handler"]
    Bridge --> Auth["Session and access checks · internal/auth"]
    Stream --> Auth
    Auth --> DB["Archive access · internal/database"]
    DB --> SQL[("SQLite · Profiles, relationships and media index")]
    DB --> Media["Verification and previews · internal/photo"]
    Media --> Originals["originals/ · Photos and recordings"]
    Media --> Worker["Image worker process"]
    Worker -->|Rendered image| Media
    Media --> Cache["renditions/ · Rebuildable preview cache"]
```

[Desktop entry point](cmd/desktop/) · [UI](web/src/) · [Sessions](internal/auth/) · [Archive access](internal/database/) · [Media processing](internal/photo/) · [Migrations](migrations/)

## Contributing

[Open an issue](https://github.com/StarTraceDev/HomeMemo/issues) in Chinese, English or another language. Include your OS version, steps to reproduce and expected results. Use fictional examples only. Keep family files, passwords and private logs out of public reports. Report security issues privately.

Review the [CI workflow](.github/workflows/verify.yml) and run the basic checks below. After reading and accepting the [DCO 1.1](https://developercertificate.org/), sign off your own commits with `git commit -s`. Include test results and outstanding checks in your pull request.

```sh
python3 scripts/check_repo.py
python3 -m unittest discover -s tests
go test -tags sqlite_fts5 ./...
npm test --prefix web
```

## License

HomeMemo’s own code and accompanying documentation use the [MIT License](LICENSE). Third-party dependencies retain their respective licenses. The project license does not cover your family photos, recordings or other private materials.

## Star history

<!-- stars:start -->
<p align="center">
  <a href="https://github.com/StarTraceDev/HomeMemo/stargazers"><img alt="GitHub Stars" src="https://img.shields.io/github/stars/StarTraceDev/HomeMemo?style=social"></a>
</p>
<p align="center">
  <a href="https://www.star-history.com/#StarTraceDev/HomeMemo&amp;Date"><img width="720" alt="GitHub Star History" src="https://api.star-history.com/image?repos=StarTraceDev/HomeMemo&amp;type=Date"></a>
</p>
<!-- stars:end -->
