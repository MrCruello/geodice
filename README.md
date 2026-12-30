# geodice

Any place on Earth, to the metre, in six words from the
[EFF diceware list](https://www.eff.org/dice).

    48.8583701, 2.2944813   =   unrivaled spirits undercoat energetic flaccid playtime

* **Same precision everywhere.** Equal squares of about 0.95 × 0.95 m, from the
  equator to the poles. The place you get back is within 0.7 m (0.82 m right at
  the poles).
* **Self-checking.** One wrong word, or two words in the wrong order, is always
  detected. Other mistakes are missed about once in 7,776 times. geodice suggests
  corrections and can recover one missing word.
* **Word prediction.** Type two or more letters and pick the word, even after a
  small typing mistake. The sixth word is never filled in from the other five,
  because that would hide a mistake in them.
* **Optional password.** The coordinate is encrypted before it becomes words. A
  wrong password gives a wrong place, never an error.
* **Offline on every device**: Windows, Android, or one HTML file for any
  browser. There is also a web server version with a map.

![The server version, showing the words for the Eiffel Tower on a map](docs/images/server.png)

## Download

Get the files from the [latest release](../../releases/latest).

| File | What it is |
|---|---|
| `geodice.exe` | Offline Windows app with a window |
| `geodice.apk` | Offline Android app (Android 8 or later, with an [up-to-date WebView](#android)) |
| `geodice.html` | Offline version in one file, for any recent browser |
| `geodice-map.html` | The same, with an optional online map |
| `geodice-cli.exe` | Offline command line version for Windows |
| `geodice-server.exe` | Web server version for Windows, with map |
| `geodice-server-linux-amd64` | The same server for Linux |

All versions give the same words. The Windows programs are single files for
64-bit Windows 10 or 11, with nothing to install.
`geodice.exe` needs Microsoft's WebView2 Runtime, which Windows 11 and most
Windows 10 computers already have.

The programs are not code-signed, so Windows may show "Windows protected your
PC". To verify a download, compare this with `SHA256SUMS`:

```powershell
Get-FileHash .\geodice.exe
```

### Android

Open `geodice.apk` on the phone. Android asks you to allow installing apps from
your browser or file manager, because geodice does not come from an app store.

The app has no internet permission, so Android itself keeps it offline.
"Use my location" reads the phone's satellite position, and asks for permission
the first time. "Open in maps app" hands a place to the maps app you have
installed.

The page inside is shown by Android System WebView (or Chrome, on some phones),
which updates like any other app. geodice is tested with version 83, from 2020,
and later. Android 8 and 9 came with older versions: if geodice says that the
browser is too old, update that app.

To check that an APK is genuine, compare its certificate:

```bash
apksigner verify --print-certs geodice.apk
```

SHA-256: `a41c082e34d7798db767230a53f8ac9233e5cb2b44aa4ca42c2e0c72e65ace3b`

### HTML files

Save the file and double-click it. `geodice.html` is not allowed to make any
network request. `geodice-map.html` loads OpenStreetMap images only after you
click "Show map". OpenStreetMap may refuse images to pages opened from a disk;
the map then works once the file is on a website, and the words always work.

## Coordinates it understands

Decimal degrees, degrees and minutes, degrees minutes seconds, UTM, UPS,
MGRS/USNG, Plus Codes, Geohash, Maidenhead, Web Mercator (EPSG:3857), ECEF and
`geo:` links. The format is detected automatically, or you can choose it.

Everything is WGS84, as used by GPS. National grids and older datums are not
supported. Heights are ignored.

## Command line

```powershell
geodice-cli encode 31U DQ 48250 11951
geodice-cli decode unrivaled spirits undercoat energetic flaccid playtime
geodice-cli check unrivaled spirits undercoat energetic flaccid playtime
geodice-cli encode --password '48.8583701, 2.2944813'
```

`decode` and `check` without words ask for them, and Tab completes each word.
`--json` gives machine-readable output. To pass a password from a script, send
it as the first line of the input. In PowerShell, put a coordinate that contains
quotes or commas between quotes.

## Server

```powershell
geodice-server.exe --port 9000
```

| Option | Variable | Default | |
|---|---|---|---|
| `--port` | `GEODICE_PORT` | `8080` | Port to listen on |
| `--host` | `GEODICE_HOST` | `127.0.0.1` | Address to listen on. Use `0.0.0.0` if the proxy is on another machine |
| `--base-path` | `GEODICE_BASE_PATH` | `/` | Only if the proxy passes on the full path |
| `--tile-url` | `GEODICE_TILE_URL` | OpenStreetMap | Map images, or `none` for no map |
| `--tile-attribution` | `GEODICE_TILE_ATTRIBUTION` | OpenStreetMap | Map credit |

An option wins over its variable. `/healthz` answers `ok` for monitoring.

All calculations happen in the visitor's browser. Coordinates, words and
passwords are never sent to the server.

### Reverse proxy

**Use HTTPS**: the page handles passwords. These examples publish geodice at
`https://example.org/geodice/`, with geodice on port 9000.

nginx:

```nginx
location /geodice/ {
    proxy_pass http://127.0.0.1:9000/;
}
```

Caddy:

```caddy
example.org {
    redir /geodice /geodice/
    handle_path /geodice/* {
        reverse_proxy 127.0.0.1:9000
    }
}
```

Apache, with `mod_proxy_http`:

```apache
RedirectMatch ^/geodice$ /geodice/
ProxyPass        /geodice/ http://127.0.0.1:9000/
ProxyPassReverse /geodice/ http://127.0.0.1:9000/
```

These remove `/geodice` before passing the request on. If your proxy keeps it,
start the server with `--base-path /geodice/`.

OpenStreetMap's tile servers are run by volunteers. For a busy site, read their
[usage policy](https://operations.osmfoundation.org/policies/tiles/) and choose
another service with `--tile-url`.

### Start with Windows

From an administrator PowerShell, with the program in `C:\geodice`:

```powershell
$run = New-ScheduledTaskAction -Execute C:\geodice\geodice-server.exe -Argument "--port 9000"
$opt = New-ScheduledTaskSettingsSet -ExecutionTimeLimit 0 -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask geodice-server -Action $run -Settings $opt -Trigger (New-ScheduledTaskTrigger -AtStartup) -User "NT AUTHORITY\LOCAL SERVICE"
Start-ScheduledTask geodice-server
```

## Before you rely on it

* A password-protected place **cannot be recovered** without the password, and
  geodice cannot tell you that a password is wrong. Try the words once before
  you throw the coordinate away.
* Read [SECURITY.md](SECURITY.md) for the limits of the protection.
* Do not depend on geodice alone in an emergency: give rescuers plain
  coordinates.

## Build

With [Go](https://go.dev/dl/) and a Bash shell, on any system:

```bash
./scripts/build.sh
```

The HTML files are built too. The Android app also needs Java 17 or later and the
Android SDK:

```bash
./scripts/build-android.sh
```

The word format is described in [docs/FORMAT.md](docs/FORMAT.md).

## Licence

[MIT](LICENSE). The word list is by the Electronic Frontier Foundation,
[CC BY 3.0 US](https://creativecommons.org/licenses/by/3.0/us/). Other
components are listed in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
