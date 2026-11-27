package main

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type picker struct {
	owner     hwnd
	overlay   hwnd
	highlight hwnd
	inst      windows.Handle
	active    bool
	hover     hwnd
	onPick    func(hwnd)
}

func newPicker(inst windows.Handle, owner hwnd, overlay hwnd, onPick func(hwnd)) *picker {
	p := &picker{inst: inst, owner: owner, overlay: overlay, onPick: onPick}
	cls := windows.StringToUTF16Ptr("BingoPickerFrame")
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    syscall.NewCallback(p.frameProc),
		Instance:   inst,
		Cursor:     loadCursor(idcCross),
		Background: createBrush(rgb(255, 50, 50)),
		ClassName:  cls,
	}
	registerClass(&wc)
	h, err := createWindow(
		wsExLayered|wsExTransparent|wsExTopmost|wsExToolwindow|wsExNoActivate,
		wsPopup|wsBorder,
		"BingoPickerFrame",
		"",
		0, 0, 0, 0,
		0, inst,
	)
	if err == nil {
		p.highlight = h
		setLayeredAlpha(h, 90)
	}
	return p
}

func (p *picker) frameProc(h hwnd, m uint32, wParam, lParam uintptr) uintptr {
	return defWindowProc(h, m, wParam, lParam)
}

func (p *picker) Start() {
	p.active = true
	setCapture(p.owner)
	setCursor(loadCursor(idcCross))
	p.updateHover()
}

func (p *picker) Stop() {
	p.active = false
	p.hover = 0
	releaseCapture()
	setCursor(loadCursor(idcArrow))
	if p.highlight != 0 {
		showWindow(p.highlight, swHide)
	}
}

func (p *picker) OnMouseMove() {
	if !p.active {
		return
	}
	setCursor(loadCursor(idcCross))
	p.updateHover()
}

func (p *picker) Finish() {
	if !p.active {
		return
	}
	target := p.hover
	p.Stop()
	if target != 0 && p.onPick != nil {
		p.onPick(target)
	}
}

func (p *picker) updateHover() {
	pt, ok := getCursorPos()
	if !ok {
		return
	}
	h := windowFromPointSafe(pt)
	if h == 0 {
		return
	}
	root := getAncestor(h, gaRoot)
	if root == 0 {
		root = h
	}
	if p.skip(root) {
		p.hover = 0
		showWindow(p.highlight, swHide)
		return
	}
	p.hover = root
	r, ok := getWindowRect(root)
	if !ok {
		return
	}
	setWindowPos(p.highlight, hwndTopmost, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, swpNoActivate|swpShowWindow)
}

func (p *picker) skip(h hwnd) bool {
	return h == 0 || h == p.owner || h == p.overlay || h == p.highlight
}

var (
	searchMu    sync.Mutex
	searchExe   string
	searchTitle string
	searchFound hwnd
	searchBest  hwnd
	searchCb    = syscall.NewCallback(enumSearchProc)
)

func enumSearchProc(h hwnd, _ uintptr) uintptr {
	if !isWindowVisible(h) || isIconic(h) {
		return 1
	}
	pid := windowPID(h)
	name := processName(pid)
	wt := getWindowText(h)
	exeOK := searchExe == "" || strings.EqualFold(name, searchExe)
	titleOK := searchTitle == "" || strings.Contains(strings.ToLower(wt), strings.ToLower(searchTitle))
	if searchExe != "" && searchTitle != "" {
		if exeOK && strings.EqualFold(wt, searchTitle) {
			searchFound = h
			return 0
		}
		if exeOK && titleOK && searchBest == 0 {
			searchBest = h
		}
		return 1
	}
	if exeOK && (searchTitle == "" || titleOK) {
		searchFound = h
		return 0
	}
	return 1
}

func findGameWindow(exe, title string) hwnd {
	exe = strings.TrimSpace(exe)
	title = strings.TrimSpace(title)
	if exe == "" && title == "" {
		return 0
	}
	searchMu.Lock()
	defer searchMu.Unlock()
	searchExe = exe
	searchTitle = title
	searchFound = 0
	searchBest = 0
	enumWindows(searchCb)
	if searchFound != 0 {
		return searchFound
	}
	return searchBest
}
