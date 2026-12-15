package proxy

import (
	"bytes"
	"context"
	"net"
	"testing"

	"github.com/fabiolb/fabio/config"
	"github.com/fabiolb/fabio/route"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type fakeServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s fakeServerStream) Context() context.Context { return s.ctx }

func TestGrpcProxyInterceptorChecksAccessRules(t *testing.T) {
	const method = "/pkg.Svc/Method"

	prev := route.GetTable()
	defer route.SetTable(prev)

	tests := []struct {
		desc   string
		opts   string
		remote string
		xff    string
		code   codes.Code
	}{
		{desc: "no rules", opts: "", remote: "1.2.3.4:5000", code: codes.OK},
		{desc: "allow list matches remote", opts: "allow=ip:10.0.0.0/8", remote: "10.1.2.3:5000", code: codes.OK},
		{desc: "allow list does not match remote", opts: "allow=ip:10.0.0.0/8", remote: "1.2.3.4:5000", code: codes.PermissionDenied},
		{desc: "allow list does not match xff", opts: "allow=ip:10.0.0.0/8", remote: "10.1.2.3:5000", xff: "1.2.3.4", code: codes.PermissionDenied},
		{desc: "deny list matches remote", opts: "deny=ip:1.2.3.0/24", remote: "1.2.3.4:5000", code: codes.PermissionDenied},
		{desc: "deny list does not match remote", opts: "deny=ip:1.2.3.0/24", remote: "10.1.2.3:5000", code: codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			def := "route add svc /pkg.Svc grpc://127.0.0.1:1234"
			if tt.opts != "" {
				def += ` opts "` + tt.opts + `"`
			}
			tbl, err := route.NewTable(bytes.NewBufferString(def))
			if err != nil {
				t.Fatal(err)
			}
			route.SetTable(tbl)

			addr, err := net.ResolveTCPAddr("tcp", tt.remote)
			if err != nil {
				t.Fatal(err)
			}
			md := metadata.MD{}
			if tt.xff != "" {
				md.Set("x-forwarded-for", tt.xff)
			}
			ctx := metadata.NewIncomingContext(context.Background(), md)
			ctx = peer.NewContext(ctx, &peer.Peer{Addr: addr})

			interceptor := GrpcProxyInterceptor{
				Config:    &config.Config{Proxy: config.Proxy{Strategy: "rnd", Matcher: "prefix"}},
				GlobCache: route.NewGlobCache(10),
			}

			called := false
			handler := func(srv any, stream grpc.ServerStream) error {
				called = true
				return nil
			}

			err = interceptor.Stream(nil, fakeServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: method}, handler)

			if got := status.Code(err); got != tt.code {
				t.Errorf("got code %v want %v (err: %v)", got, tt.code, err)
			}
			if want := tt.code == codes.OK; called != want {
				t.Errorf("handler called: got %v want %v", called, want)
			}
		})
	}
}
