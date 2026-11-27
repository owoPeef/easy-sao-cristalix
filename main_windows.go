//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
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
	btnApplyEP
	btnBrowse
	btnClearRaids
)

const (
	wmChar = 0x0102

	fieldNone = 0
	fieldEP   = 1
	fieldLog  = 2

	pad       = 20
	maxRaids  = 20
	listShown = 5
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
	epRect, logRect                 rect
	selected                        int
	moving                          bool
	focus                           int
	epInput, logInput               string
	raids                           []raidEntry
	epMinutes                       int
	epNext                          time.Time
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
var eventNames = []string{"ЛП", "СП", "СЛП", "ЭП"}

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
		status:    "Нажми «Выбрать окно» и укажи окно игры",
		epMinutes: cfg.EPMinutes, epInput: strconv.Itoa(cfg.EPMinutes),
		epNext:          time.Now().Add(time.Duration(cfg.EPMinutes) * time.Minute),
		logInput:        cfg.LogPath,
		lastEventMinute: time.Now().Unix() / 60,
		bg:              createBrush(colBg),
		font:            createFont(-16, fwNormal, "Segoe UI"),
		fontBig:         createFont(-24, fwBold, "Segoe UI"),
		fontBold:        createFont(-14, fwBold, "Segoe UI"),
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
	h, err := createWindow(wsExAppWindow, wsCaption|wsSysMenu|wsMinBox|wsVisible|wsClipChildren, "EasySAOManager", "EasySAO — игровой оверлей", 160, 60, 540, 700, 0, inst)
	if err != nil {
		return err
	}
	a.hwnd = h
	a.layout()
	a.picker = newPicker(inst, h, a.timerCard.hwnd, a.onWindowPicked)
	a.applyLogPath(true)
	setTimer(h, 1, 100)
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
		if ptInRect(a.epRect, x, y) {
			a.setField(fieldEP)
			setFocus(h)
			return 0
		}
		if ptInRect(a.logRect, x, y) {
			a.setField(fieldLog)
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
		postQuitMessage(0)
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
	epDue := !now.Before(a.epNext)
	for !now.Before(a.epNext) {
		a.epNext = a.epNext.Add(time.Duration(a.epMinutes) * time.Minute)
	}
	if epDue {
		a.showNotification("Открылось ЭП", now)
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
	minute := now.Unix() / 60
	if minute != a.lastEventMinute {
		a.lastEventMinute = minute
		if name := eventAtMinute(now); name != "" {
			a.showNotification("Открылось "+name, now)
		}
	}
	if sec := now.Unix(); sec != a.lastSec {
		a.lastSec = sec
		a.pollLog()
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
	half := (x1 - x0 - 10) / 2
	a.buttons = []uiButton{
		{btnPick, "ВЫБРАТЬ ОКНО ИГРЫ", rect{x0, 144, x0 + half, 184}, false},
		{btnCycle, "СМЕНИТЬ АКТИВНОЕ", rect{x1 - half, 144, x1, 184}, false},
		{btnMove, a.moveLabel(), rect{x0, 192, x1, 232}, false},
		{btnApplyEP, "ПРИМЕНИТЬ", rect{x0 + 142, 286, x0 + 292, 322}, false},
		{btnBrowse, "ОБЗОР…", rect{x1 - 100, 376, x1, 412}, false},
		{btnClearRaids, "ОЧИСТИТЬ", rect{x1 - 100, 463, x1, 487}, false},
	}
	a.epRect = rect{x0, 286, x0 + 130, 322}
	a.logRect = rect{x0, 376, x1 - 110, 412}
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
	case fieldEP:
		a.applyEP(false)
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
		a.selected = (a.selected + 1) % len(eventNames)
		a.status = "Активное событие: " + eventNames[a.selected]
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
	case btnApplyEP:
		a.applyEP(true)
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
	}
}

func (a *app) applyEP(force bool) {
	n, e := strconv.Atoi(strings.TrimSpace(a.epInput))
	if e != nil || n <= 0 || n > 1440 {
		if force {
			a.status = "Для ЭП укажи интервал от 1 до 1440 минут"
		} else {
			a.epInput = strconv.Itoa(a.epMinutes)
		}
		invalidate(a.hwnd)
		return
	}
	if !force && n == a.epMinutes {
		return
	}
	a.epMinutes = n
	a.epNext = time.Now().Add(time.Duration(n) * time.Minute)
	a.cfg.EPMinutes = n
	a.saveConfig()
	a.status = fmt.Sprintf("Интервал ЭП установлен: %d мин", n)
	invalidate(a.hwnd)
	a.timerCard.Refresh()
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
		a.raids = append(a.raids, got...)
		if len(a.raids) > maxRaids {
			a.raids = a.raids[len(a.raids)-maxRaids:]
		}
		a.status = "Рейд: " + got[len(got)-1].text
		if !suppress {
			for _, event := range got {
				location := strings.TrimSpace(event.text)
				a.showNotification("Открылся рейд на "+location, time.Now())
			}
		}
	}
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

func eventAtMinute(now time.Time) string {
	switch now.Minute() {
	case 0, 30:
		return "ЛП"
	case 15, 45:
		return "СП"
	case 10, 40:
		return "СЛП"
	default:
		return ""
	}
}

func (a *app) inputChar(ch uint16) {
	p, max := &a.epInput, 4
	if a.focus == fieldLog {
		p, max = &a.logInput, 400
	}
	switch {
	case ch == 8:
		if runes := []rune(*p); len(runes) > 0 {
			*p = string(runes[:len(runes)-1])
		}
	case ch == 13:
		if a.focus == fieldLog {
			a.applyLogPath(true)
		} else {
			a.applyEP(true)
		}
	case ch == 22: // Ctrl+V
		t := clipboardText()
		if a.focus == fieldEP {
			t = strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, t)
		}
		if n := len([]rune(*p)) + len([]rune(t)); n <= max {
			*p += t
		}
	case ch >= 32 && ch != 127 && (ch < 0xD800 || ch > 0xDFFF):
		if a.focus == fieldEP && (ch < '0' || ch > '9') {
			break
		}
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
	a.cfg.EPMinutes = a.epMinutes
	a.cfg.save()
}

// ---------- paint ----------

func (a *app) panel(dc windows.Handle, w, top, bottom int32, label string) {
	fillRoundRect(dc, rect{pad, top, w - pad, bottom}, 12, colPanel)
	selectObject(dc, a.fontBold)
	setTextColor(dc, colMuted)
	put(dc, label, rect{pad + 12, top + 8, w - pad - 12, top + 26}, dtLeft|dtVCenter|dtSingleLine)
}

func (a *app) paint(dc windows.Handle, rc rect) {
	w := rc.Right
	x0, x1 := int32(pad+12), w-int32(pad+12)
	fillRect(dc, &rc, a.bg)
	setBkMode(dc, transparent)

	selectObject(dc, a.fontBig)
	setTextColor(dc, colText)
	put(dc, "EasySAO", rect{pad, 12, w - 160, 46}, dtLeft|dtVCenter|dtSingleLine)
	selectObject(dc, a.fontBold)
	setTextColor(dc, colAccent)
	put(dc, time.Now().Format("15:04:05"), rect{w - 160, 12, w - pad, 46}, dtRight|dtVCenter|dtSingleLine)
	selectObject(dc, a.font)
	setTextColor(dc, colMuted)
	put(dc, "Таймеры спавна и рейды поверх игры", rect{pad, 48, w - pad, 72}, dtLeft|dtVCenter|dtSingleLine)

	a.panel(dc, w, 84, 244, "ОКНО ИГРЫ")
	a.panel(dc, w, 256, 332, "ПЕРИОД ЭП (МИНУТЫ)")
	a.panel(dc, w, 344, 446, "ПУТЬ К ЛОГАМ КЛИЕНТА (ПАПКА ИЛИ latest.log)")
	a.panel(dc, w, 458, 620, "ПОСЛЕДНИЕ РЕЙДЫ")

	selectObject(dc, a.font)
	if a.targetInfo == "" {
		setTextColor(dc, colMuted)
	} else {
		setTextColor(dc, rgb(135, 195, 250))
	}
	put(dc, a.targetInfoOrPlaceholder(), rect{x0, 112, x1, 134}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

	for _, b := range a.buttons {
		col, hot := rgb(46, 72, 128), rgb(62, 96, 170)
		switch b.id {
		case btnCycle, btnBrowse, btnClearRaids:
			col, hot = rgb(48, 53, 68), rgb(66, 72, 92)
		case btnMove:
			if a.moving {
				col, hot = rgb(36, 112, 82), rgb(46, 138, 100)
			}
		}
		if b.hot {
			col = hot
		}
		fillRoundRect(dc, b.bounds, 8, col)
		selectObject(dc, a.fontBold)
		setTextColor(dc, rgb(250, 251, 255))
		put(dc, b.label, b.bounds, dtCenter|dtVCenter|dtSingleLine)
	}

	a.paintField(dc, a.epRect, a.epInput, a.focus == fieldEP, "60")
	a.paintField(dc, a.logRect, a.logInput, a.focus == fieldLog, `C:\Users\...\logs`)

	selectObject(dc, a.font)
	if a.logOK {
		setTextColor(dc, colGood)
	} else {
		setTextColor(dc, colBad)
	}
	put(dc, a.logState, rect{x0, 418, x1, 440}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

	y := int32(492)
	if len(a.raids) == 0 {
		setTextColor(dc, colMuted)
		put(dc, "Пока пусто — жду строку «Открылся рейд» в логе", rect{x0, y, x1, y + 24}, dtLeft|dtVCenter|dtSingleLine)
	}
	for i, shown := len(a.raids)-1, 0; i >= 0 && shown < listShown; i, shown = i-1, shown+1 {
		e := a.raids[i]
		selectObject(dc, a.fontBold)
		setTextColor(dc, colWarm)
		put(dc, e.at.Format("15:04"), rect{x0, y, x0 + 52, y + 24}, dtLeft|dtVCenter|dtSingleLine)
		selectObject(dc, a.font)
		setTextColor(dc, colText)
		put(dc, e.text, rect{x0 + 58, y, x1, y + 24}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		y += 24
	}

	selectObject(dc, a.font)
	setTextColor(dc, colMuted)
	put(dc, a.status, rect{pad, rc.Bottom - 32, w - pad, rc.Bottom - 8}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
}

func (a *app) paintField(dc windows.Handle, r rect, s string, focused bool, placeholder string) {
	if focused {
		fillRoundRect(dc, r, 8, colAccent)
		fillRoundRect(dc, rect{r.Left + 2, r.Top + 2, r.Right - 2, r.Bottom - 2}, 6, colField)
	} else {
		fillRoundRect(dc, r, 8, colField)
	}
	selectObject(dc, a.font)
	inner := rect{r.Left + 12, r.Top, r.Right - 10, r.Bottom}
	flags := uint32(dtLeft | dtVCenter | dtSingleLine)
	if s == "" && !focused {
		setTextColor(dc, rgb(105, 115, 135))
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
