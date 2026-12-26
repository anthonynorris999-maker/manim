package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// browsers lists the programs that can show an app window, best first.
func browsers() []string {
	var out []string
	for _, exe := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
				k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE|view)
				if err != nil {
					continue
				}
				if v, _, err := k.GetStringValue(""); err == nil {
					out = append(out, trimQuotes(v))
				}
				k.Close()
			}
		}
		sub := map[string]string{"msedge.exe": `Microsoft\Edge\Application`, "chrome.exe": `Google\Chrome\Application`}[exe]
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "ProgramW6432", "LOCALAPPDATA"} {
			if dir := os.Getenv(env); dir != "" {
				out = append(out, filepath.Join(dir, sub, exe))
			}
		}
	}
	return existing(out...)
}

func trimQuotes(s string) string {
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

func openDefault(url string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// UserData is %LOCALAPPDATA%\LawBot Canada.
func UserData() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || dir == "" {
		dir = os.Getenv("LOCALAPPDATA")
	}
	if dir == "" {
		return "", errors.New("Windows does not say where programs keep their data")
	}
	return filepath.Join(dir, Title), nil
}

// desktopDir finds the desktop, also when OneDrive has moved it.
func desktopDir() (string, error) {
	var tries []string
	if dir, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil {
		tries = append(tries, dir)
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetStringValue("Desktop"); err == nil {
			if v, err := registry.ExpandString(v); err == nil {
				tries = append(tries, v)
			}
		}
		k.Close()
	}
	tries = append(tries, filepath.Join(os.Getenv("USERPROFILE"), "Desktop"))
	for _, dir := range tries {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, nil
		}
	}
	return "", errors.New("the desktop folder was not found")
}

// Shortcut puts an icon that starts the app on the desktop.
func Shortcut() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := desktopDir()
	if err != nil {
		return err
	}
	return writeShortcut(dir, exe)
}

// Alert shows a message in a box, for errors before there is a window.
func Alert(text string) {
	title, _ := windows.UTF16PtrFromString(Title)
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}

// AttachConsole connects the program, which has no console of its own, to the
// one it was started from, so that commands can answer there.
func AttachConsole() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return // already goes somewhere, such as a file
	}
	const parent = ^uintptr(0)
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	if r, _, _ := proc.Call(parent); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}
