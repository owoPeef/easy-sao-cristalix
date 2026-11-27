//go:build windows

package main

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCreateRoundRectRgn     = modGdi32.NewProc("CreateRoundRectRgn")
	procFillRgn                = modGdi32.NewProc("FillRgn")
	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt                 = modGdi32.NewProc("BitBlt")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procSetWindowRgn           = modUser32.NewProc("SetWindowRgn")
	procOpenClipboard          = modUser32.NewProc("OpenClipboard")
	procCloseClipboard         = modUser32.NewProc("CloseClipboard")
	procGetClipboardData       = modUser32.NewProc("GetClipboardData")
	procGlobalLock             = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock           = modKernel32.NewProc("GlobalUnlock")
)

const (
	dtEndEllipsis  = 0x8000
	dtPathEllipsis = 0x4000
)

// Палитра
var (
	colBg     = rgb(18, 20, 26)
	colPanel  = rgb(27, 30, 39)
	colField  = rgb(36, 40, 52)
	colText   = rgb(240, 242, 248)
	colMuted  = rgb(128, 138, 160)
	colAccent = rgb(95, 145, 240)
	colWarm   = rgb(248, 170, 80)
	colGood   = rgb(105, 215, 150)
	colBad    = rgb(255, 120, 120)
)

func put(dc windows.Handle, s string, r rect, f uint32) { drawText(dc, s, &r, f) }

func fillRoundRect(dc windows.Handle, r rect, radius int32, color uint32) {
	rgn, _, _ := procCreateRoundRectRgn.Call(uintptr(r.Left), uintptr(r.Top), uintptr(r.Right+1), uintptr(r.Bottom+1), uintptr(radius), uintptr(radius))
	if rgn == 0 {
		return
	}
	br := createBrush(color)
	procFillRgn.Call(uintptr(dc), rgn, uintptr(br))
	deleteObject(br)
	deleteObject(windows.Handle(rgn))
}

func setRoundRegion(h hwnd, w, hh, radius int32) {
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(hh+1), uintptr(radius), uintptr(radius))
	if rgn != 0 {
		procSetWindowRgn.Call(uintptr(h), rgn, 1) // система забирает регион себе
	}
}

// Рисуем в памяти и копируем целиком — без мерцания.
func paintBuffered(h hwnd, draw func(dc windows.Handle, rc rect)) {
	var ps paintStruct
	dc := beginPaint(h, &ps)
	defer endPaint(h, &ps)
	rc, _ := getClientRect(h)
	if rc.Right <= 0 || rc.Bottom <= 0 {
		return
	}
	mem, _, _ := procCreateCompatibleDC.Call(uintptr(dc))
	bmp, _, _ := procCreateCompatibleBitmap.Call(uintptr(dc), uintptr(rc.Right), uintptr(rc.Bottom))
	old := selectObject(windows.Handle(mem), windows.Handle(bmp))
	draw(windows.Handle(mem), rc)
	procBitBlt.Call(uintptr(dc), 0, 0, uintptr(rc.Right), uintptr(rc.Bottom), mem, 0, 0, 0x00CC0020)
	selectObject(windows.Handle(mem), old)
	deleteObject(windows.Handle(bmp))
	procDeleteDC.Call(mem)
}

// Ctrl+V
func clipboardText() string {
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return ""
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(h)
	s := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(p)))
	return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(s))
}
