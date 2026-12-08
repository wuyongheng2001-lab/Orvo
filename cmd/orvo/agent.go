package main

import (
	"github.com/wuyongheng2001-lab/Orvo/internal/agentcli"
	"io"
)

func runAgent(args []string, stdin io.Reader, stdout io.Writer) int {
	return agentcli.Main(args, stdin, stdout)
}
