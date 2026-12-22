package load

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestParseProcStat(t *testing.T) {
	text := "cpu  100 10 50 800 40 0 0 0 30 0\ncpu0 1 1 1 1 1\ncpu1 1 1 1 1 1\nintr 5\n"
	got, err := parseProcStat(text)
	want := contract.CPUCounters{Busy: 160, Total: 1000, Count: 2}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	for _, bad := range []string{"", "cpu 1 2", "cpu a b c d e"} {
		if _, err := parseProcStat(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestParseMeminfo(t *testing.T) {
	got, err := parseMeminfo("MemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 250 kB\n")
	if err != nil || got.TotalBytes != 1024000 || got.UsedBytes == nil || *got.UsedBytes != 768000 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err := parseMeminfo("MemTotal: 1000 kB\n"); err != nil || got.UsedBytes != nil {
		t.Errorf("without MemAvailable, used is absent: %+v, %v", got, err)
	}
	if _, err := parseMeminfo("nothing"); err == nil {
		t.Error("no error without MemTotal")
	}
}

func TestParseNvidiaSMI(t *testing.T) {
	long := strings.Repeat("x", 80)
	gpus, err := parseNvidiaSMI("0, Card A, 12, 100, 200\r\n1, Card\x07 B, [N/A], [N/A], 8\n2, " + long + ", 0, 0, 1\n")
	if err != nil || len(gpus) != 3 {
		t.Fatalf("got %+v, %v", gpus, err)
	}
	if *gpus[0].Percent != 12 || *gpus[0].MemoryUsedBytes != 100<<20 || *gpus[0].MemoryTotalBytes != 200<<20 {
		t.Errorf("first card: %+v", gpus[0])
	}
	if gpus[1].Name != "Card B" || gpus[1].Percent != nil || gpus[1].MemoryUsedBytes != nil {
		t.Errorf("second card: %+v", gpus[1])
	}
	if *gpus[2].Percent != 0 || !apiv3.ValidMachineLoadGPUName(gpus[2].Name) {
		t.Errorf("third card: %+v", gpus[2])
	}
	if gpus, err := parseNvidiaSMI(""); err != nil || gpus != nil {
		t.Errorf("no card: %v, %v", gpus, err)
	}
	if _, err := parseNvidiaSMI("NVIDIA-SMI has failed\n"); err == nil {
		t.Error("unreadable output gives no error")
	}
}

func TestNvidiaSMIIsNotCalled(t *testing.T) {
	ran := false
	smi := nvidiaSMI{
		path: func() (string, error) { return "", errors.New("not in PATH") },
		run: func(context.Context, string, []string) (string, error) {
			ran = true
			return "", nil
		},
		sleeping: func() bool { return false },
	}
	if gpus, err := smi.read(context.Background()); gpus != nil || err != nil || ran {
		t.Errorf("absent: %v, %v, ran %v", gpus, err, ran)
	}
	smi.path = func() (string, error) { return "nvidia-smi", nil }
	smi.sleeping = func() bool { return true }
	if gpus, err := smi.read(context.Background()); gpus != nil || err != nil || ran {
		t.Errorf("sleeping card: %v, %v, ran %v", gpus, err, ran)
	}
}

func TestSuspendedNVIDIA(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s + "\n")} }
	card := func(vendor, class, status string) fstest.MapFS {
		return fstest.MapFS{
			"0000:01:00.0/vendor":               file(vendor),
			"0000:01:00.0/class":                file(class),
			"0000:01:00.0/power/runtime_status": file(status),
		}
	}
	if !suspendedNVIDIA(card("0x10de", "0x030200", "suspended")) {
		t.Error("suspended card not seen")
	}
	for _, other := range []fstest.MapFS{
		card("0x10de", "0x030000", "active"),
		card("0x10de", "0x040300", "suspended"), // the audio function of a card
		card("0x8086", "0x030000", "suspended"),
	} {
		if suspendedNVIDIA(other) {
			t.Errorf("seen as suspended: %v", other)
		}
	}
}

type fakeReader struct {
	cpu    contract.CPUCounters
	cpuErr error
	gpus   int
}

func (f *fakeReader) CPU() (contract.CPUCounters, error) { return f.cpu, f.cpuErr }
func (f *fakeReader) Memory() (contract.MemoryCounters, error) {
	used := int64(50)
	return contract.MemoryCounters{UsedBytes: &used, TotalBytes: 100}, nil
}
func (f *fakeReader) GPUs(context.Context) ([]contract.GPUCounter, error) {
	f.gpus++
	return []contract.GPUCounter{{Index: 0, Name: "Card"}}, nil
}

// run ticks every 10 s from 12:00:00; busy gives the busy share of each
// interval, on 100 ticks.
func run(s *Sampler, f *fakeReader, from time.Time, busy ...uint64) []apiv3.MachineLoadMinute {
	out := s.Tick(context.Background(), from)
	for i, b := range busy {
		f.cpu.Busy += b
		f.cpu.Total += 100
		out = append(out, s.Tick(context.Background(), from.Add(time.Duration(i+1)*SampleEvery))...)
	}
	return out
}

var noon = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func TestSamplerFoldsAMinute(t *testing.T) {
	f := &fakeReader{cpu: contract.CPUCounters{Count: 8}}
	got := run(&Sampler{Reader: f, Log: func(string) {}}, f, noon, 10, 20, 30, 40, 50, 90)
	if len(got) != 1 || got[0].Minute != "2026-03-01T12:00:00Z" {
		t.Fatalf("got %+v", got)
	}
	m := got[0]
	if *m.CPUPercent != 40 || *m.CPUPercentMax != 90 || *m.CPUCount != 8 {
		t.Errorf("processor: %v %v %v", *m.CPUPercent, *m.CPUPercentMax, *m.CPUCount)
	}
	if *m.MemoryUsedBytes != 50 || *m.MemoryTotalBytes != 100 || len(m.GPUs) != 1 {
		t.Errorf("memory and cards: %+v", m)
	}
	if f.gpus != 2 { // once in 12:00, once in 12:01
		t.Errorf("cards read %d times", f.gpus)
	}
}

func TestSamplerDiscardsIntervals(t *testing.T) {
	read := func(busy, total uint64) contract.CPUCounters {
		return contract.CPUCounters{Busy: busy, Total: total, Count: 1}
	}
	for name, c := range map[string]struct {
		second contract.CPUCounters
		after  time.Duration
	}{
		"counter back to zero": {read(1, 10), SampleEvery},
		"total did not move":   {read(500, 1000), SampleEvery},
		"idle went back":       {read(700, 1100), SampleEvery},
		"machine slept":        {read(550, 1100), 31 * time.Second},
	} {
		f := &fakeReader{cpu: read(500, 1000)}
		s := &Sampler{Reader: f, Log: func(string) {}}
		s.Tick(context.Background(), noon)
		f.cpu = c.second
		s.Tick(context.Background(), noon.Add(c.after))
		got := s.Tick(context.Background(), noon.Add(2*time.Minute))
		if len(got) == 0 || got[0].CPUPercent != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestSamplerLogsAFailingSourceOnce(t *testing.T) {
	f := &fakeReader{cpuErr: errors.New("refused")}
	var lines []string
	s := &Sampler{Reader: f, Log: func(l string) { lines = append(lines, l) }}
	for i := range 8 {
		s.Tick(context.Background(), noon.Add(time.Duration(i)*SampleEvery))
	}
	if !reflect.DeepEqual(lines, []string{"load: processor unreadable: refused"}) {
		t.Errorf("journal: %q", lines)
	}
}

type shrinkingReader struct {
	fakeReader
	memory []int64 // total of each read, used being the same
}

func (r *shrinkingReader) Memory() (contract.MemoryCounters, error) {
	total := r.memory[0]
	if len(r.memory) > 1 {
		r.memory = r.memory[1:]
	}
	used := total
	return contract.MemoryCounters{UsedBytes: &used, TotalBytes: total}, nil
}

func (r *shrinkingReader) GPUs(context.Context) ([]contract.GPUCounter, error) {
	zero, one, two := int64(0), int64(1), int64(2)
	return []contract.GPUCounter{
		{Index: 0, Name: "No memory", MemoryUsedBytes: &zero, MemoryTotalBytes: &zero},
		{Index: 1, Name: "Over", MemoryUsedBytes: &two, MemoryTotalBytes: &one},
	}, nil
}

func TestSamplerLeavesOutWhatTheServerRefuses(t *testing.T) {
	r := &shrinkingReader{memory: []int64{200, 100}}
	s := &Sampler{Reader: r, Log: func(string) {}}
	s.Tick(context.Background(), noon)
	s.Tick(context.Background(), noon.Add(SampleEvery))
	got := s.Tick(context.Background(), noon.Add(time.Minute))
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	m := got[0]
	if m.MemoryUsedBytes != nil || m.MemoryTotalBytes == nil || *m.MemoryTotalBytes != 100 {
		t.Errorf("mean above the last total: used %v, total %v", m.MemoryUsedBytes, m.MemoryTotalBytes)
	}
	if m.GPUs[0].MemoryTotalBytes != nil {
		t.Errorf("a total of 0 is absent: %+v", m.GPUs[0])
	}
	if m.GPUs[1].MemoryUsedBytes != nil || *m.GPUs[1].MemoryTotalBytes != 1 {
		t.Errorf("used above total is absent: %+v", m.GPUs[1])
	}
}
