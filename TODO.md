# pimporter TODO

## Bug-fix pass
- [x] #1 Inverted album logic in AppleScript (create album only when it does NOT exist)
- [x] #2 Remove dead/unreachable code after `return` in importToPhotos
- [x] #3 Stop destructive in-place border (work on a temp file; never mutate source pre-import)
- [x] #4 Check correct error variable after second convert call
- [x] #5 Border size ignored (hardcoded) — superseded by film-border feature
- [x] #6 Hardcoded /opt/homebrew/bin/convert — resolved by removing ImageMagick entirely (pure-Go borders)
- [x] #7 No debounce / write-settling — coalesce fsnotify events, wait for file to settle
- [x] #8 gofmt main.go (mixed tabs/spaces)
- [x] #9 No tests despite CI running `go test`
- [x] #10 Stale plist / Makefile name mismatch; missing --album

## Feature: film borders
- [x] --film-style none|line|brush
- [x] Pure-Go physical brush-border generator (no ImageMagick), unique per photo
- [x] Brush model derived from measuring real liquid-emulsion / painted-developer prints
- [x] Unit + integration tests
- [x] Render-approval loop (locked the brush look against the reference samples)
