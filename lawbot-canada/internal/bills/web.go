package bills

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	userAgent = "LawBotCanada" // a generic name, no personal details
	parallel  = 3              // requests under way at once, at most
	maxAnswer = 64 << 20       // the largest answer known, every session at once, is 36 MB
)

// web is the only part of this package that touches the network. It keeps the
// load on Parliament's server low: few requests at once, a pause between them,
// and a longer pause for everybody when the server says it is busy.
type web struct {
	client  *http.Client
	gap     time.Duration // least time between the start of two requests
	backoff time.Duration // wait before the second try, doubled for each one after
	longest time.Duration // the longest Retry-After we are willing to sit out
	limit   time.Duration // time allowed for one try

	mu   sync.Mutex
	next time.Time // no request starts before this
}

func newWeb(client *http.Client) *web {
	if client == nil {
		client = &http.Client{}
	}
	c := *client // a copy, so the caller's redirect rule is left alone
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		first := via[0].URL
		if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
			return errElsewhere
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	return &web{
		client:  &c,
		gap:     150 * time.Millisecond,
		backoff: time.Second,
		longest: 2 * time.Minute,
		limit:   90 * time.Second,
	}
}

var (
	errElsewhere = errors.New("the address leads to another website")
	errTooBig    = errors.New("the answer is far larger than expected")
	errNotJSON   = errors.New("the answer is not JSON")
	errOther     = errors.New("the answer is about something else than what was asked")
)

// statusError is any answer other than 200.
type statusError struct {
	code  int
	after time.Duration // from Retry-After, zero when not given
}

func (e *statusError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("the website answered %d %s", e.code, http.StatusText(e.code)))
}

// temporary says whether trying again could help.
func temporary(err error) bool {
	var s *statusError
	if errors.As(err, &s) {
		return s.code == http.StatusRequestTimeout || s.code == http.StatusTooEarly ||
			s.code == http.StatusTooManyRequests || s.code >= 500
	}
	return !errors.Is(err, errElsewhere) && !errors.Is(err, errTooBig) && !errors.Is(err, errOther)
}

// missing says whether the server told us there is nothing at this address.
func missing(err error) bool {
	var s *statusError
	return errors.As(err, &s) && (s.code == http.StatusNotFound || s.code == http.StatusGone)
}

// unreachable says whether we got no answer at all: no connection, no such host.
func unreachable(err error) bool {
	var u *url.Error
	return errors.As(err, &u) && !errors.Is(err, errElsewhere)
}

// get reads one address and decodes the JSON it holds, with every key in lower
// case. An empty answer gives nil. It makes at most `tries` attempts.
func (w *web) get(ctx context.Context, address string, tries int) (any, error) {
	wait := w.backoff
	for try := 1; ; try++ {
		if err := w.turn(ctx); err != nil {
			return nil, err
		}
		v, err := w.once(ctx, address)
		if err == nil || try >= tries || ctx.Err() != nil || !temporary(err) {
			return v, err
		}
		pause := wait + rand.N(wait/4+1)
		wait *= 2
		var s *statusError
		if errors.As(err, &s) && (s.code == http.StatusTooManyRequests || s.code == http.StatusServiceUnavailable) {
			if s.after > 0 {
				pause = min(s.after, w.longest)
			}
			w.hold(pause) // a busy server wants all of us to slow down
			continue
		}
		if err := sleep(ctx, pause); err != nil {
			return nil, err
		}
	}
}

func (w *web) once(ctx context.Context, address string) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, w.limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent:
		return nil, nil
	default:
		io.CopyN(io.Discard, res.Body, 64<<10) // so the connection can be used again
		return nil, &statusError{res.StatusCode, retryAfter(res.Header.Get("Retry-After"))}
	}
	var body io.Reader = res.Body
	if strings.EqualFold(res.Header.Get("Content-Encoding"), "gzip") {
		zr, err := gzip.NewReader(body)
		if err != nil {
			return nil, fmt.Errorf("unpacking the answer: %w", err)
		}
		body = zr
	}
	data, err := io.ReadAll(io.LimitReader(body, maxAnswer+1))
	if err != nil {
		return nil, fmt.Errorf("reading the answer: %w", err)
	}
	if len(data) > maxAnswer {
		return nil, errTooBig
	}
	return decode(data)
}

// decode reads JSON into plain Go values, see fold.
func decode(data []byte) (any, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%w: %v", errNotJSON, err)
	}
	return fold(v), nil
}

// turn waits until the next request may start.
func (w *web) turn(ctx context.Context) error {
	w.mu.Lock()
	at := time.Now()
	if at.Before(w.next) {
		at = w.next
	}
	w.next = at.Add(w.gap)
	w.mu.Unlock()
	return sleep(ctx, time.Until(at))
}

// hold keeps every new request back for d.
func (w *web) hold(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if at := time.Now().Add(d); at.After(w.next) {
		w.next = at
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryAfter reads the header of that name: a number of seconds or a date.
func retryAfter(s string) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return max(0, time.Duration(n)*time.Second)
	}
	if t, err := http.ParseTime(s); err == nil {
		return max(0, time.Until(t))
	}
	return 0
}

// each runs do for every item, at most `parallel` at a time, and returns when
// all are done. It hands out no more items once ctx has ended.
func each[T any](ctx context.Context, items []T, do func(T)) {
	var wg sync.WaitGroup
	queue := make(chan T)
	for range min(parallel, len(items)) {
		wg.Go(func() {
			for it := range queue {
				do(it)
			}
		})
	}
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		select {
		case queue <- it:
		case <-ctx.Done():
		}
	}
	close(queue)
	wg.Wait()
}
