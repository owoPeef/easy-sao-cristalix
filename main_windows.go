//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type buttonID int

const (
	btnPick buttonID = iota
	btnCycle
	btnMove
	btnBrowse
	btnClearRaids
	btnMode
	btnMongo
	btnClearMongo
)

const (
	wmChar = 0x0102

	fieldNone  = 0
	fieldLog   = 2
	fieldMongo = 3

	hotkeyToggle = 1
	hotkeyExit   = 2

	pad       = 20
	maxRaids  = 20
	listShown = 20
	raidTTL   = 3 * time.Minute // рейд убирается из списка через 3 минуты после открытия
)

type uiButton struct {
	id     buttonID
	label  string
	bounds rect
	hot    bool
}

type app struct {
	hwnd                            hwnd
	inst                            windows.Handle
	font, fontBig, fontBold, bg     windows.Handle
	timerCard, raidCard, noticeCard *overlay
	picker                          *picker
	target                          hwnd
	targetInfo, status              string
	buttons                         []uiButton
	gamePanel                       rect
	timerPanel                      rect
	mongoPanel                      rect
	logPanel                        rect
	raidPanel                       rect
	statusRect                      rect
	logRect                         rect
	mongoRect                       rect
	mongoState                      string
	mongoURI                        string
	mongo                           *mongoWorker
	toggleRects                     []rect // галочки таймеров, по индексу spawnEvents
	hidden                          map[string]bool
	selected                        int
	moving                          bool
	focus                           int
	logInput                        string
	raids                           []raidEntry
	watcher                         *logWatcher
	logState                        string
	logOK                           bool
	cfg                             config
	lastSec, lastBlink              int64
	lastEventMinute                 int64
	noticeText                      string
	noticeUntil                     time.Time
	noticeQueue                     []string
	suppressRaidNotifications       bool
}

var theApp *app

// Цвета таймеров, по индексу spawnEvents.
var eventColors = []uint32{rgb(255, 198, 90), rgb(104, 190, 255), rgb(194, 140, 255), rgb(115, 225, 160)}

func (a *app) eventShown(i int) bool { return !a.hidden[spawnEvents[i].name] }

// Индексы включённых таймеров.
func (a *app) shownEvents() []int {
	var out []int
	for i := range spawnEvents {
		if a.eventShown(i) {
			out = append(out, i)
		}
	}
	return out
}

func main() {
	runtime.LockOSThread()
	if err := runUI(); err != nil {
		messageBox(0, err.Error(), "EasySAO", mbOK|mbIconErr)
	}
}

func runUI() error {
	setDPIAware()
	inst := getModuleHandle()
	cfg := loadConfig()
	a := &app{
		inst: inst, cfg: cfg,
		status:          "Нажми «Выбрать окно» и укажи окно игры",
		hidden:          map[string]bool{},
		logInput:        cfg.LogPath,
		lastEventMinute: time.Now().Unix() / 60,
		bg:              createBrush(colBg),
		font:            createFont(-16, fwNormal, "Segoe UI"),
		fontBig:         createFont(-25, fwBold, "Segoe UI"),
		fontBold:        createFont(-14, fwBold, "Segoe UI"),
		mongo:           newMongoWorker(),
		mongoState:      "MongoDB не подключена",
	}
	if uri, e := unprotectURI(cfg.MongoURIProtected); e == nil {
		a.mongoURI = uri
		if uri != "" {
			a.mongo.Connect(uri)
			a.mongoState = "Подключение к MongoDB…"
		}
	}
	for _, name := range cfg.HiddenEvents {
		a.hidden[name] = true
	}
	theApp = a
	var err error
	a.timerCard, err = newOverlay(inst, a, cardTimers)
	if err != nil {
		return err
	}
	a.raidCard, err = newOverlay(inst, a, cardRaids)
	if err != nil {
		return err
	}
	a.noticeCard, err = newOverlay(inst, a, cardNotice)
	if err != nil {
		return err
	}
	if cfg.HasPos {
		a.timerCard.offsetX, a.timerCard.offsetY = cfg.TimerX, cfg.TimerY
		a.raidCard.offsetX, a.raidCard.offsetY = cfg.RaidX, cfg.RaidY
	}
	cls := windows.StringToUTF16Ptr("EasySAOManager")
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: csHRedraw | csVRedraw | csDblClks, WndProc: syscall.NewCallback(mainWndProc), Instance: inst, Cursor: loadCursor(idcArrow), Background: a.bg, ClassName: cls}
	if _, err = registerClass(&wc); err != nil {
		return err
	}
	h, err := createWindow(wsExAppWindow, wsCaption|wsSysMenu|wsMinBox|wsClipChildren|wsVisible, "EasySAOManager", "EasySAO — игровой оверлей", 100, 50, 1060, 820, 0, inst)
	if err != nil {
		return err
	}
	a.hwnd = h
	a.layout()
	a.picker = newPicker(inst, h, a.timerCard.hwnd, a.onWindowPicked)
	registerHotKey(h, hotkeyToggle, modAlt|modControl, 'O')
	registerHotKey(h, hotkeyExit, modAlt|modControl, 'Q')
	a.applyLogPath(true)
	setTimer(h, 1, 100)
	if cfg.TargetExe != "" || cfg.TargetTitle != "" {
		if target := findGameWindow(cfg.TargetExe, cfg.TargetTitle); target != 0 {
			a.onWindowPicked(target)
		}
	}
	showWindow(h, swShow)
	updateWindow(h)
	var m msg
	for {
		n := getMessage(&m)
		if n <= 0 {
			break
		}
		translateMessage(&m)
		dispatchMessage(&m)
	}
	a.shutdown()
	return nil
}

func mainWndProc(h hwnd, m uint32, wParam, lParam uintptr) uintptr {
	if theApp == nil {
		return defWindowProc(h, m, wParam, lParam)
	}
	return theApp.wndProc(h, m, wParam, lParam)
}

func (a *app) wndProc(h hwnd, m uint32, wParam, lParam uintptr) uintptr {
	switch m {
	case wmPaint:
		paintBuffered(h, a.paint)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSize:
		a.layout()
		invalidate(h)
		return 0
	case wmLButtonDown:
		x, y := int32(int16(loword(lParam))), int32(int16(hiword(lParam)))
		if a.picker != nil && a.picker.active {
			a.picker.OnMouseMove()
			return 0
		}
		for i, r := range a.toggleRects {
			if ptInRect(r, x, y) {
				a.setField(fieldNone)
				a.toggleEvent(i)
				return 0
			}
		}
		if ptInRect(a.logRect, x, y) {
			a.setField(fieldLog)
			setFocus(h)
			return 0
		}
		if ptInRect(a.mongoRect, x, y) {
			a.setField(fieldMongo)
			setFocus(h)
			return 0
		}
		a.setField(fieldNone)
		if id, ok := a.hit(x, y); ok {
			a.click(id)
		}
		return 0
	case wmLButtonUp:
		if a.picker != nil && a.picker.active {
			a.picker.Finish()
			a.timerCard.SetVisible(true)
			a.raidCard.SetVisible(true)
			a.noticeCard.SetVisible(a.noticeUntil.After(time.Now()))
			invalidate(h)
			return 0
		}
		return 0
	case wmMouseMove:
		if a.picker != nil && a.picker.active {
			a.picker.OnMouseMove()
			return 0
		}
		x, y := int32(int16(loword(lParam))), int32(int16(hiword(lParam)))
		changed := false
		for i := range a.buttons {
			hot := ptInRect(a.buttons[i].bounds, x, y)
			if hot != a.buttons[i].hot {
				a.buttons[i].hot = hot
				changed = true
			}
		}
		if changed {
			invalidate(h)
		}
		return 0
	case wmChar:
		if a.focus != fieldNone {
			a.inputChar(uint16(wParam))
			return 0
		}
	case wmKeyDown:
		if wParam == vkDelete && a.focus != fieldNone {
			if a.focus == fieldMongo {
				a.clearMongoURI()
			} else {
				a.logInput = ""
				invalidate(a.hwnd)
			}
			return 0
		}
		if wParam == vkEscape && a.picker != nil && a.picker.active {
			a.picker.Stop()
			a.timerCard.SetVisible(true)
			a.raidCard.SetVisible(true)
			a.noticeCard.SetVisible(a.noticeUntil.After(time.Now()))
			a.status = "Выбор окна отменён"
			invalidate(h)
			return 0
		}
	case wmTimer:
		a.tick()
		return 0
	case wmStateChanged:
		a.refreshCards()
		invalidate(h)
		return 0
	case wmDestroy:
		killTimer(h, 1)
		unregisterHotKey(h, hotkeyToggle)
		unregisterHotKey(h, hotkeyExit)
		postQuitMessage(0)
		return 0
	case wmHotKey:
		if wParam == hotkeyToggle {
			if isWindowVisible(h) {
				showWindow(h, swHide)
			} else {
				showWindow(h, swShow)
				updateWindow(h)
			}
			return 0
		}
		if wParam == hotkeyExit {
			destroyWindow(h)
			return 0
		}
	case wmClose:
		destroyWindow(h)
		return 0
	}
	return defWindowProc(h, m, wParam, lParam)
}

func (a *app) tick() {
	now := time.Now()
	if !now.Before(a.noticeUntil) && len(a.noticeQueue) > 0 {
		next := a.noticeQueue[0]
		a.noticeQueue = a.noticeQueue[1:]
		a.showNotification(next, now)
	}
	if a.timerCard != nil {
		a.timerCard.sync()
	}
	if a.raidCard != nil {
		a.raidCard.sync()
	}
	if a.noticeCard != nil {
		a.noticeCard.sync()
	}
	if a.mongo != nil {
		if s, ok := a.mongo.Status(); ok {
			a.mongoState = s
			invalidate(a.hwnd)
		}
	}
	minute := now.Unix() / 60
	if minute != a.lastEventMinute {
		a.lastEventMinute = minute
		for _, i := range eventsAtMinute(now) {
			if a.eventShown(i) {
				a.showNotification("Открылось "+spawnEvents[i].name, now)
			}
		}
	}
	if sec := now.Unix(); sec != a.lastSec {
		a.lastSec = sec
		a.pollLog()
		a.raids = pruneRaids(a.raids, now)
		a.refreshCards()
		invalidate(a.hwnd)
	}
	if a.focus != fieldNone { // мигание курсора
		if b := now.UnixMilli() / 500; b != a.lastBlink {
			a.lastBlink = b
			invalidate(a.hwnd)
		}
	}
}

func (a *app) refreshCards() {
	if a.timerCard != nil {
		a.timerCard.Refresh()
	}
	if a.raidCard != nil {
		a.raidCard.Refresh()
	}
	if a.noticeCard != nil {
		a.noticeCard.Refresh()
	}
}

// ---------- layout ----------

func (a *app) moveLabel() string {
	if a.moving {
		return "РЕЖИМ ПЕРЕМЕЩЕНИЯ: ВКЛ • ТЯНИ КАРТОЧКИ"
	}
	return "РЕЖИМ ПЕРЕМЕЩЕНИЯ: ВЫКЛ"
}

func (a *app) layout() {
	cr, _ := getClientRect(a.hwnd)
	w := cr.Right
	x0, x1 := int32(pad+12), w-int32(pad+12)
	gap := int32(16)
	usable := x1 - x0 - gap
	leftW := usable * 45 / 100
	if leftW < 400 {
		leftW = 400
	}
	if leftW > usable-420 {
		leftW = usable - 420
	}
	leftEnd := x0 + leftW
	rightStart := leftEnd + gap
	half := (leftW - 10) / 2
	a.gamePanel = rect{x0, 92, leftEnd, 276}
	a.timerPanel = rect{x0, 290, leftEnd, 412}
	a.mongoPanel = rect{x0, 426, leftEnd, 572}
	a.logPanel = rect{x0, 586, leftEnd, 730}
	a.raidPanel = rect{rightStart, 92, x1, 730}
	a.statusRect = rect{pad, 746, w - pad, 774}
	a.buttons = []uiButton{
		{btnPick, "ВЫБРАТЬ ОКНО", rect{x0 + 12, 158, x0 + 12 + half, 194}, false},
		{btnCycle, "СМЕНИТЬ ЦЕЛЬ", rect{leftEnd - 12 - half, 158, leftEnd - 12, 194}, false},
		{btnMove, a.moveLabel(), rect{x0 + 12, 202, leftEnd - 12, 238}, false},
		{btnMode, a.modeLabel(), rect{x0 + 12, 242, leftEnd - 12, 272}, false},
		{btnMongo, "ПОДКЛЮЧИТЬ", rect{leftEnd - 204, 504, leftEnd - 102, 540}, false},
		{btnClearMongo, "ОЧИСТИТЬ", rect{leftEnd - 94, 504, leftEnd - 12, 540}, false},
		{btnBrowse, "ОБЗОР…", rect{leftEnd - 98, 620, leftEnd - 12, 656}, false},
		{btnClearRaids, "ОЧИСТИТЬ СПИСОК", rect{x1 - 158, 680, x1 - 12, 712}, false},
	}
	a.mongoRect = rect{x0 + 12, 460, leftEnd - 12, 496}
	a.logRect = rect{x0 + 12, 620, leftEnd - 108, 656}
	const toggleGap = int32(8)
	toggleX := x0 + 12
	toggleRight := leftEnd - 12
	cell := (toggleRight - toggleX - toggleGap) / 2
	a.toggleRects = a.toggleRects[:0]
	for i := int32(0); i < int32(len(spawnEvents)); i++ {
		col := i % 2
		row := i / 2
		l := toggleX + col*(cell+toggleGap)
		top := int32(326) + row*40
		a.toggleRects = append(a.toggleRects, rect{l, top, l + cell, top + 34})
	}
}

func (a *app) hit(x, y int32) (buttonID, bool) {
	for _, b := range a.buttons {
		if ptInRect(b.bounds, x, y) {
			return b.id, true
		}
	}
	return 0, false
}

// ---------- actions ----------

func (a *app) setField(f int) {
	prev := a.focus
	if prev == f {
		return
	}
	a.focus = f
	switch prev {
	case fieldLog:
		a.applyLogPath(false)
	case fieldMongo:
		a.saveMongoURI()
	}
	invalidate(a.hwnd)
}

func (a *app) click(id buttonID) {
	switch id {
	case btnPick:
		a.status = "Зажми ЛКМ, наведи на игру и отпусти • Esc отмена"
		a.timerCard.SetVisible(false)
		a.raidCard.SetVisible(false)
		a.noticeCard.SetVisible(false)
		invalidate(a.hwnd)
		a.picker.Start()
	case btnCycle:
		shown := a.shownEvents()
		if len(shown) == 0 {
			a.status = "Все таймеры выключены — включи хотя бы один галочкой"
			invalidate(a.hwnd)
			break
		}
		next := shown[0]
		for _, i := range shown {
			if i > a.selected {
				next = i
				break
			}
		}
		a.selected = next
		a.status = "Активное событие: " + spawnEvents[a.selected].name
		a.timerCard.Refresh()
		invalidate(a.hwnd)
	case btnMove:
		a.moving = !a.moving
		a.timerCard.SetMoveMode(a.moving)
		a.raidCard.SetMoveMode(a.moving)
		a.buttons[2].label = a.moveLabel()
		if a.moving {
			a.status = "Перетащи карточки за любую точку поверх игры"
		} else {
			a.status = "Позиции карточек сохранены"
			a.saveConfig()
		}
		invalidate(a.hwnd)
	case btnBrowse:
		if p := browseLogFile(a.hwnd); p != "" {
			a.logInput = p
			a.applyLogPath(true)
		}
		invalidate(a.hwnd)
	case btnClearRaids:
		a.raids = nil
		a.status = "Список рейдов очищен"
		a.refreshCards()
		invalidate(a.hwnd)
	case btnMode:
		a.cfg.AlwaysOnTop = !a.cfg.AlwaysOnTop
		a.saveConfig()
		a.refreshCards()
		a.status = "Режим: " + a.modeLabel()
		for i := range a.buttons {
			if a.buttons[i].id == btnMode {
				a.buttons[i].label = a.modeLabel()
			}
		}
		invalidate(a.hwnd)
	case btnMongo:
		a.connectMongo()
	case btnClearMongo:
		a.clearMongoURI()
	}
}

func (a *app) clearMongoURI() {
	a.mongoURI = ""
	a.cfg.MongoURIProtected = ""
	a.cfg.save()
	if a.mongo != nil {
		a.mongo.Connect("")
	}
	a.mongoState = "URI очищен • MongoDB отключена"
	if a.focus == fieldMongo {
		a.focus = fieldNone
	}
	invalidate(a.hwnd)
}

func (a *app) modeLabel() string {
	if a.cfg.AlwaysOnTop {
		return "РЕЖИМ: ПОВЕРХ ВСЕГО"
	}
	return "РЕЖИМ: ТОЛЬКО АКТИВНОЕ ОКНО"
}

func (a *app) saveMongoURI() {
	protected, err := protectURI(strings.TrimSpace(a.mongoURI))
	if err != nil {
		a.mongoState = "Не удалось сохранить URI MongoDB"
		return
	}
	a.cfg.MongoURIProtected = protected
	a.cfg.save()
}

func (a *app) connectMongo() {
	uri := strings.TrimSpace(a.mongoURI)
	if !strings.HasPrefix(uri, "mongodb://") && !strings.HasPrefix(uri, "mongodb+srv://") {
		a.mongoState = "Укажи MongoDB URI (mongodb:// или mongodb+srv://)"
		invalidate(a.hwnd)
		return
	}
	a.saveMongoURI()
	a.mongo.Connect(uri)
	a.mongoState = "Подключение к MongoDB…"
	invalidate(a.hwnd)
}

func (a *app) toggleEvent(i int) {
	name := spawnEvents[i].name
	if a.hidden[name] {
		delete(a.hidden, name)
		a.status = name + ": показывается"
	} else {
		a.hidden[name] = true
		a.status = name + ": скрыто"
	}
	a.saveConfig()
	a.refreshCards()
	invalidate(a.hwnd)
}

func (a *app) applyLogPath(force bool) {
	p := strings.Trim(strings.TrimSpace(a.logInput), `"`)
	a.logInput = p
	if !force {
		if a.watcher != nil && p == a.watcher.input {
			return
		}
		if a.watcher == nil && p == "" {
			return
		}
	}
	a.cfg.LogPath = p
	a.saveConfig()
	a.raids = nil
	if p == "" {
		a.watcher = nil
		a.logOK = false
		a.logState = "Путь не задан — рейды не читаются"
	} else {
		a.watcher = newLogWatcher(p)
		a.suppressRaidNotifications = true
		a.status = "Путь к логам сохранён"
		a.pollLog()
	}
	a.refreshCards()
	invalidate(a.hwnd)
}

func (a *app) pollLog() {
	if a.watcher == nil {
		return
	}
	got, err := a.watcher.poll()
	if err != nil {
		a.logOK = false
		a.logState = "Ошибка: " + err.Error()
		return
	}
	suppress := a.suppressRaidNotifications
	a.suppressRaidNotifications = false
	a.logOK = true
	a.logState = fmt.Sprintf("Читаю %s • найдено рейдов: %d", filepath.Base(a.watcher.file), a.watcher.Total)
	if len(got) > 0 {
		for _, parsed := range got {
			if parsed.Record != nil && a.mongo != nil {
				a.mongo.Enqueue(*parsed.Record)
			}
			if parsed.Raid != nil {
				a.raids = append(a.raids, *parsed.Raid)
			}
		}
		if len(a.raids) > maxRaids {
			a.raids = a.raids[len(a.raids)-maxRaids:]
		}
		for i := len(got) - 1; i >= 0; i-- {
			if got[i].Raid != nil {
				a.status = "Рейд: " + got[i].Raid.text
				break
			}
		}
		if !suppress {
			for _, event := range got {
				if event.Raid != nil {
					a.showNotification(event.Raid.notice, time.Now())
				}
			}
		}
	}
}

// Оставляет только рейды, открытые не раньше чем raidTTL назад.
func pruneRaids(raids []raidEntry, now time.Time) []raidEntry {
	kept := raids[:0]
	for _, e := range raids {
		if now.Sub(e.at) < raidTTL {
			kept = append(kept, e)
		}
	}
	return kept
}

func (a *app) showNotification(text string, now time.Time) {
	if a.noticeText != "" && now.Before(a.noticeUntil) {
		a.noticeQueue = append(a.noticeQueue, text)
		return
	}
	a.noticeText = text
	a.noticeUntil = now.Add(5 * time.Second)
	messageBeep()
	if a.noticeCard != nil {
		a.noticeCard.SetVisible(true)
		a.noticeCard.Refresh()
	}
}

func (a *app) inputChar(ch uint16) {
	p, max := &a.logInput, 400
	if a.focus == fieldMongo {
		p, max = &a.mongoURI, 500
	}
	switch {
	case ch == 1: // Ctrl+A — очистить поле целиком
		*p = ""
	case ch == 8:
		if runes := []rune(*p); len(runes) > 0 {
			*p = string(runes[:len(runes)-1])
		}
	case ch == 13:
		if a.focus == fieldMongo {
			a.connectMongo()
		} else {
			a.applyLogPath(true)
		}
	case ch == 22: // Ctrl+V
		t := clipboardText()
		if n := len([]rune(*p)) + len([]rune(t)); n <= max {
			*p += t
		}
	case ch >= 32 && ch != 127 && (ch < 0xD800 || ch > 0xDFFF):
		if len([]rune(*p)) < max {
			*p += string(rune(ch))
		}
	}
	invalidate(a.hwnd)
}

func (a *app) onWindowPicked(h hwnd) {
	if h == 0 {
		a.status = "Окно не выбрано"
		invalidate(a.hwnd)
		return
	}
	a.target = h
	title := getWindowText(h)
	pid := windowPID(h)
	exe := processName(pid)
	a.cfg.TargetExe, a.cfg.TargetTitle = exe, title
	a.cfg.save()
	a.targetInfo = fmt.Sprintf("%s  |  %s  |  PID %d", title, exe, pid)
	a.status = "Оверлей подключён к выбранному окну"
	a.timerCard.SetTarget(h)
	a.raidCard.SetTarget(h)
	a.noticeCard.SetTarget(h)
	a.timerCard.SetVisible(true)
	a.raidCard.SetVisible(true)
	a.noticeCard.SetVisible(a.noticeUntil.After(time.Now()))
	invalidate(a.hwnd)
}

func (a *app) saveConfig() {
	if a.timerCard != nil && a.raidCard != nil {
		a.cfg.HasPos = true
		a.cfg.TimerX, a.cfg.TimerY = a.timerCard.offsetX, a.timerCard.offsetY
		a.cfg.RaidX, a.cfg.RaidY = a.raidCard.offsetX, a.raidCard.offsetY
	}
	a.cfg.HiddenEvents = a.cfg.HiddenEvents[:0]
	for _, e := range spawnEvents {
		if a.hidden[e.name] {
			a.cfg.HiddenEvents = append(a.cfg.HiddenEvents, e.name)
		}
	}
	a.saveMongoURI()
	a.cfg.save()
}

// ---------- paint ----------

func (a *app) panel(dc windows.Handle, bounds rect, label string) {
	fillRoundRect(dc, bounds, 16, colPanel)
	strokeRoundRect(dc, bounds, 16, colBorder, 1)
	fillRoundRect(dc, rect{bounds.Left + 14, bounds.Top + 15, bounds.Left + 18, bounds.Top + 21}, 2, colAccent)
	selectObject(dc, a.fontBold)
	setTextColor(dc, colMuted)
	put(dc, label, rect{bounds.Left + 25, bounds.Top + 8, bounds.Right - 14, bounds.Top + 28}, dtLeft|dtVCenter|dtSingleLine)
}

func (a *app) paint(dc windows.Handle, rc rect) {
	w := rc.Right
	fillRect(dc, &rc, a.bg)
	setBkMode(dc, transparent)

	selectObject(dc, a.fontBig)
	setTextColor(dc, colText)
	fillRoundRect(dc, rect{pad, 14, pad + 36, 50}, 11, colAccent)
	selectObject(dc, a.fontBold)
	setTextColor(dc, colAccentForeground)
	put(dc, "A", rect{pad, 14, pad + 36, 50}, dtCenter|dtVCenter|dtSingleLine)
	selectObject(dc, a.fontBig)
	setTextColor(dc, colText)
	put(dc, "EasySAO", rect{pad + 48, 12, w - 160, 46}, dtLeft|dtVCenter|dtSingleLine)
	selectObject(dc, a.fontBold)
	setTextColor(dc, colAccent)
	put(dc, time.Now().Format("15:04:05"), rect{w - 160, 12, w - pad, 46}, dtRight|dtVCenter|dtSingleLine)
	selectObject(dc, a.font)
	setTextColor(dc, colMuted)
	put(dc, "Таймеры спавна и рейды поверх игры", rect{pad, 48, w - pad, 72}, dtLeft|dtVCenter|dtSingleLine)

	a.panel(dc, a.gamePanel, "ПОДКЛЮЧЕНИЕ К ИГРЕ")
	a.panel(dc, a.timerPanel, "ТАЙМЕРЫ СПАВНА")
	a.panel(dc, a.mongoPanel, "БАЗА ДАННЫХ")
	a.panel(dc, a.logPanel, "ИСТОЧНИК ЛОГА")
	a.panel(dc, a.raidPanel, "ИСТОРИЯ РЕЙДОВ • 3 МИНУТЫ")

	selectObject(dc, a.font)
	if a.targetInfo == "" {
		setTextColor(dc, colMuted)
	} else {
		setTextColor(dc, colAccent)
	}
	put(dc, a.targetInfoOrPlaceholder(), rect{a.gamePanel.Left + 14, 126, a.gamePanel.Right - 14, 152}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

	for _, b := range a.buttons {
		col, hot, textColor := colOverlay, colBorder, colText
		switch b.id {
		case btnPick, btnMongo:
			col, hot, textColor = colAccent, colAccentHover, colAccentForeground
		case btnCycle, btnBrowse:
			col, hot, textColor = colRaised, colOverlay, colText
		case btnClearMongo:
			col, hot, textColor = rgb(70, 32, 38), rgb(127, 29, 29), rgb(252, 165, 165)
		case btnClearRaids:
			col, hot, textColor = colBad, rgb(220, 38, 38), rgb(255, 255, 255)
		case btnMove:
			if a.moving {
				col, hot, textColor = colGood, rgb(22, 163, 74), rgb(5, 46, 22)
			} else {
				col, hot, textColor = colRaised, colOverlay, colMuted
			}
		case btnMode:
			col, hot, textColor = colOverlay, colBorder, colAccent
		}
		if b.hot {
			col = hot
		}
		fillRoundRect(dc, b.bounds, 12, col)
		if b.id != btnPick && b.id != btnMongo && b.id != btnClearRaids && !(b.id == btnMove && a.moving) {
			strokeRoundRect(dc, b.bounds, 12, colBorder, 1)
		}
		selectObject(dc, a.fontBold)
		setTextColor(dc, textColor)
		put(dc, b.label, b.bounds, dtCenter|dtVCenter|dtSingleLine)
	}

	for i, r := range a.toggleRects {
		a.paintToggle(dc, r, i)
	}
	maskedURI := strings.Repeat("•", len([]rune(a.mongoURI)))
	a.paintField(dc, a.mongoRect, maskedURI, a.focus == fieldMongo, "mongodb://host:27017/database")
	selectObject(dc, a.font)
	if strings.Contains(a.mongoState, "подключ") || strings.Contains(a.mongoState, "синхрониз") {
		setTextColor(dc, colGood)
	} else {
		setTextColor(dc, colMuted)
	}
	put(dc, a.mongoState+" • URI защищён Windows", rect{a.mongoPanel.Left + 14, 544, a.mongoPanel.Right - 14, 566}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	a.paintField(dc, a.logRect, a.logInput, a.focus == fieldLog, `C:\Users\...\logs`)

	selectObject(dc, a.font)
	if a.logOK {
		setTextColor(dc, colGood)
	} else {
		setTextColor(dc, colBad)
	}
	put(dc, a.logState, rect{a.logPanel.Left + 14, 664, a.logPanel.Right - 14, 688}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

	y := int32(130)
	if len(a.raids) == 0 {
		setTextColor(dc, colMuted)
		put(dc, "Пока нет рейдов — записи появятся из latest.log", rect{a.raidPanel.Left + 14, y, a.raidPanel.Right - 14, y + 28}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	for i, shown := len(a.raids)-1, 0; i >= 0 && shown < listShown; i, shown = i-1, shown+1 {
		e := a.raids[i]
		if shown%2 == 1 {
			fillRoundRect(dc, rect{a.raidPanel.Left + 10, y, a.raidPanel.Right - 10, y + 25}, 5, colRaised)
		}
		selectObject(dc, a.fontBold)
		setTextColor(dc, colWarm)
		put(dc, e.at.Format("15:04"), rect{a.raidPanel.Left + 18, y, a.raidPanel.Left + 78, y + 25}, dtLeft|dtVCenter|dtSingleLine)
		selectObject(dc, a.font)
		setTextColor(dc, colText)
		put(dc, e.text, rect{a.raidPanel.Left + 84, y, a.raidPanel.Right - 20, y + 25}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		y += 27
	}

	selectObject(dc, a.font)
	setTextColor(dc, colMuted)
	fillRoundRect(dc, a.statusRect, 10, colPanel)
	strokeRoundRect(dc, a.statusRect, 10, colBorder, 1)
	fillRoundRect(dc, rect{a.statusRect.Left + 12, a.statusRect.Top + 11, a.statusRect.Left + 18, a.statusRect.Top + 17}, 3, colAccent)
	put(dc, a.status, rect{a.statusRect.Left + 28, a.statusRect.Top, a.statusRect.Right - 12, a.statusRect.Bottom}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
}

// Галочка таймера: квадрат + название цветом таймера (серым, если выключен).
func (a *app) paintToggle(dc windows.Handle, r rect, i int) {
	on := a.eventShown(i)
	fillRoundRect(dc, r, 12, colRaised)
	border := colBorder
	if on {
		border = colAccent
	}
	strokeRoundRect(dc, r, 12, border, 1)
	box := rect{r.Left + 10, r.Top + 9, r.Left + 28, r.Top + 27}
	if on {
		fillRoundRect(dc, box, 5, colAccent)
		selectObject(dc, a.fontBold)
		setTextColor(dc, colAccentForeground)
		put(dc, "✓", box, dtCenter|dtVCenter|dtSingleLine)
	} else {
		fillRoundRect(dc, box, 5, colBorder)
		fillRoundRect(dc, rect{box.Left + 2, box.Top + 2, box.Right - 2, box.Bottom - 2}, 4, colRaised)
	}
	selectObject(dc, a.fontBold)
	if on {
		setTextColor(dc, eventColors[i])
	} else {
		setTextColor(dc, colMuted)
	}
	put(dc, spawnEvents[i].name, rect{box.Right + 8, r.Top, r.Right - 6, r.Bottom}, dtLeft|dtVCenter|dtSingleLine)
}

func (a *app) paintField(dc windows.Handle, r rect, s string, focused bool, placeholder string) {
	if focused {
		fillRoundRect(dc, r, 8, colAccent)
		fillRoundRect(dc, rect{r.Left + 2, r.Top + 2, r.Right - 2, r.Bottom - 2}, 10, colRaised)
	} else {
		fillRoundRect(dc, r, 10, colRaised)
		strokeRoundRect(dc, r, 10, colBorder, 1)
	}
	selectObject(dc, a.font)
	inner := rect{r.Left + 12, r.Top, r.Right - 10, r.Bottom}
	flags := uint32(dtLeft | dtVCenter | dtSingleLine)
	if s == "" && !focused {
		setTextColor(dc, colMuted)
		put(dc, placeholder, inner, flags)
		return
	}
	setTextColor(dc, colText)
	if focused {
		runes := []rune(s)
		if len(runes) > 42 { // показываем конец строки, где идёт ввод
			s = "…" + string(runes[len(runes)-41:])
		}
		if time.Now().UnixMilli()/500%2 == 0 {
			s += "|"
		}
	} else {
		flags |= dtPathEllipsis
	}
	put(dc, s, inner, flags)
}

func (a *app) targetInfoOrPlaceholder() string {
	if a.targetInfo == "" {
		return "Целевое окно не выбрано"
	}
	return "Подключено: " + a.targetInfo
}

func (a *app) shutdown() {
	a.saveConfig()
	if a.mongo != nil {
		a.mongo.Close()
	}
	if a.picker != nil && a.picker.active {
		a.picker.Stop()
	}
	if a.timerCard != nil {
		a.timerCard.Close()
	}
	if a.raidCard != nil {
		a.raidCard.Close()
	}
	if a.noticeCard != nil {
		a.noticeCard.Close()
	}
	for _, h := range []windows.Handle{a.font, a.fontBig, a.fontBold, a.bg} {
		if h != 0 {
			deleteObject(h)
		}
	}
}

func loword(l uintptr) uint16 { return uint16(l) }
func hiword(l uintptr) uint16 { return uint16(l >> 16) }
func ptInRect(r rect, x, y int32) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}
