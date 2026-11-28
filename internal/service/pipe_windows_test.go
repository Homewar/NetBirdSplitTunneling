package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"testing"
	"time"
)

func TestProtocol(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{{`{"Command":"status"}`, true}, {`{"Command":"enable"}`, false}, {`{"Command":"other"}`, false}, {`{"Command":"status","extra":1}`, false}} {
		client, server := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- handle(context.Background(), &Manager{}, server, false) }()
		if _, e := client.Write([]byte(tc.body)); e != nil {
			t.Fatal(e)
		}
		var r reply
		if e := json.NewDecoder(client).Decode(&r); e != nil {
			t.Fatal(e)
		}
		client.Close()
		if e := <-done; e != nil || (r.Error == "") != tc.ok || r.State.Active {
			t.Fatal(r, e)
		}
	}
}

func TestStatusPipeRejectsMutation(t *testing.T) {
	// Реальный локальный NPFS в пользовательском пространстве имён, без регистрации SCM.
	path := fmt.Sprintf(`\\.\pipe\NBST-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	// На стенде владелец слушателя — SYSTEM. Здесь создание экземпляров разрешено тестовому процессу.
	l, e := listen(path, statusACL+"(A;;GA;;;"+user.User.Sid.String()+")")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		conn, e := l.Accept()
		if e == nil {
			e = handle(ctx, &Manager{}, conn, true)
		}
		done <- e
	}()
	c, e := winio.DialPipeAccessImpLevel(ctx, path, windows.FILE_GENERIC_READ|windows.FILE_WRITE_DATA, winio.PipeImpLevelAnonymous)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	if e = c.SetDeadline(deadline); e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(c).Encode(request{Command: "reset"}); e != nil {
		t.Fatal(e)
	}
	var response reply
	if e = json.NewDecoder(c).Decode(&response); e != nil {
		t.Fatal(e)
	}
	if response.Error != windows.ERROR_ACCESS_DENIED.Error() {
		t.Fatalf("%+v", response)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
}
