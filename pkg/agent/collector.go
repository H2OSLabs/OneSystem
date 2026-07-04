package agent

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// HardwareInfo contains collected hardware information about the node.
type HardwareInfo struct {
	Hostname  string   `json:"hostname"`
	IPs       []string `json:"ips"`
	CPU       string   `json:"cpu"`
	CPUCores  int      `json:"cpu_cores"`
	MemoryMB  uint64   `json:"memory_mb"`
	DiskGB    uint64   `json:"disk_gb"`
	OS        string   `json:"os"`
	Kernel    string   `json:"kernel"`
	Arch      string   `json:"arch"`
	MachineID string   `json:"machine_id"`
	GPU       string   `json:"gpu,omitempty"`
}

// CollectHardwareInfo gathers hardware information from the current system.
func CollectHardwareInfo() *HardwareInfo {
	info := &HardwareInfo{
		Arch:     runtime.GOARCH,
		CPUCores: runtime.NumCPU(),
	}

	info.Hostname, _ = os.Hostname()
	info.IPs = collectIPs()
	info.CPU = readCPUModel()
	info.MemoryMB = readMemoryMB()
	info.DiskGB = readDiskGB()
	info.OS = readOSRelease()
	info.Kernel = readKernel()
	info.MachineID = readMachineID()
	info.GPU = detectGPU()

	return info
}

func collectIPs() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				ips = append(ips, ipnet.IP.String())
			}
		}
	}
	return ips
}

func readCPUModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return fmt.Sprintf("%d cores", runtime.NumCPU())
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return fmt.Sprintf("%d cores", runtime.NumCPU())
}

func readMemoryMB() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			var kb uint64
			fmt.Sscanf(line, "MemTotal: %d kB", &kb)
			return kb / 1024
		}
	}
	return 0
}

func readDiskGB() uint64 {
	// Use df command for cross-platform compatibility
	out, err := exec.Command("df", "-BG", "--output=size", "/").Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0
	}
	var gb uint64
	fmt.Sscanf(strings.TrimSpace(lines[1]), "%dG", &gb)
	return gb
}

func readOSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
		}
	}
	return runtime.GOOS
}

func readKernel() string {
	out, err := exec.Command("uname", "-r").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func readMachineID() string {
	data, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func detectGPU() string {
	out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Split(string(out), "\n")[0])
}

// cpuSample holds a snapshot of /proc/stat CPU counters for delta calculation.
type cpuSample struct {
	idle  uint64
	total uint64
}

// readCPUSample reads the current CPU counters from /proc/stat.
func readCPUSample() cpuSample {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSample{}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "cpu ") {
			fields := strings.Fields(line)
			if len(fields) < 5 {
				return cpuSample{}
			}
			var total, idle uint64
			for i := 1; i < len(fields); i++ {
				var v uint64
				fmt.Sscanf(fields[i], "%d", &v)
				total += v
				if i == 4 { // 4th field (index 4) is idle
					idle = v
				}
			}
			return cpuSample{idle: idle, total: total}
		}
	}
	return cpuSample{}
}

// readCPUPercent calculates CPU usage by sampling /proc/stat twice with a short interval.
func readCPUPercent() float64 {
	s1 := readCPUSample()
	time.Sleep(500 * time.Millisecond)
	s2 := readCPUSample()

	totalDelta := s2.total - s1.total
	idleDelta := s2.idle - s1.idle
	if totalDelta == 0 {
		return 0
	}
	return float64(totalDelta-idleDelta) / float64(totalDelta) * 100.0
}

// readMemoryUsedMB reads MemTotal - MemAvailable from /proc/meminfo.
func readMemoryUsedMB() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	var totalKB, availKB uint64
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fmt.Sscanf(line, "MemTotal: %d kB", &totalKB)
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			fmt.Sscanf(line, "MemAvailable: %d kB", &availKB)
		}
	}
	if totalKB == 0 {
		return 0
	}
	return (totalKB - availKB) / 1024
}

// readDiskUsedGB reads disk usage for / via the df command.
func readDiskUsedGB() uint64 {
	out, err := exec.Command("df", "-BG", "--output=used", "/").Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0
	}
	var gb uint64
	fmt.Sscanf(strings.TrimSpace(lines[1]), "%dG", &gb)
	return gb
}

// readLoadAvg reads /proc/loadavg and returns 1, 5, 15 minute load averages.
func readLoadAvg() []float64 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return nil
	}
	var l1, l5, l15 float64
	fmt.Sscanf(fields[0], "%f", &l1)
	fmt.Sscanf(fields[1], "%f", &l5)
	fmt.Sscanf(fields[2], "%f", &l15)
	return []float64{l1, l5, l15}
}

// readUptimeSeconds reads /proc/uptime and returns the system uptime in seconds.
func readUptimeSeconds() uint64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	var sec float64
	fmt.Sscanf(string(data), "%f", &sec)
	return uint64(sec)
}

// readNetworkBytes reads /proc/net/dev and sums RX and TX bytes for all non-lo interfaces.
func readNetworkBytes() (rxBytes, txBytes uint64) {
	data, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, ":") || strings.HasPrefix(line, "lo:") {
			continue
		}
		// Skip header lines
		if strings.HasPrefix(line, "Inter") || strings.HasPrefix(line, " face") {
			continue
		}
		// Format: iface: rx_bytes rx_packets ... tx_bytes tx_packets ...
		parts := strings.SplitN(line, ":", 2)
		if len(parts) < 2 {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 10 {
			continue
		}
		var rx, tx uint64
		fmt.Sscanf(fields[0], "%d", &rx)
		fmt.Sscanf(fields[8], "%d", &tx)
		rxBytes += rx
		txBytes += tx
	}
	return
}

// CollectNodeStatus gathers comprehensive runtime metrics for the heartbeat.
func CollectNodeStatus() NodeStatus {
	hw := CollectHardwareInfo()
	rx, tx := readNetworkBytes()
	return NodeStatus{
		Phase:          "running",
		CPUPercent:     readCPUPercent(),
		MemoryTotalMB:  hw.MemoryMB,
		MemoryUsedMB:   readMemoryUsedMB(),
		DiskTotalGB:    hw.DiskGB,
		DiskUsedGB:     readDiskUsedGB(),
		LoadAvg:        readLoadAvg(),
		UptimeSec:      readUptimeSeconds(),
		NetworkRxBytes: rx,
		NetworkTxBytes: tx,
		AgentVersion:   Version,
		UsersManaged:   ListManagedUsers(),
	}
}
