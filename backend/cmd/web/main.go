//go:build js && wasm

// Command web is the Versus API inside a browser tab, for the public site, which
// has no server. It has no news sources, and votes stay in this browser.
package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"syscall/js"
	"time"

	"versus/internal/api"
	"versus/internal/store"
	"versus/internal/trends"
)

const votesKey = "versus.votes" // in localStorage, same lines as votes.jsonl

func main() {
	saved, _ := readVotes() // storage may be switched off; then every vote reports that it cannot be saved
	st := store.NewSaved(time.Now().UTC(), []byte(saved), saveVote)
	mux := http.NewServeMux()
	api.New(st, false).Register(mux)
	trends.New("").RegisterReading(mux)
	go st.Run(context.Background())

	// versusAPI(method, path, body) resolves to [status, body].
	js.Global().Set("versusAPI", js.FuncOf(func(_ js.Value, args []js.Value) any {
		method, path, body := args[0].String(), args[1].String(), args[2].String()
		start := js.FuncOf(func(_ js.Value, done []js.Value) any {
			resolve := done[0]
			go func() { resolve.Invoke(serve(mux, method, path, body)) }()
			return nil
		})
		defer start.Release() // New calls it before it returns
		return js.Global().Get("Promise").New(start)
	}))
	select {}
}

func serve(h http.Handler, method, path, body string) (out []any) {
	defer func() {
		if v := recover(); v != nil {
			out = []any{http.StatusInternalServerError, `{"error":"internal error"}`}
			fmt.Println("panic:", v)
		}
	}()
	r, err := http.NewRequest(method, path, strings.NewReader(body))
	if err != nil {
		return []any{http.StatusBadRequest, `{"error":"bad request"}`}
	}
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	h.ServeHTTP(w, r)
	return []any{w.status, w.body.String()}
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *recorder) Header() http.Header         { return w.header }
func (w *recorder) WriteHeader(status int)      { w.status = status }
func (w *recorder) Write(b []byte) (int, error) { return w.body.Write(b) }

func readVotes() (saved string, err error) {
	defer storageError(&err)
	if v := js.Global().Get("localStorage").Call("getItem", votesKey); v.Type() == js.TypeString {
		saved = v.String()
	}
	return saved, nil
}

// saveVote adds to what is stored now, not to what this tab read: another tab may have voted since.
func saveVote(line []byte) (err error) {
	saved, err := readVotes()
	if err != nil {
		return err
	}
	defer storageError(&err)
	js.Global().Get("localStorage").Call("setItem", votesKey, saved+string(line))
	return nil
}

// storageError turns what localStorage throws when it is full or switched off into an error.
func storageError(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("this browser does not allow saving (%v)", v)
	}
}
