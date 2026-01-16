package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/joho/godotenv"
)

// 环境变量配置
var (
	M3U_URL                string
	EPG_URL                string
	FETCH_INTERVAL_HOURS   int
	BEST_SOURCE_COUNT      int
	SPEED_TEST_CONCURRENCY int
	SPEED_TEST_TIMEOUT     int
	PORT                   string
)

// 配置初始化
func initConfig() {
	// 加载 .env 文件
	if err := godotenv.Load(); err != nil {
		log.Println("警告: 无法加载 .env 文件，使用系统环境变量")
	}

	// 从环境变量读取，没有默认值
	M3U_URL = os.Getenv("M3U_URL")
	EPG_URL = os.Getenv("EPG_URL")

	if h := os.Getenv("FETCH_INTERVAL_HOURS"); h != "" {
		if val, err := strconv.Atoi(h); err == nil && val > 0 {
			FETCH_INTERVAL_HOURS = val
		}
	}

	if c := os.Getenv("BEST_SOURCE_COUNT"); c != "" {
		if val, err := strconv.Atoi(c); err == nil && val > 0 {
			BEST_SOURCE_COUNT = val
		}
	}

	if c := os.Getenv("SPEED_TEST_CONCURRENCY"); c != "" {
		if val, err := strconv.Atoi(c); err == nil && val > 0 {
			SPEED_TEST_CONCURRENCY = val
		}
	}

	if t := os.Getenv("SPEED_TEST_TIMEOUT"); t != "" {
		if val, err := strconv.Atoi(t); err == nil && val > 0 {
			SPEED_TEST_TIMEOUT = val
		}
	}

	PORT = os.Getenv("PORT")
	if PORT == "" {
		PORT = "3003"
	}

	// 验证必要配置
	if M3U_URL == "" {
		log.Fatal("错误: 环境变量 M3U_URL 未设置")
	}
	if EPG_URL == "" {
		log.Fatal("错误: 环境变量 EPG_URL 未设置")
	}
	if FETCH_INTERVAL_HOURS == 0 {
		log.Fatal("错误: 环境变量 FETCH_INTERVAL_HOURS 未设置")
	}
	if BEST_SOURCE_COUNT == 0 {
		log.Fatal("错误: 环境变量 BEST_SOURCE_COUNT 未设置")
	}
	if SPEED_TEST_CONCURRENCY == 0 {
		log.Fatal("错误: 环境变量 SPEED_TEST_CONCURRENCY 未设置")
	}
	if SPEED_TEST_TIMEOUT == 0 {
		log.Fatal("错误: 环境变量 SPEED_TEST_TIMEOUT 未设置")
	}
}

// 数据存储
var (
	channels = make(map[string]*Channel)
	mu       sync.RWMutex
	epgData  []byte
	epgMu    sync.RWMutex
)

// Channel 频道信息
type Channel struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Group   string   `json:"group"`
	Logo    string   `json:"logo"`
	TvgID   string   `json:"tvg_id"`
	TvgName string   `json:"tvg_name"`
	TvgLogo string   `json:"tvg_logo"`
	Sources []*Source `json:"sources"`
}

// Source 源信息
type Source struct {
	URL     string        `json:"url"`
	Latency time.Duration `json:"latency"`
	Checked time.Time     `json:"checked"`
}

func main() {
	initConfig()

	log.Printf("配置:")
	log.Printf("  M3U_URL=%s", M3U_URL)
	log.Printf("  EPG_URL=%s", EPG_URL)
	log.Printf("  FETCH_INTERVAL_HOURS=%d", FETCH_INTERVAL_HOURS)
	log.Printf("  BEST_SOURCE_COUNT=%d", BEST_SOURCE_COUNT)
	log.Printf("  SPEED_TEST_CONCURRENCY=%d", SPEED_TEST_CONCURRENCY)
	log.Printf("  SPEED_TEST_TIMEOUT=%d", SPEED_TEST_TIMEOUT)
	log.Printf("  PORT=%s", PORT)

	// 启动时先获取一次数据
	go fetchData()

	// 定时获取数据
	go scheduleFetch()

	// 路由
	http.HandleFunc("/api/live", handleLive)
	http.HandleFunc("/api/epg", handleEPG)
	http.HandleFunc("/api/channels", handleChannels)
	http.HandleFunc("/api/admin", handleAdmin)
	http.HandleFunc("/", handleViewer)

	log.Printf("Server starting on :%s", PORT)
	log.Printf("管理端: http://localhost:%s/api/admin", PORT)
	log.Printf("观看页: http://localhost:%s/", PORT)
	log.Printf("API: /api/live, /api/epg, /api/channels")

	if err := http.ListenAndServe(":"+PORT, nil); err != nil {
		log.Fatal(err)
	}
}

// scheduleFetch 定时获取数据
func scheduleFetch() {
	ticker := time.NewTicker(time.Duration(FETCH_INTERVAL_HOURS) * time.Hour)
	defer ticker.Stop()

	for range ticker.C {
		fetchData()
	}
}

// fetchData 获取数据
func fetchData() {
	log.Println("开始获取数据...")

	// 获取 m3u
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	channelsData, err := fetchAndParseM3U(ctx, M3U_URL)
	if err != nil {
		log.Printf("获取 m3u 失败: %v", err)
		return
	}

	// 获取 epg
	epgBytes, err := fetchEPG(ctx, EPG_URL)
	if err != nil {
		log.Printf("获取 epg 失败: %v", err)
		// epg 失败不影响继续
	}

	// 并发测速
	log.Printf("开始测速，共 %d 个频道...", len(channelsData))
	speedTestChannels(ctx, channelsData)

	// 保存数据
	mu.Lock()
	channels = channelsData
	mu.Unlock()

	if len(epgBytes) > 0 {
		epgMu.Lock()
		epgData = epgBytes
		epgMu.Unlock()
	}

	log.Printf("数据更新完成，共 %d 个频道", len(channels))
}

// handleLive 返回 m3u 格式的直播源
func handleLive(w http.ResponseWriter, r *http.Request) {
	mu.RLock()
	defer mu.RUnlock()

	w.Header().Set("Content-Type", "application/x-mpegURL; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	generateM3U(w)
}

// handleEPG 返回 EPG 数据
func handleEPG(w http.ResponseWriter, r *http.Request) {
	epgMu.RLock()
	defer epgMu.RUnlock()

	if len(epgData) == 0 {
		http.Error(w, "EPG data not available", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Write(epgData)
}

// handleChannels 返回频道列表 JSON
func handleChannels(w http.ResponseWriter, r *http.Request) {
	mu.RLock()
	defer mu.RUnlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// 按分组排序
	result := make(map[string][]*Channel)
	for _, ch := range channels {
		group := ch.Group
		if group == "" {
			group = "其他"
		}
		result[group] = append(result[group], ch)
	}

	json.NewEncoder(w).Encode(result)
}
