package metrics

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/proc"
	"github.com/kloudkit/ws-cli/internals/procfs"
)

type DiskStats struct {
	UsageBytes uint64
	LimitBytes uint64
}

type FileDescriptorStats struct {
	Open  uint64
	Limit uint64
}

type GPUStats struct {
	Available          bool    `json:"available"`
	UtilizationRatio   float64 `json:"utilizationRatio"`
	MemoryUsedBytes    uint64  `json:"memoryUsedBytes"`
	MemoryTotalBytes   uint64  `json:"memoryTotalBytes"`
	TemperatureCelsius float64 `json:"temperatureCelsius"`
	PowerWatts         float64 `json:"powerWatts"`
}

type NetworkStats struct {
	ReceiveBytesTotal    uint64
	TransmitBytesTotal   uint64
	ReceivePacketsTotal  uint64
	TransmitPacketsTotal uint64
	ReceiveErrorsTotal   uint64
	TransmitErrorsTotal  uint64
}

type SocketStats struct {
	TCPEstablished uint64
	TCPListen      uint64
	UDP            uint64
}

type WorkspaceSummary struct {
	CPUUsage    float64   `json:"cpuPercent"`
	CPUSeconds  float64   `json:"cpuSeconds"`
	MemoryTotal uint64    `json:"memoryTotalBytes"`
	MemoryUsed  uint64    `json:"memoryUsedBytes"`
	MemoryRSS   uint64    `json:"memoryRssBytes"`
	DiskTotal   uint64    `json:"diskTotalBytes"`
	DiskUsed    uint64    `json:"diskUsedBytes"`
	FDOpen      uint64    `json:"fileDescriptorsOpen"`
	FDLimit     uint64    `json:"fileDescriptorsLimit"`
	GPU         *GPUStats `json:"gpu,omitempty"`
}

func GetWorkspaceSummary(includeGPU bool) (*WorkspaceSummary, error) {
	cpuUsage, cpu, err := GetCPUUsagePercent()
	if err != nil {
		return nil, fmt.Errorf("failed to get CPU stats: %w", err)
	}

	mem, err := GetMemoryStats()
	if err != nil {
		return nil, fmt.Errorf("failed to get memory stats: %w", err)
	}

	disk, err := GetDiskStats()
	if err != nil {
		return nil, fmt.Errorf("failed to get disk stats: %w", err)
	}

	fd, err := GetFileDescriptorStats()
	if err != nil {
		return nil, fmt.Errorf("failed to get file descriptor stats: %w", err)
	}

	summary := &WorkspaceSummary{
		CPUUsage:    cpuUsage,
		CPUSeconds:  cpu.UsageSeconds,
		MemoryTotal: mem.LimitBytes,
		MemoryUsed:  mem.UsageBytes,
		MemoryRSS:   mem.RSSBytes,
		DiskTotal:   disk.LimitBytes,
		DiskUsed:    disk.UsageBytes,
		FDOpen:      fd.Open,
		FDLimit:     fd.Limit,
	}

	if includeGPU {
		summary.GPU = GetGPUStats()
	}

	return summary, nil
}

func GetDiskStats() (*DiskStats, error) {
	path, err := config.Load().String("server.root")
	if err != nil {
		return nil, err
	}

	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return nil, fmt.Errorf("failed to get disk stats for %s: %w", path, err)
	}

	total := stat.Blocks * uint64(stat.Bsize)

	return &DiskStats{UsageBytes: total - stat.Bavail*uint64(stat.Bsize), LimitBytes: total}, nil
}

func GetFileDescriptorStats() (*FileDescriptorStats, error) {
	processes, err := procfs.Processes()
	if err != nil {
		return nil, fmt.Errorf("failed to list %s: %w", procfs.Root, err)
	}

	stats := &FileDescriptorStats{Limit: readProcProperty(procfs.Path("self", "limits"), "Max open files", 3)}

	readable := 0
	for _, process := range processes {
		if descriptors, err := process.Descriptors(); err == nil {
			readable++
			stats.Open += uint64(len(descriptors))
		}
	}

	if readable == 0 {
		return nil, fmt.Errorf("no readable file descriptor tables under %s", procfs.Root)
	}

	return stats, nil
}

func IsGPUAvailable() bool {
	_, err := exec.LookPath("nvidia-smi")
	return err == nil
}

func GetGPUStats() *GPUStats {
	if !IsGPUAvailable() {
		return &GPUStats{}
	}

	out, err := proc.Output(5*time.Second, "nvidia-smi",
		"--query-gpu=utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw",
		"--format=csv,noheader,nounits")
	if err != nil {
		return &GPUStats{}
	}

	return parseGPUStats(string(out))
}

func parseGPUStats(out string) *GPUStats {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")

	fields := strings.Split(line, ",")
	if len(fields) < 5 {
		return &GPUStats{}
	}

	return &GPUStats{
		Available:          true,
		UtilizationRatio:   atof(fields[0]) / 100,
		MemoryUsedBytes:    uint64(atof(fields[1]) * 1024 * 1024),
		MemoryTotalBytes:   uint64(atof(fields[2]) * 1024 * 1024),
		TemperatureCelsius: atof(fields[3]),
		PowerWatts:         atof(fields[4]),
	}
}

func GetNetworkStats() (*NetworkStats, error) {
	stats := &NetworkStats{}

	err := procfs.Scan(procfs.Path("self", "net", "dev"), 2, func(fields []string) {
		_, counters, found := strings.Cut(strings.Join(fields, " "), ":")
		if fields = strings.Fields(counters); !found || len(fields) < 16 {
			return
		}

		stats.ReceiveBytesTotal += atoi(fields[0])
		stats.ReceivePacketsTotal += atoi(fields[1])
		stats.ReceiveErrorsTotal += atoi(fields[2])
		stats.TransmitBytesTotal += atoi(fields[8])
		stats.TransmitPacketsTotal += atoi(fields[9])
		stats.TransmitErrorsTotal += atoi(fields[10])
	})

	return stats, err
}

func GetSocketStats() (*SocketStats, error) {
	stats := &SocketStats{}

	for _, table := range []string{"tcp", "tcp6", "udp", "udp6"} {
		sockets, _ := procfs.Sockets(table)

		for _, socket := range sockets {
			switch {
			case strings.HasPrefix(table, "udp"):
				stats.UDP++
			case socket.State == procfs.Established:
				stats.TCPEstablished++
			case socket.State == procfs.Listen:
				stats.TCPListen++
			}
		}
	}

	return stats, nil
}
