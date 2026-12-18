# TubeShelf

A desktop app for keeping track of the YouTube playlists you learn from, and your Coursera courses and certificates. You check videos off as you watch them, and the home page shows the next one in each playlist.

It's written in Go with [MyGo](https://github.com/egoist/mygo) and made for macOS 26, where the window uses Liquid Glass. The interface is in French.

## What it does

- Paste a playlist, video or channel link (`@handle` imports all of its playlists), or a Coursera course or certificate link. TubeShelf fetches the title, thumbnail and channel. No API key needed.
- Sort playlists into spaces, nested folders and tags. Pin them, rename them, reorder them by hand.
- Open a playlist to see its videos in order and check the ones you watched. When they're all checked, the playlist counts as done.
- The home page shows the next video of every playlist you haven't finished, the most recently watched first.
- A Statistiques window adds up the time watched and left, by channel, tag or playlist, over the last 7 days, 30 days, 12 months or all time. A yearly Wrapped sums up the year.
- Download videos with their subtitles through [ytpl](https://github.com/korastrip/ytpl). Downloaded videos play from the Mac. The Downloads page shows downloads in progress and how much space each playlist takes, and moves videos to the Trash, with undo.

## MCP server

`TubeShelf mcp` runs an MCP server over stdio, so an assistant like Claude can read and organize the library: list and add playlists, check videos, see what's next, get stats, download videos. To add it to Claude Code:

```sh
claude mcp add tubeshelf -- /Applications/TubeShelf.app/Contents/MacOS/TubeShelf mcp
```

The app and the server share the same library file, and the app reloads it when the server changes it.

## Build

Needs Go 1.27.

```sh
go tool mygo dev     # run a development build with live reload
go tool mygo build   # build TubeShelf.app and a .dmg into build/
CGO_ENABLED=0 go test ./...
```

The library lives in `~/Library/Application Support/TubeShelf/library.json`.
