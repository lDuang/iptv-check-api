package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// fetchAndParseM3U 获取并解析 m3u 文件
func fetchAndParseM3U(ctx context.Context, url string) (map[string]*Channel, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return parseM3U(resp.Body)
}

// parseM3U 解析 m3u 内容
func parseM3U(r io.Reader) (map[string]*Channel, error) {
	channels := make(map[string]*Channel)
	scanner := bufio.NewScanner(r)

	var currentInfo *extInf

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#EXTVLCOPT") {
			continue
		}

		if strings.HasPrefix(line, "#EXTINF:") {
			currentInfo = parseEXTINF(line)
		} else if strings.HasPrefix(line, "#KODIPROP:") {
			// 跳过
		} else if strings.HasPrefix(line, "#") {
			// 跳过其他注释行
		} else {
			// 这是 URL 行
			if currentInfo != nil && line != "" {
				info := currentInfo
				info.URL = line

				// 生成频道 ID（基于名称，去重）
				channelID := generateChannelID(info.Name, line)

				if ch, exists := channels[channelID]; exists {
					// 已存在，添加源
					ch.Sources = append(ch.Sources, &Source{
						URL:     line,
						Latency: 0,
						Checked: time.Time{},
					})
				} else {
					// 新频道，使用 info.Group 或默认 "其他"
					group := info.Group
					if group == "" {
						group = "其他"
					}

					channels[channelID] = &Channel{
						ID:      channelID,
						Name:    info.Name,
						Group:   group,
						Logo:    info.Logo,
						TvgID:   info.TvgID,
						TvgName: info.TvgName,
						TvgLogo: info.TvgLogo,
						Sources: []*Source{{
							URL:     line,
							Latency: 0,
							Checked: time.Time{},
						}},
					}
				}

				currentInfo = nil
			}
		}
	}

	return channels, scanner.Err()
}

// extInf M3U 扩展信息
type extInf struct {
	Duration float64
	Name     string
	Logo     string
	TvgID    string
	TvgName  string
	TvgLogo  string
	Group    string
	URL      string
}

// parseEXTINF 解析 #EXTINF 行
func parseEXTINF(line string) *extInf {
	info := &extInf{
		Duration: -1,
	}

	// 提取 duration
	re := regexp.MustCompile(`#EXTINF:(-?\d+(?:\.\d+)?)`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		fmt.Sscanf(matches[1], "%f", &info.Duration)
	}

	// 提取 tvg-id
	re = regexp.MustCompile(`tvg-id="([^"]*)"`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		info.TvgID = matches[1]
	}

	// 提取 tvg-name
	re = regexp.MustCompile(`tvg-name="([^"]*)"`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		info.TvgName = matches[1]
	}

	// 提取 tvg-logo
	re = regexp.MustCompile(`tvg-logo="([^"]*)"`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		info.TvgLogo = matches[1]
		info.Logo = matches[1]
	}

	// 提取 group-title
	re = regexp.MustCompile(`group-title="([^"]*)"`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		info.Group = matches[1]
	}

	// 提取频道名称（最后一个逗号后的内容）
	if idx := strings.LastIndex(line, ","); idx > 0 {
		info.Name = strings.TrimSpace(line[idx+1:])
	}

	return info
}

// extractGroupTitle 从行中提取 group-title
func extractGroupTitle(line string) string {
	re := regexp.MustCompile(`group-title="([^"]*)"`)
	if matches := re.FindStringSubmatch(line); len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// generateChannelID 生成频道 ID
func generateChannelID(name, url string) string {
	// 使用名称作为基础，去除特殊字符
	id := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, name)

	// 如果 ID 为空，使用 URL 的 hash
	if id == "" || id == "____" {
		id = fmt.Sprintf("%x", len(url))
	}

	return id
}

// generateM3U 生成 m3u 内容
func generateM3U(w io.Writer) {
	w.Write([]byte("#EXTM3U\n"))

	// 按分组排序
	groups := make(map[string][]*Channel)
	for _, ch := range channels {
		group := ch.Group
		if group == "" {
			group = "其他"
		}
		groups[group] = append(groups[group], ch)
	}

	// 遍历分组
	for _, group := range sortedKeys(groups) {
		for _, ch := range groups[group] {
			// 只输出测速后的最佳源
			bestSources := getBestSources(ch)
			for _, src := range bestSources {
				// #EXTINF 行
				var extInf bytes.Buffer
				extInf.WriteString("#EXTINF:-1")

				if ch.TvgID != "" {
					extInf.WriteString(` tvg-id="` + ch.TvgID + `"`)
				}
				if ch.TvgName != "" {
					extInf.WriteString(` tvg-name="` + ch.TvgName + `"`)
				}
				if ch.TvgLogo != "" {
					extInf.WriteString(` tvg-logo="` + ch.TvgLogo + `"`)
				}
				extInf.WriteString(` group-title="` + group + `"`)
				extInf.WriteString("," + ch.Name + "\n")

				w.Write(extInf.Bytes())
				w.Write([]byte(src.URL + "\n"))
			}
		}
	}
}

// getBestSources 获取最佳源（已测速排序）
func getBestSources(ch *Channel) []*Source {
	if len(ch.Sources) == 0 {
		return []*Source{}
	}

	// 按延迟排序
	sorted := make([]*Source, len(ch.Sources))
	copy(sorted, ch.Sources)

	// 简单排序：未测速的放最后，已测速的按延迟排序
	for i := 0; i < len(sorted)-1; i++ {
		for j := i + 1; j < len(sorted); j++ {
			// 未测速的交换到后面
			if sorted[i].Latency == 0 && sorted[j].Latency > 0 {
				sorted[i], sorted[j] = sorted[j], sorted[i]
				continue
			}
			if sorted[i].Latency > 0 && sorted[j].Latency > 0 {
				if sorted[i].Latency > sorted[j].Latency {
					sorted[i], sorted[j] = sorted[j], sorted[i]
				}
			}
		}
	}

	// 只返回最佳源数量
	if len(sorted) > BEST_SOURCE_COUNT {
		sorted = sorted[:BEST_SOURCE_COUNT]
	}

	return sorted
}

// sortedKeys 返回排序后的键
func sortedKeys(m map[string][]*Channel) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// 简单排序
	for i := 0; i < len(keys)-1; i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[i] > keys[j] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}
