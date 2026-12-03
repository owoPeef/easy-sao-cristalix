package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modComdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	modDwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procRegisterClassExW           = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW            = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW             = modUser32.NewProc("DefWindowProcW")
	procGetMessageW                = modUser32.NewProc("GetMessageW")
	procTranslateMessage           = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW           = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage            = modUser32.NewProc("PostQuitMessage")
	procShowWindow                 = modUser32.NewProc("ShowWindow")
	procUpdateWindow               = modUser32.NewProc("UpdateWindow")
	procSetWindowTextW             = modUser32.NewProc("SetWindowTextW")
	procGetWindowTextW             = modUser32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW       = modUser32.NewProc("GetWindowTextLengthW")
	procGetWindowRect              = modUser32.NewProc("GetWindowRect")
	procGetClientRect              = modUser32.NewProc("GetClientRect")
	procSetWindowPos               = modUser32.NewProc("SetWindowPos")
	procWindowFromPoint            = modUser32.NewProc("WindowFromPoint")
	procGetCursorPos               = modUser32.NewProc("GetCursorPos")
	procGetAncestor                = modUser32.NewProc("GetAncestor")
	procSetCapture                 = modUser32.NewProc("SetCapture")
	procReleaseCapture             = modUser32.NewProc("ReleaseCapture")
	procSetCursor                  = modUser32.NewProc("SetCursor")
	procLoadCursorW                = modUser32.NewProc("LoadCursorW")
	procBeginPaint                 = modUser32.NewProc("BeginPaint")
	procEndPaint                   = modUser32.NewProc("EndPaint")
	procInvalidateRect             = modUser32.NewProc("InvalidateRect")
	procGetDC                      = modUser32.NewProc("GetDC")
	procReleaseDC                  = modUser32.NewProc("ReleaseDC")
	procFillRect                   = modUser32.NewProc("FillRect")
	procDrawTextW                  = modUser32.NewProc("DrawTextW")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")
	procGetWindowLongPtrW          = modUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = modUser32.NewProc("SetWindowLongPtrW")
	procIsWindow                   = modUser32.NewProc("IsWindow")
	procIsIconic                   = modUser32.NewProc("IsIconic")
	procIsWindowVisible            = modUser32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId   = modUser32.NewProc("GetWindowThreadProcessId")
	procSetTimer                   = modUser32.NewProc("SetTimer")
	procKillTimer                  = modUser32.NewProc("KillTimer")
	procPostMessageW               = modUser32.NewProc("PostMessageW")
	procDestroyWindow              = modUser32.NewProc("DestroyWindow")
	procMoveWindow                 = modUser32.NewProc("MoveWindow")
	procClientToScreen             = modUser32.NewProc("ClientToScreen")
	procGetSystemMetrics           = modUser32.NewProc("GetSystemMetrics")
	procSetProcessDPIAware         = modUser32.NewProc("SetProcessDPIAware")
	procMessageBoxW                = modUser32.NewProc("MessageBoxW")
	procMessageBeep                = modUser32.NewProc("MessageBeep")
	procGetClassNameW              = modUser32.NewProc("GetClassNameW")

	procCreateSolidBrush = modGdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")
	procCreateFontW      = modGdi32.NewProc("CreateFontW")
	procSelectObject     = modGdi32.NewProc("SelectObject")
	procSetBkMode        = modGdi32.NewProc("SetBkMode")
	procSetTextColor     = modGdi32.NewProc("SetTextColor")
	procSetBkColor       = modGdi32.NewProc("SetBkColor")

	procGetModuleHandleW           = modKernel32.NewProc("GetModuleHandleW")
	procQueryFullProcessImageNameW = modKernel32.NewProc("QueryFullProcessImageNameW")

	procGetOpenFileNameW = modComdlg32.NewProc("GetOpenFileNameW")

	procSetWindowDisplayAffinity = modUser32.NewProc("SetWindowDisplayAffinity")
	procDwmSetWindowAttribute    = modDwmapi.NewProc("DwmSetWindowAttribute")
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procGetForegroundWindow      = modUser32.NewProc("GetForegroundWindow")
	procSetFocus                 = modUser32.NewProc("SetFocus")
	procRegisterHotKey           = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey         = modUser32.NewProc("UnregisterHotKey")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsPopup            = 0x80000000
	wsChild            = 0x40000000
	wsCaption          = 0x00C00000
	wsSysMenu          = 0x00080000
	wsMinBox           = 0x00020000
	wsClipChildren     = 0x02000000
	wsBorder           = 0x00800000
	wsExLayered        = 0x00080000
	wsExTransparent    = 0x00000020
	wsExTopmost        = 0x00000008
	wsExToolwindow     = 0x00000080
	wsExNoActivate     = 0x08000000
	wsExAppWindow      = 0x00040000

	cwUseDefault = 0x80000000

	swShow   = 5
	swHide   = 0
	swShowNA = 8

	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmSetCursor      = 0x0020
	wmSetFont        = 0x0030
	wmNcDestroy      = 0x0082
	wmKeyDown        = 0x0100
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmCaptureChanged = 0x0215
	wmEraseBkgnd     = 0x0014
	wmNcHitTest      = 0x0084
	wmHotKey         = 0x0312
	modAlt           = 0x0001
	modControl       = 0x0002
	htTransparent    = 0xFFFFFFFF

	vkEscape = 0x1B
	vkDelete = 0x2E

	colorWindow  = 5
	transparent  = 1
	dtLeft       = 0x0000
	dtRight      = 0x0002
	dtCenter     = 0x0001
	dtVCenter    = 0x0004
	dtSingleLine = 0x0020
	dtNoClip     = 0x0100
	dtWordBreak  = 0x0010
	dtCalcrect   = 0x0400

	lwaAlpha = 0x00000002

	hwndTopmost   = ^uintptr(0) // -1
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	swpHideWindow = 0x0080
	swpNoZOrder   = 0x0004

	gwlExStyle     = -20
	gwlpHwndParent = -8
	gaRoot         = 2
	wdaNone        = 0

	smCxScreen = 0
	smCyScreen = 1

	ofnExplorer      = 0x00080000
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnHidereadonly  = 0x00000004

	mbOK      = 0
	mbIconErr = 0x00000010

	csHRedraw = 0x0002
	csVRedraw = 0x0001
	csDblClks = 0x0008

	idcArrow = 32512
	idcCross = 32515

	wdaExcludeFromCapture    = 0x00000011
	dwmwaExcludedFromCapture = 24
	smXVirtualScreen         = 76
	smYVirtualScreen         = 77

	processQueryLimited = 0x1000

	fwNormal = 400
	fwBold   = 700

	wmApp          = 0x8000
	wmStateChanged = wmApp + 1
)

type hwnd = windows.Handle

type point struct {
	X, Y int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type msg struct {
	Hwnd    hwnd
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type paintStruct struct {
	Hdc         windows.Handle
	Erase       int32
	RcPaint     rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type openFileName struct {
	StructSize    uint32
	Owner         hwnd
	Instance      windows.Handle
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

func getModuleHandle() windows.Handle {
	h, _, _ := procGetModuleHandleW.Call(0)
	return windows.Handle(h)
}

func registerClass(cls *wndClassEx) (uint16, error) {
	r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(cls)))
	if r == 0 {
		return 0, err
	}
	return uint16(r), nil
}

func createWindow(ex, style uint32, class, title string, x, y, w, h int32, parent hwnd, instance windows.Handle) (hwnd, error) {
	r, _, err := procCreateWindowExW.Call(
		uintptr(ex),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))),
		uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent),
		0,
		uintptr(instance),
		0,
	)
	if r == 0 {
		return 0, err
	}
	return hwnd(r), nil
}

func defWindowProc(h hwnd, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(uintptr(h), uintptr(msg), wParam, lParam)
	return r
}

func getMessage(m *msg) int {
	r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(m)), 0, 0, 0)
	return int(r)
}

func translateMessage(m *msg)  { procTranslateMessage.Call(uintptr(unsafe.Pointer(m))) }
func dispatchMessage(m *msg)   { procDispatchMessageW.Call(uintptr(unsafe.Pointer(m))) }
func postQuitMessage(code int) { procPostQuitMessage.Call(uintptr(code)) }

func showWindow(h hwnd, cmd int) { procShowWindow.Call(uintptr(h), uintptr(cmd)) }
func updateWindow(h hwnd)        { procUpdateWindow.Call(uintptr(h)) }
func destroyWindow(h hwnd)       { procDestroyWindow.Call(uintptr(h)) }

func setWindowText(h hwnd, s string) {
	procSetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(s))))
}

func getWindowText(h hwnd) string {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(h))
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(n+1))
	return windows.UTF16ToString(buf)
}

func getWindowRect(h hwnd) (rect, bool) {
	var r rect
	ok, _, _ := procGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func getClientRect(h hwnd) (rect, bool) {
	var r rect
	ok, _, _ := procGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func setWindowPos(h hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uint32) {
	procSetWindowPos.Call(uintptr(h), insertAfter, uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
}

func getCursorPos() (point, bool) {
	var p point
	ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p, ok != 0
}

func getAncestor(h hwnd, ga uint32) hwnd {
	r, _, _ := procGetAncestor.Call(uintptr(h), uintptr(ga))
	return hwnd(r)
}

func setCapture(h hwnd) { procSetCapture.Call(uintptr(h)) }
func releaseCapture()   { procReleaseCapture.Call() }

func loadCursor(id uint16) windows.Handle {
	r, _, _ := procLoadCursorW.Call(0, uintptr(id))
	return windows.Handle(r)
}

func setCursor(c windows.Handle) { procSetCursor.Call(uintptr(c)) }

func beginPaint(h hwnd, ps *paintStruct) windows.Handle {
	r, _, _ := procBeginPaint.Call(uintptr(h), uintptr(unsafe.Pointer(ps)))
	return windows.Handle(r)
}

func endPaint(h hwnd, ps *paintStruct) {
	procEndPaint.Call(uintptr(h), uintptr(unsafe.Pointer(ps)))
}

func invalidate(h hwnd) {
	procInvalidateRect.Call(uintptr(h), 0, 1)
}

func fillRect(hdc windows.Handle, r *rect, brush windows.Handle) {
	procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(r)), uintptr(brush))
}

func drawText(hdc windows.Handle, s string, r *rect, format uint32) {
	p := windows.StringToUTF16Ptr(s)
	procDrawTextW.Call(uintptr(hdc), uintptr(unsafe.Pointer(p)), uintptr(^uint32(0)), uintptr(unsafe.Pointer(r)), uintptr(format))
}

func setLayeredAlpha(h hwnd, alpha byte) {
	procSetLayeredWindowAttributes.Call(uintptr(h), 0, uintptr(alpha), lwaAlpha)
}

func isWindow(h hwnd) bool {
	r, _, _ := procIsWindow.Call(uintptr(h))
	return r != 0
}

func isIconic(h hwnd) bool {
	r, _, _ := procIsIconic.Call(uintptr(h))
	return r != 0
}

func isWindowVisible(h hwnd) bool {
	r, _, _ := procIsWindowVisible.Call(uintptr(h))
	return r != 0
}

func windowPID(h hwnd) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(uintptr(h), uintptr(unsafe.Pointer(&pid)))
	return pid
}

func setTimer(h hwnd, id, ms uintptr) {
	procSetTimer.Call(uintptr(h), id, ms, 0)
}

func killTimer(h hwnd, id uintptr) {
	procKillTimer.Call(uintptr(h), id)
}

func postMessage(h hwnd, msg uint32, w, l uintptr) {
	procPostMessageW.Call(uintptr(h), uintptr(msg), w, l)
}

func clientToScreen(h hwnd, p *point) {
	procClientToScreen.Call(uintptr(h), uintptr(unsafe.Pointer(p)))
}

func createBrush(color uint32) windows.Handle {
	r, _, _ := procCreateSolidBrush.Call(uintptr(color))
	return windows.Handle(r)
}

func deleteObject(h windows.Handle) { procDeleteObject.Call(uintptr(h)) }

func createFont(height int32, weight int32, name string) windows.Handle {
	r, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))),
	)
	return windows.Handle(r)
}

func selectObject(hdc, obj windows.Handle) windows.Handle {
	r, _, _ := procSelectObject.Call(uintptr(hdc), uintptr(obj))
	return windows.Handle(r)
}

func setBkMode(hdc windows.Handle, mode int32) { procSetBkMode.Call(uintptr(hdc), uintptr(mode)) }
func setTextColor(hdc windows.Handle, color uint32) {
	procSetTextColor.Call(uintptr(hdc), uintptr(color))
}
func setBkColor(hdc windows.Handle, color uint32) {
	procSetBkColor.Call(uintptr(hdc), uintptr(color))
}

func rgb(r, g, b byte) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16
}

func messageBox(parent hwnd, text, caption string, flags uint32) {
	procMessageBoxW.Call(uintptr(parent),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(caption))),
		uintptr(flags))
}

func messageBeep() { procMessageBeep.Call(0x00000040) } // MB_ICONASTERISK

func processName(pid uint32) string {
	h, err := windows.OpenProcess(processQueryLimited, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 260)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	full := windows.UTF16ToString(buf)
	for i := len(full) - 1; i >= 0; i-- {
		if full[i] == '\\' || full[i] == '/' {
			return full[i+1:]
		}
	}
	return full
}

func utf16Filter(pairs ...string) []uint16 {
	var out []uint16
	for _, p := range pairs {
		u, _ := windows.UTF16FromString(p)
		out = append(out, u...)
	}
	return append(out, 0)
}

func browseLogFile(owner hwnd) string {
	buf := make([]uint16, 4096)
	filter := utf16Filter("Логи Minecraft (*.log)", "*.log", "Все файлы (*.*)", "*.*")
	title := windows.StringToUTF16Ptr("Выберите latest.log Cristalix")
	ofn := openFileName{
		StructSize:  uint32(unsafe.Sizeof(openFileName{})),
		Owner:       owner,
		File:        &buf[0],
		MaxFile:     uint32(len(buf)),
		Filter:      &filter[0],
		FilterIndex: 1,
		Title:       title,
		Flags:       ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHidereadonly,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func setDPIAware() { procSetProcessDPIAware.Call() }

func getSystemMetrics(idx int) int32 {
	r, _, _ := procGetSystemMetrics.Call(uintptr(idx))
	return int32(r)
}

func setCaptureVisibility(h hwnd, showOnScreenshots bool) {
	if showOnScreenshots {
		procSetWindowDisplayAffinity.Call(uintptr(h), wdaNone)
		off := int32(0)
		procDwmSetWindowAttribute.Call(uintptr(h), dwmwaExcludedFromCapture, uintptr(unsafe.Pointer(&off)), 4)
		return
	}
	procSetWindowDisplayAffinity.Call(uintptr(h), wdaExcludeFromCapture)
	on := int32(1)
	procDwmSetWindowAttribute.Call(uintptr(h), dwmwaExcludedFromCapture, uintptr(unsafe.Pointer(&on)), 4)
}

func setOwner(h, owner hwnd) {
	procSetWindowLongPtrW.Call(uintptr(h), ^uintptr(7), uintptr(owner)) // GWLP_HWNDPARENT = -8
}

func getForegroundWindow() hwnd {
	r, _, _ := procGetForegroundWindow.Call()
	return hwnd(r)
}

func setFocus(h hwnd) { procSetFocus.Call(uintptr(h)) }

func registerHotKey(h hwnd, id, modifiers, key int) bool {
	r, _, _ := procRegisterHotKey.Call(uintptr(h), uintptr(id), uintptr(modifiers), uintptr(key))
	return r != 0
}
func unregisterHotKey(h hwnd, id int) { procUnregisterHotKey.Call(uintptr(h), uintptr(id)) }

func enumWindows(cb uintptr) {
	procEnumWindows.Call(cb, 0)
}

func windowFromPointSafe(p point) hwnd {
	type packed struct{ x, y int32 }
	// WindowFromPoint takes POINT by value on x64 as two 32-bit fields in one 64-bit arg.
	r, _, _ := procWindowFromPoint.Call(uintptr(uint32(p.X)) | (uintptr(uint32(p.Y)) << 32))
	return hwnd(r)
}
