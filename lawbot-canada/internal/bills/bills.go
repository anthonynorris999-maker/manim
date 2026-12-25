// Package bills downloads every bill that Parliament's LEGISinfo publishes, from
// the 35th Parliament (January 1994) to today, House of Commons and Senate, and
// turns them into the importer's Bill.
//
// It asks one website, www.parl.ca, for two kinds of page, both JSON and open to
// everyone:
//
//	/legisinfo/en/bills/json?parlsession=44-1   every bill of one session, in one answer
//	/legisinfo/en/bill/44-1/c-18/json           everything about one bill
//
// The first kind gives the number, titles, type, status and main dates of each
// bill in about twenty requests. It leaves the sponsor, the chapter number and
// the detailed stages blank, so the second kind is read for each bill as well:
// about 7,150 requests on a first run, some twenty minutes at the slow pace this
// package keeps. After that, Refresh only asks about bills that can still change.
package bills

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"lawbot/internal/ingest"
)

// knownSessions are the sessions LEGISinfo held on 25 December 2026. Newer ones
// are found by asking, see newer.
var knownSessions = []session{
	{35, 1}, {35, 2}, {36, 1}, {36, 2}, {37, 1}, {37, 2}, {37, 3}, {38, 1}, {39, 1}, {39, 2},
	{40, 1}, {40, 2}, {40, 3}, {41, 1}, {41, 2}, {42, 1}, {43, 1}, {43, 2}, {44, 1}, {45, 1},
}

const (
	listTries   = 4    // tries for a session list
	billTries   = 3    // tries for one bill's own record
	probeTries  = 2    // tries for a session that may not exist
	giveUpAfter = 12   // bills in a row without an answer before we stop asking
	guessBills  = 7200 // for the progress bar, until the lists are in
)

// PartialError says what is missing from a result that is otherwise good. Fetch
// and Refresh return it together with the bills they did get:
//
//	got, err := bills.Refresh(ctx, client, saved, progress)
//	var partial *bills.PartialError
//	if err != nil && !errors.As(err, &partial) {
//		return err
//	}
//	// got can be used; tell the reader about partial if it is not nil
type PartialError struct {
	Sessions []SessionError // sessions whose list could not be read
	Basic    int            // bills left with basic facts only
	Unknown  int            // records left out because they had no bill number
}

func (e *PartialError) Error() string {
	var out []string
	for _, s := range e.Sessions {
		out = append(out, s.Error())
	}
	if e.Basic > 0 {
		out = append(out, fmt.Sprintf("%s bills have basic facts only, because LEGISinfo stopped answering", thousands(e.Basic)))
	}
	if e.Unknown > 0 {
		out = append(out, fmt.Sprintf("%s records had no bill number and were left out", thousands(e.Unknown)))
	}
	return "some bills are missing or incomplete: " + strings.Join(out, "; ")
}

func (e *PartialError) Unwrap() []error {
	var out []error
	for _, s := range e.Sessions {
		out = append(out, s)
	}
	return out
}

// SessionError is a session whose list of bills could not be read.
type SessionError struct {
	Parliament, Session int
	Err                 error
}

func (e SessionError) Error() string {
	return session{e.Parliament, e.Session}.name() + ": " + e.Err.Error()
}

func (e SessionError) Unwrap() error { return e.Err }

// Fetch downloads every bill. It is Refresh with nothing saved.
func Fetch(ctx context.Context, client *http.Client, progress func(done, total int, detail string)) ([]ingest.Bill, error) {
	return Refresh(ctx, client, nil, progress)
}

// Refresh brings saved bills up to date. It reads every session list again, but
// asks for a bill's own record only if that was never done or if the bill can
// still change. Nothing in have is lost: a session that cannot be read this time
// keeps its saved bills. Without saved bills everything is downloaded.
//
// The bills come back sorted by session and number, each once. The error is nil,
// or a *PartialError when some sessions or details are missing, or another error
// and no bills when nothing could be read. If ctx ends early, the bills read so
// far come back with ctx's error; save them, and the next Refresh goes on from
// there.
//
// client may be nil. progress may be nil; it is never called twice at the same
// time, and total can change while the work goes on.
func Refresh(ctx context.Context, client *http.Client, have []ingest.Bill, progress func(done, total int, detail string)) ([]ingest.Bill, error) {
	return newRun(client, progress).refresh(ctx, have)
}

// run is one Fetch or Refresh.
type run struct {
	web *web
	bar meter
}

func newRun(client *http.Client, progress func(done, total int, detail string)) *run {
	return &run{web: newWeb(client), bar: meter{fn: progress}}
}

// entry is one bill on its way through a run.
type entry struct {
	key  key
	row  record      // from the session list
	bill ingest.Bill // what we can tell so far
	own  bool        // bill was made from the bill's own record
	read bool        // LEGISinfo has nothing more to tell about it
}

func (r *run) refresh(ctx context.Context, have []ingest.Bill) ([]ingest.Bill, error) {
	saved := make(map[string]ingest.Bill, len(have))
	guess := guessBills
	if len(have) > 0 {
		guess = 0
	}
	for _, b := range have {
		saved[b.ID] = b
		if b.Status == "active" || !detailed(b) {
			guess++
		}
	}
	r.bar.plan(1 + len(knownSessions) + guess)
	lists, partial, err := r.lists(ctx)
	if err != nil {
		return nil, err
	}

	// A session is over when a newer one exists, or when LEGISinfo says so.
	newest := knownSessions[len(knownSessions)-1]
	for s := range lists {
		if newest.before(s) {
			newest = s
		}
	}
	over := map[session]bool{}
	for s, list := range lists {
		over[s] = s.before(newest) || closed(list)
	}

	entries := map[string]*entry{}
	for s, list := range lists {
		for _, row := range list {
			n, ok := row.number()
			if !ok {
				partial.Unknown++
				continue
			}
			k := key{s, n}
			if e := entries[k.id()]; e == nil || len(row) > len(e.row) { // listed twice: keep the fuller row
				entries[k.id()] = &entry{key: k, row: row}
			}
		}
	}
	if ctx.Err() == nil && len(entries) == 0 {
		// %v, not %w: this must not pass for a PartialError, which means usable bills.
		return nil, fmt.Errorf("no bill could be recognised in what LEGISinfo sent: %v", partial)
	}

	var ask []*entry
	for id, e := range entries {
		e.bill = convert(e.key, e.row, over[e.key.ses], false)
		if old, ok := saved[id]; !ok || !settled(old, e.bill, over[e.key.ses]) {
			ask = append(ask, e)
		}
	}
	// Newest first, so that a run cut short has what matters most.
	slices.SortFunc(ask, func(a, b *entry) int {
		return cmp.Or(b.key.ses.compare(a.key.ses), a.key.num.compare(b.key.num))
	})
	basic, stopped := r.details(ctx, ask, over)
	if stopped {
		partial.Basic = basic
	}

	for id, b := range saved {
		if e := entries[id]; e != nil {
			if !e.own {
				e.bill = keepDetails(e.bill, b)
			}
			continue
		}
		// Not listed this time, but nothing saved is thrown away.
		if s := (session{b.Parliament, b.Session}); b.Status == "active" && (over[s] || s.before(newest)) {
			b.Status, b.StageText = facts{text: b.StageText, proForma: b.StageText == proFormaText, ended: true}.judge()
		}
		entries[id] = &entry{bill: b}
	}
	result := make([]ingest.Bill, 0, len(entries))
	for _, e := range entries {
		result = append(result, e.bill)
	}
	sortBills(result)

	done := thousands(len(result)) + " bills read"
	if basic > 0 {
		done += ", " + thousands(basic) + " of them with basic facts only for now"
	}
	r.bar.say(done)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if len(partial.Sessions) > 0 || partial.Basic > 0 || partial.Unknown > 0 {
		return result, partial
	}
	return result, nil
}

// lists reads the list of every session. It fails only if none could be read.
func (r *run) lists(ctx context.Context) (map[session][]record, *PartialError, error) {
	var (
		mu      sync.Mutex
		found   = map[session][]record{}
		partial = &PartialError{}
	)
	fail := func(s session, err error) {
		mu.Lock()
		defer mu.Unlock()
		partial.Sessions = append(partial.Sessions, SessionError{s.parl, s.num, err})
	}

	// Asked without a session, LEGISinfo lists the one sitting now.
	r.bar.say("Reading the bills now before Parliament")
	now, err := r.list(ctx, session{}, listTries)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if unreachable(err) {
		return nil, nil, fmt.Errorf("LEGISinfo could not be reached, check the internet connection: %w", err)
	}
	r.bar.step("Read the bills now before Parliament")
	current := mostly(now)
	if current != (session{}) {
		found[current] = of(current, now)
	}

	var rest []session
	for _, s := range slices.Backward(knownSessions) {
		if s != current {
			rest = append(rest, s)
		}
	}
	each(ctx, rest, func(s session) {
		list, err := r.list(ctx, s, listTries)
		if ctx.Err() != nil {
			return
		}
		r.bar.step("Read the list of bills: " + s.name())
		if err == nil && len(list) == 0 {
			err = errors.New("the list came back empty") // all of these had bills
		}
		if err != nil {
			fail(s, err)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		found[s] = list
	})

	if err := r.newer(ctx, current, found); err != nil && current == (session{}) {
		last := knownSessions[len(knownSessions)-1]
		fail(session{last.parl, last.num + 1}, fmt.Errorf("could not check whether it has begun: %w", err))
	}
	slices.SortFunc(partial.Sessions, func(a, b SessionError) int {
		return session{a.Parliament, a.Session}.compare(session{b.Parliament, b.Session})
	})
	if ctx.Err() == nil && len(found) == 0 {
		return nil, nil, fmt.Errorf("LEGISinfo gave no list of bills: %w", partial.Sessions[len(partial.Sessions)-1].Err)
	}
	return found, partial, nil
}

// mostly is the session that most of the rows belong to.
func mostly(list []record) (most session) {
	count := map[session]int{}
	for _, row := range list {
		if s, ok := row.session(); ok {
			if count[s]++; count[s] > count[most] {
				most = s
			}
		}
	}
	return most
}

// of keeps the rows of one session. A row that does not name its session is
// taken to belong to the one that was asked for.
func of(s session, list []record) []record {
	return slices.DeleteFunc(slices.Clone(list), func(row record) bool {
		own, ok := row.session()
		return ok && own != s
	})
}

// newer looks for sessions that began after this program was written: the next
// session of the same Parliament, else the first of the next one, until neither
// exists. current is the session sitting now, if known. What it returns is an
// error that kept it from being sure.
//
// Not known: what LEGISinfo answers for a session that does not exist. An error,
// an empty list, a page that is not JSON and the bills of another session are
// all taken to mean that there is none.
func (r *run) newer(ctx context.Context, current session, found map[session][]record) (trouble error) {
	exists := func(s session) bool {
		if len(found[s]) == 0 {
			r.bar.say("Looking for the " + s.name())
			list, err := r.list(ctx, s, probeTries)
			if unreachable(err) || err != nil && temporary(err) && !errors.Is(err, errNotJSON) {
				trouble = err
			}
			if mostly(list) == s { // the rows must say so themselves
				found[s] = list
			}
		}
		return len(found[s]) > 0
	}
	for s := knownSessions[len(knownSessions)-1]; ctx.Err() == nil; {
		switch {
		case exists(session{s.parl, s.num + 1}):
			s.num++
		case exists(session{s.parl + 1, 1}):
			s = session{s.parl + 1, 1}
		case s.before(current):
			s = current
		default:
			return trouble
		}
	}
	return nil
}

// list reads the bills of one session, or of the current one if s is zero.
func (r *run) list(ctx context.Context, s session, tries int) ([]record, error) {
	address := site + "/legisinfo/en/bills/json"
	if s != (session{}) {
		address += "?parlsession=" + s.String()
	}
	v, err := r.web.get(ctx, address, tries)
	if err != nil {
		return nil, err
	}
	list := rows(v)
	if s == (session{}) || len(list) == 0 {
		return list, nil
	}
	if list = of(s, list); len(list) == 0 {
		return nil, errOther
	}
	return list, nil
}

// details reads the own record of each bill. It returns how many had to do
// without, and whether that is because LEGISinfo stopped answering. The odd bill
// that fails on its own keeps its basic facts and is asked for again next time.
func (r *run) details(ctx context.Context, ask []*entry, over map[session]bool) (basic int, stopped bool) {
	r.bar.plan(r.bar.count() + len(ask))
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var (
		answered, silent atomic.Int64
		gaveUp           atomic.Bool
	)
	each(ctx, ask, func(e *entry) {
		own, err := r.own(ctx, e.key)
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			e.bill = convert(e.key, merge(e.row, own), over[e.key.ses], true)
			e.own, e.read = true, true
			answered.Add(1)
			silent.Store(0)
		case missing(err) && answered.Load() > 0:
			// Other bills have a record of their own and this one has none: the row
			// in the list is all there is.
			e.bill, e.read = convert(e.key, e.row, over[e.key.ses], true), true
			silent.Store(0)
		default:
			if silent.Add(1) >= giveUpAfter {
				gaveUp.Store(true)
				stop()
			}
		}
		r.bar.step(e.key.name())
	})
	for _, e := range ask {
		if !e.read {
			basic++
		}
	}
	return basic, gaveUp.Load() || basic > 0 && answered.Load() == 0
}

// own reads one bill's own record.
func (r *run) own(ctx context.Context, k key) (record, error) {
	v, err := r.web.get(ctx, k.page()+"/json", billTries)
	if err != nil {
		return nil, err
	}
	for _, rec := range rows(v) {
		n, ok := rec.number()
		if s, has := rec.session(); ok && n == k.num && (!has || s == k.ses) {
			return rec, nil
		}
	}
	return nil, errOther
}

// closed says whether LEGISinfo marks a session as over. Reported: every row
// carries IsSessionOngoing, false on all 412 bills of the 44th Parliament.
func closed(list []record) bool {
	given := false
	for _, row := range list {
		if ongoing, ok := row.flag("IsSessionOngoing"); ongoing {
			return false
		} else if ok {
			given = true
		}
	}
	return given
}

// detailed says whether LEGISinfo has told us all it has about a bill. Only then
// do all its stages carry LEGISinfo's own words for their state.
func detailed(b ingest.Bill) bool {
	return official(b) && !slices.ContainsFunc(b.Stages, func(s ingest.BillStage) bool {
		return s.State == statePassed || s.State == stateReceived
	})
}

// official says whether any stage comes from the bill's own record.
func official(b ingest.Bill) bool {
	return slices.ContainsFunc(b.Stages, func(s ingest.BillStage) bool {
		return s.State != "" && s.State != statePassed && s.State != stateReceived
	})
}

// settled says whether a saved bill still tells the whole story. now is what the
// session list says today.
func settled(old, now ingest.Bill, over bool) bool {
	if !detailed(old) || old.Status != now.Status || !strings.HasPrefix(old.StageText, now.StageText) ||
		now.AssentOn != "" && old.AssentOn == "" ||
		now.LongTitle != "" && old.LongTitle != now.LongTitle ||
		now.ShortTitle != "" && old.ShortTitle != now.ShortTitle {
		return false
	}
	return over || old.Status == "defeated" || old.Status == "law" && old.Chapter != ""
}

// keepDetails fills today's basic facts with what an earlier run learned.
func keepDetails(now, old ingest.Bill) ingest.Bill {
	now.Sponsor = cmp.Or(now.Sponsor, old.Sponsor)
	now.Chapter = cmp.Or(now.Chapter, old.Chapter)
	now.ShortTitle = cmp.Or(now.ShortTitle, old.ShortTitle)
	now.LongTitle = cmp.Or(now.LongTitle, old.LongTitle)
	now.Title = cmp.Or(now.ShortTitle, now.LongTitle, now.Title)
	now.Type = cmp.Or(now.Type, old.Type)
	now.IntroducedOn = cmp.Or(old.IntroducedOn, now.IntroducedOn)
	now.AssentOn = cmp.Or(old.AssentOn, now.AssentOn)
	now.LatestOn = max(now.LatestOn, old.LatestOn)
	if strings.HasPrefix(old.StageText, now.StageText) {
		now.StageText = old.StageText // it may name the bill that carried on
	}
	if now.Status == old.Status {
		now.TextURL = old.TextURL
	}
	if official(old) {
		stages := slices.Clone(old.Stages)
		if now.AssentOn != "" && !slices.ContainsFunc(stages, isAssent) {
			stages = append(stages, ingest.BillStage{Name: "Royal assent", Date: now.AssentOn, State: stateReceived})
		}
		now.Stages = stages
	}
	return now
}

// sortBills puts bills in order of session, chamber and number.
func sortBills(list []ingest.Bill) {
	slices.SortFunc(list, func(a, b ingest.Bill) int {
		m, _ := parseNumber(a.Number)
		n, _ := parseNumber(b.Number)
		return cmp.Or(cmp.Compare(a.Parliament, b.Parliament), cmp.Compare(a.Session, b.Session), m.compare(n), cmp.Compare(a.ID, b.ID))
	})
}

// meter passes progress on, one call at a time.
type meter struct {
	fn          func(done, total int, detail string)
	mu          sync.Mutex
	done, total int
}

func (m *meter) plan(total int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.total = total
}

func (m *meter) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.done
}

func (m *meter) step(detail string) { m.report(1, detail) }
func (m *meter) say(detail string)  { m.report(0, detail) }

func (m *meter) report(n int, detail string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.done += n
	m.total = max(m.total, m.done)
	if m.fn != nil {
		m.fn(m.done, m.total, detail)
	}
}

// thousands writes 7150 as 7,150.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
