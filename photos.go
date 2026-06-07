package main

import (
	"fmt"
	"os/exec"
)

// buildImportScript returns AppleScript that ensures the album exists, then
// imports the file into it. The album is created only when it does NOT
// already exist (this was inverted in the original implementation).
func buildImportScript(album, posixPath string) string {
	return fmt.Sprintf(`tell application "Photos"
  set albumExists to (count (albums whose name is "%s")) > 0
  if not albumExists then
    make new album named "%s"
  end if
  import (POSIX file "%s") into album "%s"
end tell`, album, album, posixPath, album)
}

// importToPhotos imports the file at filePath into the named album.
func importToPhotos(filePath, album string) error {
	cmd := exec.Command("osascript", "-e", buildImportScript(album, filePath))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("osascript import failed: %v: %s", err, out)
	}
	return nil
}
