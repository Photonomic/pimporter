package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
)

var (
	watchDir   string
	albumName  string
	borderSize int
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "pimporter",
		Short: "A tool to import JPG files into a specific album in Photos on macOS",
		Run: func(cmd *cobra.Command, args []string) {
			if err := watchDirectory(watchDir); err != nil {
				log.Fatalf("Error watching directory: %v", err)
			}
		},
	}

	rootCmd.Flags().StringVarP(&watchDir, "watch", "w", "", "Directory to watch for JPG files")
	rootCmd.Flags().StringVarP(&albumName, "album", "a", "", "Album to import JPG files into")
	rootCmd.Flags().IntVarP(&borderSize, "border", "b", -1, "Add a white border (default 50px if no value)")
	rootCmd.MarkFlagRequired("watch")
	rootCmd.MarkFlagRequired("album")

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func watchDirectory(dir string) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()

	done := make(chan bool)

	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&fsnotify.Write == fsnotify.Write || event.Op&fsnotify.Create == fsnotify.Create {
					if filepath.Ext(event.Name) == ".jpg" {
						fmt.Printf("Detected change in: %s\n", event.Name)
						if err := importToPhotos(event.Name, albumName); err != nil {
							log.Println(err)
						} else {
							deleteFile(event.Name)
						}
					}
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Println("Error:", err)
			}
		}
	}()

	err = watcher.Add(dir)
	if err != nil {
		return err
	}
	<-done
	return nil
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
