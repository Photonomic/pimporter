# pimporter TODO

## Bug-fix pass (do first)
- [ ] #1 Inverted album logic in AppleScript (create album only when it does NOT exist)
- [ ] #2 Remove dead/unreachable code after `return` in importToPhotos
- [ ] #3 Stop destructive in-place border (work on a temp file; never mutate source pre-import)
- [ ] #4 Check correct error variable after second convert call
- [ ] #5 Border size ignored (hardcoded) — superseded by film-border feature
- [ ] #6 Hardcoded /opt/homebrew/bin/convert — auto-detect magick/convert
- [ ] #7 No debounce / write-settling — coalesce fsnotify events, wait for file to settle
- [ ] #8 gofmt main.go (mixed tabs/spaces)
- [ ] #9 No tests despite CI running `go test`
- [ ] #10 Stale plist / Makefile name mismatch; missing --album

## Feature: film-reverse borders
- [ ] --film-style none|line|carrier|brush|rebate
- [ ] Procedural rough rebate via ImageMagick (unique per photo)
- [ ] Unit + integration tests
- [ ] Manual render-approval loop
