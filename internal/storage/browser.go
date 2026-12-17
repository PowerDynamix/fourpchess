package storage

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fourpchess/internal/game"
)

// ReplayEntry holds lightweight metadata for a replay file shown in the Analysis browser.
type ReplayEntry struct {
	Path      string
	Name      string
	DirLabel  string
	Mode      game.Mode
	Seats     [4]string
	HasReview bool
	ModTime   time.Time
}

// ListReplayEntries scans dirs for .pgn4, .pgn, and .json replay files (excluding .review.json and archive bundles)
// and returns lightweight metadata sorted by modification time (newest first).
func ListReplayEntries(dirs []string) []ReplayEntry {
	var entries []ReplayEntry
	for _, dir := range dirs {
		dirEnts, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		dirLabel := filepath.Base(dir)
		for _, de := range dirEnts {
			if de.IsDir() {
				continue
			}
			lower := strings.ToLower(de.Name())
			if strings.HasSuffix(lower, ".review.json") || strings.Contains(lower, "archive") {
				continue
			}
			ext := filepath.Ext(lower)
			if ext != ".pgn4" && ext != ".pgn" && ext != ".json" {
				continue
			}
			fullPath := filepath.Join(dir, de.Name())
			info, err := de.Info()
			var modTime time.Time
			if err == nil {
				modTime = info.ModTime()
			}
			ent := ReplayEntry{
				Path:     fullPath,
				Name:     de.Name(),
				DirLabel: dirLabel,
				Mode:     game.ModeFFA,
				ModTime:  modTime,
			}
			if _, revErr := os.Stat(fullPath + ".review.json"); revErr == nil {
				ent.HasReview = true
			}
			if ext == ".json" {
				if rec, err := LoadGameRecordFile(fullPath); err == nil {
					ent.Mode = rec.Mode
					ent.Seats = rec.Seats
				}
			} else {
				ent.Mode, ent.Seats = readPGN4HeaderSummary(fullPath)
			}
			entries = append(entries, ent)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].ModTime.Equal(entries[j].ModTime) {
			return entries[i].ModTime.After(entries[j].ModTime)
		}
		return entries[i].Name < entries[j].Name
	})
	return entries
}

func readPGN4HeaderSummary(path string) (game.Mode, [4]string) {
	f, err := os.Open(path)
	if err != nil {
		return game.ModeFFA, [4]string{}
	}
	defer f.Close()

	rec := GameRecord{Mode: game.ModeFFA}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			parsePGN4Header(line[1:len(line)-1], &rec)
			continue
		}
		break
	}
	return rec.Mode, rec.Seats
}
