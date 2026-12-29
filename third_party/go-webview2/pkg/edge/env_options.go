//go:build windows

package edge

import (
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const targetRuntimeVersion = "86.0.616.0"

var (
	iidIUnknown    = windows.GUID{Data1: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidEnvOptions  = windows.GUID{Data1: 0x2fde08a8, Data2: 0x1e9a, Data3: 0x4766, Data4: [8]byte{0x8c, 0x05, 0x95, 0xa9, 0xce, 0xb9, 0xd1, 0xc5}}
	iidEnvOptions6 = windows.GUID{Data1: 0x57d29cc3, Data2: 0xc84f, Data3: 0x42a0, Data4: [8]byte{0xb0, 0xe2, 0xef, 0xfb, 0xd5, 0xe1, 0x79, 0xde}}
)

type envOptionsPart struct{ vtbl *uintptr }

type envOptions struct {
	base envOptionsPart
	ext  envOptionsPart
}

var (
	extEnvOptions  envOptions
	envBaseVtbl    [11]uintptr
	envExtVtbl     [5]uintptr
	coTaskMemAlloc = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemAlloc")
)

func oleString(out uintptr, s string) uintptr {
	if out == 0 {
		return 0x80004003
	}
	u := utf16.Encode([]rune(s + "\x00"))
	p, _, _ := coTaskMemAlloc.Call(uintptr(len(u) * 2))
	if p == 0 {
		return 0x8007000E
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	*(*uintptr)(unsafe.Pointer(out)) = p
	return 0
}

func boolOut(out uintptr, v int32) uintptr {
	if out == 0 {
		return 0x80004003
	}
	*(*int32)(unsafe.Pointer(out)) = v
	return 0
}

func extensionOptions() uintptr {
	if extEnvOptions.base.vtbl != nil {
		return uintptr(unsafe.Pointer(&extEnvOptions.base))
	}
	query := windows.NewCallback(func(_, riid, ppv uintptr) uintptr {
		if ppv == 0 || riid == 0 {
			return 0x80004003
		}
		iid := *(*windows.GUID)(unsafe.Pointer(riid))
		out := (*uintptr)(unsafe.Pointer(ppv))
		switch iid {
		case iidIUnknown, iidEnvOptions:
			*out = uintptr(unsafe.Pointer(&extEnvOptions.base))
		case iidEnvOptions6:
			*out = uintptr(unsafe.Pointer(&extEnvOptions.ext))
		default:
			*out = 0
			return 0x80004002
		}
		return 0
	})
	ref := windows.NewCallback(func(_ uintptr) uintptr { return 1 })
	ignore := windows.NewCallback(func(_, _ uintptr) uintptr { return 0 })
	empty := windows.NewCallback(func(_, out uintptr) uintptr { return oleString(out, "") })
	version := windows.NewCallback(func(_, out uintptr) uintptr { return oleString(out, targetRuntimeVersion) })
	no := windows.NewCallback(func(_, out uintptr) uintptr { return boolOut(out, 0) })
	yes := windows.NewCallback(func(_, out uintptr) uintptr { return boolOut(out, 1) })

	envBaseVtbl = [11]uintptr{query, ref, ref, empty, ignore, empty, ignore, version, ignore, no, ignore}
	envExtVtbl = [5]uintptr{query, ref, ref, yes, ignore}
	extEnvOptions.base.vtbl = &envBaseVtbl[0]
	extEnvOptions.ext.vtbl = &envExtVtbl[0]
	return uintptr(unsafe.Pointer(&extEnvOptions.base))
}
