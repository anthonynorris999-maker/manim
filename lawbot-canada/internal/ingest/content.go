package ingest

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// content is the researched material: guides, questions, topics, summaries and
// the lists. A missing or unreadable file is reported and left out; it never
// stops a build, because the official text does not depend on it.
type content struct {
	summaries map[string]*written
	topics    []topicEntry
	aka       map[string][]string
	questions []question
	keys      map[string]json.RawMessage // for the content table
	problems  []string
}

type topicEntry struct {
	topic string
	Doc   string   `json:"doc"`
	Tier  string   `json:"tier"`
	Group string   `json:"group"`
	Why   string   `json:"why"`
	Aka   []string `json:"aka"`
}

type question struct {
	raw          json.RawMessage
	id, topic    string
	q, a, tags   string
	order, count int
}

func readContent(fsys fs.FS) *content {
	c := &content{summaries: map[string]*written{}, aka: map[string][]string{}, keys: map[string]json.RawMessage{}}
	if fsys == nil {
		return c
	}
	fail := func(name string, err error) {
		c.problems = append(c.problems, "content/"+name+": "+err.Error()+" (left out)")
	}
	read := func(name string, into any) bool {
		b, err := fs.ReadFile(fsys, name)
		if err == nil {
			err = json.Unmarshal(b, into)
		}
		if err != nil {
			fail(name, err)
		}
		return err == nil
	}
	list := func(dir string) []string {
		m, _ := fs.Glob(fsys, dir)
		sort.Strings(m)
		return m
	}
	stem := func(p string) string { return strings.TrimSuffix(path.Base(p), path.Ext(p)) }

	for _, f := range list("summaries/*.json") {
		var m map[string]*written
		if !read(f, &m) {
			continue
		}
		for id, w := range m {
			if c.summaries[id] != nil {
				c.problems = append(c.problems, "content/"+f+": a second summary for "+id)
			}
			c.summaries[id] = w
		}
	}
	for _, f := range list("topics/*.json") {
		var l []topicEntry
		if !read(f, &l) {
			continue
		}
		for _, t := range l {
			t.topic = stem(f)
			c.topics = append(c.topics, t)
			for _, a := range t.Aka {
				if !contains(c.aka[t.Doc], a) {
					c.aka[t.Doc] = append(c.aka[t.Doc], a)
				}
			}
		}
	}
	for _, f := range list("questions/*.json") {
		var l []json.RawMessage
		if !read(f, &l) {
			continue
		}
		seen := map[string]bool{}
		for i, raw := range l {
			var q struct {
				ID, Topic, Q, A, More string
				Tags                  []string
			}
			if err := json.Unmarshal(raw, &q); err != nil || q.ID == "" {
				fail(f, fmt.Errorf("question %d cannot be read", i+1))
				continue
			}
			if seen[q.ID] {
				fail(f, fmt.Errorf("question id %s is used twice", q.ID))
				continue
			}
			seen[q.ID] = true
			c.questions = append(c.questions, question{raw: raw, id: q.ID, topic: first(q.Topic, stem(f)), q: q.Q, a: q.A + " " + q.More, tags: strings.Join(q.Tags, " "), order: i})
		}
	}
	for _, f := range list("guides/*.json") {
		var raw json.RawMessage
		if read(f, &raw) {
			c.keys["guide:"+stem(f)] = raw
		}
	}
	// A list may come whole or in parts: provinces.json, or provinces-east.json
	// and provinces-west.json.
	for _, key := range []string{"timeline", "provinces", "parliaments", "programs"} {
		var all []json.RawMessage
		files := list(key + "*.json")
		for _, f := range files {
			var raw json.RawMessage
			if !read(f, &raw) {
				continue
			}
			var l []json.RawMessage
			if json.Unmarshal(raw, &l) == nil {
				all = append(all, l...)
			} else {
				c.keys[key] = raw // an object, such as the timeline with its introduction
			}
		}
		if len(files) == 0 {
			c.problems = append(c.problems, "content/"+key+".json: not there yet")
		}
		if len(all) > 0 {
			b, _ := json.Marshal(all)
			c.keys[key] = b
		}
	}
	for _, t := range []string{"automotive", "insurance", "business"} {
		for _, dir := range []string{"guides", "questions", "topics"} {
			if len(list(dir+"/"+t+".json")) == 0 {
				c.problems = append(c.problems, "content/"+dir+"/"+t+".json: not there yet")
			}
		}
	}
	return c
}

func contains(l []string, s string) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

// checkCites makes sure that every reference to the law leads somewhere.
func (c *content) checkCites(docs map[string]*doc, labels map[string]map[string]string) {
	check := func(where, js string) {
		var v any
		if json.Unmarshal([]byte(js), &v) != nil {
			return
		}
		var walk func(at string, v any)
		walk = func(at string, v any) {
			switch v := v.(type) {
			case []any:
				for _, x := range v {
					walk(at, x)
				}
			case map[string]any:
				if id, ok := v["id"].(string); ok {
					at = where + " " + id
				}
				if id, ok := v["doc"].(string); ok && v["label"] != nil {
					sec, _ := v["section"].(string)
					old, _ := v["historical"].(bool)
					d := docs[id]
					base, _, _ := strings.Cut(sec, "(")
					base = strings.TrimSpace(base)
					switch {
					case d == nil:
						c.problems = append(c.problems, at+": cites "+id+", which we do not hold")
					case d.status == "repealed" && !old:
						c.problems = append(c.problems, at+": cites "+id+", which is repealed")
					case sec == "":
					default:
						flag, ok := labels[id][sec]
						if !ok {
							flag, ok = labels[id][base]
						}
						if !ok {
							c.problems = append(c.problems, at+": "+id+" has no section "+sec)
						} else if flag == "repealed" && !old {
							c.problems = append(c.problems, at+": "+id+" section "+sec+" is repealed")
						}
					}
				}
				for _, x := range v {
					walk(at, x)
				}
			}
		}
		walk(where, v)
	}
	keys := make([]string, 0, len(c.keys))
	for k := range c.keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		check(k, string(c.keys[k]))
	}
	for _, q := range c.questions {
		check("question "+q.id, string(q.raw))
	}
	for _, t := range c.topics {
		if docs[t.Doc] == nil {
			c.problems = append(c.problems, "topic "+t.topic+": lists "+t.Doc+", which we do not hold")
		}
	}
	for id := range c.summaries {
		if docs[id] == nil {
			c.problems = append(c.problems, "summary for "+id+", which we do not hold")
		}
	}
	sort.Strings(c.problems)
}
