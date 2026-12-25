package desktop

import (
	"log"
	"os"
	"path/filepath"
	"sync"
)

const maxLog = 1 << 20

// logFile starts a new file when the current one is full and keeps one old one.
type logFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// NewLog opens lawbot.log in the data folder. Without it the app still runs.
func NewLog(data string) (*log.Logger, func()) {
	l := &logFile{path: filepath.Join(data, "lawbot.log")}
	l.open()
	return log.New(l, "", log.LstdFlags), func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.f != nil {
			l.f.Close()
			l.f = nil
		}
	}
}

func (l *logFile) open() {
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	l.f, l.size = f, 0
	if st, err := f.Stat(); err == nil {
		l.size = st.Size()
	}
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return len(p), nil
	}
	if l.size+int64(len(p)) > maxLog {
		l.f.Close()
		os.Remove(l.path + ".old")
		os.Rename(l.path, l.path+".old")
		l.f = nil
		if l.open(); l.f == nil {
			return len(p), nil
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}
