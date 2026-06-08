package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
)

var (
	watchDir   string
	albumName  string
	borderSize int
	filmStyle  string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "pimporter",
		Short: "Import JPG files into a Photos album on macOS, with optional film borders",
		RunE: func(cmd *cobra.Command, args []string) error {
			borderEnabled := cmd.Flags().Changed("border")
			if borderEnabled && !validStyles[filmStyle] {
				return fmt.Errorf("invalid --film-style %q (want none|line|brush|carrier|frame)", filmStyle)
			}
			paper := borderSize
			if paper <= 0 {
				paper = 50
			}
			opts := BorderOptions{PaperPx: paper, Style: filmStyle}
			return watchDirectory(watchDir, albumName, borderEnabled, opts)
		},
	}

	rootCmd.Flags().StringVarP(&watchDir, "watch", "w", "", "Directory to watch for JPG files")
	rootCmd.Flags().StringVarP(&albumName, "album", "a", "", "Album to import JPG files into")
	rootCmd.Flags().IntVarP(&borderSize, "border", "b", -1, "Add a white paper border N px wide (default 50)")
	rootCmd.Flags().Lookup("border").NoOptDefVal = "50"
	rootCmd.Flags().StringVar(&filmStyle, "film-style", "brush", "Film edge style: none|line|brush|carrier|frame")
	rootCmd.MarkFlagRequired("watch")
	rootCmd.MarkFlagRequired("album")

	var renderStyle string
	var renderBorder int
	renderCmd := &cobra.Command{
		Use:   "render <src> <dst>",
		Short: "Apply a film border to one file and write it (no Photos import)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validStyles[renderStyle] {
				return fmt.Errorf("invalid --film-style %q", renderStyle)
			}
			paper := renderBorder
			if paper <= 0 {
				paper = 50
			}
			return ApplyFilmBorder(args[0], args[1], BorderOptions{PaperPx: paper, Style: renderStyle})
		},
	}
	renderCmd.Flags().StringVar(&renderStyle, "film-style", "brush", "Film edge style: none|line|brush|carrier|frame")
	renderCmd.Flags().IntVarP(&renderBorder, "border", "b", 50, "White paper border width (px)")
	rootCmd.AddCommand(renderCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func watchDirectory(dir, album string, borderEnabled bool, opts BorderOptions) error {
	if borderEnabled && !validStyles[opts.Style] {
		return fmt.Errorf("invalid --film-style %q (want none|line|brush|carrier|frame)", opts.Style)
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()

	d := newDebouncer(750*time.Millisecond, func(path string) {
		processFile(path, album, borderEnabled, opts)
	})

	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create) == 0 {
					continue
				}
				ext := strings.ToLower(filepath.Ext(event.Name))
				if (ext == ".jpg" || ext == ".jpeg") &&
					!strings.HasPrefix(filepath.Base(event.Name), tempPrefix) {
					d.trigger(event.Name)
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Println("watch error:", err)
			}
		}
	}()

	if err := watcher.Add(dir); err != nil {
		return err
	}
	select {} // block forever
}

// tempPrefix marks pimporter's intermediate bordered files.
const tempPrefix = "pimporter-"

// inFlight guards against processing the same path more than once at a time —
// e.g. an exporter that writes the image and then touches its metadata,
// emitting a second event while the first border+import is still running.
var (
	inFlightMu sync.Mutex
	inFlight   = map[string]bool{}
)

func claim(path string) bool {
	inFlightMu.Lock()
	defer inFlightMu.Unlock()
	if inFlight[path] {
		return false
	}
	inFlight[path] = true
	return true
}

func release(path string) {
	inFlightMu.Lock()
	delete(inFlight, path)
	inFlightMu.Unlock()
}

// processFile borders (optionally) and imports a single file, deleting the
// original only after a successful import. The source is never modified, and
// the bordered copy is written to the system temp dir — never the watched
// directory — so it can never be re-imported or double-bordered.
func processFile(path, album string, borderEnabled bool, opts BorderOptions) {
	if !claim(path) {
		return // already being processed — avoids duplicate / double-bordered imports
	}
	defer release(path)

	if !waitForStableSize(path, 300*time.Millisecond, 10) {
		log.Printf("file never settled, skipping: %s", path)
		return
	}

	finalPath := path
	if borderEnabled {
		tmp := filepath.Join(os.TempDir(),
			fmt.Sprintf("%s%x-%s", tempPrefix, rand.Uint64(), filepath.Base(path)))
		if err := ApplyFilmBorder(path, tmp, opts); err != nil {
			log.Printf("border failed for %s (leaving original untouched): %v", path, err)
			return
		}
		defer os.Remove(tmp)
		finalPath = tmp
	}

	fmt.Printf("Importing: %s\n", path)
	if err := importToPhotos(finalPath, album); err != nil {
		log.Printf("import failed for %s: %v", path, err)
		return
	}
	fmt.Printf("Imported %s into album %q\n", path, album)
	deleteFile(path) // delete the original only on success
}

// waitForStableSize returns true once the file size is unchanged across two
// consecutive checks. It returns false if the file disappears or never settles
// within maxChecks polls — a still-growing file is left for a later write event
// to re-trigger, rather than imported half-written.
func waitForStableSize(path string, interval time.Duration, maxChecks int) bool {
	var last int64 = -1
	for i := 0; i < maxChecks; i++ {
		fi, err := os.Stat(path)
		if err != nil {
			return false
		}
		if fi.Size() == last {
			return true
		}
		last = fi.Size()
		time.Sleep(interval)
	}
	return false
}

func deleteFile(filePath string) {
	err := os.Remove(filePath)
	if err != nil {
		log.Printf("Failed to delete %s: %v", filePath, err)
	} else {
		fmt.Printf("Successfully deleted %s\n", filePath)
	}
}

// debouncer collapses rapid repeated triggers for the same path into a single
// callback fired after the path has been quiet for `delay`.
type debouncer struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
	delay  time.Duration
	fn     func(string)
}

func newDebouncer(delay time.Duration, fn func(string)) *debouncer {
	return &debouncer{timers: map[string]*time.Timer{}, delay: delay, fn: fn}
}

func (d *debouncer) trigger(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.timers[path]; ok {
		t.Stop()
	}
	d.timers[path] = time.AfterFunc(d.delay, func() {
		d.mu.Lock()
		delete(d.timers, path)
		d.mu.Unlock()
		d.fn(path)
	})
}
