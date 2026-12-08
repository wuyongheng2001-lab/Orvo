package main

import (
	"errors"

	"github.com/wuyongheng2001-lab/Orvo/internal/orvocmd"
)

// Only explicit commands may forward arguments to the guest. Agent arguments
// stay separate argv; unknown names never enter the retired account router.
func orvoArgs(args []string) (command []string, named bool, err error) {
	if len(args) == 0 {
		return []string{"help"}, false, nil
	}
	if orvocmd.IsCommand(args[0]) {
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
	return nil, false, errors.New("请运行 orvo codex [参数]、orvo opencode、orvo vibe 或 orvo pi。运行 orvo 查看帮助。")
}
