//go:build windows

package main

import (
	"fmt"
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
	btnAddRaid
	btnClearRaids
)
const wmChar = 0x0102
const vkReturn = 0x0D

type uiButton struct {
	id     buttonID
	label  string
	bounds rect
	hot    bool
}
type raidEntry struct {
	at   time.Time
	text string
}

type app struct {
	hwnd                hwnd
	inst                windows.Handle
	font, fontBig, bg   windows.Handle
	timerCard, raidCard *overlay
	picker              *picker
	target              hwnd
	targetInfo, status  string
	buttons             []uiButton
	selected            int
	moving              bool
	inputMode           int // 1 = raid, 2 = EP period
	raidInput, epInput  string
	raids               []raidEntry
	epMinutes           int
	epNext              time.Time
	lastRefresh         time.Time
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
	a := &app{inst: inst, status: "Нажми «Выбрать окно» и укажи окно игры", epMinutes: 60, epInput: "60", epNext: time.Now().Add(time.Hour), bg: createBrush(rgb(20, 22, 28)), font: createFont(-16, fwNormal, "Segoe UI"), fontBig: createFont(-22, fwBold, "Segoe UI")}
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
	cls := windows.StringToUTF16Ptr("EasySAOManager")
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: csHRedraw | csVRedraw | csDblClks, WndProc: syscall.NewCallback(mainWndProc), Instance: inst, Cursor: loadCursor(idcArrow), Background: a.bg, ClassName: cls}
	if _, err = registerClass(&wc); err != nil {
		return err
	}
	h, err := createWindow(wsExAppWindow, wsCaption|wsSysMenu|wsMinBox|wsVisible|wsClipChildren, "EasySAOManager", "EasySAO — игровой оверлей", 160, 100, 540, 620, 0, inst)
	if err != nil {
		return err
	}
	a.hwnd = h
	a.layoutButtons()
	a.picker = newPicker(inst, h, a.timerCard.hwnd, a.onWindowPicked)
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
		var ps paintStruct
		dc := beginPaint(h, &ps)
		a.paint(dc)
		endPaint(h, &ps)
		return 0
	case wmSize:
		a.layoutButtons()
		invalidate(h)
		return 0
	case wmLButtonDown:
		x, y := int32(loword(lParam)), int32(hiword(lParam))
		if a.picker != nil && a.picker.active {
			a.picker.OnMouseMove()
			return 0
		}
		if x >= 22 && x <= 342 && y >= 320 && y <= 364 {
			a.inputMode = 1
			setFocus(h)
			return 0
		}
		if x >= 190 && x <= 300 && y >= 224 && y <= 268 {
			a.inputMode = 2
			setFocus(h)
			return 0
		}
		a.inputMode = 0
		if id, ok := a.hit(x, y); ok {
			a.click(id)
		}
		return 0
	case wmLButtonUp:
		if a.picker != nil && a.picker.active {
			a.picker.Finish()
			a.timerCard.SetVisible(true)
			a.raidCard.SetVisible(true)
			invalidate(h)
			return 0
		}
		return 0
	case wmMouseMove:
		if a.picker != nil && a.picker.active {
			a.picker.OnMouseMove()
			return 0
		}
		x, y := int32(loword(lParam)), int32(hiword(lParam))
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
		if a.inputMode != 0 {
			a.inputChar(uint16(wParam))
			return 0
		}
	case wmKeyDown:
		if wParam == vkEscape && a.picker != nil && a.picker.active {
			a.picker.Stop()
			a.timerCard.SetVisible(true)
			a.raidCard.SetVisible(true)
			a.status = "Выбор окна отменён"
			invalidate(h)
			return 0
		}
		if wParam == vkReturn && a.inputMode == 1 {
			a.addRaid()
			return 0
		}
	case wmTimer:
		if !time.Now().Before(a.epNext) {
			a.epNext = a.epNext.Add(time.Duration(a.epMinutes) * time.Minute)
		}
		if a.timerCard != nil {
			a.timerCard.sync()
		}
		if a.raidCard != nil {
			a.raidCard.sync()
		}
		if time.Since(a.lastRefresh) >= time.Second {
			a.lastRefresh = time.Now()
			if a.timerCard != nil {
				a.timerCard.Refresh()
			}
			if a.raidCard != nil {
				a.raidCard.Refresh()
			}
			invalidate(h)
		}
		return 0
	case wmStateChanged:
		if a.timerCard != nil {
			a.timerCard.Refresh()
		}
		if a.raidCard != nil {
			a.raidCard.Refresh()
		}
		invalidate(h)
		return 0
	case wmDestroy:
		killTimer(h, 1)
		postQuitMessage(0)
		return 0
	}
	return defWindowProc(h, m, wParam, lParam)
}

func (a *app) layoutButtons() {
	cr, _ := getClientRect(a.hwnd)
	w := cr.Right
	pad := int32(22)
	gap := 10
	half := (w - 2*pad - int32(gap)) / 2
	a.buttons = []uiButton{
		{btnPick, "ВЫБРАТЬ ОКНО ИГРЫ", rect{pad, 84, pad + half, 128}, false},
		{btnCycle, "СМЕНИТЬ АКТИВНОЕ", rect{pad + half + int32(gap), 84, w - pad, 128}, false},
		{btnMove, "РЕЖИМ ПЕРЕМЕЩЕНИЯ: ВЫКЛ", rect{pad, 138, w - pad, 180}, false},
		{btnApplyEP, "ПРИМЕНИТЬ", rect{310, 224, w - pad, 268}, false},
		{btnAddRaid, "ЗАПИСАТЬ РЕЙД", rect{pad + 330, 320, w - pad, 364}, false},
		{btnClearRaids, "ОЧИСТИТЬ РЕЙДЫ", rect{pad, 503, w - pad, 545}, false},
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
func (a *app) click(id buttonID) {
	switch id {
	case btnPick:
		a.status = "Зажми ЛКМ, наведи на игру и отпусти • Esc отмена"
		a.timerCard.SetVisible(false)
		a.raidCard.SetVisible(false)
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
		if a.moving {
			a.buttons[2].label = "РЕЖИМ ПЕРЕМЕЩЕНИЯ: ВКЛ • ТЯНИ КАРТОЧКИ"
		} else {
			a.buttons[2].label = "РЕЖИМ ПЕРЕМЕЩЕНИЯ: ВЫКЛ"
		}
		a.status = "Перетащи карточки за любую точку поверх игры"
		invalidate(a.hwnd)
	case btnApplyEP:
		if n, e := strconv.Atoi(strings.TrimSpace(a.epInput)); e == nil && n > 0 && n <= 1440 {
			a.epMinutes = n
			a.epNext = time.Now().Add(time.Duration(n) * time.Minute)
			a.status = fmt.Sprintf("Интервал ЭП установлен: %d мин", n)
		} else {
			a.status = "Для ЭП укажи интервал от 1 до 1440 минут"
		}
		invalidate(a.hwnd)
		a.timerCard.Refresh()
	case btnAddRaid:
		a.addRaid()
	case btnClearRaids:
		a.raids = nil
		a.status = "Список рейдов очищен"
		a.raidCard.Refresh()
		invalidate(a.hwnd)
	}
}
func (a *app) inputChar(ch uint16) {
	var p *string
	max := 64
	if a.inputMode == 1 {
		p = &a.raidInput
	} else {
		p = &a.epInput
		max = 4
	}
	if ch == 8 {
		if runes := []rune(*p); len(runes) > 0 {
			*p = string(runes[:len(runes)-1])
		}
	} else if ch == 13 {
		if a.inputMode == 1 {
			a.addRaid()
		} else {
			a.click(btnApplyEP)
		}
	} else if (ch >= 32 && ch <= 126) || (ch >= 160) {
		if len(*p) < max {
			*p += string(rune(ch))
		}
	}
	invalidate(a.hwnd)
}
func (a *app) addRaid() {
	s := strings.TrimSpace(a.raidInput)
	if s == "" {
		return
	}
	a.raids = append(a.raids, raidEntry{time.Now(), s})
	if len(a.raids) > 6 {
		a.raids = a.raids[len(a.raids)-6:]
	}
	a.raidInput = ""
	a.status = "Записан рейд: " + s
	a.raidCard.Refresh()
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
	a.timerCard.SetVisible(true)
	a.raidCard.SetVisible(true)
	invalidate(a.hwnd)
}

func (a *app) paint(dc windows.Handle) {
	rc, _ := getClientRect(a.hwnd)
	fillRect(dc, &rc, a.bg)
	setBkMode(dc, transparent)
	selectObject(dc, a.fontBig)
	setTextColor(dc, rgb(247, 248, 252))
	r := rect{22, 18, rc.Right - 22, 52}
	drawText(dc, "EasySAO", &r, dtLeft|dtVCenter|dtSingleLine)
	selectObject(dc, a.font)
	setTextColor(dc, rgb(150, 160, 180))
	r = rect{24, 52, rc.Right - 22, 78}
	drawText(dc, "Игровой оверлей таймеров и рейдов", &r, dtLeft|dtVCenter|dtSingleLine)
	for _, b := range a.buttons {
		color := rgb(48, 76, 130)
		if b.hot {
			color = rgb(63, 100, 170)
		}
		if b.id == btnMove && a.moving {
			color = rgb(42, 130, 95)
		}
		br := createBrush(color)
		rr := b.bounds
		fillRect(dc, &rr, br)
		deleteObject(br)
		setTextColor(dc, rgb(250, 251, 255))
		drawText(dc, b.label, &rr, dtCenter|dtVCenter|dtSingleLine)
	}
	setTextColor(dc, rgb(185, 195, 210))
	r = rect{22, 190, rc.Right - 22, 214}
	drawText(dc, "Период ЭП (минуты)", &r, dtLeft|dtVCenter|dtSingleLine)
	paintInput(dc, rect{22, 224, 190, 268}, a.epInput, a.inputMode == 2, "60")
	setTextColor(dc, rgb(185, 195, 210))
	r = rect{22, 286, rc.Right - 22, 310}
	drawText(dc, "Новая запись рейда — укажи локацию", &r, dtLeft|dtVCenter|dtSingleLine)
	paintInput(dc, rect{22, 320, 342, 364}, a.raidInput, a.inputMode == 1, "локация")
	setTextColor(dc, rgb(135, 195, 250))
	r = rect{22, 378, rc.Right - 22, 404}
	drawText(dc, a.targetInfoOrPlaceholder(), &r, dtLeft|dtVCenter|dtSingleLine|dtNoClip)
	setTextColor(dc, rgb(180, 190, 205))
	r = rect{22, 407, rc.Right - 22, 430}
	drawText(dc, a.status, &r, dtLeft|dtVCenter|dtSingleLine|dtNoClip)
	selectObject(dc, a.fontBig)
	setTextColor(dc, rgb(245, 246, 250))
	r = rect{22, 440, rc.Right - 22, 470}
	drawText(dc, "Последние рейды", &r, dtLeft|dtVCenter|dtSingleLine)
	selectObject(dc, a.font)
	setTextColor(dc, rgb(210, 215, 225))
	y := int32(473)
	for i := len(a.raids) - 1; i >= 0 && y < 502; i-- {
		r = rect{24, y, rc.Right - 24, y + 23}
		drawText(dc, a.raids[i].at.Format("15:04")+"   Рейд ("+a.raids[i].text+")", &r, dtLeft|dtVCenter|dtSingleLine|dtNoClip)
		y += 22
	}
}
func paintInput(dc windows.Handle, r rect, text string, focused bool, placeholder string) {
	bg := createBrush(rgb(33, 36, 45))
	fillRect(dc, &r, bg)
	deleteObject(bg)
	setTextColor(dc, rgb(245, 246, 250))
	if text == "" {
		text = placeholder
		setTextColor(dc, rgb(115, 125, 145))
	}
	inner := rect{r.Left + 10, r.Top, r.Right - 8, r.Bottom}
	drawText(dc, text, &inner, dtLeft|dtVCenter|dtSingleLine|dtNoClip)
	if focused {
		pen := createBrush(rgb(95, 145, 240))
		fillRect(dc, &rect{r.Left, r.Top, r.Right, r.Top + 2}, pen)
		deleteObject(pen)
	}
}
func (a *app) targetInfoOrPlaceholder() string {
	if a.targetInfo == "" {
		return "Целевое окно не выбрано"
	}
	return "Подключено: " + a.targetInfo
}
func (a *app) shutdown() {
	if a.picker != nil && a.picker.active {
		a.picker.Stop()
	}
	if a.timerCard != nil {
		a.timerCard.Close()
	}
	if a.raidCard != nil {
		a.raidCard.Close()
	}
	for _, h := range []windows.Handle{a.font, a.fontBig, a.bg} {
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
