# Security

## What the password protects

Someone who has the six words but not the password cannot find the place, and
cannot confirm a guess from the words alone: **every** password gives a place
that looks real. The cost of one guess is one Argon2id calculation with 64 MiB
of memory.

Six words have little room to spare, which sets limits you should know:

* **The password must be strong.** Someone who knows roughly where the place is,
  such as a town, or on land, can try many passwords and keep those that fit.
  Use the suggested passwords (five random EFF words, about 64 bits).
* **You will not be told about a mistyped password.** You get a wrong place.
* **There is no protection against tampering.** Someone can replace the words
  with other valid ones. The self-check finds accidents, not attacks.
* The random salt has only 15 bits. If you protect the same place with the same
  password many times, two results will sometimes be equal, which reveals that
  it is the same place. The salt also only modestly slows down attacks prepared
  in advance.
* The words show whether a password was used.
* Without a password, the words are not secret at all: anyone can read them.

The cryptography is standard (Argon2id, and NIST FF1 with AES-256) and is tested
against published vectors, but geodice has not been independently audited.

## Offline version

`geodice.exe` opens no port. Its page is not allowed to load anything, and the
WebView2 browser engine behind the window is pointed at a proxy that does not
exist. The engine's temporary profile is deleted when the window closes.
WebView2 updates are installed by Windows itself, separately from geodice.

## HTML versions

`geodice.html` carries a content policy that forbids every network request.
`geodice-map.html` allows images from OpenStreetMap only, and asks for them only
after you click "Show map"; the notes about maps below then apply. Browser
extensions can read any page, so use a browser you trust. An HTML file is easy to
alter: check it against `SHA256SUMS` if you did not download it yourself.

## Android version

The app does not have the internet permission, so Android blocks any connection.
It asks for one permission, location, and only when you tap "Use my location".
Places and passwords are not stored, backed up or offered to autofill. "Open in
maps app" gives the place to another app, which may well be online. What you
copy goes to the clipboard, which the keyboard and other apps may read.

## Server version

The server only delivers fixed files. Coordinates, words and passwords are
handled inside the visitor's browser and never sent to it. Visitors still have to
trust the server, because it supplies the program they run. Always publish it
with HTTPS, or someone in between could change that program.

If a visitor opens the map, the tile service (OpenStreetMap by default) sees
the visitor's IP address, the address of your site and the area being viewed.
Use `--tile-url` for your own tile service, or `--tile-url none` for no map.

## Reporting a problem

Please use "Report a vulnerability" on the Security tab of this repository.
