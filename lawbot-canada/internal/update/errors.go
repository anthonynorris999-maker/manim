package update

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"strings"

	"modernc.org/sqlite"
)

// StatusError is an answer other than "here you are" from a website.
type StatusError struct {
	Site string
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered with status %d", e.Site, e.Code)
}

type spaceError struct{ need, free uint64 }

func (e *spaceError) Error() string { return fmt.Sprintf("need %d bytes, %d free", e.need, e.free) }

var (
	errStalled    = errors.New("the download stopped moving")
	errDamaged    = errors.New("the download is damaged")
	errIncomplete = errors.New("the new library is incomplete")
	errNoBills    = errors.New("no bills arrived")
)

const (
	sqliteFull  = 13
	sqliteIOErr = 10
)

func isDiskFull(err error) bool {
	var s *sqlite.Error
	if errors.As(err, &s) && s.Code()&0xff == sqliteFull {
		return true
	}
	return diskFull(err)
}

func gb(n uint64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }

// Plain says in one or two plain sentences what went wrong and what to do.
func Plain(err error) string {
	const retry = " Please try again later."
	var (
		status *StatusError
		space  *spaceError
		name   *net.DNSError
		op     *net.OpError
		link   *url.Error
		s      *sqlite.Error
	)
	site := "the official website"
	if errors.As(err, &link) {
		if u, e := url.Parse(link.URL); e == nil && u.Hostname() != "" {
			site = u.Hostname()
		}
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "The update was stopped before it finished."
	case errors.As(err, &space):
		return fmt.Sprintf("There is not enough room on this drive. The update needs about %s and %s is free. Make some room and try again.", gb(space.need), gb(space.free))
	case isDiskFull(err):
		return "The drive filled up during the update. Make some room and try again."
	case errors.As(err, &status):
		switch {
		case status.Code == 429 || status.Code == 403:
			return status.Site + " refused the request. That can happen when too many requests come from one network, or when a firewall blocks it. Please try again in an hour."
		case status.Code == 407:
			return "The network asks for a sign-in before it lets LawBot reach the internet. Sign in to the network, or use another one."
		case status.Code >= 500:
			return status.Site + " is having trouble right now." + retry
		}
		return fmt.Sprintf("%s gave an unexpected answer (%d).", status.Site, status.Code) + retry
	case isCertificate(err):
		return "The secure connection to " + site + " could not be confirmed. A virus scanner, a firewall or a wrong date on this computer can cause that."
	case errors.As(err, &name):
		return "LawBot could not find " + name.Name + ". Check that this computer is connected to the internet, then try again."
	case errors.Is(err, errStalled):
		return "The download stopped moving. Check the internet connection and try again."
	case errors.Is(err, errDamaged), errors.Is(err, io.ErrUnexpectedEOF):
		return "The download did not arrive in one piece. Please try again."
	case errors.Is(err, errNoBills):
		return "Parliament's website did not send any bills." + retry
	case errors.Is(err, errIncomplete):
		return "The new library failed its checks, so it was not used." + retry
	case errors.Is(err, context.DeadlineExceeded), isTimeout(err):
		return strings.ToUpper(site[:1]) + site[1:] + " took too long to answer. Check the internet connection and try again."
	case errors.As(err, &op), errors.As(err, &link):
		return "LawBot could not reach " + site + ". Check that this computer is connected to the internet and that no firewall blocks LawBot, then try again."
	case errors.Is(err, fs.ErrPermission):
		return "LawBot is not allowed to write to its folder. Move it to a folder of your own, such as Documents, and try again."
	case errors.As(err, &s) && s.Code()&0xff == sqliteIOErr:
		return "Writing the new library failed. The drive may be full, disconnected or damaged."
	}
	return "Something unexpected happened. The log file in the LawBot folder says more. Please try again."
}

func isTimeout(err error) bool {
	var t net.Error
	return errors.As(err, &t) && t.Timeout()
}

func isCertificate(err error) bool {
	var (
		a *tls.CertificateVerificationError
		b x509.UnknownAuthorityError
		c x509.HostnameError
		d x509.CertificateInvalidError
	)
	return errors.As(err, &a) || errors.As(err, &b) || errors.As(err, &c) || errors.As(err, &d)
}

func roomFor(dir string, need uint64) error {
	free, err := freeSpace(dir)
	if err != nil || free >= need {
		return nil // when the system cannot say, try
	}
	return &spaceError{need, free}
}
