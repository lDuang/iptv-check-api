package main

import (
	"bufio"
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// speedTestChannels 并发测速所有频道的所有源
func speedTestChannels(ctx context.Context, channels map[string]*Channel) {
	// 收集所有需要测速的源
	type sourceRef struct {
		channel *Channel
		source  *Source
		index   int
	}

	var allSources []sourceRef
	for _, ch := range channels {
		for i, src := range ch.Sources {
			allSources = append(allSources, sourceRef{
				channel: ch,
				source:  src,
				index:   i,
			})
		}
	}

	log.Printf("共有 %d 个源需要测速", len(allSources))

	// 使用环境变量中的并发数
	sem := make(chan struct{}, SPEED_TEST_CONCURRENCY)
	var wg sync.WaitGroup

	startTime := time.Now()
	completed := 0
	var completedMu sync.Mutex

	for _, ref := range allSources {
		wg.Add(1)
		go func(ref sourceRef) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			// 测速
			latency := testSourceSpeed(ctx, ref.source.URL)

			// 更新延迟
			ref.source.Latency = latency
			ref.source.Checked = time.Now()

			completedMu.Lock()
			completed++
			if completed%100 == 0 || completed == len(allSources) {
				elapsed := time.Since(startTime)
				log.Printf("测速进度: %d/%d (%.1f%%), 耗时: %v",
					completed, len(allSources),
					float64(completed)/float64(len(allSources))*100,
					elapsed.Round(time.Second))
			}
			completedMu.Unlock()
		}(ref)
	}

	wg.Wait()

	// 统计结果
	totalSources := 0
	workingSources := 0
	for _, ch := range channels {
		for _, src := range ch.Sources {
			totalSources++
			if src.Latency > 0 {
				workingSources++
			}
		}
	}

	log.Printf("测速完成: %d/%d 个源可用 (%.1f%%)",
		workingSources, totalSources,
		float64(workingSources)/float64(totalSources)*100)
}

// testSourceSpeed 测试单个源的速度 - 下载实际数据测速
func testSourceSpeed(ctx context.Context, url string) time.Duration {
	timeout := time.Duration(SPEED_TEST_TIMEOUT) * time.Second
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()

	// 检查是否是 m3u8 流
	if strings.HasSuffix(url, ".m3u8") {
		return testM3U8Stream(timeoutCtx, url, start)
	}

	// 其他流：下载前 2 秒数据（约 500KB）
	return testDirectStream(timeoutCtx, url, start)
}

// testM3U8Stream 测试 m3u8 流
func testM3U8Stream(ctx context.Context, url string, start time.Time) time.Duration {
	// 1. 下载 m3u8 文件
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0
	}

	client := &http.Client{Timeout: time.Duration(SPEED_TEST_TIMEOUT) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0
	}

	// 读取 m3u8 内容
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0
	}

	m3uContent := string(body)

	// 2. 检查是否是主 m3u8（包含其他 m3u8 的引用）
	if strings.Contains(m3uContent, ".m3u8") {
		// 找到第一个子 m3u8 URL
		scanner := bufio.NewScanner(strings.NewReader(m3uContent))
		baseURL := getBaseURL(url)

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" && !strings.HasPrefix(line, "#") && strings.HasSuffix(line, ".m3u8") {
				// 构建完整的 URL
				subURL := line
				if strings.HasPrefix(line, "http") {
					subURL = line
				} else {
					subURL = baseURL + line
				}

				// 测试子 m3u8
				return testM3U8Stream(ctx, subURL, start)
			}
		}
	}

	// 3. 找到第一个 ts 分片并测试
	scanner := bufio.NewScanner(strings.NewReader(m3uContent))
	baseURL := getBaseURL(url)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			// 构建完整的 ts URL
			tsURL := line
			if strings.HasPrefix(line, "http") {
				tsURL = line
			} else {
				tsURL = baseURL + line
			}

			// 测试下载 ts 分片
			tsStart := time.Now()
			if testDownloadURL(ctx, tsURL, 100*1024) { // 下载前 100KB
				return time.Since(tsStart)
			}
		}
	}

	return 0
}

// testDirectStream 测试直接流（非 m3u8）
func testDirectStream(ctx context.Context, url string, start time.Time) time.Duration {
	// 下载前 500KB 数据
	if testDownloadURL(ctx, url, 500*1024) {
		return time.Since(start)
	}
	return 0
}

// testDownloadURL 下载指定字节数测试
func testDownloadURL(ctx context.Context, url string, maxBytes int64) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}

	client := &http.Client{Timeout: time.Duration(SPEED_TEST_TIMEOUT) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	// 限制读取字节数
	reader := io.LimitReader(resp.Body, maxBytes)
	_, err = io.Copy(io.Discard, reader)
	return err == nil
}

// getBaseURL 获取基础 URL
func getBaseURL(url string) string {
	if idx := strings.LastIndex(url, "/"); idx > 0 {
		return url[:idx+1]
	}
	return url + "/"
}
