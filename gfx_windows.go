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
	procFrameRgn               = modGdi32.NewProc("FrameRgn")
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
	// Палитра вдохновлена тёмной темой arvion.pw.
	colBg               = rgb(11, 15, 20) // background
	colPanel            = rgb(21, 27, 36) // surface
	colRaised           = rgb(28, 36, 48) // surface-raised
	colOverlay          = rgb(36, 48, 68) // surface-overlay
	colField            = colRaised
	colBorder           = rgb(45, 58, 77)
	colText             = rgb(226, 232, 240) // foreground
	colMuted            = rgb(148, 163, 184)
	colAccent           = rgb(45, 212, 191) // teal accent
	colAccentHover      = rgb(20, 184, 166)
	colAccentForeground = rgb(4, 47, 46)
	colWarm             = rgb(251, 191, 36)
	colGood             = rgb(34, 197, 94)
	colBad              = rgb(239, 68, 68)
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

func strokeRoundRect(dc windows.Handle, r rect, radius int32, color uint32, width int32) {
	rgn, _, _ := procCreateRoundRectRgn.Call(uintptr(r.Left), uintptr(r.Top), uintptr(r.Right+1), uintptr(r.Bottom+1), uintptr(radius), uintptr(radius))
	if rgn == 0 {
		return
	}
	br := createBrush(color)
	procFrameRgn.Call(uintptr(dc), rgn, uintptr(br), uintptr(width), uintptr(width))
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
