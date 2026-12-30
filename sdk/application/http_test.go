package sdk

import "github.com/Zubrium/crico/sdk/presentation"

func testHTTP(s *Server) *presentation.Server {
	server, err := presentation.NewServer(s)
	if err != nil {
		panic(err)
	}
	return server
}
