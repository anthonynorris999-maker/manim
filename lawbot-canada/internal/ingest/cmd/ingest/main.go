// Command ingest builds the law database from a checkout or zip of the
// official files, without the rest of the app.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/pprof"
	"strings"
	"time"

	"lawbot/internal/bills"
	"lawbot/internal/ingest"
)

func main() {
	src := flag.String("src", "/workspace/justicecanada/laws-lois-xml", "official files: folder or zip")
	out := flag.String("out", "lawbot.db", "database to write")
	content := flag.String("content", "content", "folder with the researched content")
	billFile := flag.String("bills", "", "bills file saved by the app's updater")
	commit := flag.String("commit", "", "commit of the official files")
	log := flag.String("log", "", "write the problems here")
	prof := flag.String("prof", "", "write a CPU profile here")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *prof != "" {
		f, err := os.Create(*prof)
		if err != nil {
			fail(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	s := ingest.DirSource(*src)
	if strings.HasSuffix(*src, ".zip") {
		z, done, err := ingest.ZipSource(*src)
		if err != nil {
			fail(err)
		}
		defer done()
		s = z
	}
	var list []ingest.Bill
	if *billFile != "" {
		var err error
		if list, err = bills.Load(*billFile); err != nil {
			fail(err)
		}
	}
	start, last := time.Now(), ""
	rep, err := ingest.Build(ctx, s, ingest.Options{
		Out: *out, Content: os.DirFS(*content), SourceCommit: *commit, Bills: list,
		Progress: func(step string, pct float64, detail string) {
			if step != last {
				fmt.Printf("%6.1fs %3.0f%% %s\n", time.Since(start).Seconds(), pct, step)
				last = step
			}
		},
	})
	if err != nil {
		fail(err)
	}
	fmt.Printf("%.1fs %v, %d problems\n", time.Since(start).Seconds(), rep.Counts, len(rep.Problems))
	if *log != "" {
		os.WriteFile(*log, []byte(strings.Join(rep.Problems, "\n")+"\n"), 0o644)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
