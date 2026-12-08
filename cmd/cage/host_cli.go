package main

import (
	"errors"

	"github.com/Lee-xeo/Claude-Cage/internal/cagecmd"
)

// Only explicit commands may forward arguments to the guest. Agent arguments
// stay separate argv; unknown names never enter the retired account router.
func cageArgs(args []string) (command []string, named bool, err error) {
	if len(args) == 0 {
		return []string{"help"}, false, nil
	}
	if cagecmd.IsCommand(args[0]) {
		return args, false, nil
	}
	if args[0] == "--debug" {
		for _, word := range args {
			if word != "--debug" {
				if word == "hostagent" {
					return args, false, nil
				}
				break
			}
		}
	}
	return nil, false, errors.New("请运行 cage codex [参数]、cage opencode、cage vibe 或 cage pi。运行 cage 查看帮助。")
}
