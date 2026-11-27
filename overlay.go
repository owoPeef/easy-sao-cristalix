//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type cardKind int

const (
	cardTimers cardKind = iota
	cardRaids
	cardNotice
)

type overlay struct {
	hwnd, target                  hwnd
	inst                          windows.Handle
	app                           *app
	kind                          cardKind
	font, fontBold, titleFont, bg windows.Handle
	visible, moveMode             bool
	offsetX, offsetY              int32
	lastW, lastH                  int32
}

const (
	wmMove    = 0x0003
	htCaption = 2

	cardW        = 250
	noticeW      = 520
	noticeH      = 54
	raidRowH     = 26
	raidMaxShown = 4
)

func newOverlay(inst windows.Handle, a *app, kind cardKind) (*overlay, error) {
	o := &overlay{inst: inst, app: a, kind: kind, offsetX: 18, offsetY: 22}
	if kind == cardRaids {
		o.offsetX = 18 + cardW + 10
	}
	if kind == cardNotice {
		o.offsetX, o.offsetY = 0, 20
	}
	class := fmt.Sprintf("EasySAOOverlay%d", kind)
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: csHRedraw | csVRedraw, WndProc: syscall.NewCallback(o.wndProc), Instance: inst, Cursor: loadCursor(idcArrow), Background: createBrush(colBg), ClassName: windows.StringToUTF16Ptr(class)}
	if _, err := registerClass(&wc); err != nil {
		return nil, err
	}
	w, h := o.size()
	title := "EasySAO • Таймеры"
	if kind == cardRaids {
		title = "EasySAO • Рейды"
	} else if kind == cardNotice {
		title = "EasySAO • Уведомление"
	}
	win, err := createWindow(wsExLayered|wsExTransparent|wsExToolwindow|wsExNoActivate, wsPopup, class, title, 0, 0, w, h, 0, inst)
	if err != nil {
		return nil, err
	}
	o.hwnd = win
	o.font = createFont(-15, fwNormal, "Segoe UI")
	o.fontBold = createFont(-17, fwBold, "Segoe UI")
	o.titleFont = createFont(-15, fwBold, "Segoe UI")
	o.bg = createBrush(colBg)
	setLayeredAlpha(win, 235)
	return o, nil
}

// Размер карточки: рейды — компактно и растут по числу записей.
func (o *overlay) size() (int32, int32) {
	if o.kind == cardTimers {
		return cardW, 180
	}
	if o.kind == cardNotice {
		return noticeW, noticeH
	}
	n := 1
	if o.app != nil && len(o.app.raids) > 0 {
		n = len(o.app.raids)
		if n > raidMaxShown {
			n = raidMaxShown
		}
	}
	return cardW, int32(40 + n*raidRowH + 8)
}

func (o *overlay) wndProc(h hwnd, m uint32, wParam, lParam uintptr) uintptr {
	switch m {
	case wmPaint:
		paintBuffered(h, o.paint)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmNcHitTest:
		if o.moveMode {
			return htCaption
		}
		return htTransparent
	case wmMove:
		if o.moveMode && o.target != 0 {
			o.updateOffset()
		}
		return 0
	}
	return defWindowProc(h, m, wParam, lParam)
}

func (o *overlay) paint(dc windows.Handle, rc rect) {
	fillRect(dc, &rc, o.bg)
	setBkMode(dc, transparent)

	accent, title := colAccent, "ТАЙМЕРЫ СПАВНА"
	if o.kind == cardRaids {
		accent, title = colWarm, "РЕЙДЫ"
	} else if o.kind == cardNotice {
		accent, title = colGood, ""
	}
	strip := rect{0, 0, rc.Right, 3}
	br := createBrush(accent)
	fillRect(dc, &strip, br)
	deleteObject(br)

	if o.kind == cardNotice {
		selectObject(dc, o.fontBold)
		setTextColor(dc, colText)
		put(dc, o.app.noticeText, rect{18, 6, rc.Right - 18, rc.Bottom - 6}, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
	} else {
		selectObject(dc, o.titleFont)
		setTextColor(dc, colText)
		put(dc, title, rect{14, 9, rc.Right - 80, 32}, dtLeft|dtVCenter|dtSingleLine)
		selectObject(dc, o.font)
		setTextColor(dc, colMuted)
	}
	if o.kind == cardTimers {
		put(dc, time.Now().Format("15:04:05"), rect{rc.Right - 90, 9, rc.Right - 14, 32}, dtRight|dtVCenter|dtSingleLine)
		o.paintTimers(dc, rc)
	} else if o.kind == cardRaids {
		o.paintRaids(dc, rc)
	}
	if o.moveMode { // рамка в режиме перемещения
		for _, e := range []rect{{0, 0, rc.Right, 2}, {0, rc.Bottom - 2, rc.Right, rc.Bottom}, {0, 0, 2, rc.Bottom}, {rc.Right - 2, 0, rc.Right, rc.Bottom}} {
			b := createBrush(accent)
			fillRect(dc, &e, b)
			deleteObject(b)
		}
	}
}

func (o *overlay) paintTimers(dc windows.Handle, rc rect) {
	now := time.Now()
	rows := []struct {
		name  string
		color uint32
		next  time.Time
	}{
		{"ЛП", rgb(255, 198, 90), nextSlot(now, 0, 30)},
		{"СП", rgb(104, 190, 255), nextSlot(now, 15, 45)},
		{"СЛП", rgb(194, 140, 255), nextSlot(now, 10, 40)},
		{"ЭП", rgb(115, 225, 160), o.app.epNext},
	}
	y := int32(40)
	for i, row := range rows {
		if i == o.app.selected {
			fillRoundRect(dc, rect{8, y, rc.Right - 8, y + 31}, 8, rgb(44, 50, 66))
		}
		selectObject(dc, o.fontBold)
		setTextColor(dc, row.color)
		put(dc, row.name, rect{18, y, 68, y + 31}, dtLeft|dtVCenter|dtSingleLine)

		selectObject(dc, o.font)
		setTextColor(dc, colMuted)
		put(dc, row.next.Format("15:04"), rect{68, y, 124, y + 31}, dtLeft|dtVCenter|dtSingleLine)

		left := countdown(row.next, now)
		col := row.color
		if left <= 10 {
			col = colBad
		}
		selectObject(dc, o.fontBold)
		setTextColor(dc, col)
		put(dc, fmt.Sprintf("%02d:%02d", left/60, left%60), rect{124, y, rc.Right - 16, y + 31}, dtRight|dtVCenter|dtSingleLine)
		y += 33
	}
}

func (o *overlay) paintRaids(dc windows.Handle, rc rect) {
	entries := o.app.raids
	selectObject(dc, o.font)
	setTextColor(dc, colMuted)
	if len(entries) == 0 {
		put(dc, "Рейдов пока нет", rect{14, 40, rc.Right - 14, 40 + raidRowH}, dtLeft|dtVCenter|dtSingleLine)
		return
	}
	y := int32(40)
	shown := 0
	for i := len(entries) - 1; i >= 0 && shown < raidMaxShown; i-- {
		e := entries[i]
		selectObject(dc, o.fontBold)
		setTextColor(dc, colWarm)
		put(dc, e.at.Format("15:04"), rect{14, y, 62, y + raidRowH}, dtLeft|dtVCenter|dtSingleLine)
		selectObject(dc, o.font)
		setTextColor(dc, colText)
		put(dc, e.text, rect{64, y, rc.Right - 12, y + raidRowH}, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		y += raidRowH
		shown++
	}
}

func (o *overlay) SetTarget(target hwnd) {
	o.target = target
	if target != 0 {
		setOwner(o.hwnd, target)
	} else {
		setOwner(o.hwnd, 0)
	}
	o.sync()
}
func (o *overlay) SetVisible(v bool) { o.visible = v; o.sync() }
func (o *overlay) SetMoveMode(v bool) {
	o.moveMode = v
	index := int32(gwlExStyle)
	style, _, _ := procGetWindowLongPtrW.Call(uintptr(o.hwnd), uintptr(index))
	if v {
		style &^= uintptr(wsExTransparent)
	} else {
		style |= uintptr(wsExTransparent)
	}
	procSetWindowLongPtrW.Call(uintptr(o.hwnd), uintptr(index), style)
	setWindowPos(o.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
	invalidate(o.hwnd)
}
func (o *overlay) Refresh() {
	if o.hwnd != 0 {
		invalidate(o.hwnd)
		o.sync()
	}
}
func (o *overlay) sync() {
	if o.hwnd == 0 {
		return
	}
	if !o.visible || o.target == 0 || !isWindow(o.target) || isIconic(o.target) || !isWindowVisible(o.target) {
		showWindow(o.hwnd, swHide)
		return
	}
	if o.kind == cardNotice && !time.Now().Before(o.app.noticeUntil) {
		showWindow(o.hwnd, swHide)
		return
	}
	fg := getForegroundWindow()
	root := getAncestor(fg, gaRoot)
	if root != o.target && fg != o.target {
		showWindow(o.hwnd, swHide)
		return
	}
	var p point
	clientToScreen(o.target, &p)
	w, h := o.size()
	x, y := p.X+o.offsetX, p.Y+o.offsetY
	if o.kind == cardNotice {
		client, _ := getClientRect(o.target)
		x = p.X + (client.Right-w)/2
	}
	setWindowPos(o.hwnd, hwndTopmost, x, y, w, h, swpNoActivate|swpShowWindow)
	if w != o.lastW || h != o.lastH {
		o.lastW, o.lastH = w, h
		setRoundRegion(o.hwnd, w, h, 14)
	}
}
func (o *overlay) updateOffset() {
	wr, ok := getWindowRect(o.hwnd)
	if !ok {
		return
	}
	var p point
	clientToScreen(o.target, &p)
	o.offsetX = wr.Left - p.X
	o.offsetY = wr.Top - p.Y
}
func (o *overlay) Close() {
	if o.hwnd != 0 {
		destroyWindow(o.hwnd)
	}
	for _, h := range []windows.Handle{o.font, o.fontBold, o.titleFont, o.bg} {
		if h != 0 {
			deleteObject(h)
		}
	}
}

// Ближайший спавн по настенным часам: minutes — минуты в часе (xx:MM:00).
// ЛП: 0, 30 • СП: 15, 45 • СЛП: 10, 40
func nextSlot(now time.Time, minutes ...int) time.Time {
	var best time.Time
	for dh := 0; dh <= 1; dh++ {
		for _, m := range minutes {
			c := time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+dh, m, 0, 0, now.Location())
			if c.After(now) && (best.IsZero() || c.Before(best)) {
				best = c
			}
		}
	}
	return best
}

func countdown(target, now time.Time) int {
	n := int(math.Ceil(target.Sub(now).Seconds()))
	if n < 0 {
		return 0
	}
	return n
}
