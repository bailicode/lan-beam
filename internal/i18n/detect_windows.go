//go:build windows

package i18n

import (
	"os"

	"golang.org/x/sys/windows"
)

var (
	kernel32DLL                    = windows.NewLazySystemDLL("kernel32.dll")
	procGetUserDefaultUILanguage   = kernel32DLL.NewProc("GetUserDefaultUILanguage")
	procGetSystemDefaultUILanguage = kernel32DLL.NewProc("GetSystemDefaultUILanguage")
)

func detectOSLanguage() string {
	if norm, ok := Normalize(os.Getenv("LANBEAM_LANG")); ok {
		return norm
	}
	if langID := queryWindowsUILangID(); langID != 0 {
		return LangIDToLocale(langID)
	}
	return LangEN
}

func queryWindowsUILangID() uint16 {
	if procGetUserDefaultUILanguage.Find() == nil {
		if r1, _, _ := procGetUserDefaultUILanguage.Call(); r1 != 0 {
			return uint16(r1)
		}
	}
	if procGetSystemDefaultUILanguage.Find() == nil {
		if r1, _, _ := procGetSystemDefaultUILanguage.Call(); r1 != 0 {
			return uint16(r1)
		}
	}
	return 0
}
