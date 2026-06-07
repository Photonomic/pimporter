package main

import "strings"

import "testing"

func TestBuildImportScript_CreatesAlbumOnlyWhenMissing(t *testing.T) {
	script := buildImportScript("InstagramMe", "/tmp/photo.jpg")

	if !strings.Contains(script, "if not albumExists then") {
		t.Errorf("expected album to be created only when missing; got:\n%s", script)
	}
	if !strings.Contains(script, `make new album named "InstagramMe"`) {
		t.Errorf("expected album creation by name; got:\n%s", script)
	}
	if !strings.Contains(script, `import (POSIX file "/tmp/photo.jpg") into album "InstagramMe"`) {
		t.Errorf("expected import into named album; got:\n%s", script)
	}
}
