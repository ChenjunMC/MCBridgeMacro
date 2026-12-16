package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	winmm                = syscall.NewLazyDLL("winmm.dll")
	procSendInput        = user32.NewProc("SendInput")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procTimeBeginPeriod  = winmm.NewProc("timeBeginPeriod")
)

func init() {
	// 把系统定时器精度调到 1ms，保证 wait 的毫秒级时序
	procTimeBeginPeriod.Call(1)
}

const (
	inputMouse    = 0
	inputKeyboard = 1

	keyeventfExtended = 0x0001
	keyeventfKeyUp    = 0x0002
	keyeventfScanCode = 0x0008

	mouseeventfMove      = 0x0001
	mouseeventfLeftDown  = 0x0002
	mouseeventfLeftUp    = 0x0004
	mouseeventfRightDown = 0x0008
	mouseeventfRightUp   = 0x0010
)

type keybdInput struct {
	vk        uint16
	scan      uint16
	flags     uint32
	time      uint32
	_         uint32
	extraInfo uintptr
}

type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	_         uint32
	extraInfo uintptr
}

// winInput 对应 Win32 的 INPUT 结构：x64 下共 40 字节（type 4 + 对齐 4 + union 32）
type winInput struct {
	typ  uint32
	_    uint32
	data [32]byte
}

func sendInput(in *winInput) error {
	r, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(in)), unsafe.Sizeof(*in))
	if r == 0 {
		return fmt.Errorf("SendInput 失败（可能被权限拦截）：%v", err)
	}
	return nil
}

// keyEvent 用硬件扫描码发送按键（Minecraft 只认扫描码，不认纯虚拟键码）
func keyEvent(scan uint16, ext bool, up bool) error {
	in := winInput{typ: inputKeyboard}
	ki := (*keybdInput)(unsafe.Pointer(&in.data[0]))
	ki.scan = scan
	flags := uint32(keyeventfScanCode)
	if ext {
		flags |= keyeventfExtended
	}
	if up {
		flags |= keyeventfKeyUp
	}
	ki.flags = flags
	return sendInput(&in)
}

func mouseFlagEvent(flag uint32) error {
	in := winInput{typ: inputMouse}
	mi := (*mouseInput)(unsafe.Pointer(&in.data[0]))
	mi.flags = flag
	return sendInput(&in)
}

func mouseMove(dx, dy int32) error {
	in := winInput{typ: inputMouse}
	mi := (*mouseInput)(unsafe.Pointer(&in.data[0]))
	mi.dx = dx
	mi.dy = dy
	mi.flags = mouseeventfMove
	return sendInput(&in)
}

// keyPressed 读取某个虚拟键当前是否按下（用于全局热键轮询）
func keyPressed(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return uint16(r)&0x8000 != 0
}

type keyDef struct {
	scan uint16
	ext  bool
}

// keyTable：宏里可用的按键名 -> (扫描码, 是否扩展键)
var keyTable = map[string]keyDef{
	"ESC": {0x01, false}, "1": {0x02, false}, "2": {0x03, false}, "3": {0x04, false},
	"4": {0x05, false}, "5": {0x06, false}, "6": {0x07, false}, "7": {0x08, false},
	"8": {0x09, false}, "9": {0x0A, false}, "0": {0x0B, false},
	"Q": {0x10, false}, "W": {0x11, false}, "E": {0x12, false}, "R": {0x13, false}, "T": {0x14, false},
	"A": {0x1E, false}, "S": {0x1F, false}, "D": {0x20, false}, "F": {0x21, false}, "G": {0x22, false},
	"Z": {0x2C, false}, "X": {0x2D, false}, "C": {0x2E, false}, "V": {0x2F, false}, "B": {0x30, false},
	"TAB": {0x0F, false}, "SPACE": {0x39, false}, "ENTER": {0x1C, false},
	"SHIFT": {0x2A, false}, "LSHIFT": {0x2A, false}, "RSHIFT": {0x36, false},
	"CTRL": {0x1D, false}, "LCTRL": {0x1D, false}, "RCTRL": {0x1D, true},
	"ALT": {0x38, false}, "LALT": {0x38, false},
	"F1": {0x3B, false}, "F2": {0x3C, false}, "F3": {0x3D, false}, "F4": {0x3E, false},
	"F5": {0x3F, false}, "F6": {0x40, false}, "F7": {0x41, false}, "F8": {0x42, false},
	"F9": {0x43, false}, "F10": {0x44, false}, "F11": {0x57, false}, "F12": {0x58, false},
	"UP": {0x48, true}, "DOWN": {0x50, true}, "LEFT": {0x4B, true}, "RIGHT": {0x4D, true},
}

// 可用于启动/停止热键的键（虚拟键码，支持鼠标中键和侧键）
var hotkeyNames = []string{
	"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
	"`", "Insert", "Delete", "Home", "End", "PgUp", "PgDn",
	"鼠标中键", "鼠标侧键1", "鼠标侧键2",
}

var hotkeyVK = map[string]uint16{
	"F1": 0x70, "F2": 0x71, "F3": 0x72, "F4": 0x73, "F5": 0x74, "F6": 0x75,
	"F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
	"`": 0xC0, "Insert": 0x2D, "Delete": 0x2E, "Home": 0x24, "End": 0x23,
	"PgUp": 0x21, "PgDn": 0x22,
	"鼠标中键": 0x04, "鼠标侧键1": 0x05, "鼠标侧键2": 0x06,
}
