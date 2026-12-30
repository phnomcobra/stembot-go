package cli

import (
	"fmt"
	"sync"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdBench benchmarks file I/O / network throughput against agtuuid across
// a matrix of payload sizes and concurrency levels.
func CmdBench(client *executor.AgentClient, agtuuid string, timeoutSecs uint64) error {
	var sizes []int64
	for i := 0; i < 21; i++ {
		sizes = append(sizes, int64(KB)<<uint(i))
	}
	var concurrencies []int
	for i := 0; i < 5; i++ {
		concurrencies = append(concurrencies, 1<<uint(i))
	}

	fmt.Println(border(76))
	fmt.Printf("%-10s %-22s %-14s %-16s %-14s %s\n", "Size", "Elapsed (out/in)", "Total Bytes", "Success (out/in)", "Bytes/Op", "Bandwidth (out/in)")
	fmt.Println(border(76))

	for _, size := range sizes {
		for _, conc := range concurrencies {
			if size*int64(conc) > 256*int64(MB) {
				continue
			}
			benchRun(client, agtuuid, size, conc, timeoutSecs)
		}
	}
	fmt.Println(border(76))
	return nil
}

func benchRun(client *executor.AgentClient, agtuuid string, size int64, concurrency int, timeoutSecs uint64) {
	outElapsed, outSuccess, _ := benchDirection(client, agtuuid, size, concurrency, timeoutSecs, true)
	inElapsed, inSuccess, totalBytes := benchDirection(client, agtuuid, size, concurrency, timeoutSecs, false)

	outBW := 0.0
	if outElapsed > 0 {
		outBW = float64(totalBytes) / outElapsed
	}
	inBW := 0.0
	if inElapsed > 0 {
		inBW = float64(totalBytes) / inElapsed
	}

	fmt.Printf("%-10s %8s/%-8s %-14s %6d/%-7d %-14s %s/%s\n",
		FormatBytes(float64(size)),
		FormatDuration(outElapsed), FormatDuration(inElapsed),
		FormatBytes(float64(totalBytes)),
		outSuccess, inSuccess,
		FormatBytes(float64(size)),
		FormatBandwidth(outBW), FormatBandwidth(inBW),
	)
}

// benchDirection sends `concurrency` Benchmark tickets (outbound if
// outbound=true, else inbound) of `size` bytes each, waits for completion,
// and returns elapsed time, success count, and total bytes transferred.
func benchDirection(client *executor.AgentClient, agtuuid string, size int64, concurrency int, timeoutSecs uint64, outbound bool) (elapsed float64, success int, totalBytes int64) {
	start := time.Now()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			form := models.Benchmark{}
			if outbound {
				form.OutboundSize = &size
			} else {
				form.InboundSize = &size
			}
			ticket := models.NewControlFormTicket(form)
			ticket.Dst = agtuuid
			resp, err := client.SendTicket(ticket)
			if err != nil {
				return
			}
			result := PollTicket(client, resp, timeoutSecs)
			bench, ok := result.Form.(models.Benchmark)
			if !ok || result.ServiceTime == nil || bench.Error != nil {
				return
			}
			mu.Lock()
			success++
			totalBytes += size
			mu.Unlock()
		}()
	}
	wg.Wait()
	return time.Since(start).Seconds(), success, totalBytes
}
