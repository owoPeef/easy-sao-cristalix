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
	timerRowStep = 33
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
		n := 1 // при всех выключенных — строка-подсказка
		if o.app != nil {
			if c := len(o.app.shownEvents()); c > 0 {
				n = c
			}
		}
		return cardW, int32(40 + n*timerRowStep + 7)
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
	shown := o.app.shownEvents()
	y := int32(40)
	if len(shown) == 0 {
		selectObject(dc, o.font)
		setTextColor(dc, colMuted)
		put(dc, "Все таймеры выключены", rect{14, y, rc.Right - 14, y + 31}, dtLeft|dtVCenter|dtSingleLine)
		return
	}
	for _, i := range shown {
		ev := spawnEvents[i]
		color := eventColors[i]
		next := nextSlot(now, ev.minutes...)
		if i == o.app.selected {
			fillRoundRect(dc, rect{8, y, rc.Right - 8, y + 31}, 8, rgb(44, 50, 66))
		}
		selectObject(dc, o.fontBold)
		setTextColor(dc, color)
		put(dc, ev.name, rect{18, y, 68, y + 31}, dtLeft|dtVCenter|dtSingleLine)

		selectObject(dc, o.font)
		setTextColor(dc, colMuted)
		put(dc, next.Format("15:04"), rect{68, y, 124, y + 31}, dtLeft|dtVCenter|dtSingleLine)

		left := countdown(next, now)
		col := color
		if left <= 10 {
			col = colBad
		}
		selectObject(dc, o.fontBold)
		setTextColor(dc, col)
		put(dc, fmt.Sprintf("%02d:%02d", left/60, left%60), rect{124, y, rc.Right - 16, y + 31}, dtRight|dtVCenter|dtSingleLine)
		y += timerRowStep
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
	after := uintptr(0)
	if o.app.cfg.AlwaysOnTop {
		after = hwndTopmost
	}
	setWindowPos(o.hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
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
	if !o.app.cfg.AlwaysOnTop {
		foreground := getAncestor(getForegroundWindow(), gaRoot)
		target := getAncestor(o.target, gaRoot)
		if foreground == 0 || target == 0 || foreground != target {
			showWindow(o.hwnd, swHide)
			return
		}
	}
	var p point
	clientToScreen(o.target, &p)
	w, h := o.size()
	x, y := p.X+o.offsetX, p.Y+o.offsetY
	if o.kind == cardNotice {
		client, _ := getClientRect(o.target)
		x = p.X + (client.Right-w)/2
	}
	after := uintptr(0)
	if o.app.cfg.AlwaysOnTop {
		after = hwndTopmost
	}
	setWindowPos(o.hwnd, after, x, y, w, h, swpNoActivate|swpShowWindow)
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

func countdown(target, now time.Time) int {
	n := int(math.Ceil(target.Sub(now).Seconds()))
	if n < 0 {
		return 0
	}
	return n
}
