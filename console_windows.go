package main

import "syscall"

func init() {
	prepareOutput = prepareWindowsOutput
}

func prepareWindowsOutput(fd int) (func() error, error) {
	const (
		enableProcessedOutput           = 0x0001
		enableVirtualTerminalProcessing = 0x0004
		disableNewlineAutoReturn        = 0x0008
	)

	handle := syscall.Handle(fd)
	var previous uint32
	if err := syscall.GetConsoleMode(handle, &previous); err != nil {
		return nil, err
	}
	setConsoleMode := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	setMode := func(mode uint32) error {
		ok, _, err := setConsoleMode.Call(uintptr(handle), uintptr(mode))
		if ok == 0 {
			return err
		}
		return nil
	}
	mode := previous | enableProcessedOutput | enableVirtualTerminalProcessing | disableNewlineAutoReturn
	if err := setMode(mode); err != nil {
		return nil, err
	}
	return func() error { return setMode(previous) }, nil
}
