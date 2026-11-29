package feynman

import (
	"os/exec"

	"github.com/Bayern99/mark-go-go/internal/pirpc"
)

type rpcClient = pirpc.Client

var splitJSONLLines = pirpc.SplitJSONLLines

func newRPCClient(cmd *exec.Cmd) (*rpcClient, error) {
	return pirpc.New(pirpc.Config{Command: cmd, Name: "Feynman"})
}
