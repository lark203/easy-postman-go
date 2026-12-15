package perf

import (
	"os"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

// resourceUsage 是一次采样时刻的机器 / 当前进程资源占用。
type resourceUsage struct {
	CPUPercent        float64 // 整机 CPU 使用率（0-100）
	MemPercent        float64 // 整机内存使用率（0-100）
	MemUsedMB         float64 // 整机已用内存 MB
	ProcessCPUPercent float64 // 当前进程 CPU 使用率（0-100，可能超过 100）
	ProcessMemoryMB   float64 // 当前进程常驻内存 MB
}

// resourceSampler 保存进程句柄并预热 CPU 计数器。gopsutil 的 CPUPercent
// 是「距上次调用」的增量，第一次调用需要先建立基线。
type resourceSampler struct {
	proc *process.Process
}

func newResourceSampler() *resourceSampler {
	s := &resourceSampler{}
	_, _ = cpu.Percent(0, false)
	_, _ = mem.VirtualMemory()
	if p, err := process.NewProcess(int32(os.Getpid())); err == nil {
		s.proc = p
		_, _ = p.CPUPercent()
	}
	return s
}

func (s *resourceSampler) sample() resourceUsage {
	var u resourceUsage
	if vals, err := cpu.Percent(0, false); err == nil && len(vals) > 0 {
		u.CPUPercent = vals[0]
	}
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		u.MemPercent = vm.UsedPercent
		u.MemUsedMB = float64(vm.Used) / 1024 / 1024
	}
	if s != nil && s.proc != nil {
		if v, err := s.proc.CPUPercent(); err == nil {
			u.ProcessCPUPercent = v
		}
		if mi, err := s.proc.MemoryInfo(); err == nil && mi != nil {
			u.ProcessMemoryMB = float64(mi.RSS) / 1024 / 1024
		}
	}
	return u
}
