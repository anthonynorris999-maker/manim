//go:build js

// The phone version: the same library and server code, run inside the browser.
// There is no network server; engine.js calls lawbotAnswer for each request.
package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http/httptest"
	"syscall/js"
	"testing/fstest"

	"lawbot/internal/server"
	"lawbot/internal/store"
)

var version = "dev"

func main() {
	fail := func(err error) { js.Global().Call("lawbotReady", err.Error()) }
	law := store.NewLaw()
	if err := law.Open("/law/lawbot.db"); err != nil {
		fail(err)
		return
	}
	mine, err := store.OpenMine("/mine/mydata.db")
	if err != nil {
		fail(err)
		return
	}
	log := func(format string, args ...any) {
		js.Global().Get("console").Call("error", fmt.Sprintf(format, args...))
	}
	srv := server.New(server.Config{Law: law, Mine: mine, Web: fstest.MapFS{}, Version: version, Logf: log})

	js.Global().Set("lawbotAnswer", js.FuncOf(func(_ js.Value, a []js.Value) any {
		method, path, body, done := a[0].String(), a[1].String(), a[2], a[3]
		var in io.Reader
		if body.Type() == js.TypeString {
			in = bytes.NewReader([]byte(body.String()))
		}
		go func() {
			r := httptest.NewRequest(method, "http://localhost/api/"+path, in)
			if in != nil {
				r.Header.Set("Content-Type", "application/json")
			}
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, r)
			done.Invoke(w.Code, w.Body.String())
		}()
		return nil
	}))
	js.Global().Call("lawbotReady", js.Null())
	select {}
}
