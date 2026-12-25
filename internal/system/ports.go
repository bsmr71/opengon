package system

import (
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"opengon/internal/cmdutil"
)

// PortStatus describes whether a local TCP port is in use and by which process.
type PortStatus struct {
	Port        int    `json:"port"`
	Label       string `json:"label"`
	InUse       bool   `json:"inUse"`
	PID         int    `json:"pid"`
	ProcessName string `json:"processName"`
}

// InspectPorts checks a list of TCP ports and identifies listening processes on Windows & Linux.
func InspectPorts(ports []PortStatus) []PortStatus {
	out := make([]PortStatus, len(ports))
	copy(out, ports)

	var procMap map[int]PortStatus
	if runtime.GOOS == "windows" {
		procMap = scanWindowsPorts()
	} else {
		procMap = scanLinuxPorts()
	}

	for i := range out {
		if info, ok := procMap[out[i].Port]; ok {
			out[i].InUse = true
			out[i].PID = info.PID
			out[i].ProcessName = info.ProcessName
			continue
		}
		// Fallback TCP dial check (catches services where PID inspection required root)
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", out[i].Port), 120*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			out[i].InUse = true
			if out[i].ProcessName == "" {
				out[i].ProcessName = "in use (system/other)"
			}
		}
	}
	return out
}

// InspectPort checks a single TCP port.
func InspectPort(port int, label string) PortStatus {
	res := InspectPorts([]PortStatus{{Port: port, Label: label}})
	if len(res) > 0 {
		return res[0]
	}
	return PortStatus{Port: port, Label: label}
}

// KillPID terminates a process by PID (using taskkill on Windows, kill / pkexec kill on Linux).
func KillPID(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid PID %d", pid)
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid))
		cmdutil.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			// Retry elevated via UAC if access denied (e.g. system/IIS/service process)
			ps := fmt.Sprintf("Start-Process -FilePath 'taskkill.exe' -ArgumentList '/F','/PID','%d' -Verb RunAs -Wait", pid)
			uac := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
			cmdutil.HideWindow(uac)
			if err2 := uac.Run(); err2 != nil {
				return fmt.Errorf("failed to kill PID %d: %v (%s)", pid, err, strings.TrimSpace(string(out)))
			}
		}
		return nil
	}

	cmd := exec.Command("kill", "-9", strconv.Itoa(pid))
	if err := cmd.Run(); err != nil {
		if pk, pkErr := exec.LookPath("pkexec"); pkErr == nil {
			uac := exec.Command(pk, "kill", "-9", strconv.Itoa(pid))
			if err2 := uac.Run(); err2 == nil {
				return nil
			}
		}
		return fmt.Errorf("failed to kill PID %d: %w", pid, err)
	}
	return nil
}

func scanWindowsPorts() map[int]PortStatus {
	result := map[int]PortStatus{}
	cmd := exec.Command("netstat", "-ano", "-p", "TCP")
	cmdutil.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return result
	}

	pids := map[int]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		localAddr := fields[1]
		idx := strings.LastIndex(localAddr, ":")
		if idx == -1 {
			continue
		}
		port, err1 := strconv.Atoi(localAddr[idx+1:])
		pid, err2 := strconv.Atoi(fields[4])
		if err1 != nil || err2 != nil || port <= 0 {
			continue
		}
		if _, exists := result[port]; !exists {
			result[port] = PortStatus{Port: port, InUse: true, PID: pid}
			pids[pid] = true
		}
	}

	if len(pids) == 0 {
		return result
	}
	names := lookupWindowsProcessNames()
	for port, st := range result {
		if n, ok := names[st.PID]; ok {
			st.ProcessName = n
			result[port] = st
		}
	}
	return result
}

func lookupWindowsProcessNames() map[int]string {
	names := map[int]string{}
	cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
	cmdutil.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return names
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `"`) {
			continue
		}
		parts := strings.Split(line, `","`)
		if len(parts) < 2 {
			continue
		}
		name := strings.TrimPrefix(parts[0], `"`)
		pidStr := strings.Trim(parts[1], `"`)
		if pid, err := strconv.Atoi(pidStr); err == nil {
			names[pid] = name
		}
	}
	return names
}

var ssProcRe = regexp.MustCompile(`users:\(\("([^"]+)",pid=(\d+)`)

func scanLinuxPorts() map[int]PortStatus {
	result := map[int]PortStatus{}
	if _, err := exec.LookPath("ss"); err == nil {
		cmd := exec.Command("ss", "-tlnp")
		if out, err := cmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if !strings.Contains(line, "LISTEN") {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) < 4 {
					continue
				}
				localAddr := fields[3]
				idx := strings.LastIndex(localAddr, ":")
				if idx == -1 {
					continue
				}
				port, err := strconv.Atoi(localAddr[idx+1:])
				if err != nil || port <= 0 {
					continue
				}
				st := PortStatus{Port: port, InUse: true}
				if m := ssProcRe.FindStringSubmatch(line); len(m) == 3 {
					st.ProcessName = m[1]
					st.PID, _ = strconv.Atoi(m[2])
				}
				if _, exists := result[port]; !exists {
					result[port] = st
				}
			}
		}
	}
	return result
}
