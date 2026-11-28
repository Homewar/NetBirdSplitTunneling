package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type observation struct {
	Protocol, Local, Remote string
	Observed                netip.Addr
}

func probe(ctx context.Context, protocol, endpoint string) (r observation, err error) {
	r.Protocol = protocol
	switch protocol {
	case "tcp4", "tcp6":
		u, e := url.Parse(endpoint)
		if e != nil || u.Scheme != "https" || u.Host == "" {
			return r, errors.New("укажите HTTPS URL сервера, возвращающего IP текстом")
		}
		d := net.Dialer{}
		tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) { return d.DialContext(ctx, protocol, addr) }}
		defer tr.CloseIdleConnections()
		client := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if e != nil {
			return r, e
		}
		trace := httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
			r.Local = i.Conn.LocalAddr().String()
			r.Remote = i.Conn.RemoteAddr().String()
		}}
		resp, e := client.Do(req.WithContext(httptrace.WithClientTrace(ctx, &trace)))
		if e != nil {
			return r, e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return r, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, 128))
		if e != nil {
			return r, e
		}
		r.Observed, err = netip.ParseAddr(strings.TrimSpace(string(b)))
	case "udp4", "udp6":
		var d net.Dialer
		c, e := d.DialContext(ctx, protocol, endpoint)
		if e != nil {
			return r, e
		}
		defer c.Close()
		if limit, ok := ctx.Deadline(); ok {
			if e = c.SetDeadline(limit); e != nil {
				return r, e
			}
		}
		var token [16]byte
		if _, e = rand.Read(token[:]); e != nil {
			return r, e
		}
		prefix := "NBST1 " + hex.EncodeToString(token[:]) + " "
		if _, e = c.Write([]byte(prefix + strings.Repeat(".", 64))); e != nil {
			return r, e
		}
		buf := make([]byte, 128)
		n, e := c.Read(buf)
		if e != nil {
			return r, e
		}
		s := string(buf[:n])
		if !strings.HasPrefix(s, prefix) {
			return r, errors.New("ответ UDP не соответствует запросу")
		}
		r.Local = c.LocalAddr().String()
		r.Remote = c.RemoteAddr().String()
		r.Observed, err = netip.ParseAddr(strings.TrimPrefix(s, prefix))
	default:
		return r, errors.New("поддерживаются tcp4, tcp6, udp4, udp6")
	}
	if err == nil && r.Observed.Unmap().Is4() != strings.HasSuffix(protocol, "4") {
		err = errors.New("наблюдатель вернул адрес другого семейства")
	}
	return
}
func main() {
	protocol := flag.String("network", "tcp4", "tcp4/tcp6/udp4/udp6")
	endpoint := flag.String("endpoint", "", "HTTPS URL или адрес UDP-наблюдателя")
	expected := flag.String("expect", "", "ожидаемый внешний IP")
	child := flag.String("child-probe", "", "абсолютный путь второй лабораторной копии probe для проверки наследования")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if *child != "" {
		if !filepath.IsAbs(*child) {
			fmt.Fprintln(os.Stderr, "требуется абсолютный путь дочерней копии")
			os.Exit(1)
		}
		proc := exec.CommandContext(ctx, *child, "-network", *protocol, "-endpoint", *endpoint, "-expect", *expected)
		proc.Stdout, proc.Stderr = os.Stdout, os.Stderr
		if err := proc.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	r, e := probe(ctx, *protocol, *endpoint)
	if e == nil {
		e = json.NewEncoder(os.Stdout).Encode(r)
	}
	if e == nil && *expected != "" {
		want, err := netip.ParseAddr(*expected)
		if err != nil {
			e = err
		} else if r.Observed != want {
			e = fmt.Errorf("получен %s, ожидался %s", r.Observed, want)
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
