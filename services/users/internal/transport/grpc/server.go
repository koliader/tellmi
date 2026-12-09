package users_server

import (
	"github.com/koliader/tellmi-sdk/middleware"
	pb "github.com/koliader/tellmi-sdk/proto/pb"
)

type Server struct {
	pb.UnimplementedUsersServer
	usersService UserService
	middleware   middleware.GRPCMiddleware
}

func NewServer(usersService UserService, mw middleware.GRPCMiddleware) *Server {
	return &Server{usersService: usersService, middleware: mw}
}
