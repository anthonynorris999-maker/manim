package ingest

import (
	"sort"
	"strings"

	"lawbot/internal/store"
)

type stats struct {
	Counts        map[string]map[string]int `json:"counts"`
	Topics        []store.TopicCount        `json:"topics"`
	PassedPerYear []yearN                   `json:"passedPerYear"`
	// AmendedPerYear counts the Acts and regulations that some instrument of that
	// year changed, as the notes under their sections and the Table of Public
	// Statutes record it.
	AmendedPerYear []yearAmended   `json:"amendedPerYear"`
	Recent         []recentStat    `json:"recent"`
	Oldest         []docYear       `json:"oldest"`
	Longest        []docWords      `json:"longest"`
	MostAmended    []docN          `json:"mostAmended"`
	BillsLatest    []store.DocCard `json:"billsLatest"`
	BillsByStage   []stageN        `json:"billsByStage"`
	ByDecade       []decadeN       `json:"byDecade"`
	// UndatedActs counts the in-force Acts carried into the 1985 revision whose
	// first year the official files do not give. They are not in ByDecade.
	UndatedActs int     `json:"undatedActs"`
	Shelf       []shelf `json:"shelf"`
}

type (
	yearN struct {
		Year int `json:"year"`
		N    int `json:"n"`
	}
	decadeN struct {
		Decade int `json:"decade"`
		N      int `json:"n"`
	}
	yearAmended struct {
		Year int `json:"year"`
		Acts int `json:"acts"`
		Regs int `json:"regs"`
	}
	recentStat struct {
		Doc      store.DocRef  `json:"doc"`
		Date     string        `json:"date"`
		Citation string        `json:"citation"`
		By       *store.DocRef `json:"by"`
	}
	docYear struct {
		Doc  store.DocRef `json:"doc"`
		Year int          `json:"year"`
	}
	docWords struct {
		Doc   store.DocRef `json:"doc"`
		Words int          `json:"words"`
	}
	docN struct {
		Doc store.DocRef `json:"doc"`
		N   int          `json:"n"`
	}
	stageN struct {
		Stage string `json:"stage"`
		N     int    `json:"n"`
	}
	shelf struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Words int    `json:"words"`
		Year  int    `json:"year"`
		Topic string `json:"topic"`
	}
)

func (d *doc) ref() store.DocRef {
	return store.DocRef{ID: d.id, Kind: d.kind, Title: d.title, Citation: d.citation, Status: d.status}
}

func newStats(docs []*doc, core map[string]string, inTopic map[string]map[string]bool, qs []question, cat *catalog, rid map[string]int) *stats {
	s := &stats{
		Counts: map[string]map[string]int{
			"act": {"total": 0, "in_force": 0, "repealed": 0, "not_in_force": 0}, "reg": {"total": 0, "in_force": 0, "repealed": 0, "not_in_force": 0},
			"enacted": {"total": 0}, "bill": {"total": 0, "law": 0, "active": 0, "died": 0},
		},
		PassedPerYear: []yearN{}, AmendedPerYear: []yearAmended{}, Recent: []recentStat{}, Oldest: []docYear{}, Longest: []docWords{},
		MostAmended: []docN{}, BillsLatest: []store.DocCard{}, BillsByStage: []stageN{}, ByDecade: []decadeN{}, Shelf: []shelf{},
	}
	for _, t := range store.TopicNames {
		n := 0
		for _, q := range qs {
			if q.topic == t {
				n++
			}
		}
		s.Topics = append(s.Topics, store.TopicCount{Topic: t, Docs: len(inTopic[t]), Questions: n})
	}
	passed, decade := map[int]int{}, map[int]int{}
	acts, regs := map[int]int{}, map[int]int{}
	var live []*doc
	for _, d := range docs {
		if m := s.Counts[d.kind]; m != nil {
			m["total"]++
			if d.kind != "enacted" {
				m[d.status]++
			}
		}
		switch d.kind {
		case "enacted":
			passed[d.year]++
		case "act", "reg":
			for _, y := range d.changed {
				switch {
				case y < 1986: // the 1985 revision absorbed what came before
				case d.kind == "act":
					acts[y]++
				default:
					regs[y]++
				}
			}
			if d.kind == "act" && d.status == "in_force" {
				live = append(live, d)
				if d.decade == 0 {
					s.UndatedActs++
				} else {
					decade[d.decade]++
				}
			}
			for _, a := range d.recent {
				r := recentStat{Doc: d.ref(), Date: a.date, Citation: a.citation}
				if y, n, ok := strings.Cut(a.link, "_"); ok {
					if i := rid[cat.annual[y+"-"+strings.TrimLeft(n, "0")]]; i != 0 {
						by := docs[i-1].ref()
						r.By = &by
					}
				} else if i := rid[cat.byInstrument(a.citation)]; i != 0 {
					by := docs[i-1].ref()
					r.By = &by
				}
				s.Recent = append(s.Recent, r)
			}
		}
	}
	for _, y := range keys(passed) {
		s.PassedPerYear = append(s.PassedPerYear, yearN{y, passed[y]})
	}
	for _, y := range keys(decade) {
		s.ByDecade = append(s.ByDecade, decadeN{y, decade[y]})
	}
	both := map[int]bool{}
	for y := range acts {
		both[y] = true
	}
	for y := range regs {
		both[y] = true
	}
	for _, y := range keys(both) {
		s.AmendedPerYear = append(s.AmendedPerYear, yearAmended{y, acts[y], regs[y]})
	}
	sort.SliceStable(s.Recent, func(i, j int) bool { return s.Recent[i].Date > s.Recent[j].Date })
	s.Recent = s.Recent[:min(40, len(s.Recent))]

	sort.SliceStable(live, func(i, j int) bool { return live[i].sort < live[j].sort })
	for _, d := range live {
		s.Shelf = append(s.Shelf, shelf{d.id, d.title, d.words, d.year, core[d.id]})
	}
	top := append([]*doc{}, live...)
	sort.SliceStable(top, func(i, j int) bool { return top[i].year < top[j].year })
	for _, d := range top[:min(8, len(top))] {
		s.Oldest = append(s.Oldest, docYear{d.ref(), d.year})
	}
	sort.SliceStable(top, func(i, j int) bool { return top[i].words > top[j].words })
	for _, d := range top[:min(8, len(top))] {
		s.Longest = append(s.Longest, docWords{d.ref(), d.words})
	}
	sort.SliceStable(top, func(i, j int) bool { return len(top[i].by) > len(top[j].by) })
	for _, d := range top[:min(8, len(top))] {
		s.MostAmended = append(s.MostAmended, docN{d.ref(), len(d.by)})
	}
	var cards []store.DocCard
	for _, d := range docs {
		if d.kind == "bill" {
			cards = append(cards, store.DocCard{DocRef: d.ref(), LongTitle: d.long, StatusNote: d.note, Year: d.year, EnactedOn: d.enacted, LastAmended: d.amended,
				Preview: d.preview, Summary: d.summary.Source, BillNumber: d.bill, Parliament: d.parl, Session: d.sess, BillType: d.billType, Sponsor: d.sponsor})
		}
	}
	s.setBills(cards)
	return s
}

// setBills fills in the parts of the statistics that come from bills.
func (s *stats) setBills(cards []store.DocCard) {
	sort.SliceStable(cards, func(i, j int) bool { return cards[i].LastAmended > cards[j].LastAmended })
	s.BillsLatest = append([]store.DocCard{}, cards[:min(10, len(cards))]...)
	n := map[string]int{}
	c := map[string]int{"total": 0, "law": 0, "active": 0, "died": 0}
	newest := 0
	for _, b := range cards {
		c["total"]++
		c[b.Status]++
		newest = max(newest, b.Parliament*100+b.Session)
	}
	// Stages are counted for the current session: older bills are all finished.
	for _, b := range cards {
		if b.StatusNote != "" && b.Parliament*100+b.Session == newest {
			n[b.StatusNote]++
		}
	}
	s.Counts["bill"] = c
	s.BillsByStage = []stageN{}
	for k, v := range n {
		s.BillsByStage = append(s.BillsByStage, stageN{k, v})
	}
	sort.Slice(s.BillsByStage, func(i, j int) bool {
		a, b := s.BillsByStage[i], s.BillsByStage[j]
		return a.N > b.N || a.N == b.N && a.Stage < b.Stage
	})
}

func keys[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		if k > 0 {
			out = append(out, k)
		}
	}
	sort.Ints(out)
	return out
}
