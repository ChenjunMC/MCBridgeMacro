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
		return fmt.Errorf("SendInput 被系统拦截（若游戏以管理员身份运行，请同样用管理员身份运行本工具）：%v", err)
	}
	return nil
}

// keyEvent 同时发送虚拟键码与硬件扫描码（和真实键盘一致）：
// Minecraft 1.8.9 的 LWJGL2 读 WM_KEYDOWN 的虚拟键，1.13+ 的 GLFW 与像素级程序读扫描码，两者都给才都能识别
func keyEvent(vk, scan uint16, ext bool, up bool) error {
	in := winInput{typ: inputKeyboard}
	ki := (*keybdInput)(unsafe.Pointer(&in.data[0]))
	ki.vk = vk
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
	vk   uint16
}

// keyTable：宏里可用的按键名 -> (扫描码, 是否扩展键)
var keyTable = map[string]keyDef{
	"ESC": {0x01, false, 0x1B}, "1": {0x02, false, 0x31}, "2": {0x03, false, 0x32}, "3": {0x04, false, 0x33},
	"4": {0x05, false, 0x34}, "5": {0x06, false, 0x35}, "6": {0x07, false, 0x36}, "7": {0x08, false, 0x37},
	"8": {0x09, false, 0x38}, "9": {0x0A, false, 0x39}, "0": {0x0B, false, 0x30},
	"Q": {0x10, false, 0x51}, "W": {0x11, false, 0x57}, "E": {0x12, false, 0x45}, "R": {0x13, false, 0x52}, "T": {0x14, false, 0x54},
	"A": {0x1E, false, 0x41}, "S": {0x1F, false, 0x53}, "D": {0x20, false, 0x44}, "F": {0x21, false, 0x46}, "G": {0x22, false, 0x47},
	"Z": {0x2C, false, 0x5A}, "X": {0x2D, false, 0x58}, "C": {0x2E, false, 0x43}, "V": {0x2F, false, 0x56}, "B": {0x30, false, 0x42},
	"TAB": {0x0F, false, 0x09}, "SPACE": {0x39, false, 0x20}, "ENTER": {0x1C, false, 0x0D},
	"SHIFT": {0x2A, false, 0xA0}, "LSHIFT": {0x2A, false, 0xA0}, "RSHIFT": {0x36, false, 0xA1},
	"CTRL": {0x1D, false, 0xA2}, "LCTRL": {0x1D, false, 0xA2}, "RCTRL": {0x1D, true, 0xA3},
	"ALT": {0x38, false, 0xA4}, "LALT": {0x38, false, 0xA4},
	"F1": {0x3B, false, 0x70}, "F2": {0x3C, false, 0x71}, "F3": {0x3D, false, 0x72}, "F4": {0x3E, false, 0x73},
	"F5": {0x3F, false, 0x74}, "F6": {0x40, false, 0x75}, "F7": {0x41, false, 0x76}, "F8": {0x42, false, 0x77},
	"F9": {0x43, false, 0x78}, "F10": {0x44, false, 0x79}, "F11": {0x57, false, 0x7A}, "F12": {0x58, false, 0x7B},
	"UP": {0x48, true, 0x26}, "DOWN": {0x50, true, 0x28}, "LEFT": {0x4B, true, 0x25}, "RIGHT": {0x4D, true, 0x27},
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
