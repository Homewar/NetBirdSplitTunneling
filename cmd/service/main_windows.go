package main

import (
	"fmt"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"log/slog"
	"netbird-split/internal/service"
	"os"
)

type sink struct{ log *eventlog.Log }

func (s sink) Write(b []byte) (int, error) {
	if e := s.log.Info(1, string(b)); e != nil {
		return 0, e
	}
	return len(b), nil
}
func main() {
	log, e := eventlog.Open(service.Name)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	defer log.Close()
	slog.SetDefault(slog.New(slog.NewJSONHandler(sink{log}, nil)))
	if e := svc.Run(service.Name, service.Host{}); e != nil {
		slog.Error("SCM", "error", e)
		os.Exit(1)
	}
}
