package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type raidEntry struct {
	at   time.Time
	text string
}

var (
	raidRe  = regexp.MustCompile(`(?i)открылся\s+рейд[\s:\-–—,.]*(.*)$`)
	timeRe  = regexp.MustCompile(`^\[(\d{1,2}):(\d{2}):(\d{2})\]`)
	colorRe = regexp.MustCompile(`§.`)
)

type logWatcher struct {
	input    string // что ввёл пользователь
	file     string // реальный путь к latest.log
	offset   int64
	started  bool
	pending  []byte
	fileInfo os.FileInfo
	Total    int
}

func newLogWatcher(input string) *logWatcher {
	return &logWatcher{input: input, file: resolveLogFile(input)}
}

// Можно указать как папку logs, так и сам файл.
func resolveLogFile(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if p == "" {
		return ""
	}
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return filepath.Join(p, "latest.log")
	}
	return p
}

// poll дочитывает новые строки и возвращает найденные рейды. При первом
// запуске проходит весь latest.log, дальше читает только дописанную часть.
func (w *logWatcher) poll() ([]raidEntry, error) {
	f, err := os.Open(w.file)
	if err != nil {
		return nil, fmt.Errorf("файл не найден: %s", w.file)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := fi.Size()
	if !w.started {
		w.started = true
	} else if (w.fileInfo != nil && !os.SameFile(w.fileInfo, fi)) || size < w.offset { // лог заменён или сброшен
		w.offset, w.pending = 0, nil
		w.Total = 0
	}
	w.fileInfo = fi
	if size == w.offset {
		return nil, nil
	}
	if _, err := f.Seek(w.offset, io.SeekStart); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(io.LimitReader(f, size-w.offset), 64*1024)
	var out []raidEntry
	for {
		line, readErr := r.ReadBytes('\n')
		w.offset += int64(len(line))
		if len(line) > 0 {
			if line[len(line)-1] == '\n' {
				complete := append(w.pending, line...)
				w.pending = nil
				complete = bytes.TrimRight(complete, "\r\n")
				if e, ok := parseRaidLine(decodeLine(complete)); ok {
					out = append(out, e)
					w.Total++
				}
			} else {
				w.pending = append(w.pending, line...)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return out, readErr
		}
	}
	return out, nil
}

// Ищет «Открылся рейд ...» и забирает весь текст после маркера.
func parseRaidLine(line string) (raidEntry, bool) {
	line = colorRe.ReplaceAllString(line, "")
	m := raidRe.FindStringSubmatch(line)
	if m == nil {
		return raidEntry{}, false
	}
	text := strings.TrimSpace(m[1])
	for _, prefix := range []string{"на ", "в "} {
		if strings.HasPrefix(strings.ToLower(text), prefix) {
			text = strings.TrimSpace(text[len(prefix):])
			break
		}
	}
	if text == "" {
		text = "без указания локации"
	}
	at := time.Now()
	if t := timeRe.FindStringSubmatch(line); t != nil {
		h, _ := strconv.Atoi(t[1])
		mi, _ := strconv.Atoi(t[2])
		s, _ := strconv.Atoi(t[3])
		c := time.Date(at.Year(), at.Month(), at.Day(), h, mi, s, 0, at.Location())
		if c.After(at.Add(time.Minute)) {
			c = c.AddDate(0, 0, -1)
		}
		at = c
	}
	return raidEntry{at, text}, true
}

// UTF-8, а если не получилось — cp1251.
func decodeLine(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		switch {
		case c < 0x80:
			r[i] = rune(c)
		case c >= 0xC0:
			r[i] = rune(c) - 0xC0 + 0x410
		case c == 0xA8:
			r[i] = 0x401
		case c == 0xB8:
			r[i] = 0x451
		default:
			r[i] = rune(c)
		}
	}
	return string(r)
}
