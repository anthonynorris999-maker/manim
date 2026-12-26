//go:build js

// Package sqlite takes the place of modernc.org/sqlite in the phone build. It
// hands each query to the SQLite that runs beside this program in the browser
// (see phone/web/js/engine.js).
package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"syscall/js"
	"time"
)

// Error is a fault reported by SQLite.
type Error struct {
	code int
	msg  string
}

func (e *Error) Error() string { return e.msg }

// Code is SQLite's result code.
func (e *Error) Code() int { return e.code }

func init() { sql.Register("sqlite", drv{}) }

var lb = js.Global().Get("lawbotSQL")

// call runs one function of engine.js. A fault comes back as {code, message}.
func call(name string, args ...any) (js.Value, error) {
	v := lb.Call(name, args...)
	if v.Type() == js.TypeObject {
		if c := v.Get("code"); c.Type() == js.TypeNumber {
			return v, &Error{c.Int(), v.Get("message").String()}
		}
	}
	return v, nil
}

type drv struct{}

func (drv) Open(name string) (driver.Conn, error) {
	which := "law"
	if strings.Contains(name, "mydata.db") {
		which = "mine"
	}
	if _, err := call("open", which); err != nil {
		return nil, err
	}
	return &conn{which}, nil
}

// conn is a name only: all connections to one file share it.
type conn struct{ db string }

func (c *conn) Close() error { return nil }

func (c *conn) Begin() (driver.Tx, error) { return c.BeginTx(context.Background(), driver.TxOptions{}) }

func (c *conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if c.db == "law" {
		return tx{}, nil // never written, so there is nothing to keep still
	}
	_, err := c.exec("BEGIN IMMEDIATE", nil)
	return tx{c}, err
}

type tx struct{ c *conn }

func (t tx) end(q string) error {
	if t.c == nil {
		return nil
	}
	_, err := t.c.exec(q, nil)
	return err
}
func (t tx) Commit() error   { return t.end("COMMIT") }
func (t tx) Rollback() error { return t.end("ROLLBACK") }

func (c *conn) Prepare(q string) (driver.Stmt, error) { return &stmt{c, q}, nil }

func (c *conn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	return c.exec(q, args)
}

func (c *conn) exec(q string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(q, "VACUUM INTO") {
		return result{}, nil // the copy kept outside this program is the backup
	}
	b, err := pack(args)
	if err != nil {
		return nil, err
	}
	v, err := call("exec", c.db, q, b)
	if err != nil {
		return nil, err
	}
	return result{int64(v.Index(0).Float()), int64(v.Index(1).Float())}, nil
}

type result struct{ id, n int64 }

func (r result) LastInsertId() (int64, error) { return r.id, nil }
func (r result) RowsAffected() (int64, error) { return r.n, nil }

func (c *conn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	b, err := pack(args)
	if err != nil {
		return nil, err
	}
	v, err := call("query", c.db, q, b)
	if err != nil {
		return nil, err
	}
	names := v.Index(1)
	r := &rows{id: v.Index(0).Int(), cols: make([]string, names.Length())}
	for i := range r.cols {
		r.cols[i] = names.Index(i).String()
	}
	return r, nil
}

type stmt struct {
	c *conn
	q string
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }
func (s *stmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("not used")
}
func (s *stmt) Query([]driver.Value) (driver.Rows, error) { return nil, errors.New("not used") }
func (s *stmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return s.c.ExecContext(ctx, s.q, args)
}
func (s *stmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return s.c.QueryContext(ctx, s.q, args)
}

// Values travel as one block: a type byte, then the value. Crossing over once
// for many rows is far quicker than once for each value.
const (
	tNull = iota
	tInt
	tFloat
	tText
	tBlob
)

func pack(args []driver.NamedValue) (js.Value, error) {
	if len(args) == 0 {
		return js.Null(), nil
	}
	var b []byte
	long := func(t byte, s string) {
		b = binary.LittleEndian.AppendUint32(append(b, t), uint32(len(s)))
		b = append(b, s...)
	}
	for i, a := range args {
		if a.Name != "" || a.Ordinal != i+1 {
			return js.Null(), errors.New("named values are not supported")
		}
		switch v := a.Value.(type) {
		case nil:
			b = append(b, tNull)
		case int64:
			b = binary.LittleEndian.AppendUint64(append(b, tInt), uint64(v))
		case bool:
			n := uint64(0)
			if v {
				n = 1
			}
			b = binary.LittleEndian.AppendUint64(append(b, tInt), n)
		case float64:
			b = binary.LittleEndian.AppendUint64(append(b, tFloat), math.Float64bits(v))
		case string:
			long(tText, v)
		case []byte:
			long(tBlob, string(v))
		case time.Time:
			long(tText, v.String())
		default:
			return js.Null(), fmt.Errorf("cannot send a %T to SQLite", v)
		}
	}
	u := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u, b)
	return u, nil
}

type rows struct {
	id   int
	cols []string
	buf  []byte
	end  bool
}

func (r *rows) Columns() []string { return r.cols }

func (r *rows) Close() error {
	if !r.end {
		lb.Call("close", r.id)
		r.end = true
	}
	return nil
}

func (r *rows) Next(to []driver.Value) error {
	if len(r.buf) == 0 {
		if r.end {
			return io.EOF
		}
		v, err := call("step", r.id) // the statement is closed over there at its end
		if err != nil {
			r.end = true
			return err
		}
		block := v.Index(0)
		r.end = v.Index(1).Bool()
		r.buf = make([]byte, block.Length())
		js.CopyBytesToGo(r.buf, block)
		if len(r.buf) == 0 {
			return io.EOF
		}
	}
	b := r.buf
	for i := range to {
		t := b[0]
		b = b[1:]
		switch t {
		case tNull:
			to[i] = nil
		case tInt:
			to[i] = int64(binary.LittleEndian.Uint64(b))
			b = b[8:]
		case tFloat:
			to[i] = math.Float64frombits(binary.LittleEndian.Uint64(b))
			b = b[8:]
		default:
			n := binary.LittleEndian.Uint32(b)
			if b = b[4:]; t == tText {
				to[i] = string(b[:n])
			} else {
				to[i] = append([]byte(nil), b[:n]...)
			}
			b = b[n:]
		}
	}
	r.buf = b
	return nil
}
