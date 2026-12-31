<h1 align="center">家忆空间 · HomeMemo</h1>
<p align="center"><strong>整理亲属关系，珍藏老照片，听见家人的声音。</strong></p>
<p align="center">简体中文 · <a href="README.en.md">English</a> · 桌面开发预览 0.1.25 · <a href="LICENSE">MIT</a></p>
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
5. **写一段家庭故事**。打开「家庭故事」，填写标题和正文，按记忆写下「约 1990 年」和「老宅厨房」。可以选择讲述人、关联人物、调整合照和录音的顺序。解除关联保留原件。遇到版本冲突时，可以把草稿另存为新故事。
6. **把故事带给家人**。在「家庭故事」中点「导出阅读包」，逐篇勾选故事和附件。核对正文、日期、地点和人物姓名后，选择档案目录外的保存位置。将整个文件夹复制给家人，双击 `index.html` 即可按人物或日期离线阅读、看照片和听录音。

> **分享前请确认**。阅读包未加密，分享后无法撤回。包内只提供照片预览和单声道 WAV 录音（合计最多 10 分钟），无法用来恢复档案。可按 `README.txt` 中的说明核对 `SHA256SUMS`。

| 媒体 | 支持的文件 | 当前限制 |
| --- | --- | --- |
| 照片 | JPEG、PNG | 单张不超过 64 MiB、5000 万像素 |
| 录音 | WAV、MP3、M4A | 单个不超过 64 MiB，播放取决于系统解码器 |
| 视频 | MP4、MOV、M4V、MKV、WebM、AVI | 单个不超过 2 GiB、时长不超过 4 小时；转码需要本机 FFmpeg 与 FFprobe |

导入时，应用复制并校验原件，源文件保持不变。内容相同的文件共用一份原件，每次导入保留独立记录。照片、视频和录音列表各显示最近 20 条。

## 视频转码与预览

打开「视频档案」选择一段视频，原件复制并校验后立即保存，可以马上离开页面。应用在后台一次只处理一个任务，用 FFmpeg 生成最长边 1280 像素、H.264/AAC 的 MP4 预览和一张海报，并把尺寸与时长写回媒体记录。播放时只读取独立发布的预览文件，原件始终只读、哈希不变。

预览生成失败时条目会显示原因，例如「无法读取视频内容」「缺少视频转码工具」「超过 4 小时」，原件仍保留在档案里，可以点「重试」。排队或转码中的任务可以取消，取消会终止转码并清理临时文件。应用退出或意外中断后再次打开会接管未完成的任务，已发布的预览直接复用，不会重复生成。同一段视频重复导入只复用已有原件和任务，不重复占用空间。

视频也可以作为故事附件关联到家庭故事中，在故事里直接播放。成员只能播放已获授权的视频预览，撤权后重新登录即不再显示。视频与录音一样随完整归档备份和恢复，恢复后的旧档案会按原件自动补建预览任务。

本机需要能够找到 `ffmpeg` 和 `ffprobe`（程序目录、`tools` 子目录或 PATH，也可用 `HOMEMEMO_FFMPEG`、`HOMEMEMO_FFPROBE` 指定）。当前开发预览尚未把媒体工具打进安装包，缺少工具时导入的视频会显示「缺少视频转码工具」并保留原件，安装后点「重试」即可。

## 更改档案存储位置

管理员登录桌面版后，打开侧栏「设置」。Mac 的独立设置窗口会显示当前文件夹和磁盘可用空间，也可以在访达中打开该目录。

选择「更改存储位置」，指定本机或直连磁盘上的上级文件夹，确认新路径。HomeMemo 在该处新建 `HomeMemo Data`，复制数据库和原件，重新打开并校验后切换。请保持两块磁盘连接，完成后重新登录。已有同名目录不会被覆盖。

原目录仍保留，之后的编辑只写入新位置。预览缓存会重新生成，历史升级副本及自行放入的其他文件仍在原目录。两处档案都含未加密的家庭资料，请妥善保管。

## 从自己开始看家谱

管理员可以收起左侧导航，给家谱留出更多空间。选中人物后，右栏会列出已确认的亲属。点击亲属可切换人物，若对方在五代画布之外，会以对方为新起点。窄屏可从「档案导航」展开菜单。

在「资料权限」绑定本人档案后，管理员再次登录就会看到家谱。点「追溯先人」逐层展开两支，也可以用卡片上方的加减号单独展开或收起。每次最多显示五代。要继续往上查，选中一位先人，点「以此人为起点」。可按姓名、别名或编号搜索，用「定位我」回到本人。

「三代亲属」按登记的关系显示父母、同辈、配偶和子女。用 Tab 选中亲属，按 Enter 以此人为中心。打开人物档案可查看生平和关联故事，返回后保留选中人物和已展开的分支。只展示已确认的关系。切换人物不会改变登录身份。成员登录仍只显示获准的资料与支系职责。

在「人物档案」添加或编辑人物，点「选择肖像」，从已导入的照片中为少年、成年、晚年各选一张。保存后可在家谱的人物主页对照查看，点图可放大。选择「暂无肖像」再保存即可解除关联，原照片仍保留。只有管理员能查看肖像与人物的关联，照片原有的共享范围保持不变。

### 曾居地与房屋照片

在「人物档案」编辑人物，点「添加曾居地」，填写地点名称和居住年代，例如「约 1950 年」或「1980-1990」。每条记录可从已导入的照片中选一张房屋照片。保存后，人物主页按起始年代排列，年代不详的记录排在后面。移除记录会保留原照片。

地点名称只写村镇或房屋别称，门牌请填在「精确地址」。在「资料权限」先为曾居地确认名单，再按需分别授权精确地址和照片。成员只能在获准查看该地点时看到单独授权的地址。已共享的照片也会独立显示在共享资料中，请检查画面是否包含门牌。

更改精确地址后需重新授权地址。修改地点名称、居住年代或关联照片后，地点和地址均需重新授权。移除地点不会撤销照片本身的共享权限。

### 时间线、标签与检索

在「时间线」可按「全家」或某位人物查看故事，列表按起始年份分组，时间不详单独列出。日期保留原始写法，例如「约 1990 年」不会补成具体月日；「1980-1990」按起始年归组。

写故事或编辑故事时可在「标签」中填写逗号分隔的标签，每个故事最多 16 个。搜索框可按姓名、别名或称谓（例如记录为别名的「奶奶」）、故事标题、正文、地点和标签查找，并可与人物范围和标签组合过滤。成员登录后，「分享给我的资料」中的时间线、检索结果与标签计数只统计已授权的故事，撤权后重新登录即同步更新。

## 在同一台电脑上给家人看资料

在「资料权限」中绑定本人档案，再核实家人的身份并设置只读账号。绑定后不能自行更换主人。每篇故事、每张照片和每段录音默认仅本人可见。选择资料后，可以指定成员、近亲、后代或分支，手动增减成员，再预览并确认名单。明确排除优先。近亲包括已确认的父母、子女和明确登记的亲兄弟姐妹。

锁定档案后，家人可从「成员登录」查看获准资料。分享故事不会一并开放附件。新成员不会自动加入旧名单，因关系变更撤销的授权需重新确认。备份保留名单，恢复后须重新核实成员并设置密码。这些限制只在应用内生效，本机档案目录未加密。

如果修改亲属关系会撤销查看或管理权限，保存前会列出受影响的成员和资料或关系编号。修改表单后需重新核对。确认时应用再次计算名单，如果名单变了，本次修改不会生效。

在「资料权限 → 支系管理」中选择支系起点和已核验成员，确认任命。管理人可查看任命时支系内已确认的亲子关系双方姓名，修订起止日期。新增关系不会自动纳入，同一关系只能由一个支系管理。换任或撤销后原管理人失去该职责。管理职责不附带故事或媒体的查看权。管理员可查阅任免和日期修订记录。

## 加密备份

1. 打开「加密备份」，选择「创建新密钥」。设置独立口令，单独保存密钥文件夹。再次备份时可从 `recipient.txt` 复制公钥。私钥 `key.age` 和口令缺一不可。
2. 核对收件人公钥，确认授权，选择另一块介质保存备份。备份包含人物备注、肖像关联、曾居地和精确地址、关系、故事标签、历次故事及原件，不含旧登录密码验证值。生成新密钥无法解开以前的备份。
3. 使用包外 `README.txt` 的步骤核对密文、用 age 解密、解开 tar 并核对内部 `SHA256SUMS`。核对后双击 `index.html`。解密结果是明文，请妥善保管。Mac 镜像与 Linux 安装介质附带独立 age 工具，Windows 安装在应用目录。

**检查备份**。在首次设置或「加密备份」页选择「检查备份」，输入密钥口令，依次选择备份文件夹和 `key.age`。应用在临时目录解密，用隔离数据库核对格式、路径、两层校验和、角色和关联记录，显示人物、故事和媒体数量。当前档案保持不变。临时空间至少要能容纳解密副本。

**换机恢复**。在新电脑上选择数据位置，首次设置时先点「检查备份」。核对编号和计数后点「恢复到新目录」，再次输入密钥口令并设置新管理员密码。应用在当前数据目录旁新建 `HomeMemo Restored`，重新打开数据库并核对原件后切换。原目录保留。若当前实例已有记录或该目标已存在，恢复会停止。请用新密码登录。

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

### 用本机浏览器打开档案

不带参数运行 `go run ./cmd/homememo` 只显示静态起始页。要管理已有档案，请先退出桌面端，再指定包含 `location.json` 的配置目录。macOS 示例见下方。

```sh
go run -tags sqlite_fts5,production ./cmd/homememo -settings "$HOME/Library/Application Support/HomeMemo"
```

打开 [127.0.0.1:8787](http://127.0.0.1:8787)，用管理员或成员账号登录。服务只监听本机回环地址。同一时间只有一个有效会话，重新登录会替换原会话，30 分钟后到期。浏览器可管理人物、关系、故事和权限，预览照片并播放录音。导入文件、导出阅读包、备份和恢复需要桌面端。按 Ctrl+C 停止服务后再打开桌面端。

[HTTP 接口契约](contracts/openapi.json)列出同源请求、会话和响应字段。配置目录或原档案缺失时，服务拒绝启动。

[打包脚本](scripts/package_desktop.py)支持 macOS、Windows 和 Linux 构建。Mac 通用包已在 Apple Silicon 和 Rosetta 下试运行，使用临时签名，未经公证。各平台的全新安装尚未全部验证。

### 通过 Compose 创建独立档案

[Compose 配置](deploy/compose.yaml)将宿主机目录挂载到 `/store`，只发布 `127.0.0.1:8787`。容器重建尚未实测，请使用虚构资料。首次安装时，在项目根目录用 Bash 逐行执行以下命令。请选择全新目录，密码为 15 至 256 个字符。任一步失败请停止并检查提示。

```bash
export HOMEMEMO_DATA="$HOME/HomeMemo-Server"
export HOMEMEMO_UID="$(id -u)" HOMEMEMO_GID="$(id -g)"
mkdir -m 700 "$HOMEMEMO_DATA"
docker compose -f deploy/compose.yaml build
read -rs -p 'Password: ' first
echo
read -rs -p 'Repeat: ' second
echo
printf '%s\n' "$first" "$second" | docker compose -f deploy/compose.yaml run --rm -T homememo -init /store/archive
unset first second
docker compose -f deploy/compose.yaml up -d --wait
```

再次启动只需设置相同的三个环境变量并执行最后一行。保留整个目录，包括 `settings` 和 `archive`。挂载目录丢失时先接回原目录，不要重新初始化。可在端口空闲时运行 `python3 scripts/check_compose.py`，用临时档案验证容器重建和挂载缺失。

## 桌面与自托管架构

桌面窗口加载内嵌的界面资源。人物、关系和媒体操作由 Go 核心校验当前会话。录音播放器通过窗口内的资源服务分段读取文件，每次请求都核对录音归属，无需开放网络端口。

```mermaid
flowchart TB
    UI["React 19 · TypeScript"] -->|桌面调用| Bridge["Wails · cmd/desktop"]
    UI -->|录音分段请求| Stream["内嵌媒体服务"]
    UI --> Nav["可收起的档案导航 · web/src/Sidebar"]
    Nav --> Family["五代家谱、三代亲属与人物故事 · web/src/kinship"]
    Family --> Homes["曾居地、房屋照片与地址授权 · web/src/Homes"]
    Family --> Portraits["分期肖像 · web/src/Portraits"]
    UI --> Timeline["时间线、标签与中文检索 · web/src/Timeline"]
    UI --> HTTP["本机回环服务 · cmd/homememo"]
    Compose["Compose · 127.0.0.1:8787"] --> HTTP
    HTTP --> Auth
    Bridge --> Settings["原生设置窗口与存储位置 · cmd/desktop"]
    Settings --> Auth
    Bridge --> Auth["会话与权限 · internal/auth"]
    Stream --> Auth
    DB --> Audience["逐项受众与亲属范围 · internal/audience"]
    DB --> Review["关系修订前核对撤权清单"]
    DB --> Branch["支系职责与变更审计"]
    Auth --> Reader["离线阅读包 · internal/reader"]
    Reader --> HTML["index.html · JPEG · WAV · SHA256SUMS"]
    DB --> Story["故事与日期校验 · internal/story"]
    Timeline --> Search["本地中文分词与 FTS5 索引 · internal/search"]
    Auth --> DB["档案读写 · internal/database"]
    DB --> Snapshot["一致性快照 · 原件引用保护"]
    Snapshot --> Exchange["JSON · CSV · HTML · SHA256SUMS"]
    Exchange --> Backup["tar · age · internal/backup"]
    Backup --> Cipher["archive.tar.age · SHA256SUMS"]
    Cipher --> Inspection["隔离预检 · 临时文件与内存库"]
    Inspection --> Restore["新目录 · 重开并核对原件"]
    Restore --> DB
    DB --> SQL[("SQLite · 人物、关系、故事修订与媒体索引")]
    DB --> Media["文件校验与预览 · internal/photo"]
    Media --> Originals["originals/ · 照片和录音原件"]
    Media --> Worker["独立图片处理进程"]
    Worker -->|返回预览图| Media
    Media --> Cache["renditions/ · 可重建的预览缓存"]
```

归档核心从同一个 SQLite 副本读取人物、关系、故事历史和媒体索引，逐个校验原件。导出开始后新增的记录留到下一份快照。完整备份通过 tar 流直接写入 age 密文，写完回读校验。

[桌面入口](cmd/desktop/) · [界面组件](web/src/) · [会话管理](internal/auth/) · [档案读写](internal/database/) · [故事模型](internal/story/) · [阅读包](internal/reader/) · [加密备份](internal/backup/) · [媒体处理](internal/photo/) · [数据库迁移](migrations/)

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
