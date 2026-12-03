package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	at     time.Time
	text   string
	notice string // текст всплывающего уведомления
}

var (
	// [Рейд] » Открылись врата на рейд: Пиратский корабль (#2), Волшебная шахта (#9)
	gateRe              = regexp.MustCompile(`(?i)открыл(?:ись|ось|ся|ась)?\s+врата\s+на\s+рейд\s*[:\-–—]?\s*(.*)$`)
	gateNoRe            = regexp.MustCompile(`#\s*(\d+)`)
	raidRe              = regexp.MustCompile(`(?i)открылся\s+рейд[\s:\-–—,.]*(.*)$`)
	timeRe              = regexp.MustCompile(`^\[(\d{1,2}):(\d{2}):(\d{2})\]`)
	colorRe             = regexp.MustCompile(`§.`)
	chatRe              = regexp.MustCompile(`\[CHAT\]\s*`)
	chatTimeRe          = regexp.MustCompile(`^\[\d{1,2}:\d{2}:\d{2}(?:\s+\d{1,2}-\d{1,2})?\]\s*`)
	eventTagRe          = regexp.MustCompile(`(?i)^\[(событие|рейд|подземелье)\]\s*[»>]\s*(.+)$`)
	playerEventRe       = regexp.MustCompile(`(?i)проводит\s+(?:ивент|событие)\s*[:：]\s*(.+)`)
	lootWithSourceRe    = regexp.MustCompile(`(?i)^игрок\s+(.+?)\s+получил\s+из\s+(.+?)\s+предмет\s+(.+?)\s*$`)
	lootGenericRe       = regexp.MustCompile(`(?i)^игрок\s+(.+?)\s+(?:получил|выбил|подобрал|наш[её]л)\s+(?:из\s+(.+?)\s+)?предмет\s+(.+?)\s*$`)
	lootInverseRe       = regexp.MustCompile(`(?i)^предмет\s+(.+?)\s+выпал\s+(?:игроку\s+)?(.+?)\s*$`)
	lootPlayerIDRe      = regexp.MustCompile(`(?i)^(.+?)\s+\[#(?:\d+|\?)\]\s+выбил\s+(.+?)\s*$`)
	playerRankPrefixRe  = regexp.MustCompile(`^\[[^\]]+\]\s*`)
	leadingChatIconRe   = regexp.MustCompile(`^\s*`)
	interactionPromptRe = regexp.MustCompile(`(?i)нажми\s*,?\s*чтобы\s+перем`)
	logPrefixTimeRe     = regexp.MustCompile(`^\[\d{1,2}:\d{2}:\d{2}\]\s*`)
)

type parsedLogLine struct {
	Raid   *raidEntry
	Record *mongoRecord
}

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

// poll при старте ставит курсор в конец latest.log; читает только новые строки.
func (w *logWatcher) poll() ([]parsedLogLine, error) {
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
		w.offset = size
		w.started = true
		w.fileInfo = fi
		return nil, nil
	} else if (w.fileInfo != nil && !os.SameFile(w.fileInfo, fi)) || size < w.offset { // лог заменён или сброшен
		w.offset = size
		w.pending = nil
		w.Total = 0
		w.fileInfo = fi
		return nil, nil
	}
	w.fileInfo = fi
	if size == w.offset {
		return nil, nil
	}
	if _, err := f.Seek(w.offset, io.SeekStart); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(io.LimitReader(f, size-w.offset), 64*1024)
	var out []parsedLogLine
	for {
		line, readErr := r.ReadBytes('\n')
		w.offset += int64(len(line))
		if len(line) > 0 {
			if line[len(line)-1] == '\n' {
				complete := append(w.pending, line...)
				w.pending = nil
				complete = bytes.TrimRight(complete, "\r\n")
				line := decodeLine(complete)
				parsed := parseRelevantLogLine(line)
				if parsed.Record != nil {
					parsed.Record.Source = filepath.Base(w.file)
				}
				if parsed.Raid != nil {
					w.Total++
				}
				if parsed.Raid != nil || parsed.Record != nil {
					out = append(out, parsed)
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

func parseRelevantLogLine(line string) parsedLogLine {
	line = colorRe.ReplaceAllString(line, "")
	parsed := parsedLogLine{}
	if raid, ok := parseRaidLine(line); ok {
		parsed.Raid = &raid
	}
	parsed.Record = classifyLogLine(line)
	return parsed
}

func classifyLogLine(line string) *mongoRecord {
	line = colorRe.ReplaceAllString(line, "")
	at := parseLogTime(line)
	payload := line
	if idx := chatRe.FindStringIndex(line); idx != nil {
		payload = strings.TrimSpace(line[idx[1]:])
		payload = chatTimeRe.ReplaceAllString(payload, "")
	} else {
		payload = logPrefixTimeRe.ReplaceAllString(payload, "")
		payload = strings.TrimSpace(payload)
	}
	if payload == "" {
		return nil
	}
	payload = strings.TrimSpace(leadingChatIconRe.ReplaceAllString(payload, ""))
	if payload == "" {
		return nil
	}
	if interactionPromptRe.MatchString(payload) {
		return nil
	}

	var kind, player, item string
	if m := lootWithSourceRe.FindStringSubmatch(payload); m != nil {
		kind, player, item = "item_drop", strings.TrimSpace(m[1]), strings.TrimSpace(m[3])
	} else if m := lootGenericRe.FindStringSubmatch(payload); m != nil {
		kind, player, item = "item_drop", strings.TrimSpace(m[1]), strings.TrimSpace(m[3])
	} else if m := lootInverseRe.FindStringSubmatch(payload); m != nil {
		kind, player, item = "item_drop", strings.TrimSpace(m[2]), strings.TrimSpace(m[1])
	} else if m := lootPlayerIDRe.FindStringSubmatch(payload); m != nil {
		kind, player, item = "item_drop", strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
	}
	if kind == "item_drop" {
		return makeMongoRecord(kind, at, normalizePlayerName(player), item, payload)
	}

	if m := eventTagRe.FindStringSubmatch(payload); m != nil {
		tag, message := strings.ToLower(m[1]), strings.TrimSpace(m[2])
		switch tag {
		case "событие":
			kind = "event"
		case "рейд":
			kind = "raid_event"
			lower := strings.ToLower(message)
			if strings.Contains(lower, "открылись врата") {
				kind = "raid_open"
			} else if strings.Contains(lower, "закрылись врата") {
				kind = "raid_close"
			}
		case "подземелье":
			kind = "dungeon_event"
		}
		return makeMongoRecord(kind, at, "", "", payload)
	}
	if m := playerEventRe.FindStringSubmatch(payload); m != nil {
		return makeMongoRecord("player_event", at, "", strings.TrimSpace(m[1]), payload)
	}
	return nil
}

func normalizePlayerName(player string) string {
	player = strings.TrimSpace(player)
	if i := strings.LastIndex(player, "┃"); i >= 0 {
		player = strings.TrimSpace(player[i+len("┃"):])
		if fields := strings.Fields(player); len(fields) > 0 {
			return fields[0]
		}
		return ""
	}
	for playerRankPrefixRe.MatchString(player) {
		player = playerRankPrefixRe.ReplaceAllString(player, "")
	}
	fields := strings.Fields(player)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func makeMongoRecord(kind string, at time.Time, player, item, message string) *mongoRecord {
	normalized := strings.ToLower(strings.Join(strings.Fields(chatTimeRe.ReplaceAllString(message, "")), " "))
	// Клиенты могут записать одно событие с разницей в несколько секунд,
	// поэтому привязываем ID к минуте, а не к точной секунде или только тексту.
	minute := at.UTC().Truncate(time.Minute).Format(time.RFC3339)
	sum := sha256.Sum256([]byte(kind + "\x00" + minute + "\x00" + normalized))
	id := hex.EncodeToString(sum[:])
	return &mongoRecord{ID: id, DedupeKey: id, Kind: kind, OccurredAt: at.UTC(), Player: player, Item: item, Message: message}
}

func parseLogTime(line string) time.Time {
	if t := timeRe.FindStringSubmatch(line); t != nil {
		now := time.Now()
		h, _ := strconv.Atoi(t[1])
		mi, _ := strconv.Atoi(t[2])
		s, _ := strconv.Atoi(t[3])
		at := time.Date(now.Year(), now.Month(), now.Day(), h, mi, s, 0, now.Location())
		if at.After(now.Add(time.Minute)) {
			at = at.AddDate(0, 0, -1)
		}
		return at
	}
	return time.Now()
}

// Ищет «Открылись врата на рейд: ... (#N)» и собирает номера локаций,
// а для старого формата «Открылся рейд ...» забирает весь текст после маркера.
func parseRaidLine(line string) (raidEntry, bool) {
	line = colorRe.ReplaceAllString(line, "")
	var text, notice string
	if m := gateRe.FindStringSubmatch(line); m != nil {
		text = formatGateLocations(m[1])
		notice = "Открылись врата: " + text
	} else if m := raidRe.FindStringSubmatch(line); m != nil {
		text = strings.TrimSpace(m[1])
		for _, prefix := range []string{"на ", "в "} {
			if strings.HasPrefix(strings.ToLower(text), prefix) {
				text = strings.TrimSpace(text[len(prefix):])
				break
			}
		}
		if text == "" {
			text = "без указания локации"
		}
		notice = "Открылся рейд на " + text
	} else {
		return raidEntry{}, false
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
	return raidEntry{at, text, notice}, true
}

// «Пиратский корабль (#2), Волшебная шахта (#9)» → «Локации № 2, 9».
// Если номеров нет, возвращает список как есть.
func formatGateLocations(list string) string {
	list = strings.TrimSpace(list)
	var nums []string
	for _, m := range gateNoRe.FindAllStringSubmatch(list, -1) {
		nums = append(nums, m[1])
	}
	switch {
	case len(nums) == 1:
		return "Локация № " + nums[0]
	case len(nums) > 1:
		return "Локации № " + strings.Join(nums, ", ")
	case list != "":
		return list
	default:
		return "без указания локации"
	}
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
