# TubeShelf

A desktop app for keeping track of the YouTube playlists you learn from, and your Coursera courses and certificates. You check videos off as you watch them, and the home page shows the next one in each playlist.

It's written in Go with [MyGo](https://github.com/egoist/mygo) and made for macOS 26, where the window uses Liquid Glass. The interface is in French.

## What it does

- Paste a playlist, video or channel link (`@handle` imports all of its playlists), or a Coursera course or certificate link. TubeShelf fetches the title, thumbnail and channel. No API key needed.
- Sort playlists into spaces, nested folders and tags. Pin them, rename them, reorder them by hand.
- Open a playlist to see its videos in order and check the ones you watched. When they're all checked, the playlist counts as done.
- The home page shows the next video of every playlist you haven't finished, the most recently watched first. A video you downloaded plays from the Mac.
- The player plays downloaded videos over the app's window, or in a window of its own (Réglages › Lecteur). Space plays or pauses, and doubles the speed while it is held; ← and → skip 10 seconds; Escape leaves. It has the subtitles, the speed, Picture in Picture and full screen. At its end, a video is checked, and the next one of the playlist, or of the next playlist, is one click away: nothing plays on its own.
- Give a playlist or a course a reminder (right click › Rappel…): every 1, 2, 3 or 7 days, from a time of day. When nothing in it was checked for that long, TubeShelf sends a notification, one a day at most, until you get back to it. Clicking it opens the next video. Reminders come while the app runs, so closing the window keeps it running in the Dock and the menu bar; ⌘Q quits.
- The menu bar icon lists the 4 next videos of the home page, each with a submenu: play it, check it, see its playlist. The first item plays the next video at once. A downloaded video plays in TubeShelf's player, the others open in the browser, with the window closed too. `open -a TubeShelf --args --background` starts it with the icon alone.
- Réglages (⌘, or the menu bar icon) can start TubeShelf at login, without its window; hide its Dock icon; set a global shortcut that plays the next video from any app; and download the next 1 to 5 videos ahead, one at a time. All of it is off by default. A download that failed is not tried again until you ask, and downloading ahead deletes nothing.
- Réglages can also move a video to the Trash once it is finished, off by default: one that played into its end (skipping there does not count), as you close the player or go to another video. Playing it again keeps it, and so does quitting the app. The settings are in `settings.json`, beside the library.
- A Statistiques window adds up the time watched and left, by channel, tag or playlist, over the last 7 days, 30 days, 12 months or all time. A yearly Wrapped sums up the year.
- Download videos with their subtitles through [ytpl](https://github.com/korastrip/ytpl). Downloaded videos play from the Mac. The Downloads page shows downloads in progress and how much space each playlist takes, and moves videos to the Trash, with undo.

## MCP server

`TubeShelf mcp` runs an MCP server over stdio, so an assistant like Claude can read and organize the library: list and add playlists, check videos, see what's next, get stats, download videos, set reminders. To add it to Claude Code:

```sh
claude mcp add tubeshelf -- /Applications/TubeShelf.app/Contents/MacOS/TubeShelf mcp
```

The app and the server share the same library file, and the app reloads it when the server changes it.

## Build

Needs Go 1.27.

```sh
go tool mygo dev     # run TubeShelf Dev, a development build with live reload
go tool mygo build   # build TubeShelf.app and a .dmg into build/
CGO_ENABLED=0 go test ./...
```

The library lives in `~/Library/Application Support/TubeShelf/library.json`.

Development runs keep theirs in `~/Library/Application Support/TubeShelf Dev`, and show "Dev" in the menu bar and the window. These are `go tool mygo dev`, which makes an app of its own that runs beside the installed one, `go run .`, and any build with `TUBESHELF_DEV=1` in its environment, `mcp` included:

```sh
TUBESHELF_DEV=1 build/darwin-arm64/TubeShelf.app/Contents/MacOS/TubeShelf mcp
```

Downloaded videos are ytpl's, so both see the same ones, and moving one to the Trash from TubeShelf Dev really moves it.
