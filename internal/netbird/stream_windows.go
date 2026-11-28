package netbird

import (
	"context"
	"errors"
	"github.com/Microsoft/go-winio"
	pb "github.com/netbirdio/netbird/client/proto"
	"golang.org/x/sys/windows"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net"
)

const daemonPipe = `\\.\pipe\ProtectedPrefix\Administrators\netbird`

func Subscribe(ctx context.Context) (<-chan Status, error) {
	// ProtectedPrefix принадлежит администраторам. Identification позволяет NetBird проверить SID.
	conn, e := grpc.NewClient("passthrough:///netbird", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return winio.DialPipeAccessImpLevel(ctx, daemonPipe, windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelIdentification)
	}))
	if e != nil {
		return nil, e
	}
	updates := make(chan Status)
	go func() {
		defer close(updates)
		defer conn.Close()
		send := func(s Status) bool {
			select {
			case updates <- s:
				return true
			case <-ctx.Done():
				return false
			}
		}
		stream, e := pb.NewDaemonServiceClient(conn).SubscribeStatus(ctx, &pb.StatusRequest{GetFullPeerStatus: true})
		for e == nil {
			var msg *pb.StatusResponse
			msg, e = stream.Recv()
			if e != nil {
				break
			}
			full := msg.GetFullStatus()
			local := full.GetLocalPeerState()
			s := Status{Connection: msg.GetStatus(), Installed: true, Version: msg.GetDaemonVersion(), Service: "running", IPv4: address(local.GetIP()), IPv6: address(local.GetIpv6())}
			for _, p := range full.GetPeers() {
				s.peer(p.GetConnStatus(), p.GetPubKey(), p.GetNetworks())
			}
			if !send(s) {
				return
			}
		}
		if ctx.Err() == nil {
			send(Status{Error: e.Error()})
		}
	}()
	return updates, nil
}
func Next(ctx context.Context, updates <-chan Status) (Status, error) {
	select {
	case s, ok := <-updates:
		if !ok {
			return s, errors.New("поток статуса NetBird закрыт")
		}
		if s.Error != "" {
			return s, errors.New(s.Error)
		}
		return s, nil
	case <-ctx.Done():
		return Status{}, ctx.Err()
	}
}
