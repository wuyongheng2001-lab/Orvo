package guestos

import (
	"context"
	"runtime"

	"github.com/wuyongheng2001-lab/Orvo/internal/host"
	"github.com/wuyongheng2001-lab/Orvo/internal/vm"
	"github.com/lima-vm/lima/v2/pkg/limatype"
)

func Inspect(_ context.Context) Inspection {
	return linuxInspection(runtime.GOARCH, host.LinuxPrereqs, linuxFirmware)
}

func linuxFirmware() (string, error) {
	return vm.UEFIFirmware(limatype.X8664)
}
