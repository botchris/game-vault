# Game Vault

[![Development build (dev branch)](https://img.shields.io/github/actions/workflow/status/botchris/game-vault/ci.yml?branch=dev&label=dev%20build&logo=githubactions&logoColor=white)](https://github.com/botchris/game-vault/actions/workflows/ci.yml?query=branch%3Adev)
[![Latest Docker image release](https://img.shields.io/github/actions/workflow/status/botchris/game-vault/release.yml?label=docker%20image%20release&logo=docker&logoColor=white)](https://github.com/botchris/game-vault/actions/workflows/release.yml)

**Know which games you own, and where.** A self-hosted web app for your whole game collection:
store libraries, keys and discs, on your own server, used from any browser.

![Game Vault's home page: today's deals for games you don't own yet, historical lows, and what needs your attention in your collection](docs/images/home.jpg)

If you have played on PC and consoles for a while, your games are scattered: Steam, Epic, GOG,
Battle.net, the EA app, Ubisoft Connect, Xbox, PlayStation, a pile of Humble Bundle keys you
never redeemed, and shelves of discs. Before buying a game, or when a bundle hands you a key,
it is hard to answer a simple question: *do I already have it?*

Game Vault puts your whole collection in one catalog. You run it yourself, on a home server, a NAS
or your own computer (a single Docker container or program), and open it from the browser of any
device: there is nothing to install on your phone and no account in anyone's cloud. What you get:

- **Every copy of a game, together.** A game lists every copy you own: in a store library, as a
  CD key, on a disc. Browse your library by platform, where each one has its own card and box (a
  PS3 disc and an Xbox 360 disc side by side), or by game.
- **Your store libraries are imported automatically** and kept up to date. Connecting most stores
  takes one click with the Game Vault Connector browser extension (`extension/`).
- **Physical games are added by scanning their barcode** with your phone's camera, one after
  another.
- **What your physical games are worth:** second-hand prices from CeX and eBay for each copy with a
  barcode, kept up to date, and the value of the whole collection.
- **Keys are tracked:** which ones you have not redeemed, which expire soon, and which you don't
  need because you already own the game on that platform (so you can gift them). Steam keys get a
  direct "redeem" link.
- **A home page** that opens with what needs your attention, the deals of the day for games you don't
  own yet (with a free [IsThereAnyDeal](https://isthereanydeal.com) key) and the upcoming releases of
  your series (with IGDB).
- **Do I already own it?** With the browser extension, Steam, GOG, Humble Bundle and Fanatical pages show whether a game is in
  your collection, and bundle pages how many of their games you own. If the extension talks to Game
  Vault from another device, use HTTPS or a private tunnel.
- **A proper catalog:**
  - box art for every game, found automatically, or chosen by you from several sources, a web
    search or a photo of your own copy;
  - a sheet for every game with its summary, genres, developer, release date, trailers and
    screenshots;
  - search, sort, and filters by platform, store, kind of copy, genre and play status, plus ready
    lists such as "keys you don't need" or "games you own on several platforms".
- **Your own fields:** add the details you care about (where you bought it, who you lent it to,
  which shelf it is on…) to games or to copies, and filter by them.
- **Notifications** to Telegram, ntfy or any webhook: new games, upcoming releases, keys about to
  expire, sign-ins that failed, and problems that need your attention.
- **A health check** tells you when something needs your attention: an account that signed you
  out, a failed backup, a service that is not answering, a disk running out of space.
- A web app for desktop and phone browsers, in English and Spanish. Your data stays on your own
  server.

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/images/library.jpg" alt="The library: every game with its box art and the platforms you have it on"></td>
    <td width="50%"><img src="docs/images/game.jpg" alt="A game's sheet: summary, platforms, release, developer and rating"></td>
  </tr>
  <tr>
    <td align="center"><sub><b>The library.</b> Every game once, with the platforms you have it on and what needs doing.</sub></td>
    <td align="center"><sub><b>A game's sheet.</b> Summary, genres, ratings and trailers, found automatically.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/images/copies.jpg" alt="A game's copies: a sealed PAL collector's edition on shelf A, and the Steam copy"></td>
    <td width="50%"><img src="docs/images/phone.jpg" alt="The library, a game's sheet and its copies on a phone"></td>
  </tr>
  <tr>
    <td align="center"><sub><b>Every copy you own.</b> Store libraries, keys and discs, with edition, condition, region and shelf.</sub></td>
    <td align="center"><sub><b>In your phone's browser.</b> The same catalog, and the barcode scanner for your discs.</sub></td>
  </tr>
</table>

<sub>The home page above is the maintainer's own collection; these screenshots are a demo catalog,
rebuilt with `task screenshots`.</sub>

## Supported platforms

| | How it gets in |
|---|---|
| Steam, Epic Games Store, GOG, Battle.net, EA app, Ubisoft Connect, Xbox / Microsoft Store, PlayStation (PS4, PS5), Amazon Games (Prime Gaming), itch.io | Imported from your account and rescanned automatically |
| Humble Bundle keys (Steam, Epic, GOG, Ubisoft, EA… keys) | Imported from your Humble Bundle account, with their redeem deadlines |
| Fanatical keys ⚠️ | Imported from your Fanatical account, **at your own risk**: Fanatical's terms do not allow other apps to read your account, and it could suspend it. You have to accept that in its settings before it works |
| Physical games of consoles, handhelds and classic computers of every generation (NES, Mega Drive, PS1, Xbox 360, Switch…), with their region | Barcode scan from the phone, or typed in |
| Anything else (other launchers, older keys…) | Added by hand, or imported from a CSV file |

Game Vault only **reads** your accounts: it never buys, redeems, installs or changes anything.
Most stores have no official way to list what you own, so it signs in the same way their own apps or
well-known open-source launchers do; each source's settings dialog walks you through connecting
it, step by step.

## Install and run

### With Docker

```bash
docker run -d --name game-vault -p 8080:8080 -v game-vault-data:/config botchrishub/game-vault
```

Or with Docker Compose: download [`compose.yaml`](compose.yaml), set your time zone in it, and run
`docker compose up -d`.

Then open **http://127.0.0.1:8080**. Your data lives in the `game-vault-data` volume. To update,
pull the image again (`docker pull botchrishub/game-vault`) and recreate the container. In Docker,
devices on your home network get in without a password until you change that in
**System → Security**.

### From the source code

You need [Docker](https://www.docker.com/) and [Task](https://taskfile.dev)
(on macOS: `brew install go-task`). Nothing else: everything is built inside a container.

```bash
git clone https://github.com/botchris/game-vault.git
cd game-vault
task run
```

The first run takes a few minutes while the build container is prepared. Then open
**http://127.0.0.1:8080**.

Once it is running:

1. **Sources** — connect your stores and your Humble Bundle account, then press **Scan all**.
2. **Providers** — box art and game sheets work out of the box (Steam, Wikipedia). For games that
   are not on Steam, such as console games, add a free [IGDB](https://www.igdb.com) access (a
   Twitch application) for their sheets and covers, and a free [TheGamesDB](https://thegamesdb.net)
   key for the box art of physical games.
   - ⚠️ [SteamGridDB](https://www.steamgriddb.com) community covers, off by default and **at your
     own risk**: its terms do not allow automated use, and it could revoke your key or suspend your
     account. You need your own free API key and must accept that risk in its settings first.
3. **Scan** — add your discs by scanning their barcodes.

To stop it, press `Ctrl+C`. To update, pull the latest code and run `task run` again.

`task build:release` builds ready-to-run binaries for Linux, macOS and Windows into
`bin/release/`, if you prefer to run Game Vault without building it each time.

## Your data

Everything lives in the `config/` folder next to the program: the database, the downloaded box
art and images, the photos you take of your copies, the logs and the automatic daily backups (the
last 14 are kept, photos included). Back up that
folder, and keep it private: it contains your CD keys and the sessions of your accounts. It is
excluded from git.

Game Vault only listens on this computer (`127.0.0.1`), and on this computer you get in without a
password. To use it from other devices, create a user in **System → Security**; there you can also
make the password required everywhere, or let in your home network without one. To scan barcodes
from your phone, open Game Vault through HTTPS (the camera requires it), e.g. behind a reverse
proxy. Forgot the password? Start Game Vault with `-reset-auth`. You can also sign in
through your own [OpenID Connect provider](docs/technical.md#single-sign-on-openid-connect).

The store sign-ins in the database are not encrypted: read [SECURITY.md](SECURITY.md) for what is
stored, how access works, how to run Game Vault safely and how to report a security problem.

## License

Game Vault is **source-available** under the [PolyForm Noncommercial License 1.0.0](LICENSE): you
may use, study, modify and share it for free for personal, hobby, educational and other
non-commercial purposes. Commercial use is not allowed, including selling it, offering it as a
paid service or building it into a commercial product, whether modified or not.

Game Vault is not affiliated with, endorsed or sponsored by Valve, Epic Games, GOG, Blizzard,
Electronic Arts, Ubisoft, Microsoft, Sony, Humble Bundle or any other store or service it works
with. Their names and logos are trademarks of their respective owners and are only used to show
where your games come from. Most stores offer no official way to list what you own: Game Vault
signs in the way their own apps or well-known open-source launchers do, and you are responsible for
using it in line with each service's terms.

## More

- [Technical notes](docs/technical.md): architecture, configuration options, how each source
  and provider works.
- [CLAUDE.md](CLAUDE.md): how to work on the code (commands, conventions, tests), also used by AI
  coding agents such as Claude Code.
