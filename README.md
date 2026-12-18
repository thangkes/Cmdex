# Cmdex

**A command library that you build as you work — with a builder, an explainer, built-in terminals (local shell, SSH, Telnet, serial/COM) and Webdex, a window for testing websites. Windows and Linux.**

[English](#english) · [Tiếng Việt](#tiếng-việt)

<p align="center"><img src="docs/img/map-galaxy.png" width="780" alt="Cmdex folder map: a project drawn as a galaxy, a file hovered with its details and the path from the centre traced, and the commands for train.py ready to paste"></p>

---

## English

### What it does

- **Find commands by asking.** Type what you want to do — "show open ports", "restart a service", or in Vietnamese with or without accents — and get the commands of your library ranked from most to least relevant. Commands for the platform of the session you are in come first.
- **Build them.** Every command is a template with `{parameters}`; fill them in and see the final line.
- **Paste them, then run.** ▶ pastes the line into the active terminal — a local shell (PowerShell, bash…), an SSH server, a Telnet device or a serial console — and you press Enter. Commands that change the system are labelled **Warning**, those that may delete data or cut service **Critical**.
- **Network devices too.** Starter commands for **Cisco IOS/IOS-XE** switches and routers and for **pfSense** firewalls. Set a connection's device type and its commands come first; Cisco lines are explained keyword by keyword, abbreviations included (`sh ip int br`, `conf t`).
- **Understand any command.** Paste a command line and Cmdex draws it with every part labelled — program, options, values, operators — with arrows pointing at each part. Combined options like `-ano` or `-tulpn` are split letter by letter. Knowledge comes from your library and from the help already on your computer (`man`, `Get-Help`, `/?`).
- **Collect while you work.** Cmdex reads your shell history and the commands you run through it, **hides passwords and tokens first**, turns values (IPs, hosts, ports, paths, numbers) into parameters, merges lines that differ only in values, classifies them with your rules, and waits for your approval before anything enters the library. Every command counts, `cd`, `dir` and `ls` included: the folders you visit become `{path}`, so `cd Desktop` and `cd D:\Work` are one template. Optionally, commands that resemble one in your library (50, 75, 85 or 100% alike — your choice) are merged into it automatically; new ones always wait for you. The collected log can be cleared at any time or after 7, 30 or 90 days.
- **Your library, your environment.** Two SQLite files on your computer, read as one library:
  - **your database** (`%APPDATA%\Cmdex\cmdex.db`, `~/.config/cmdex/cmdex.db`): the commands you add, collect or change, connections and settings. Updates never touch it. Its sensitive values (connections, your commands, the collected log) are **encrypted**, with a key kept in the system keychain.
  - **the starter commands** (`cmdex-defaults-….db`, next to it): about 100 common Windows and Linux commands with explanations, built from the packs inside the program and refreshed by every update.

  Edit a starter command and it becomes your own copy, which updates leave alone; delete one and it stays deleted (**Restore starter commands** brings it back). Import and export packs as JSON.
- **See your folders as a galaxy.** Work ▸ Map draws the terminal's folder as stars you can hover, fly into and act on; the trash is a black hole. See [Folder map](#folder-map).
- **Keep notes like chat messages.** The bubble in the corner (Ctrl+Shift+N) opens the notes in a window of their own, beside Cmdex; it holds formatted text, tasks, code with colours and images, encrypted in your library; find with match count, pin a note to a file on the map. See [Notes](#notes).
- **Share a terminal without its secrets.** **Masked log** (above the terminal) opens a second window that shows the terminal's output with passwords, keys, IP and MAC addresses, serial numbers, user and host names masked (`IP-1`, `SN-2`, `••••••`), ready for screen sharing while Cmdex's own window stays protected. Select text there and choose **Mask this too** to add a rule. The output is kept in memory only and erased when you close the tab. See [Masked log](#masked-log).
- **Filter a file.** **Filter a file** in the menu opens a window where you drop a text file (a config, a log) and see it next to a masked copy — the same masking as the terminal log (passwords, keys, IP and MAC addresses, serial numbers, user and host names). Turn kinds on or off for this file, select text to **mask this too**, then save the masked copy (`config.txt` → `config.masked.txt`) or copy it. The original stays in memory and is never written; only the masked copy is saved. See [Filter a file](#filter-a-file).
- **Test a website** (Windows and Linux). **Webdex** in the menu opens a browser whose every request and response is recorded, can be held and changed before it goes out (Intercept) and sent again (Repeater), in place of a separate intercepting proxy. It decodes, compares and maps what it recorded, flags weak spots passively, changes traffic by declared rules, records WebSocket messages, trusts your own devices' self-signed certificates one by one, and saves the session to a project file (encrypted with a password if you like). A request goes to the terminal as a `curl` or PowerShell command, or to the masked log; payloads come from your library. It never opens your database. See [Webdex](#webdex).
- **English and Vietnamese interface**, five color themes, self-update from GitHub releases (checksum-verified). **Settings** (the gear) can open Cmdex when you sign in to Windows or Linux; it is off until you turn it on. It also checks for a new version on demand (**Settings ▸ Updates**) and can turn the automatic check off.

### Install

- **Windows 10/11:** download `Cmdex-Windows-Setup-<version>.exe` from [Releases](https://github.com/thangkes/Cmdex/releases). It installs for your user only (no administrator rights) and, unless you untick it, adds Cmdex to your PATH so `cmdex` works in any new terminal; uninstalling takes it out again.
- **Linux (x86-64):** step by step below.

#### Linux: install the released program

The released program needs **WebKitGTK 4.1**: Ubuntu 22.04+, Debian 12+, Linux Mint 21+, Fedora, Arch, openSUSE, RHEL/Rocky/Alma 10. On RHEL/Rocky/Alma 9 or Ubuntu 20.04 (WebKitGTK 4.0 only), [build from source](#linux-build-from-source) instead.

**1. Libraries** — the one command for your distribution:

| Distribution | Command |
|---|---|
| Ubuntu, Debian, Linux Mint, Pop!_OS | `sudo apt install curl libwebkit2gtk-4.1-0` |
| Fedora, RHEL / Rocky / Alma 10 | `sudo dnf install curl webkit2gtk4.1` |
| Arch, Manjaro, EndeavourOS | `sudo pacman -S --needed curl webkit2gtk-4.1` |
| openSUSE Tumbleweed, Leap 15.6 | `sudo zypper install curl libwebkit2gtk-4_1-0` |

**2. Download, check, install** (no root; the program goes to `~/.local/bin`, with a menu entry):

```bash
VER=$(curl -fsSL https://api.github.com/repos/thangkes/Cmdex/releases/latest | sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p')
mkdir -p ~/cmdex-setup && cd ~/cmdex-setup
curl -fLO "https://github.com/thangkes/Cmdex/releases/download/v$VER/Cmdex-Linux-amd64-$VER.tar.gz"
curl -fLO "https://github.com/thangkes/Cmdex/releases/download/v$VER/SHA256SUMS.txt"
sha256sum -c --ignore-missing SHA256SUMS.txt
tar -xzf "Cmdex-Linux-amd64-$VER.tar.gz"
./install.sh
```

`sha256sum` must print `OK`; stop otherwise. `install.sh` then says which of the next steps your system still needs.

**3. After installing**

- Start Cmdex from the menu, or `cmdex` in a terminal. If the terminal says "command not found", add `~/.local/bin` to your PATH: `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.profile`, then open a new terminal.
- Serial consoles (Cisco console cable, USB-serial): `sudo usermod -aG dialout "$USER"` (Arch: `uucp` instead of `dialout`), then log out and in.
- A password keyring (Secret Service) keeps the key of your encrypted library and your connection passwords: GNOME Keyring is there on GNOME desktops (else install `gnome-keyring`); recent KDE Plasma's KWallet works too. Without one, Cmdex asks for a master password at each start and for connection passwords each time.
- Updates: Cmdex offers them itself; `cmdex --update` installs one at once.

**Uninstall**

```bash
rm -f ~/.local/bin/cmdex ~/.local/share/applications/cmdex.desktop ~/.config/autostart/cmdex.desktop ~/.local/share/icons/hicolor/512x512/apps/cmdex.png
rm -rf ~/.config/cmdex   # your library and settings: only if you want them gone too
```

### Security

- SSH servers are checked against `~/.ssh/known_hosts`. A new server shows its fingerprint before you trust it; a changed key is refused.
- Passwords and key passphrases are stored in the system keychain (Windows Credential Manager, Secret Service on Linux), never in the database.
- Collected commands have secrets masked before they are stored; collecting can be turned off per source.
- Help lookup never runs an unknown program: it reads `man` pages, PowerShell `Get-Help`, and `/?` only for Windows' own tools in System32.
- Updates are downloaded from this repository's releases and installed only when their SHA-256 matches the published `SHA256SUMS.txt`.
- JSON backups can be encrypted with a password of your choice, or kept plain; see [Moving to another computer](#moving-to-another-computer). Details in [SECURITY.md](SECURITY.md).
- Webdex never opens the database: its browser has a temporary profile deleted on close, its history stays in memory (or in a project file you save, encrypted if you give a password), it sees only the library commands you mark as payloads, and its HTTPS certificate authority is made in memory for each session and trusted by its own browser only, never added to the system's certificate store. See [Webdex](#webdex).
- Filter a file never opens the database: the file you drop stays in that window, in memory, and is forgotten when it closes; only the masked copy is written, and only to the file you choose. See [Filter a file](#filter-a-file).

### Build from source

Windows (Go 1.27+; the installer needs Inno Setup 6):

```sh
go test ./...
./scripts/build-windows.ps1
```

<a id="linux-build-from-source"></a>
#### Linux: build from source

One script does every step below (it asks for `sudo` only to install the libraries):

```bash
git clone https://github.com/thangkes/Cmdex.git && cd Cmdex
./scripts/build-linux.sh                 # --no-deps, --no-test, --no-install to skip steps
```

By hand, step by step:

**1. Libraries.** Wails (the window) is built with cgo against GTK 3 and WebKitGTK, so it needs a C compiler, `pkg-config` and their development files:

| Distribution | Command |
|---|---|
| Ubuntu 22.04+, Debian 12+, Mint 21+ | `sudo apt install build-essential pkg-config curl libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Ubuntu 20.04, Debian 11 | same, with `libwebkit2gtk-4.0-dev` |
| Fedora, RHEL / Rocky / Alma 10 | `sudo dnf install gcc pkgconf-pkg-config curl tar gzip 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)'` |
| RHEL / Rocky / Alma 9 | `sudo dnf config-manager --set-enabled crb`, then the line above with `'pkgconfig(webkit2gtk-4.0)'` |
| Arch, Manjaro, EndeavourOS | `sudo pacman -S --needed base-devel pkgconf curl gtk3 webkit2gtk-4.1` |
| openSUSE Tumbleweed, Leap 15.6 | `sudo zypper install gcc pkg-config curl tar gzip 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)'` |

The other Go libraries need nothing from the system to build: SSH, Telnet, serial ports, terminals and SQLite are pure Go. At run time the password keyring and the `dialout` group matter (see "After installing" above).

**2. Go**, the version in `go.mod` (distribution packages are often older), into your home folder, with its checksum checked:

```bash
GOV=$(sed -n 's/^go //p' go.mod)
curl -fLO "https://dl.google.com/go/go$GOV.linux-amd64.tar.gz"
echo "$(curl -fsSL "https://dl.google.com/go/go$GOV.linux-amd64.tar.gz.sha256")  go$GOV.linux-amd64.tar.gz" | sha256sum -c -
mkdir -p ~/.local/go-$GOV && tar -C ~/.local/go-$GOV --strip-components=1 -xzf go$GOV.linux-amd64.tar.gz
export PATH="$HOME/.local/go-$GOV/bin:$PATH" GOTOOLCHAIN=local
go version
```

**3. Go modules**, downloaded and checked against `go.sum`:

```bash
go mod download
go mod verify
```

**4. Test and build:**

```bash
go test ./...
go build -tags desktop,production,webkit2_41 -trimpath -buildvcs=false \
  -ldflags "-w -s -X github.com/thangkes/cmdex/internal/app.Version=$(cat VERSION)" -o dist/cmdex .
```

With WebKitGTK 4.0 (RHEL 9, Ubuntu 20.04): drop `,webkit2_41`, and add `-X github.com/thangkes/cmdex/internal/app.Updates=off` to the `-ldflags`. Released programs need 4.1, so such a build must not update itself; it updates by building again.

**5. Install** (as the released program: `~/.local/bin` and a menu entry):

```bash
cp build/appicon.png dist/cmdex.png
cp packaging/linux/cmdex.desktop packaging/linux/install.sh dist/
sh dist/install.sh
```

For interface work without the desktop shell: `CMDEX_DB=./tmp/cmdex.db go run ./tools/devserve`, then open http://127.0.0.1:34115.

### Moving to another computer

**Library ▸ Export…** saves a full backup (`.json`: commands, explanations, rules, synonyms, connections, collected lines, notes and their images, settings — never passwords) or a copy of the database file (`.db`). **Library ▸ Import…** loads either one, merging into your library or replacing it. **Settings ▸ Backups** does the same in one place, and can also back up only your notes or only your commands (with their explanations, synonyms and rules); those are merged in when restored, never replacing the library.

**With or without a password: you choose** (since 0.2.1). A full backup asks how to keep it:

- **With a password** (at least 8 characters, typed twice on the secure keypad), the backup is encrypted (AES-256-GCM, key from the password with Argon2id). It opens on any Windows or Linux computer, but only with that password; a forgotten password cannot be recovered. Import asks for it and lets you try again.
- **Without one**, it is plain JSON that anything can read (the file is readable by your account only): keep it as safe as the library itself.

A `.db` copy stays encrypted with this computer's key, so it imports only on the computer that made it; use a JSON backup to move.

From a terminal:

```
cmdex --export backup.json              # plain JSON
cmdex --export backup.json --password   # encrypted: the password is asked twice
cmdex --import backup.json [--replace]  # asks for the password if the file has one
```

Passwords are always asked, never given on the command line. The file format is described in [docs/backup-format.md](docs/backup-format.md).

### Folder map

**Work ▸ Map** draws the terminal's folder as a galaxy: the folder is the bright core, sub-folders are white stars, files are coloured dots (code, documents, media, data, programs).

- **Hover** a star for its type, size, date and path; the path from the core lights up. No need to aim: the nearest star is picked. **Find** traces a file by name.
- **Click a folder** to fly to it, and click again to make it the new core. Four layers are read at a time, so large drives stay light.
- **File actions** (right-click): open, show in the file manager, rename, new folder, copy the path.
- **Several at once**: Ctrl+click adds a star, Shift+drag chooses every star in a box; throw the whole group into the black hole with one confirmation.
- The map **opens where you left it**: the folder shown last is remembered (encrypted).
- **The black hole is the trash.** Drag a star into it and the file is stretched into a strand that winds into the hole, while it goes to the system trash (restorable). Deleting never bypasses the trash.
- **Commands for a file** come from your library (`python …`, `java -jar …`, `mvn package` for a `pom.xml`) and are pasted into the terminal.
- **Tree** arranges the same stars as branches, from the core on the left to the third layer on the right; switching between the two views morphs one into the other.

| The black hole | Galaxy ⇄ branches |
|---|---|
| <img src="docs/img/map-blackhole.gif" width="380" alt="A file star stretched into a strand and pulled into the black hole"> | <img src="docs/img/map-morph.gif" width="420" alt="The galaxy unrolling into branches and curling back"> |

<p align="center"><img src="docs/img/map-tree.png" width="720" alt="The tree view: branches from the core on the left, a hovered photo and its path traced"></p>

### Notes

The chat bubble in the corner (Ctrl+Shift+N) opens the notes in a **window of their own**, which you can place beside Cmdex or on another screen; clicking the bubble again brings it to the front. It has its own button and icon on the taskbar, but belongs to the Cmdex that opened it (no separate shortcut, and it closes with Cmdex): the notes stay in the same library and the same backups. Right-click a note to edit or copy it; delete sits apart, in the note's bottom corner, and asks first. It keeps notes like messages: text in any language with **bold**, *italic*, __underline__, ~~strike~~, ==highlight==, colours, headings, lists, tasks you can tick, quotes and code blocks, plus images you paste or drop. Commands and scripts in a note are coloured (PowerShell, bash, cmd, Python, JavaScript, Go, SQL, JSON, YAML…) and can only be copied, never run from there. **Find** marks every match, shows how many there are and steps through them with the arrows (accents and case ignored). A note can be pinned to the file or folder chosen on the map. Notes and their images are encrypted in your database and travel in backups.

**Terminal copy and paste**: right-click in a terminal to copy the selection or everything it holds, paste, select all or clear the screen. Ctrl+C copies when text is selected and interrupts otherwise; pasting several lines asks first.

### Masked log

Click **Masked log** above a terminal. The panel shows what was masked in this tab ("4 masked: IP addresses 1, secrets 1…"), lets you turn kinds of values on or off (secrets, private keys, IP, MAC, e-mail, serial numbers, user names, host names; domain names are off by default because they catch a lot), and add your own rules:

- **Text**: a piece of text, e.g. a customer's name;
- **Word after**: the word that follows a keyword, e.g. `site-code`;
- **Pattern (RE2)**: a regular expression; group 1, if there is one, is what gets masked.

A rule gives a name (`LABEL-1`) or hides the value (`••••••`). Every log is masked again when a rule changes. **Open the shared window** to get a window that receives only masked text: share that one. Select text in it and choose **Mask this too**. The real values behind `IP-1`, `HOST-2`… are listed only in the main window, after you ask. Masking by patterns is never complete: check the shared window before you share it.

### Filter a file

**Filter a file** (in the menu) opens a window that masks a whole file the way the masked log masks a terminal — for sharing a config or a log without its secrets. It works on Windows and Linux.

Drop a text file onto the window, use **Open file…**, or paste a log straight into the box (whichever you use, the other is hidden). The original is shown on the left, a masked copy on the right (with the masked parts highlighted, like the shared log window), and a count of what was masked ("masked 4: 1 e-mail, 1 IP…"). It uses the same categories and rules as the masked log; **What is masked** turns kinds on or off for this file only (it does not change your masked-log settings). Select text in either panel and right-click for **Copy** or **Mask this too** (masking hides that exact text everywhere, in this file only). **Clear** empties the window for a different file; dropping a new file also resets the previous one.

- **Save masked file** writes the masked copy next to the original name: `config.txt` → `config.masked.txt`, `server.log` → `server.masked.log`. Only the masked text is ever written.
- **Copy masked** puts the masked text on the clipboard.

The original file stays in this window, in memory, and is never written anywhere or sent anywhere; it is forgotten when you close the window. The window never opens your database. The left panel shows the real secrets, so do not share your screen while it is visible. Only text files are accepted (up to 8 MiB); masking by patterns is never complete, so read the masked copy before you share it.

### Webdex

<p align="center"><img src="docs/img/webdex.png" width="780" alt="Webdex: example.com open in the browser on the left; on the right the History tab lists its requests and shows the request headers, with tabs for Intercept, Repeater, Comparer, Decoder, Site map, Findings, Rules and Scope"></p>

**Webdex** (in the menu; Windows, and now Linux with WebKitGTK) is a window for testing websites you are allowed to test: a browser on the left, what it sends and receives on the right. Drag the bar between them, or put the browser in a window of its own (⧉) on another screen; Ctrl + / Ctrl − / Ctrl 0 change the text size of the right side.

- **History**: every request and response, filtered by host, path or status, with images, CSS and fonts hidden if you like; headers coloured, cookies and credentials marked, JSON indented.
- **Scope**: the hosts recorded (`example.com`, `*.example.com`); the address bar says whether the page open is in scope. Empty: everything is recorded. Edge's own background traffic is never recorded.
- **Intercept**: holds each request in scope before it goes out; edit it, then forward or drop it.
- **Repeater**: change a request and send it again, in as many tabs as you like.
- **To terminal**: the request as one command, PowerShell (`Invoke-WebRequest`) or `curl`, pasted into Cmdex's terminal for you to read and run. Its cookies and credentials are hidden in the log and never kept with collected commands; once run, the shell's own history may keep them.
- **Log to Cmdex**: the request and response added to a "Webdex" tab of the masked log.
- **Comparer**: two requests or two responses side by side, line by line (send them with **To Comparer**).
- **Decoder**: Base64, URL, HTML and hex, both ways, and JWTs (header, claims, dates; the signature is not checked). Select text in a request and click **Decode selection**.
- **Site map**: the paths seen, as a tree per host; click one to see its requests.
- **Findings**: passive checks on what was recorded, sending nothing: cookies without Secure/HttpOnly/SameSite, missing HSTS, CSP or framing protection, permissive CORS, software versions shown, credentials in addresses, passwords over plain HTTP, JWTs with `alg: none`, and a hint for a direct numeric id in an authenticated request (a possible IDOR, to check by hand). Each is a sign to look at, not a confirmed vulnerability.
- **Attack** (Intruder): mark positions in a request with `§…§`, give a payload list, and Webdex sends the request once per payload — in scope, rate-limited (1–50/s), confirmed first and stoppable — then sorts the answers by status or length and flags reflected payloads. At most 5000 requests a run.
- **Active checks**: on one request, a few crafted values per parameter look for an open redirect, a reflected value (sign of XSS) or a database error (sign of SQL injection) — the least that shows the sign, nothing more; in scope, rate-limited, confirmed first. Findings join the Findings tab.
- **Session handling** (optional): when a run meets a 401, Webdex sends a login request you configured once, reads the fresh token by a pattern, sets it on a header, and retries — only to a host in scope. Declared, no scripts; the token stays in memory.
- **Report**: save the findings (passive and active) as a Markdown report, grouped by kind, with a plain note of what the checks cover and do not.
- **HAR**: save the requests shown as a HAR file (for browsers' developer tools and other proxies), with cookies, credentials and secret parameters hidden, or complete.
- **Rules** (match and replace): change requests and responses on their way, for hosts in scope: a header added, replaced or removed, a text or an RE2 pattern replaced in a body. Declared rules only, never scripts; Repeater sends what you wrote.
- **WebSocket**: the messages of each WebSocket, both ways, under **Messages** (the first 5000 kept, text cut at 64 KB each).
- **Your devices** (cameras, routers, NAS with a self-signed certificate): Webdex refuses a certificate it cannot verify and shows its SHA-256 fingerprint; **Trust this device** accepts that certificate only, for that host and port only, once you have checked the fingerprint the device shows. The list is under **Scope**.
- **Projects** (📁): save the session (history, WebSocket messages, scope, rules, trusted devices, Repeater tabs) to a file you choose, encrypted with a password (Argon2id + AES-256-GCM) or not, and open it again later.
- **Payloads**: the **Payload ▾** button in Intercept, Repeater and Decoder inserts a command of your library whose category is `Payloads` (or tagged `payload`); Webdex sees those and nothing else of the library.
- Large downloads (over 16 MB) go straight through; their first 2 MB are kept.

The browser has a temporary profile (cookies, cache, history) deleted when Webdex closes; 🧹 deletes the cookies and storage at once. Its traffic goes through a proxy inside Webdex that listens on this computer only, with a certificate authority made in memory for this session: only Webdex's browser trusts it, nothing is added to the system's own certificate store. Webdex keeps its history in memory (or in the project files you save), never opens your database and can ask Cmdex for three things only: paste a command, add to the masked log, list the commands marked as payloads. What comes next: [Webdex roadmap](docs/webdex-roadmap.md).

### Packs

A pack is a JSON file of commands, explanations, synonyms and rules; texts may be plain strings or `{"en": "…", "vi": "…"}`. See [`packs/`](packs) for the starter packs. Library ▸ Import / Export moves your library between computers.

**Tool packs** (Library ▸ Tool packs) hold commands for programs such as nmap or python. They are built into Cmdex, so nothing is downloaded. Cmdex offers one when it finds its program on `PATH`; it only looks at file names and never runs the program. Turning a pack off removes its commands, but the ones you edited stay. See [`packs/tools/`](packs/tools) for the format and the tldr-pages converter. The Python, Java, Maven and Gradle packs are adapted from [tldr-pages](https://github.com/tldr-pages/tldr) ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)), with a Vietnamese translation added. The Nmap pack is written from Nmap's own help: common scans with every option explained; loud, intrusive or spoofing scans carry a **Warning** label (dos scripts **Critical**), and nothing is blocked.

License: [MIT](LICENSE).

---

## Tiếng Việt

### Cmdex làm gì

- **Tìm lệnh bằng cách hỏi.** Gõ việc cần làm — "xem cổng đang mở", "khởi động lại dịch vụ", có dấu hay không dấu đều được — Cmdex liệt kê lệnh trong thư viện từ liên quan nhất đến ít nhất, ưu tiên lệnh hợp với phiên đang mở.
- **Dựng lệnh.** Mỗi lệnh là một mẫu có `{tham số}`; điền vào là thấy ngay dòng lệnh hoàn chỉnh.
- **Dán rồi mới chạy.** Nút ▶ dán lệnh vào terminal đang chọn — shell trên máy (PowerShell, bash…), máy chủ SSH, thiết bị Telnet hay cổng COM — và bạn tự nhấn Enter. Lệnh thay đổi hệ thống có nhãn **Cảnh báo**, lệnh có thể xóa dữ liệu hoặc ngắt dịch vụ có nhãn **Critical**.
- **Cả thiết bị mạng.** Có sẵn lệnh cho switch/router **Cisco IOS/IOS-XE** và tường lửa **pfSense**. Chọn loại thiết bị cho kết nối thì lệnh của thiết bị đó lên đầu; lệnh Cisco được giải nghĩa từng từ khóa, kể cả viết tắt (`sh ip int br`, `conf t`).
- **Hiểu mọi dòng lệnh.** Dán một lệnh vào, Cmdex vẽ lệnh đó với từng phần được ghi chú — chương trình, tùy chọn, giá trị, toán tử — có mũi tên chỉ vào đúng chỗ. Tùy chọn ghép như `-ano`, `-tulpn` được tách từng chữ. Giải nghĩa lấy từ thư viện của bạn và từ trợ giúp có sẵn trên máy (`man`, `Get-Help`, `/?`).
- **Tự thu thập khi bạn làm việc.** Cmdex đọc lịch sử shell và các lệnh chạy qua nó, **che mật khẩu/token trước tiên**, đổi giá trị (IP, tên máy, cổng, đường dẫn, số) thành tham số, gộp những dòng chỉ khác giá trị, phân loại theo quy tắc của bạn, và chờ bạn duyệt rồi mới đưa vào thư viện. Mọi lệnh đều được thu thập, kể cả `cd`, `dir`, `ls`: thư mục bạn vào được đổi thành `{path}`, nên `cd Desktop` và `cd D:\Work` gộp chung một mẫu. Có thể bật tự gộp: lệnh giống một lệnh trong thư viện từ mức bạn chọn (50, 75, 85 hoặc 100%) được gộp luôn vào lệnh đó; lệnh mới vẫn luôn chờ bạn duyệt. Nhật ký thu thập xoá được bất cứ lúc nào, hoặc tự xoá sau 7, 30, 90 ngày.
- **Thư viện của bạn, theo môi trường của bạn.** Hai file SQLite trên máy, được đọc gộp thành một thư viện:
  - **database của bạn** (`%APPDATA%\Cmdex\cmdex.db`, `~/.config/cmdex/cmdex.db`): lệnh bạn thêm, thu thập hay sửa, kết nối và cài đặt. Cập nhật không bao giờ đụng vào. Dữ liệu nhạy cảm trong đó (kết nối, lệnh của bạn, nhật ký thu thập) được **mã hóa**, khóa nằm trong kho bảo mật của hệ điều hành.
  - **lệnh mẫu** (`cmdex-defaults-….db`, nằm cạnh file trên): khoảng 100 lệnh Windows và Linux thông dụng kèm giải nghĩa, dựng từ các gói lệnh có sẵn trong chương trình và được làm mới mỗi lần cập nhật.

  Sửa một lệnh mẫu thì nó thành bản của riêng bạn, các bản cập nhật không đè lên; xoá thì nó không tự quay lại (nút **Khôi phục lệnh mẫu** đưa lại). Nhập/xuất gói lệnh dạng JSON.
- **Thư mục thành thiên hà.** Làm việc ▸ Bản đồ vẽ thư mục của terminal thành các vì sao để rê chuột, bay vào và thao tác; thùng rác là một hố đen. Xem [Bản đồ thư mục](#bản-đồ-thư-mục).
- **Ghi chú như nhắn tin.** Bong bóng chat ở góc (Ctrl+Shift+N) mở ghi chú trong một cửa sổ riêng cạnh Cmdex; lưu chữ có định dạng, việc cần làm, code tô màu và ảnh, được mã hoá trong thư viện; tìm có đếm số kết quả, gắn ghi chú với file trên bản đồ. Xem [Ghi chú](#ghi-chú).
- **Kiểm thử trang web** (Windows và Linux). **Webdex** trên menu mở một trình duyệt mà mọi request và response đều được ghi lại, có thể giữ lại và sửa trước khi gửi đi (Intercept) và gửi lại (Repeater), thay cho một proxy chặn bắt riêng. Nó giải mã, so sánh và vẽ site map từ những gì đã ghi, phát hiện điểm yếu một cách thụ động, sửa lưu lượng theo luật khai báo, ghi tin nhắn WebSocket, tin chứng chỉ tự ký của từng thiết bị của bạn, và lưu phiên làm việc thành file dự án (có thể mã hoá bằng mật khẩu). Một request có thể đưa sang terminal thành lệnh `curl` hoặc PowerShell, hoặc sang log đã che; payload lấy từ thư viện của bạn. Webdex không bao giờ mở database. Xem [Webdex](#webdex-1).
- **Chia sẻ terminal mà không lộ bí mật.** **Log đã che** (phía trên terminal) mở một cửa sổ thứ hai hiện đầu ra của terminal với mật khẩu, khoá, địa chỉ IP và MAC, số serial, tên người dùng và tên máy đã được che (`IP-1`, `SN-2`, `••••••`), sẵn để chia sẻ màn hình trong khi cửa sổ chính của Cmdex vẫn được bảo vệ. Bôi đen chữ ở đó rồi chọn **Che thêm đoạn này** để thêm luật. Đầu ra chỉ nằm trong bộ nhớ và bị xoá khi đóng tab. Xem [Log đã che](#log-đã-che).
- **Lọc một file.** **Lọc file** trên menu mở một cửa sổ để bạn kéo một file văn bản (file cấu hình, file log) vào và xem nó cạnh bản đã che — cùng cách che như log terminal (mật khẩu, khoá, địa chỉ IP và MAC, số serial, tên người dùng và tên máy). Bật/tắt từng loại cho riêng file này, bôi đen để **che thêm đoạn này**, rồi lưu bản đã che (`config.txt` → `config.masked.txt`) hoặc copy. Bản gốc chỉ nằm trong bộ nhớ, không bao giờ ghi ra; chỉ bản đã che mới được lưu. Xem [Lọc file](#lọc-file).
- **Giao diện tiếng Việt và tiếng Anh**, 5 theme màu, tự cập nhật từ GitHub (có kiểm tra mã băm). **Cài đặt** (bánh răng) cho phép mở Cmdex khi đăng nhập Windows hoặc Linux; mặc định tắt cho đến khi bạn bật. Ở đó còn kiểm tra bản mới khi bạn bấm (**Cài đặt ▸ Cập nhật**) và tắt được việc tự kiểm tra.

### Cài đặt

- **Windows 10/11:** tải `Cmdex-Windows-Setup-<phiên bản>.exe` ở [Releases](https://github.com/thangkes/Cmdex/releases). Cài cho riêng tài khoản của bạn, không cần quyền Administrator, và (nếu bạn không bỏ chọn) thêm Cmdex vào PATH để gõ `cmdex` trong mọi terminal mở sau đó; gỡ cài đặt sẽ bỏ ra.
- **Linux (x86-64):** làm theo từng bước dưới đây.

#### Linux: cài bản phát hành

Bản phát hành cần **WebKitGTK 4.1**: Ubuntu 22.04+, Debian 12+, Linux Mint 21+, Fedora, Arch, openSUSE, RHEL/Rocky/Alma 10. Với RHEL/Rocky/Alma 9 hoặc Ubuntu 20.04 (chỉ có WebKitGTK 4.0), hãy [build từ mã nguồn](#linux-build-tu-ma-nguon).

**1. Thư viện** — chạy đúng một lệnh theo distro của bạn:

| Distro | Lệnh |
|---|---|
| Ubuntu, Debian, Linux Mint, Pop!_OS | `sudo apt install curl libwebkit2gtk-4.1-0` |
| Fedora, RHEL / Rocky / Alma 10 | `sudo dnf install curl webkit2gtk4.1` |
| Arch, Manjaro, EndeavourOS | `sudo pacman -S --needed curl webkit2gtk-4.1` |
| openSUSE Tumbleweed, Leap 15.6 | `sudo zypper install curl libwebkit2gtk-4_1-0` |

**2. Tải, kiểm tra, cài** (không cần root; chương trình nằm ở `~/.local/bin`, có thêm vào menu):

```bash
VER=$(curl -fsSL https://api.github.com/repos/thangkes/Cmdex/releases/latest | sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p')
mkdir -p ~/cmdex-setup && cd ~/cmdex-setup
curl -fLO "https://github.com/thangkes/Cmdex/releases/download/v$VER/Cmdex-Linux-amd64-$VER.tar.gz"
curl -fLO "https://github.com/thangkes/Cmdex/releases/download/v$VER/SHA256SUMS.txt"
sha256sum -c --ignore-missing SHA256SUMS.txt
tar -xzf "Cmdex-Linux-amd64-$VER.tar.gz"
./install.sh
```

`sha256sum` phải in ra `OK`; nếu không thì dừng lại. Sau đó `install.sh` sẽ báo máy bạn còn thiếu bước nào bên dưới.

**3. Sau khi cài**

- Mở Cmdex từ menu, hoặc gõ `cmdex` trong terminal. Nếu báo "command not found", thêm `~/.local/bin` vào PATH: `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.profile`, rồi mở terminal mới.
- Cổng COM (cáp console Cisco, USB-serial): `sudo usermod -aG dialout "$USER"` (Arch dùng `uucp` thay cho `dialout`), rồi đăng xuất và đăng nhập lại.
- Kho mật khẩu (Secret Service) giữ khóa của thư viện đã mã hóa và mật khẩu kết nối: desktop GNOME có sẵn GNOME Keyring (nếu không thì cài gói `gnome-keyring`); KWallet của KDE Plasma bản mới cũng dùng được. Không có thì Cmdex hỏi mật khẩu chính mỗi lần mở, và hỏi mật khẩu kết nối mỗi lần dùng.
- Cập nhật: Cmdex tự báo khi có bản mới; `cmdex --update` để cài ngay.

**Gỡ cài đặt**

```bash
rm -f ~/.local/bin/cmdex ~/.local/share/applications/cmdex.desktop ~/.config/autostart/cmdex.desktop ~/.local/share/icons/hicolor/512x512/apps/cmdex.png
rm -rf ~/.config/cmdex   # thư viện và cài đặt của bạn: chỉ xóa khi muốn bỏ luôn
```

<a id="linux-build-tu-ma-nguon"></a>
#### Linux: build từ mã nguồn

Một script làm hết các bước bên dưới (chỉ hỏi `sudo` khi cài thư viện):

```bash
git clone https://github.com/thangkes/Cmdex.git && cd Cmdex
./scripts/build-linux.sh                 # --no-deps, --no-test, --no-install để bỏ bớt bước
```

Làm tay từng bước:

**1. Thư viện.** Wails (phần cửa sổ) build bằng cgo với GTK 3 và WebKitGTK, nên cần trình biên dịch C, `pkg-config` và gói phát triển của chúng:

| Distro | Lệnh |
|---|---|
| Ubuntu 22.04+, Debian 12+, Mint 21+ | `sudo apt install build-essential pkg-config curl libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Ubuntu 20.04, Debian 11 | như trên, thay bằng `libwebkit2gtk-4.0-dev` |
| Fedora, RHEL / Rocky / Alma 10 | `sudo dnf install gcc pkgconf-pkg-config curl tar gzip 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)'` |
| RHEL / Rocky / Alma 9 | `sudo dnf config-manager --set-enabled crb`, rồi lệnh như trên với `'pkgconfig(webkit2gtk-4.0)'` |
| Arch, Manjaro, EndeavourOS | `sudo pacman -S --needed base-devel pkgconf curl gtk3 webkit2gtk-4.1` |
| openSUSE Tumbleweed, Leap 15.6 | `sudo zypper install gcc pkg-config curl tar gzip 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)'` |

Các thư viện Go còn lại không cần gì từ hệ thống khi build: SSH, Telnet, cổng COM, terminal và SQLite đều viết bằng Go thuần. Lúc chạy thì cần kho mật khẩu và nhóm `dialout` (xem "Sau khi cài" ở trên).

**2. Go** đúng phiên bản ghi trong `go.mod` (gói Go của distro thường cũ hơn), cài vào thư mục home, có kiểm tra checksum:

```bash
GOV=$(sed -n 's/^go //p' go.mod)
curl -fLO "https://dl.google.com/go/go$GOV.linux-amd64.tar.gz"
echo "$(curl -fsSL "https://dl.google.com/go/go$GOV.linux-amd64.tar.gz.sha256")  go$GOV.linux-amd64.tar.gz" | sha256sum -c -
mkdir -p ~/.local/go-$GOV && tar -C ~/.local/go-$GOV --strip-components=1 -xzf go$GOV.linux-amd64.tar.gz
export PATH="$HOME/.local/go-$GOV/bin:$PATH" GOTOOLCHAIN=local
go version
```

**3. Module Go**: tải về và đối chiếu với `go.sum`:

```bash
go mod download
go mod verify
```

**4. Test và build:**

```bash
go test ./...
go build -tags desktop,production,webkit2_41 -trimpath -buildvcs=false \
  -ldflags "-w -s -X github.com/thangkes/cmdex/internal/app.Version=$(cat VERSION)" -o dist/cmdex .
```

Với WebKitGTK 4.0 (RHEL 9, Ubuntu 20.04): bỏ `,webkit2_41` và thêm `-X github.com/thangkes/cmdex/internal/app.Updates=off` vào `-ldflags`. Bản phát hành cần 4.1, nên bản build này không được tự cập nhật; muốn cập nhật thì build lại.

**5. Cài** (giống bản phát hành: `~/.local/bin` và thêm vào menu):

```bash
cp build/appicon.png dist/cmdex.png
cp packaging/linux/cmdex.desktop packaging/linux/install.sh dist/
sh dist/install.sh
```

### Bảo mật

- Máy chủ SSH được đối chiếu với `~/.ssh/known_hosts`. Máy chủ mới hiện vân tay để bạn xác nhận; khóa bị thay đổi thì Cmdex từ chối kết nối.
- Mật khẩu và passphrase lưu trong kho bảo mật của hệ điều hành (Windows Credential Manager, Secret Service trên Linux), không bao giờ nằm trong database.
- Lệnh thu thập được che bí mật trước khi lưu; tắt được từng nguồn thu thập.
- Tra trợ giúp không bao giờ chạy chương trình lạ: chỉ đọc `man`, `Get-Help` của PowerShell, và `/?` với công cụ hệ thống của Windows trong System32.
- Bản cập nhật tải từ Releases của repo này và chỉ được cài khi mã SHA-256 khớp với `SHA256SUMS.txt` đã công bố.
- Bản sao lưu JSON có thể mã hoá bằng mật khẩu bạn đặt, hoặc để dạng thường; xem [Chuyển sang máy khác](#chuyển-sang-máy-khác). Chi tiết trong [SECURITY.md](SECURITY.md).
- Webdex không bao giờ mở database: trình duyệt của nó dùng hồ sơ tạm bị xoá khi đóng, lịch sử chỉ nằm trong bộ nhớ (hoặc trong file dự án bạn lưu, có mã hoá nếu đặt mật khẩu), nó chỉ thấy các lệnh trong thư viện được đánh dấu là payload, CA để đọc HTTPS được tạo trong bộ nhớ cho từng phiên và chỉ trình duyệt của Webdex tin, không bao giờ được thêm vào kho chứng chỉ của hệ thống. Xem [Webdex](#webdex-1).
- Lọc file không bao giờ mở database: file bạn kéo vào chỉ nằm trong cửa sổ đó, trong bộ nhớ, và bị quên khi đóng; chỉ bản đã che được ghi ra, và chỉ ghi vào đúng file bạn chọn. Xem [Lọc file](#lọc-file).

### Chuyển sang máy khác

**Thư viện lệnh ▸ Xuất…** lưu bản sao lưu đầy đủ (`.json`: lệnh, giải nghĩa, quy tắc, từ đồng nghĩa, kết nối, lệnh thu thập, ghi chú kèm ảnh, cài đặt — không bao giờ có mật khẩu) hoặc bản chép file database (`.db`). **Thư viện lệnh ▸ Nhập…** nạp lại một trong hai, chọn gộp hoặc thay thế toàn bộ. **Cài đặt ▸ Sao lưu** gom các việc này vào một chỗ, và còn sao lưu được riêng ghi chú hoặc riêng lệnh (kèm giải nghĩa, từ đồng nghĩa và quy tắc); bản sao lưu riêng phần đó khi khôi phục chỉ được gộp vào, không bao giờ thay thế cả thư viện.

**Có hay không mật khẩu: bạn chọn** (từ 0.2.1). Khi sao lưu đầy đủ, Cmdex hỏi bạn muốn giữ file thế nào:

- **Có mật khẩu** (ít nhất 8 ký tự, gõ hai lần trên bàn phím bảo mật): bản sao lưu được mã hoá (AES-256-GCM, khoá sinh từ mật khẩu bằng Argon2id). Mở được trên mọi máy Windows hay Linux, nhưng chỉ khi có đúng mật khẩu; quên mật khẩu thì không khôi phục được. Lúc nhập, Cmdex hỏi mật khẩu và cho nhập lại nếu sai.
- **Không mật khẩu**: file JSON thường, ai mở cũng đọc được (file chỉ tài khoản của bạn đọc được): hãy giữ nó cẩn thận như chính thư viện.

Bản chép `.db` vẫn mã hoá bằng khoá của máy này nên chỉ nhập lại được trên chính máy đã tạo ra nó; muốn chuyển máy thì dùng bản sao lưu JSON.

Dùng dòng lệnh:

```
cmdex --export backup.json              # JSON thường
cmdex --export backup.json --password   # mã hoá: hỏi mật khẩu hai lần
cmdex --import backup.json [--replace]  # tự hỏi mật khẩu nếu file có đặt
```

Mật khẩu luôn được hỏi, không bao giờ ghi trên dòng lệnh. Cấu trúc file mô tả trong [docs/backup-format.md](docs/backup-format.md).

### Bản đồ thư mục

**Làm việc ▸ Bản đồ** vẽ thư mục của terminal thành một thiên hà: thư mục là lõi sáng, thư mục con là sao trắng, file là các chấm màu (code, tài liệu, ảnh/video, dữ liệu, chương trình).

- **Rê chuột** vào ngôi sao để xem loại, dung lượng, ngày sửa và đường dẫn; đường đi từ lõi sẽ sáng lên. Không cần trỏ trúng, Cmdex tự bắt ngôi sao gần nhất. Ô **Tìm** giúp truy vết file theo tên.
- **Bấm thư mục** để bay tới, bấm lần nữa để nó thành lõi mới. Mỗi lần chỉ đọc 4 lớp nên ổ lớn vẫn nhẹ.
- **Thao tác file** (chuột phải): mở, hiện trong Explorer, đổi tên, tạo thư mục, chép đường dẫn.
- **Nhiều file cùng lúc**: Ctrl+bấm để thêm từng ngôi sao, Shift+kéo để chọn mọi sao trong khung; ném cả nhóm vào hố đen chỉ với một lần xác nhận.
- Bản đồ **mở lại đúng chỗ bạn đang làm**: thư mục xem lần cuối được nhớ (mã hoá).
- **Hố đen là Thùng rác.** Kéo ngôi sao thả vào hố đen: file bị kéo thành sợi xoắn vào hố đen, còn thực tế là vào Thùng rác của hệ điều hành (khôi phục được). Không bao giờ xoá vĩnh viễn.
- **Lệnh cho file** lấy từ thư viện (`python …`, `java -jar …`, `mvn package` cho `pom.xml`) và được dán vào terminal.
- **Cây thư mục** xếp chính các ngôi sao đó thành nhánh, từ lõi bên trái sang lớp thứ ba bên phải; chuyển qua lại giữa hai chế độ có hiệu ứng thiên hà duỗi thành nhánh và cuộn lại.

| Hố đen | Ngân hà ⇄ nhánh |
|---|---|
| <img src="docs/img/map-blackhole.gif" width="380" alt="Ngôi sao file bị kéo thành sợi và hút vào hố đen"> | <img src="docs/img/map-morph.gif" width="420" alt="Thiên hà duỗi thành nhánh rồi cuộn lại"> |

<p align="center"><img src="docs/img/map-tree.png" width="720" alt="Chế độ cây: các nhánh từ lõi bên trái, một ảnh đang được rê chuột và truy vết"></p>

### Ghi chú

Bong bóng chat ở góc (Ctrl+Shift+N) mở ghi chú trong **một cửa sổ riêng**, đặt cạnh Cmdex hay sang màn hình khác tuỳ ý; bấm bong bóng lần nữa sẽ đưa cửa sổ đó lên trước. Cửa sổ này thuộc về Cmdex đã mở nó (không có icon hay shortcut riêng, đóng Cmdex là đóng theo): ghi chú vẫn nằm trong cùng thư viện và cùng bản sao lưu. Ghi chú được lưu như tin nhắn: chữ ngôn ngữ nào cũng được, có **đậm**, *nghiêng*, __gạch chân__, ~~gạch ngang~~, ==tô sáng==, chữ màu, tiêu đề, danh sách, việc cần làm tick được, trích dẫn và khối code, cùng ảnh dán hoặc kéo thả vào. Lệnh và script trong ghi chú được tô màu (PowerShell, bash, cmd, Python, JavaScript, Go, SQL, JSON, YAML…) và chỉ sao chép được, không bao giờ chạy từ đó. Ô **Tìm** tô sáng mọi chỗ khớp, hiện số kết quả và dùng mũi tên để rà lần lượt (không phân biệt dấu và hoa thường). Ghi chú có thể gắn với file hay thư mục đang chọn trên bản đồ. Ghi chú và ảnh được mã hoá trong database của bạn và có trong bản sao lưu.

**Sao chép và dán trong terminal**: chuột phải trong terminal để sao chép đoạn đang chọn hoặc toàn bộ nội dung, dán, chọn tất cả hoặc xoá màn hình. Ctrl+C sao chép khi đang bôi đen và ngắt lệnh khi không; dán nhiều dòng sẽ được hỏi lại trước.

### Webdex

<p align="center"><img src="docs/img/webdex.png" width="780" alt="Webdex: example.com mở trong trình duyệt bên trái; bên phải tab History liệt kê các request và hiện header của request, cùng các tab Intercept, Repeater, Comparer, Decoder, Site map, Findings, Rules và Scope"></p>

**Webdex** (trên menu; Windows, và nay cả Linux với WebKitGTK) là cửa sổ để kiểm thử những trang web bạn được phép kiểm thử: trình duyệt bên trái, những gì nó gửi và nhận bên phải. Kéo thanh ở giữa để đổi tỉ lệ, hoặc tách trình duyệt ra cửa sổ riêng (⧉) sang màn hình khác; Ctrl + / Ctrl − / Ctrl 0 đổi cỡ chữ của phần bên phải.

- **Lịch sử**: mọi request và response, lọc theo host, đường dẫn hoặc mã, có thể ẩn ảnh, CSS và font; header được tô màu, cookie và thông tin đăng nhập được đánh dấu, JSON được thụt lề.
- **Phạm vi**: các host được ghi (`example.com`, `*.example.com`); thanh địa chỉ cho biết trang đang mở có nằm trong phạm vi không. Để trống: ghi tất cả. Lưu lượng nền của Edge không bao giờ được ghi.
- **Intercept**: giữ từng request trong phạm vi trước khi gửi đi; sửa rồi gửi tiếp hoặc huỷ.
- **Repeater**: sửa một request và gửi lại, bao nhiêu tab tuỳ ý.
- **Sang terminal**: request thành một lệnh, PowerShell (`Invoke-WebRequest`) hoặc `curl`, dán vào terminal của Cmdex để bạn đọc rồi tự chạy. Cookie và thông tin đăng nhập trong đó được che trong log và không bao giờ được lưu cùng các lệnh thu thập; khi đã chạy, lịch sử của chính shell có thể giữ chúng.
- **Log sang Cmdex**: request và response được thêm vào tab "Webdex" của log đã che.
- **So sánh**: hai request hoặc hai response, so từng dòng (gửi sang bằng **Sang So sánh**).
- **Decoder**: Base64, URL, HTML và hex, cả hai chiều, và JWT (header, claim, ngày giờ; không kiểm tra chữ ký). Bôi đen chữ trong request rồi bấm **Giải mã đoạn chọn**.
- **Site map**: các đường dẫn đã thấy, dạng cây theo từng host; bấm vào một mục để xem các request của nó.
- **Phát hiện**: kiểm tra thụ động trên những gì đã ghi, không gửi thêm gì: cookie thiếu Secure/HttpOnly/SameSite, thiếu HSTS, CSP hoặc chống nhúng khung, CORS quá lỏng, lộ phiên bản phần mềm, thông tin đăng nhập trong URL, mật khẩu gửi qua HTTP thường, JWT `alg: none`, và dấu hiệu khi một request có xác thực gọi tài nguyên bằng ID số trực tiếp (có thể IDOR, cần tự kiểm). Mỗi mục là dấu hiệu cần xem lại, chưa phải lỗ hổng đã xác nhận.
- **Tấn công** (Intruder): đánh dấu vị trí trong request bằng `§…§`, đưa một danh sách payload, Webdex gửi request mỗi payload một lần — trong phạm vi, có giới hạn tốc độ (1–50/giây), xác nhận trước và dừng được — rồi sắp các phản hồi theo mã hoặc độ dài và cờ payload bị phản chiếu. Tối đa 5000 request mỗi lần chạy.
- **Kiểm tra chủ động**: trên một request, vài giá trị thử cho mỗi tham số để tìm open redirect, giá trị bị phản chiếu (dấu hiệu XSS) hoặc lỗi database (dấu hiệu SQL injection) — chỉ gửi đủ để lộ dấu hiệu, không hơn; trong phạm vi, giới hạn tốc độ, xác nhận trước. Phát hiện vào chung tab Phát hiện.
- **Phiên đăng nhập** (tuỳ chọn): khi một lần chạy gặp 401, Webdex gửi request đăng nhập bạn cấu hình một lần, lấy token mới theo mẫu, đặt vào một header rồi thử lại — chỉ tới host trong phạm vi. Khai báo, không script; token chỉ nằm trong bộ nhớ.
- **Báo cáo**: lưu các phát hiện (thụ động và chủ động) thành báo cáo Markdown, nhóm theo loại, kèm ghi chú thẳng về những gì các kiểm tra có và không bao phủ.
- **HAR**: lưu các request đang hiện thành file HAR (dùng được trong công cụ dành cho nhà phát triển của trình duyệt và các proxy khác), có che cookie, thông tin đăng nhập và tham số bí mật, hoặc đầy đủ.
- **Luật sửa** (match and replace): sửa request và response trên đường đi, cho các host trong phạm vi: thêm, thay hoặc xoá một header, thay một đoạn chữ hoặc mẫu RE2 trong nội dung. Chỉ là luật khai báo, không bao giờ là script; Repeater gửi đúng như bạn viết.
- **WebSocket**: tin nhắn của từng WebSocket, cả hai chiều, trong mục **Tin nhắn** (giữ 5000 tin đầu, mỗi tin cắt ở 64 KB).
- **Thiết bị của bạn** (camera, router, NAS dùng chứng chỉ tự ký): Webdex từ chối chứng chỉ không xác minh được và hiện dấu vân tay SHA-256 của nó; **Tin thiết bị này** chỉ chấp nhận đúng chứng chỉ đó, cho đúng host và cổng đó, sau khi bạn đã đối chiếu với dấu vân tay thiết bị hiện. Danh sách nằm trong **Phạm vi**.
- **Dự án** (📁): lưu phiên làm việc (lịch sử, tin nhắn WebSocket, phạm vi, luật sửa, thiết bị đã tin, các tab Repeater) vào file bạn chọn, có mã hoá bằng mật khẩu (Argon2id + AES-256-GCM) hoặc không, rồi mở lại sau.
- **Payload**: nút **Payload ▾** trong Intercept, Repeater và Decoder chèn một lệnh trong thư viện có category `Payloads` (hoặc tag `payload`); Webdex chỉ thấy những lệnh đó, không thấy gì khác của thư viện.
- File tải lớn (trên 16 MB) đi thẳng qua; 2 MB đầu được giữ lại.

Trình duyệt dùng một hồ sơ tạm (cookie, cache, lịch sử), bị xoá khi đóng Webdex; nút 🧹 xoá cookie và bộ nhớ trang ngay lập tức. Lưu lượng của nó đi qua một proxy bên trong Webdex, chỉ nghe trên máy này, với một CA tạo trong bộ nhớ cho riêng phiên đó: chỉ trình duyệt của Webdex tin nó, không có gì được thêm vào kho chứng chỉ của hệ thống. Webdex giữ lịch sử trong bộ nhớ (hoặc trong file dự án bạn lưu), không bao giờ mở database của bạn và chỉ được nhờ Cmdex ba việc: dán một lệnh, thêm vào log đã che, liệt kê các lệnh được đánh dấu là payload. Các giai đoạn tiếp theo: [lộ trình Webdex](docs/webdex-roadmap.md#tiếng-việt).

### Log đã che

Bấm **Log đã che** phía trên terminal. Bảng này cho biết tab hiện tại đã che những gì ("đã che 4: địa chỉ IP 1, bí mật 1…"), cho bật/tắt từng loại (bí mật, khoá riêng, IP, MAC, email, số serial, tên người dùng, tên máy; tên miền mặc định tắt vì bắt quá nhiều), và thêm luật của bạn:

- **Đoạn chữ**: một đoạn chữ, vd. tên khách hàng;
- **Từ đứng sau**: từ đứng sau một từ khoá, vd. `site-code`;
- **Mẫu (RE2)**: biểu thức chính quy; nhóm 1 (nếu có) là phần bị che.

Mỗi luật đặt tên thay thế (`NHAN-1`) hoặc ẩn hẳn (`••••••`). Đổi luật là mọi log được che lại từ đầu. **Mở cửa sổ chia sẻ** để có một cửa sổ chỉ nhận chữ đã che: hãy chia sẻ cửa sổ đó. Bôi đen chữ trong đó rồi chọn **Che thêm đoạn này**. Giá trị thật đằng sau `IP-1`, `HOST-2`… chỉ hiện ở cửa sổ chính, khi bạn yêu cầu. Che theo mẫu không bao giờ đủ 100%: hãy xem lại cửa sổ chia sẻ trước khi chia sẻ.

### Lọc file

**Lọc file** (trên menu) mở một cửa sổ che cả một file, giống như log đã che che đầu ra terminal — để chia sẻ một file cấu hình hay file log mà không lộ bí mật. Chạy được trên cả Windows và Linux.

Kéo một file văn bản vào cửa sổ, dùng **Mở file…**, hoặc dán thẳng log vào ô (dùng cách nào thì cách kia ẩn đi). Bản gốc hiện bên trái, bản đã che bên phải (các chỗ đã che được tô nổi, giống cửa sổ log chia sẻ), kèm số đếm đã che gì ("đã che 4: 1 email, 1 IP…"). Nó dùng đúng các loại và luật của log đã che; mục **Che những gì** cho bật/tắt từng loại chỉ cho riêng file này (không đổi cấu hình log đã che của bạn). Bôi đen chữ ở một trong hai khung rồi chuột phải để chọn **Copy** hoặc **Che cả cái này** (che sẽ ẩn đúng đoạn đó ở mọi nơi, chỉ trong file này). Nút **Xóa** dọn cửa sổ để nạp file khác; kéo file mới cũng tự reset file cũ.

- **Lưu file đã che** ghi bản đã che theo tên cũ: `config.txt` → `config.masked.txt`, `server.log` → `server.masked.log`. Chỉ bản đã che được ghi ra.
- **Copy bản đã che** đưa chữ đã che vào clipboard.

File gốc chỉ nằm trong cửa sổ này, trong bộ nhớ, không bao giờ được ghi ra đâu hay gửi đi đâu; nó bị quên khi bạn đóng cửa sổ. Cửa sổ này không bao giờ mở database. Khung bên trái hiện bí mật thật, nên đừng chia sẻ màn hình khi nó đang hiện. Chỉ nhận file văn bản (tối đa 8 MiB); che theo mẫu không bao giờ đủ 100%, nên hãy đọc lại bản đã che trước khi chia sẻ.

### Gói công cụ

**Thư viện lệnh ▸ Gói công cụ** chứa lệnh cho các chương trình như nmap, python. Các gói có sẵn trong Cmdex nên không tải gì về. Cmdex gợi ý một gói khi thấy chương trình đó trong `PATH`. Nó chỉ xem tên file, không chạy chương trình. Tắt gói sẽ bỏ các lệnh của gói, nhưng lệnh bạn đã sửa vẫn được giữ. Định dạng gói và công cụ chuyển từ tldr-pages xem ở [`packs/tools/`](packs/tools). Các gói Python, Java, Maven, Gradle được chuyển thể từ [tldr-pages](https://github.com/tldr-pages/tldr) ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)) và dịch thêm tiếng Việt. Gói Nmap được viết dựa trên phần trợ giúp của chính Nmap: các kiểu quét hay dùng, giải nghĩa từng tuỳ chọn; kiểu quét ồn, có tính xâm nhập hoặc giả mạo được gắn nhãn **Warning** (script dos là **Critical**), không lệnh nào bị chặn.

Giấy phép: [MIT](LICENSE).
