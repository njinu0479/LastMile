// Package cmdprogress는 장시간 DB 작업 등에서 터미널에 경과 시간을 찍습니다.
package cmdprogress

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// RunWithHeartbeat는 fn 실행 동안 interval마다 stderr에 경과 시간을 출력합니다.
// CMDPROGRESS_LINES=1 이면 매 tick마다 새 줄로 찍어 nohup/로그 파일에서도 진행이 보입니다.
func RunWithHeartbeat(label string, interval time.Duration, fn func() error) error {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	lineMode := os.Getenv("CMDPROGRESS_LINES") == "1"
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(interval)
		defer t.Stop()
		start := time.Now()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				elapsed := time.Since(start).Truncate(time.Second)
				if lineMode {
					fmt.Fprintf(os.Stderr, "[%s] 진행 중… %s 경과\n", label, elapsed)
				} else {
					fmt.Fprintf(os.Stderr, "\r\033[K[%s] 진행 중… %s 경과", label, elapsed)
				}
				_ = os.Stderr.Sync()
			}
		}
	}()
	err := fn()
	close(stop)
	wg.Wait()
	if !lineMode {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[%s] 완료\n", label)
	_ = os.Stderr.Sync()
	return nil
}
