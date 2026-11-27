//go:build windows

package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type cardKind int

const (
	cardTimers cardKind = iota
	cardRaids
)

type overlay struct {
	hwnd, target        hwnd
	inst                windows.Handle
	app                 *app
	kind                cardKind
	font, titleFont, bg windows.Handle
	visible, moveMode   bool
	offsetX, offsetY    int32
}

const (
	wmMove    = 0x0003
	htCaption = 2
)

func newOverlay(inst windows.Handle, a *app, kind cardKind) (*overlay, error) {
	o := &overlay{inst: inst, app: a, kind: kind, visible: false, offsetX: 18, offsetY: 22}
	if kind == cardRaids {
		o.offsetX = 302
	}
	class := fmt.Sprintf("EasySAOOverlay%d", kind)
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: csHRedraw | csVRedraw, WndProc: syscall.NewCallback(o.wndProc), Instance: inst, Cursor: loadCursor(idcArrow), Background: createBrush(rgb(20, 22, 28)), ClassName: windows.StringToUTF16Ptr(class)}
	if _, err := registerClass(&wc); err != nil {
		return nil, err
	}
	w, h := int32(280), int32(202)
	title := "EasySAO • Таймеры"
	if kind == cardRaids {
		w, h = 310, 228
		title = "EasySAO • Рейды"
	}
	win, err := createWindow(wsExLayered|wsExTransparent|wsExToolwindow|wsExNoActivate, wsPopup, class, title, 0, 0, w, h, 0, inst)
	if err != nil {
		return nil, err
	}
	o.hwnd = win
	o.font = createFont(-16, fwNormal, "Segoe UI")
	o.titleFont = createFont(-19, fwBold, "Segoe UI")
	o.bg = createBrush(rgb(20, 22, 28))
	setLayeredAlpha(win, 232)
	return o, nil
}
func (o *overlay) wndProc(h hwnd, m uint32, wParam, lParam uintptr) uintptr {
	switch m {
	case wmPaint:
		var ps paintStruct
		dc := beginPaint(h, &ps)
		o.paint(dc)
		endPaint(h, &ps)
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
func (o *overlay) paint(dc windows.Handle) {
	rc, _ := getClientRect(o.hwnd)
	fillRect(dc, &rc, o.bg)
	setBkMode(dc, transparent)
	selectObject(dc, o.titleFont)
	setTextColor(dc, rgb(248, 249, 252))
	title := "ТАЙМЕРЫ СПАВНА"
	if o.kind == cardRaids {
		title = "РЕЙДЫ"
	}
	r := rect{14, 10, rc.Right - 14, 40}
	drawText(dc, title, &r, dtLeft|dtVCenter|dtSingleLine)
	if o.kind == cardTimers {
		o.paintTimers(dc, rc)
	} else {
		o.paintRaids(dc, rc)
	}
}
func (o *overlay) paintTimers(dc windows.Handle, rc rect) {
	selectObject(dc, o.font)
	now := time.Now()
	rows := []struct {
		name  string
		color uint32
		next  time.Time
	}{{"ЛП", rgb(255, 198, 90), nextSchedule(now, 0, 30)}, {"СП", rgb(104, 190, 255), nextSchedule(now, 15, 45)}, {"СЛП", rgb(194, 140, 255), nextSchedule(now, 10, 40)}, {"ЭП", rgb(115, 225, 160), o.app.epNext}}
	y := int32(52)
	for i, row := range rows {
		if i == o.app.selected {
			br := createBrush(rgb(45, 50, 64))
			rr := rect{8, y - 2, rc.Right - 8, y + 30}
			fillRect(dc, &rr, br)
			deleteObject(br)
		}
		setTextColor(dc, row.color)
		r := rect{18, y, rc.Right - 18, y + 27}
		left := countdown(row.next, now)
		drawText(dc, fmt.Sprintf("%-4s    %02d:%02d", row.name, left/60, left%60), &r, dtLeft|dtVCenter|dtSingleLine)
		y += 34
	}
}
func (o *overlay) paintRaids(dc windows.Handle, rc rect) {
	selectObject(dc, o.font)
	setTextColor(dc, rgb(155, 165, 185))
	if len(o.app.raids) == 0 {
		r := rect{16, 58, rc.Right - 16, 95}
		drawText(dc, "Записей пока нет", &r, dtLeft|dtVCenter|dtSingleLine)
		return
	}
	entries := o.app.raids
	start := len(entries) - 5
	if start < 0 {
		start = 0
	}
	y := int32(55)
	for i := len(entries) - 1; i >= start; i-- {
		entry := entries[i]
		setTextColor(dc, rgb(248, 194, 108))
		r := rect{16, y, rc.Right - 16, y + 24}
		drawText(dc, entry.at.Format("15:04")+"  •  Рейд", &r, dtLeft|dtVCenter|dtSingleLine)
		y += 23
		setTextColor(dc, rgb(225, 229, 237))
		r = rect{28, y, rc.Right - 12, y + 30}
		drawText(dc, entry.text, &r, dtLeft|dtVCenter|dtSingleLine|dtNoClip)
		y += 32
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
	fg := getForegroundWindow()
	root := getAncestor(fg, gaRoot)
	if root != o.target && fg != o.target {
		showWindow(o.hwnd, swHide)
		return
	}
	var p point
	clientToScreen(o.target, &p)
	w, h := int32(280), int32(202)
	if o.kind == cardRaids {
		w, h = 310, 228
	}
	setWindowPos(o.hwnd, hwndTopmost, p.X+o.offsetX, p.Y+o.offsetY, w, h, swpNoActivate|swpShowWindow)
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
	for _, h := range []windows.Handle{o.font, o.titleFont, o.bg} {
		if h != 0 {
			deleteObject(h)
		}
	}
}

func nextSchedule(now time.Time, slots ...int) time.Time {
	base := now.Truncate(time.Minute)
	var best time.Time
	for minute := 0; minute < 3; minute++ {
		for _, sec := range slots {
			candidate := base.Add(time.Duration(minute*60+sec) * time.Second)
			if candidate.After(now) && (best.IsZero() || candidate.Before(best)) {
				best = candidate
			}
		}
	}
	return best
}
func countdown(target, now time.Time) int {
	n := int(target.Sub(now).Seconds())
	if n < 0 {
		return 0
	}
	return n
}
