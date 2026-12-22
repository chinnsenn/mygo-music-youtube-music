package browsersession

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 用公开 AppModel 当前用户查询，不读取浏览器内容或猜 Arc.exe 路径。
func SystemDiscoveryConfig() (DiscoveryConfig, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DiscoveryConfig{}, errors.New("home directory unavailable")
	}
	cfg := DiscoveryConfig{Platform: "windows", Home: home, LocalAppData: os.Getenv("LOCALAPPDATA"), AppData: os.Getenv("APPDATA"), Executables: map[string]string{}}
	commands := map[string]string{"chrome": "chrome", "chromium": "chromium", "edge": "msedge", "brave": "brave", "vivaldi": "vivaldi", "opera": "opera", "firefox": "firefox"}
	for browser, name := range commands {
		if path, err := exec.LookPath(name); err == nil {
			cfg.Executables[browser] = path
		}
	}
	paths := map[string]string{"chrome": "Google/Chrome/Application/chrome.exe", "edge": "Microsoft/Edge/Application/msedge.exe", "brave": "BraveSoftware/Brave-Browser/Application/brave.exe", "vivaldi": "Vivaldi/Application/vivaldi.exe", "opera": "Programs/Opera/launcher.exe", "firefox": "Mozilla Firefox/firefox.exe", "chromium": "Chromium/Application/chrome.exe"}
	for browser, rel := range paths {
		if cfg.Executables[browser] != "" {
			continue
		}
		for _, root := range []string{cfg.LocalAppData, os.Getenv("PROGRAMFILES"), os.Getenv("PROGRAMFILES(X86)")} {
			if root == "" {
				continue
			}
			path := filepath.Join(root, filepath.FromSlash(rel))
			if regularFile(path) {
				cfg.Executables[browser] = path
				break
			}
		}
	}
	exe, err := installedArcExecutable()
	if err == nil {
		cfg.Executables["arc"] = exe
	} else if !os.IsNotExist(err) {
		cfg.ArcInstallationUnreadable = true
	}
	return cfg, nil
}

func installedArcExecutable() (string, error) {
	unreadable := errors.New("Arc installation metadata is unreadable")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	getPackages := kernel.NewProc("GetPackagesByPackageFamily")
	getPath := kernel.NewProc("GetPackagePathByFullName")
	if getPackages.Find() != nil || getPath.Find() != nil {
		return "", unreadable
	}
	family, err := windows.UTF16PtrFromString(arcPackageFamily)
	if err != nil {
		return "", unreadable
	}
	var count, length uint32
	code, _, _ := getPackages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&length)), 0)
	if code == 0 && count == 0 {
		return "", os.ErrNotExist
	}
	if code != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || count == 0 || count > 64 || length == 0 || length > 1<<20 {
		return "", unreadable
	}
	names := make([]*uint16, count)
	buffer := make([]uint16, length)
	code, _, _ = getPackages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&buffer[0])))
	runtime.KeepAlive(family)
	runtime.KeepAlive(buffer)
	if code != 0 || int(count) > len(names) {
		return "", unreadable
	}
	var selected string
	for _, name := range names[:count] {
		fullName := windows.UTF16PtrToString(name)
		if !strings.HasPrefix(fullName, "TheBrowserCompany.Arc_") || !strings.HasSuffix(fullName, "_ttt1ap7aakyb4") {
			continue
		}
		var pathLength uint32
		code, _, _ = getPath.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&pathLength)), 0)
		if code != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || pathLength == 0 || pathLength > 32768 {
			return "", unreadable
		}
		pathBuffer := make([]uint16, pathLength)
		code, _, _ = getPath.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&pathLength)), uintptr(unsafe.Pointer(&pathBuffer[0])))
		if code != 0 || int(pathLength) > len(pathBuffer) {
			return "", unreadable
		}
		root := windows.UTF16ToString(pathBuffer)
		file, err := os.Open(filepath.Join(root, "AppxManifest.xml"))
		if err != nil {
			return "", unreadable
		}
		exe, err := arcManifestExecutable(root, file)
		_ = file.Close()
		if err != nil {
			return "", unreadable
		}
		if selected != "" && selected != exe {
			return "", unreadable
		}
		selected = exe
	}
	runtime.KeepAlive(buffer)
	runtime.KeepAlive(names)
	if selected == "" {
		return "", unreadable
	}
	return selected, nil
}
