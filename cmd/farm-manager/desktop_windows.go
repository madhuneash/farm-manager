package main

import (
	"syscall"
	"unsafe"
)

// tellUser shows a message box: the installed app has no window to print to.
func tellUser(text string) {
	t, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := syscall.UTF16PtrFromString("Farm Manager")
	const iconWarning = 0x30
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(title)), iconWarning)
}
