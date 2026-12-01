package cdf

import (
	"strings"
	"sync"
	"testing"
)

func BenchmarkDetectLongApplicationName(b *testing.B) {
	data := makeCDF(512, nil, "\x05SummaryInformation", summaryStream(strings.Repeat("x", 96)+"Microsoft Office Word", true))
	b.ReportAllocs()
	for b.Loop() {
		if got := Detect(data); got != CDFTypeDoc {
			b.Fatalf("got %v, want Word document", got)
		}
	}
}

func TestDetectWithoutSSATAllocations(t *testing.T) {
	for _, secSize := range testSecSizes {
		data := makeCDF(secSize, nil, "\x05SummaryInformation", summaryStream("Microsoft Office Word", false))
		if got := Detect(data); got != CDFTypeDoc {
			t.Fatalf("got %v, want Word document", got)
		}

		if allocs := testing.AllocsPerRun(100, func() { Detect(data) }); allocs != 0 {
			t.Fatalf("sector size %d: got %g allocations, want zero", secSize, allocs)
		}
	}
}

func TestFragmentedDetectionConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for _, size := range testSecSizes {
		data := makeFragmentedDirCDF(size)
		for range 8 {
			wg.Go(func() {
				for range 100 {
					if got := Detect(data); got != CDFTypeDoc {
						t.Errorf("got %v, want Word document", got)
						return
					}
				}
			})
		}
	}

	wg.Wait()
}

func TestDetectLongApplicationNames(t *testing.T) {
	prefix := strings.Repeat("x", 96)
	word := makeCDF(512, nil, "\x05SummaryInformation", summaryStream(prefix+"Microsoft Office Word", true))
	excel := makeCDF(512, nil, "\x05SummaryInformation", summaryStream(prefix+"Microsoft Excel", false))
	unknown := makeCDF(512, nil, "\x05SummaryInformation", summaryStream(prefix, false))
	for range 10 {
		if got := Detect(word); got != CDFTypeDoc {
			t.Fatalf("got %v, want Word document", got)
		}

		if got := Detect(excel); got != CDFTypeXls {
			t.Fatalf("got %v, want Excel document", got)
		}

		if got := Detect(unknown); got != CDFTypeGeneric {
			t.Fatalf("got %v, want generic CDF", got)
		}
	}
}
