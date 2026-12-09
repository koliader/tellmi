package e2e

import (
	"net"
	"os"
	"testing"
	"time"

	"github.com/koliader/tellmi-tests/internal/config"
)

var testCfg config.Config

func TestMain(m *testing.M) {
	cfg, err := config.LoadConfig("..")
	if err != nil {
		println("failed to load config:", err.Error())
		os.Exit(1)
	}
	testCfg = cfg

	if !isAvailable(testCfg.UsersServiceAddress) {
		println("users service not available at", testCfg.UsersServiceAddress, ", skipping e2e tests")
		os.Exit(0)
	}
	if !isAvailable(testCfg.PostsServiceAddress) {
		println("posts service not available at", testCfg.PostsServiceAddress, ", skipping e2e tests")
		os.Exit(0)
	}

	os.Exit(m.Run())
}

func isAvailable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
