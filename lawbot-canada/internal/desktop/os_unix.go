//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func browsers() []string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		var out []string
		for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
			for _, name := range []string{"Microsoft Edge", "Google Chrome", "Chromium", "Brave Browser"} {
				out = append(out, filepath.Join(root, name+".app/Contents/MacOS", name))
			}
		}
		return existing(out...)
	}
	var out []string
	for _, name := range []string{"microsoft-edge", "microsoft-edge-stable", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "brave-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func openDefault(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// UserData is the folder the system sets aside for this app.
func UserData() (string, error) {
	home, err := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", Title), nil
	}
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "lawbot-canada"), nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "lawbot-canada"), nil
}

// Shortcut puts an icon that starts the app on the desktop.
func Shortcut() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "Desktop")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return errors.New("the desktop folder was not found")
	}
	if runtime.GOOS == "darwin" {
		link := filepath.Join(dir, Title)
		os.Remove(link)
		return os.Symlink(exe, link)
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`, "%", "%%").Replace(exe) + `"`
	entry := "[Desktop Entry]\nType=Application\nName=" + Title + "\nExec=" + quoted + "\nTerminal=false\n"
	return os.WriteFile(filepath.Join(dir, "lawbot-canada.desktop"), []byte(entry), 0o755)
}

// Alert prints a message; these systems start programs from places that show it.
func Alert(text string) { fmt.Fprintln(os.Stderr, text) }

// AttachConsole does nothing here.
func AttachConsole() {}
