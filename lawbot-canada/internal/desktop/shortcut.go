package desktop

import (
	"bytes"
	"encoding/binary"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// shortcutFile makes the text of an internet shortcut that starts exe. Windows
// reads such files as ANSI unless they start with a UTF-16 mark.
func shortcutFile(exe string) []byte {
	path := strings.ReplaceAll(exe, `\`, "/")
	text := "[InternetShortcut]\r\nURL=file:///" + (&url.URL{Path: path}).EscapedPath() +
		"\r\nWorkingDirectory=" + windowsDir(exe) + "\r\nIconFile=" + exe + "\r\nIconIndex=0\r\n"
	ascii := true
	for _, c := range exe {
		ascii = ascii && c < 128
	}
	if ascii {
		return []byte(text)
	}
	// Accents stay as they are: Windows would read their escapes as ANSI.
	text = strings.Replace(text, (&url.URL{Path: path}).EscapedPath(),
		strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F", " ", "%20").Replace(path), 1)
	var b bytes.Buffer
	b.Write([]byte{0xff, 0xfe})
	binary.Write(&b, binary.LittleEndian, utf16.Encode([]rune(text)))
	return b.Bytes()
}

func windowsDir(exe string) string {
	if i := strings.LastIndexAny(exe, `\/`); i >= 0 {
		return exe[:i]
	}
	return "."
}

func writeShortcut(desktop, exe string) error {
	return os.WriteFile(filepath.Join(desktop, Title+".url"), shortcutFile(exe), 0o644)
}
