package client

import (
	"crypto/tls"
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func NewGamesConn(addr string) (*grpc.ClientConn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("games grpc address: %w", err)
	}
	loopback := host == "localhost" || net.ParseIP(host).IsLoopback()
	if loopback {
		return newConn(addr)
	}
	transport := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	return newConn(addr, grpc.WithTransportCredentials(transport))
}
