<h1 align="center">HomeMemo · 家忆空间</h1>
<p align="center"><strong>Keep family relationships, photographs and voices in one local archive.</strong></p>
<p align="center"><a href="README.md">简体中文</a> · English · Desktop preview 0.1.25 · <a href="LICENSE">MIT</a></p>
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

1. **Choose an archive folder** on a local volume that supports hard links. Set an administrator password on first launch. Follow the setup prompt or open **Recovery code** in the sidebar, re-enter the password, write down the code offline and verify it within ten minutes. Activation locks the archive and revokes the old code. Reset a forgotten password from the sign-in screen and generate a new code after use. Recovery codes cannot decrypt backups. On Mac, you can also choose the folder during installation. Only one app instance can write to an archive at a time.
2. **Create two profiles** and add a relationship. IDs distinguish people with the same name. Mark uncertain relationships for later review.
3. **Open Photos** and import a picture. Select its thumbnail to enlarge it and press Esc to return. Retry individual previews if they fail.
4. **Open Recordings** and import a clip. Play, pause or drag the seek bar. If the system cannot decode a saved recording, the archive keeps the original.
5. **Write a family story**. In **Family stories**, enter a title and text. Add a place and a date such as “c. 1990”. Choose a narrator, link people, and arrange photos and recordings. Unlinking keeps the originals. If someone has already edited the story, you can save your draft as a separate story. Select **Record a narration** to record up to ten minutes. Listen, retake or cancel before saving. If microphone access is denied, choose a WAV, MP3 or M4A file up to 64 MiB. Audio is submitted when you save the story.
6. **Share a story**. In **Family stories**, choose **Export reading copy**. Select each story and attachment. Review the text, dates, places and names, then choose a destination outside the archive. Copy the whole folder. Open `index.html` to browse by person or date, view photos and play recordings offline.

> **Before sharing**, remember that this copy is unencrypted and cannot be recalled. It includes photo previews and mono WAV audio (up to 10 minutes total). It cannot restore your archive. Follow `README.txt` to verify the files against `SHA256SUMS`.

| Media | Formats | Current limits |
| --- | --- | --- |
| Photos | JPEG, PNG | 64 MiB and 50 megapixels per image |
| Recordings | WAV, MP3, M4A | 64 MiB per file, subject to local codec support |
| Videos | MP4, MOV, M4V, MKV, WebM, AVI | 10 GiB and 4 hours per file; transcoding requires FFmpeg and FFprobe on this device |

HomeMemo copies and verifies each original without changing the source. Identical files share one stored copy while each import keeps its own entry. The photo, video and recording lists each show the 20 most recent imports.

## Video previews

Open **Videos** and choose a clip. The original is copied, verified and saved immediately, so you can leave the page right away. A background worker handles one job at a time and uses FFmpeg to build an H.264/AAC MP4 preview (at most 1280 pixels on the long edge) plus a poster image, then records the dimensions and duration. Playback only reads the separately published preview; the original stays read-only and its hash never changes.

When a preview fails, the entry explains why, for example “the video could not be read”, “video tools are missing” or “longer than 4 hours”. The original is kept and you can retry. Queued or running jobs can be cancelled, which stops the transcode and removes temporary files. If the app quits or is interrupted, the next launch takes over unfinished jobs and reuses previews that were already published instead of generating them twice. Importing the same video again reuses the stored original and its job.

Videos can also be attached to family stories and played there. Members can play only previews that were shared with them, and the entry disappears after signing in again once access is revoked. Videos travel with full backups and restores; restored archives queue preview jobs from their originals automatically.

The device must provide `ffmpeg` and `ffprobe` (in the app folder, a `tools` subfolder or on PATH, or set `HOMEMEMO_FFMPEG` and `HOMEMEMO_FFPROBE`). This development preview does not bundle the media tools yet. Without them an imported video shows “video tools are missing”, keeps its original and can be retried after installing them.

## Settings and personal information

Open **Settings → Appearance** to change the language or theme. Sign in as administrator and choose **My profile** to edit the person linked to your account. If you have no linked profile, create a person and link yourself in access management. Exact dates use a calendar. Choose **Approximate or lunar date** to preserve a year, a date range or the original wording.

### Change the archive location

In the desktop app, choose **Settings → Storage → View or change location**. On Mac the storage window shows available space and can reveal the folder in Finder.

Choose a new parent folder on a local or directly attached drive and confirm the destination. HomeMemo creates `HomeMemo Data`, copies the database and originals, then reopens and verifies the copy before switching. Keep both drives connected and sign in again when prompted. An existing folder of the same name will never be overwritten.

During the copy, archive operations, playback and transcoding pause. After an interruption, restart with both drives connected. If the original is still selected, retry the move. A partial copy remains untouched and the retry uses a new folder with a unique suffix. If the verified destination is already active, continue using it.

The old folder remains in place. Only the new location receives subsequent edits. Previews are rebuilt as needed. Earlier upgrade snapshots and files added outside the app stay in the original folder. Protect both copies as unencrypted family data.

## Explore your family tree

Administrators can collapse the left sidebar to make more room for the tree. Select a person to see confirmed relatives on the right. Choose a relative to focus on them. In the five-generation view, someone outside the displayed tree becomes the new starting point. On small screens, open **Archive navigation** to switch sections.

Link your own profile in **Sharing**. The next administrator sign-in opens the family tree. Use **Trace ancestors** to expand both lines one generation at a time, or the plus and minus buttons to follow one branch. Each view spans up to five generations. Select an ancestor and choose **Start here** to go further. Search by name, alias or ID and use **Find me** to return to your profile.

**Close family** shows recorded parents, siblings, partners and children. Tab to a relative and press Enter to change the center. Open a profile to read biographical details and linked stories. Returning preserves the selection and expanded branches. Only confirmed links appear. Browsing keeps the signed-in identity unchanged. Member accounts still see only approved items and delegated branch duties.

In **People**, add or edit a person and click **Choose portraits**. Select one imported photo each for youth, adulthood and later life. Save the profile and open it from the tree to compare the photos. Select a photo to enlarge it. Choose **No portrait** and save to remove a link while keeping the original. Only administrators can see portrait links. Photo sharing permissions stay unchanged.

### Residences and house photos

Edit a profile in **People** and choose **Add residence**. Enter a place name and a period such as “c. 1950” or “1980-1990”. You can select one imported house photo per entry. Profiles show residences by starting year, with undated entries last. Removing a residence keeps the original photo.

Use a village or house name for the place. Put street details in **Exact address**. In **Sharing**, approve the residence first. Approve its address and photo separately as needed. Members need both residence and address access to see the exact address. Shared photos are also visible independently, so check for house numbers in the image.

Changing the exact address resets its audience. Changing the place name, period or linked photo resets both residence and address audiences. Removing a residence leaves the photo’s own sharing permissions unchanged.

### Timeline, tags and search

In **Timeline**, browse stories for the whole family or one person. Entries are grouped by starting year, with undated stories listed separately. Dates keep their original wording, so “c. 1990” is never expanded into a month or day, and “1980-1990” appears under its starting year.

Add comma-separated tags when writing or editing a story, up to 16 per story. Search matches names, nicknames or kinship terms stored as aliases (for example “Grandma”), story titles, text, places and tags, and can be combined with a person scope and a tag filter. For members, the shared timeline, search results and tag counts include only approved stories and update after access is revoked.

Choose **Move to trash** on a story or media item to hide it from browsing, playback and search. Administrators can restore links from **Trash** in the sidebar for 30 days. Opening Trash clears expired items. Permanent deletion removes historical links and keeps originals referenced by other records. It cannot erase older backups, downloads or offline copies remotely.

## Share items on the same computer

In **Sharing**, link your own profile, verify a relative’s identity and set up a read-only account. You cannot change the linked owner yourself. Each story, photo and recording starts out private. Choose individuals, close relatives, descendants or a branch. Add or exclude people, then preview and confirm the list. Exclusions take precedence. Close relatives include confirmed parents, children and explicitly recorded siblings.

Lock the archive and choose **Member sign-in** to see approved items. Sharing a story leaves its attachments private until approved separately. New members do not join existing lists automatically. A grant lost after a relationship change needs fresh approval. Backups retain the lists. After a restore, verify members again and set new passwords. These controls apply inside the app. The local archive folder is unencrypted.

If a relationship edit would remove access, HomeMemo lists the affected members and item or relationship IDs before saving. Changing the form clears the review. HomeMemo checks the list again at confirmation and leaves the relationship unchanged if the list has changed.

Under **Sharing → Branch management**, choose a branch founder and a verified member. Once appointed, the manager can see the names on confirmed parent-child links in that branch and edit their dates. New links are excluded. Each link can be managed by only one branch. A replacement signs in separately, checks the branch ID and link count, and accepts the nomination. The current manager stays in office until acceptance. Withdraw and repeat the nomination if the scope changes. Stories and media still require separate permission. The administrator can review appointments, removals and date edits.

## Encrypted backups

1. Open **Encrypted backup** and select **Create a key**. Choose a separate passphrase. Store the key folder separately. Reuse the public key from `recipient.txt` for later backups. Decryption requires both `key.age` and its passphrase.
2. Check the recipient, confirm access and choose a different device for the backup. It includes private notes, portrait links, residences, exact addresses, relationships, story tags, story revisions and original files. Login verifiers are excluded. A new key cannot unlock earlier backups.
3. Follow the outer `README.txt` to verify the ciphertext, decrypt with age, extract the tar and check the inner `SHA256SUMS`. Then open `index.html`. Protect the decrypted files as plaintext. The Mac image and Linux bundle include a standalone age tool. On Windows it is installed alongside the app.

**Check a backup** during setup or from **Encrypted backup**. Enter the key passphrase, select the backup folder and then choose `key.age`. HomeMemo decrypts into a temporary folder, checks paths, format, both checksum lists, roles and references in isolation, and reports counts of people, stories and media. The current archive stays unchanged. Allow enough temporary space for the decrypted copy.

**Restore on another computer**. Choose a data location, then select **Check backup** during initial setup. Review the archive ID and counts. Select **Restore to a new folder**, re-enter the key passphrase and set a new administrator password. HomeMemo creates `HomeMemo Restored` beside the current data folder, reopens the database, verifies the originals and switches folders. The previous directory remains intact. Restore stops if the instance contains records or the destination already exists. Sign in with the new password.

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

### Open an archive in a local browser

Running `go run ./cmd/homememo` without arguments serves only the static start page. To open an existing archive, quit the desktop app and point the server at the configuration folder containing `location.json`. On macOS, run the following command.

```sh
go run -tags sqlite_fts5,production ./cmd/homememo -settings "$HOME/Library/Application Support/HomeMemo"
```

Visit [127.0.0.1:8787](http://127.0.0.1:8787) and sign in as administrator or member. The server listens on loopback only. One session can be active at a time. A new login replaces the previous session, and sessions expire after 30 minutes. Manage people, relationships, stories and permissions, preview photos and play audio. Use the desktop app for reading copies, backups and restores. Press Ctrl+C to stop the server before reopening the desktop app.

Administrators can upload photos and recordings up to 64 MiB each and videos up to 10 GiB. Select the same file after a connection loss or service restart. The browser computes SHA-256 in chunks, then resumes at the acknowledged offset. A matching name, length and digest within your account reuse the upload. The server verifies the complete file before publishing it. Incomplete uploads stay on this computer and are excluded from backups.

In the local browser, choose **Save preview** on a photo, recording or ready video. Wait for **Available offline** before disconnecting. **Offline favorites** shows the size of each saved preview and lets you remove individual items or clear the list. Keep the same tab open. The cache is limited to this sign-in, may be evicted by the browser and is cleared on lock. Access changes are checked on reconnection. After an offline reload, reconnect and sign in again.

The [HTTP contract](contracts/openapi.json) describes same-origin requests, sessions and response fields. The server refuses to start if the configuration or original archive is missing.

The [packaging script](scripts/package_desktop.py) targets macOS, Windows and Linux. The universal Mac build has run on Apple Silicon and under Rosetta. It is ad hoc signed and has not been notarized. Clean installations have not been verified on all platforms.

### Create a separate archive with Compose

The [Compose configuration](deploy/compose.yaml) mounts a host directory at `/store` and publishes only `127.0.0.1:8787`. Container recreation remains unverified. Use synthetic data. For the first installation, run these commands one line at a time in Bash from the project root. Choose a new directory and a password of 15 to 256 characters. Stop if a step fails.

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

To restart, set the same three environment variables and run only the last command. Keep the entire directory, including `settings` and `archive`. If the mount is missing, reconnect the original directory before starting the service. With the port free, `python3 scripts/check_compose.py` checks container recreation and a missing mount using a temporary archive.

## Desktop and self-hosted architecture

The desktop window loads the bundled interface. The Go core checks the session for profile, relationship and media operations. The audio player requests byte ranges through the embedded resource handler. Each request checks recording ownership without opening a network port.

```mermaid
flowchart TB
    UI["React 19 · TypeScript · Tailwind CSS"] -->|Desktop calls| Bridge["Wails · cmd/desktop"]
    UI -->|Audio byte ranges| Stream["Embedded media handler"]
    UI --> Nav["Collapsible archive navigation · web/src/app/Sidebar"]
    Nav --> Family["Family tree, close relatives and linked stories · web/src/features/family/kinship"]
    Family --> Homes["Residences, photos and address sharing · web/src/features/people/Homes"]
    Family --> Portraits["Portraits through the years · web/src/features/people/Portraits"]
    UI --> Timeline["Timeline, tags and Chinese search · web/src/features/timeline/Timeline"]
    UI --> Offline["Offline previews · IndexedDB"]
    UI --> HTTP["Loopback server · internal/httpapi"]
    Compose["Compose · 127.0.0.1:8787"] --> HTTP
    HTTP --> Upload["Resumable uploads · 8 MiB"]
    Upload --> Auth
    HTTP --> Auth
    UI --> Preferences["Application settings · web/src/features/settings"]
    Preferences --> Bridge
    Bridge --> Settings["Native storage settings · cmd/desktop"]
    Settings --> Auth
    Bridge --> Auth["Session and access checks · internal/auth"]
    Stream --> Auth
    DB --> Audience["Item permissions and family relationships · internal/audience"]
    DB --> Review["Review access removals before saving"]
    DB --> Branch["Branch roles and change history"]
    Auth --> Recovery["Administrator recovery and session revocation"]
    Recovery --> DB
    Auth --> Reader["Offline reading copy · internal/reader"]
    Reader --> HTML["index.html · JPEG · WAV · SHA256SUMS"]
    DB --> Trash["Trash and offline access checks"]
    DB --> Story["Story and date validation · internal/story"]
    Timeline --> Search["Local Chinese tokenizer and FTS5 index · internal/search"]
    Auth --> DB["Archive access · internal/database"]
    DB --> Snapshot["Consistent snapshot · Protected originals"]
    Snapshot --> Exchange["JSON · CSV · HTML · SHA256SUMS"]
    Exchange --> Backup["tar · age · internal/backup"]
    Backup --> Cipher["archive.tar.age · SHA256SUMS"]
    Cipher --> Inspection["Preflight · Temporary files and in-memory database"]
    Inspection --> Restore["Fresh directory · Reopen and verify originals"]
    Restore --> DB
    DB --> SQL[("SQLite · Profiles, relationships, story revisions and media index")]
    DB --> Media["Verification and previews · internal/photo"]
    Media --> Originals["originals/ · Photos and recordings"]
    Media --> Worker["Image worker process"]
    Worker -->|Rendered image| Media
    DB --> Jobs["Video jobs · internal/video"]
    Jobs --> Cache
    Media --> Cache["renditions/ · Rebuildable preview cache"]
```

The archive core reads profiles, relationships, story revisions and media references from one SQLite snapshot. It verifies each original. Later imports appear in the next snapshot. The backup streams a tar archive through age and verifies the ciphertext by reading it back.

[Desktop entry point](cmd/desktop/) · [UI](web/src/) · [Sessions](internal/auth/) · [Archive access](internal/database/) · [Story model](internal/story/) · [Reading copy](internal/reader/) · [Encrypted backup](internal/backup/) · [Media processing](internal/photo/) · [Migrations](migrations/)

The [app shell](web/src/app/) hosts [feature modules](web/src/features/). [Shared controls, translation and HTTP access](web/src/shared/) use a [single Tailwind entry](web/src/styles/). The [server command](cmd/homememo/) starts the [loopback API](internal/httpapi/).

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
