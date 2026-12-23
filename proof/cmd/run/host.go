package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const ticksPerSecond = 100

type usage struct {
	at          time.Time
	all, server float64
	ours        float64
	container   float64
}

func busy(serverCPUs []int) (all, server float64) {
	raw, err := os.ReadFile("/proc/stat")
	must(err)
	for line := range strings.Lines(string(raw)) {
		fields := strings.Fields(line)
		number, isCPU := strings.CutPrefix(fields[0], "cpu")
		if !isCPU || number == "" {
			continue
		}
		seconds := (parsed(fields[1]) + parsed(fields[2]) + parsed(fields[3]) + parsed(fields[8])) / ticksPerSecond
		all += seconds
		for _, cpu := range serverCPUs {
			if strconv.Itoa(cpu) == number {
				server += seconds
			}
		}
	}
	return all, server
}

func processSeconds(pid int) float64 {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	return (parsed(fields[11]) + parsed(fields[12])) / ticksPerSecond
}

func field(file, name string) float64 {
	raw, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(raw)) {
		if value, found := strings.CutPrefix(line, name+" "); found {
			return parsed(strings.TrimSpace(value))
		}
	}
	return 0
}

func parsed(text string) float64 {
	value, err := strconv.ParseFloat(text, 64)
	must(err)
	return value
}

func cpuList(text string) []int {
	var list []int
	for part := range strings.SplitSeq(text, ",") {
		first, last, isRange := strings.Cut(part, "-")
		if !isRange {
			last = first
		}
		for cpu := int(parsed(first)); cpu <= int(parsed(last)); cpu++ {
			list = append(list, cpu)
		}
	}
	return list
}

func groupOf(container string) string {
	found, err := filepath.Glob("/sys/fs/cgroup/system.slice/docker-" + container + "*.scope")
	must(err)
	if len(found) != 1 {
		panic("the control group of the container is missing")
	}
	return found[0]
}
