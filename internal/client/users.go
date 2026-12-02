package client

import "google.golang.org/grpc"

func NewUsersConn(addr string) (*grpc.ClientConn, error) {
	return newConn(addr)
}
