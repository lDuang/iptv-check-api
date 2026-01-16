package main

import (
	"net/http"
)

// handleViewer 观看页面
func handleViewer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(viewerPage))
}

// handleAdmin 管理端页面
func handleAdmin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(adminPage))
}

// 观看页面 HTML
const viewerPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>IPTV 观看</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            background: #0a0a0f;
            color: #eee;
            display: flex;
            height: 100vh;
        }
        .sidebar {
            width: 320px;
            background: #111118;
            border-right: 1px solid #222;
            display: flex;
            flex-direction: column;
        }
        .sidebar-header {
            padding: 15px;
            border-bottom: 1px solid #222;
            background: #1a1a24;
        }
        .sidebar-header h2 {
            font-size: 18px;
            margin-bottom: 10px;
        }
        .search-box {
            width: 100%;
            padding: 10px;
            background: #0a0a0f;
            border: 1px solid #333;
            border-radius: 6px;
            color: #eee;
            font-size: 14px;
        }
        .search-box:focus {
            outline: none;
            border-color: #4a9eff;
        }
        .channel-list {
            flex: 1;
            overflow-y: auto;
            padding: 10px;
        }
        .group {
            margin-bottom: 15px;
        }
        .group-title {
            padding: 8px 10px;
            background: #1a1a24;
            border-radius: 6px;
            font-size: 13px;
            font-weight: 600;
            margin-bottom: 5px;
            cursor: pointer;
            user-select: none;
        }
        .group-title:hover {
            background: #22222e;
        }
        .group-content {
            display: none;
        }
        .group-content.open {
            display: block;
        }
        .channel-item {
            padding: 10px;
            border-radius: 6px;
            cursor: pointer;
            display: flex;
            align-items: center;
            gap: 10px;
            margin-bottom: 2px;
        }
        .channel-item:hover {
            background: #1a1a24;
        }
        .channel-item.active {
            background: #2a2a3a;
        }
        .channel-logo {
            width: 40px;
            height: 40px;
            border-radius: 4px;
            background: #222;
            object-fit: contain;
        }
        .channel-info {
            flex: 1;
            min-width: 0;
        }
        .channel-name {
            font-size: 14px;
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
        }
        .channel-count {
            font-size: 11px;
            color: #888;
        }
        .main {
            flex: 1;
            display: flex;
            flex-direction: column;
        }
        .video-container {
            flex: 1;
            display: flex;
            align-items: center;
            justify-content: center;
            background: #000;
            position: relative;
        }
        video {
            max-width: 100%;
            max-height: 100%;
        }
        .placeholder {
            text-align: center;
            color: #666;
        }
        .placeholder-icon {
            font-size: 64px;
            margin-bottom: 20px;
        }
        .source-switcher {
            position: absolute;
            bottom: 20px;
            right: 20px;
            background: rgba(0,0,0,0.8);
            padding: 15px;
            border-radius: 8px;
            display: none;
        }
        .source-switcher.show {
            display: block;
        }
        .source-switcher h4 {
            font-size: 13px;
            margin-bottom: 10px;
            color: #888;
        }
        .source-btn {
            display: block;
            width: 100%;
            padding: 8px 15px;
            margin-bottom: 5px;
            background: #222;
            border: none;
            border-radius: 4px;
            color: #eee;
            cursor: pointer;
            text-align: left;
            font-size: 13px;
        }
        .source-btn:hover {
            background: #333;
        }
        .source-btn.active {
            background: #4a9eff;
        }
        .loading {
            position: absolute;
            top: 50%;
            left: 50%;
            transform: translate(-50%, -50%);
            color: #4a9eff;
            font-size: 14px;
        }
        ::-webkit-scrollbar { width: 6px; }
        ::-webkit-scrollbar-track { background: #111; }
        ::-webkit-scrollbar-thumb { background: #333; border-radius: 3px; }
    </style>
</head>
<body>
    <div class="sidebar">
        <div class="sidebar-header">
            <h2>📺 IPTV 直播</h2>
            <input type="text" class="search-box" id="search" placeholder="搜索频道...">
        </div>
        <div class="channel-list" id="channelList"></div>
    </div>
    <div class="main">
        <div class="video-container" id="videoContainer">
            <div class="placeholder" id="placeholder">
                <div class="placeholder-icon">📺</div>
                <div>选择频道开始观看</div>
            </div>
            <video id="video" style="display:none" controls autoplay></video>
            <div class="loading" id="loading" style="display:none">加载中...</div>
        </div>
        <div class="source-switcher" id="sourceSwitcher">
            <h4>换源</h4>
            <div id="sourceList"></div>
        </div>
    </div>

    <script>
        const HLS = 'https://cdn.jsdelivr.net/npm/hls.js@latest';
        let channels = {};
        let currentChannel = null;
        let currentSourceIndex = 0;
        let hls = null;

        // 加载频道列表
        async function loadChannels() {
            try {
                const res = await fetch('/api/channels');
                channels = await res.json();
                renderChannels();
            } catch (err) {
                console.error('加载频道失败:', err);
            }
        }

        // 渲染频道列表
        function renderChannels(filter = '') {
            const list = document.getElementById('channelList');
            list.innerHTML = '';

            const filterLower = filter.toLowerCase();

            for (const [group, chans] of Object.entries(channels)) {
                const filtered = chans.filter(ch =>
                    ch.name.toLowerCase().includes(filterLower)
                );

                if (filtered.length === 0) continue;

                const groupDiv = document.createElement('div');
                groupDiv.className = 'group';

                const groupTitle = document.createElement('div');
                groupTitle.className = 'group-title';
                groupTitle.textContent = group + ' (' + filtered.length + ')';
                groupTitle.onclick = () => {
                    const content = groupDiv.querySelector('.group-content');
                    content.classList.toggle('open');
                };
                groupDiv.appendChild(groupTitle);

                const groupContent = document.createElement('div');
                groupContent.className = 'group-content open';

                filtered.forEach(ch => {
                    const item = document.createElement('div');
                    item.className = 'channel-item';
                    item.onclick = () => playChannel(ch);

                    const logo = document.createElement('img');
                    logo.className = 'channel-logo';
                    logo.src = ch.logo || 'data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><rect fill="%23222" width="40" height="40"/><text x="20" y="25" text-anchor="middle" fill="%23666" font-size="16">📺</text></svg>';
                    logo.onerror = () => logo.src = 'data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><rect fill="%23222" width="40" height="40"/><text x="20" y="25" text-anchor="middle" fill="%23666" font-size="16">📺</text></svg>';

                    const info = document.createElement('div');
                    info.className = 'channel-info';

                    const name = document.createElement('div');
                    name.className = 'channel-name';
                    name.textContent = ch.name;

                    const count = document.createElement('div');
                    count.className = 'channel-count';
                    count.textContent = ch.sources.length + ' 个源';

                    info.appendChild(name);
                    info.appendChild(count);
                    item.appendChild(logo);
                    item.appendChild(info);
                    groupContent.appendChild(item);
                });

                groupDiv.appendChild(groupContent);
                list.appendChild(groupDiv);
            }
        }

        // 播放频道
        async function playChannel(channel) {
            currentChannel = channel;
            currentSourceIndex = 0;

            // 更新选中状态
            document.querySelectorAll('.channel-item').forEach(el => {
                el.classList.remove('active');
            });
            event.currentTarget.classList.add('active');

            playSource(0);
        }

        // 播放指定源
        function playSource(index) {
            if (!currentChannel || !currentChannel.sources[index]) return;

            currentSourceIndex = index;
            const url = currentChannel.sources[index].url;

            const video = document.getElementById('video');
            const placeholder = document.getElementById('placeholder');
            const loading = document.getElementById('loading');
            const switcher = document.getElementById('sourceSwitcher');

            placeholder.style.display = 'none';
            loading.style.display = 'block';
            video.style.display = 'none';
            switcher.classList.remove('show');

            if (hls) {
                hls.destroy();
                hls = null;
            }

            if (url.endsWith('.m3u8')) {
                // HLS
                loadScript(HLS).then(() => {
                    hls = new Hls();
                    hls.loadSource(url);
                    hls.attachMedia(video);

                    hls.on(Hls.Events.MANIFEST_PARSED, () => {
                        loading.style.display = 'none';
                        video.style.display = 'block';
                        video.play().catch(console.error);
                    });

                    hls.on(Hls.Events.ERROR, (event, data) => {
                        if (data.fatal) {
                            switchToNextSource();
                        }
                    });
                });
            } else {
                // 普通 MP4 等
                video.src = url;
                video.onloadedmetadata = () => {
                    loading.style.display = 'none';
                    video.style.display = 'block';
                    video.play().catch(console.error);
                };
                video.onerror = () => {
                    switchToNextSource();
                };
            }

            updateSourceSwitcher();
        }

        // 切换到下一个源
        function switchToNextSource() {
            if (!currentChannel) return;

            const nextIndex = currentSourceIndex + 1;
            if (nextIndex < currentChannel.sources.length) {
                console.log('切换到源', nextIndex + 1);
                playSource(nextIndex);
            } else {
                document.getElementById('loading').textContent = '所有源都不可用';
            }
        }

        // 更新换源面板
        function updateSourceSwitcher() {
            if (!currentChannel || currentChannel.sources.length <= 1) return;

            const switcher = document.getElementById('sourceSwitcher');
            const list = document.getElementById('sourceList');
            list.innerHTML = '';

            currentChannel.sources.forEach((src, i) => {
                const btn = document.createElement('button');
                btn.className = 'source-btn' + (i === currentSourceIndex ? ' active' : '');
                btn.textContent = '源 ' + (i + 1);
                if (src.latency > 0) {
                    btn.textContent += ' (' + (src.latency / 1000000).toFixed(0) + 'ms)';
                }
                btn.onclick = () => playSource(i);
                list.appendChild(btn);
            });

            switcher.classList.add('show');
        }

        // 加载脚本
        function loadScript(src) {
            return new Promise((resolve, reject) => {
                if (document.querySelector('script[src="' + src + '"]')) {
                    resolve();
                    return;
                }
                const script = document.createElement('script');
                script.src = src;
                script.onload = resolve;
                script.onerror = reject;
                document.head.appendChild(script);
            });
        }

        // 搜索
        document.getElementById('search').addEventListener('input', (e) => {
            renderChannels(e.target.value);
        });

        // 初始化
        loadChannels();
    </script>
</body>
</html>`

// 管理端页面 HTML
const adminPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>IPTV 管理后台</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            background: linear-gradient(135deg, #1a1a2e 0%, #16213e 100%);
            min-height: 100vh;
            padding: 20px;
            color: #eee;
        }
        .container {
            max-width: 1000px;
            margin: 0 auto;
        }
        .header {
            margin-bottom: 20px;
        }
        .header h1 {
            font-size: 24px;
            margin-bottom: 5px;
        }
        .header p {
            color: #888;
            font-size: 13px;
        }
        .card {
            background: rgba(255,255,255,0.05);
            border-radius: 12px;
            padding: 20px;
            margin-bottom: 15px;
        }
        .card h3 {
            font-size: 16px;
            margin-bottom: 15px;
            color: #4a9eff;
        }
        .stat-grid {
            display: grid;
            grid-template-columns: repeat(4, 1fr);
            gap: 15px;
        }
        .stat-item {
            background: rgba(0,0,0,0.2);
            padding: 15px;
            border-radius: 8px;
            text-align: center;
        }
        .stat-value {
            font-size: 28px;
            font-weight: 700;
            color: #4a9eff;
        }
        .stat-label {
            font-size: 12px;
            color: #888;
            margin-top: 5px;
        }
        .api-list {
            display: grid;
            grid-template-columns: repeat(2, 1fr);
            gap: 10px;
        }
        .api-item {
            background: rgba(0,0,0,0.2);
            padding: 12px;
            border-radius: 6px;
        }
        .api-item a {
            color: #4a9eff;
            text-decoration: none;
            font-size: 13px;
        }
        .api-item span {
            display: block;
            font-size: 11px;
            color: #888;
            margin-top: 3px;
        }
        .btn {
            padding: 10px 20px;
            border: none;
            border-radius: 6px;
            font-size: 14px;
            cursor: pointer;
            transition: all 0.2s;
        }
        .btn-primary {
            background: #4a9eff;
            color: white;
        }
        .btn-primary:hover {
            background: #3a8eef;
        }
        .status {
            margin-top: 15px;
            padding: 12px;
            border-radius: 6px;
            display: none;
            font-size: 13px;
        }
        .status.show {
            display: block;
        }
        .status.success {
            background: rgba(76, 175, 80, 0.2);
            color: #4caf50;
        }
        .status.error {
            background: rgba(244, 67, 54, 0.2);
            color: #f44336;
        }
        .status.info {
            background: rgba(74, 158, 255, 0.2);
            color: #4a9eff;
        }
        .env-list {
            display: grid;
            grid-template-columns: repeat(2, 1fr);
            gap: 10px;
        }
        .env-item {
            background: rgba(0,0,0,0.2);
            padding: 12px;
            border-radius: 6px;
            font-size: 13px;
        }
        .env-item strong {
            color: #4a9eff;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>📺 IPTV 管理后台</h1>
            <p>自动从 iptv-api 获取数据，测速并优化直播源</p>
        </div>

        <div class="card">
            <h3>📊 数据统计</h3>
            <div class="stat-grid">
                <div class="stat-item">
                    <div class="stat-value" id="channelCount">-</div>
                    <div class="stat-label">频道数量</div>
                </div>
                <div class="stat-item">
                    <div class="stat-value" id="sourceCount">-</div>
                    <div class="stat-label">源总数</div>
                </div>
                <div class="stat-item">
                    <div class="stat-value" id="workingCount">-</div>
                    <div class="stat-label">可用源</div>
                </div>
                <div class="stat-item">
                    <div class="stat-value" id="groupCount">-</div>
                    <div class="stat-label">分组数量</div>
                </div>
            </div>
        </div>

        <div class="card">
            <h3>🔗 API 接口</h3>
            <div class="api-list">
                <div class="api-item">
                    <a href="/api/live" target="_blank">/api/live</a>
                    <span>M3U 直播源（已测速优化）</span>
                </div>
                <div class="api-item">
                    <a href="/api/epg" target="_blank">/api/epg</a>
                    <span>EPG 节目单</span>
                </div>
                <div class="api-item">
                    <a href="/api/channels" target="_blank">/api/channels</a>
                    <span>频道列表 JSON</span>
                </div>
                <div class="api-item">
                    <a href="/" target="_blank">/</a>
                    <span>观看页面</span>
                </div>
            </div>
        </div>

        <div class="card">
            <h3>⚙️ 环境变量配置</h3>
            <div class="env-list">
                <div class="env-item">
                    <strong>FETCH_INTERVAL_HOURS</strong> - 定时获取间隔（小时），默认 6
                </div>
                <div class="env-item">
                    <strong>BEST_SOURCE_COUNT</strong> - 每频道保留的最佳源数量，默认 3
                </div>
            </div>
        </div>

        <div class="card">
            <h3>🔄 数据操作</h3>
            <button class="btn btn-primary" onclick="fetchNow()">立即获取数据</button>
            <div id="fetchStatus" class="status"></div>
        </div>
    </div>

    <script>
        // 加载统计数据
        async function loadStats() {
            try {
                const res = await fetch('/api/channels');
                const data = await res.json();

                let channelCount = 0;
                let sourceCount = 0;
                let workingCount = 0;
                const groups = Object.keys(data);

                for (const chans of Object.values(data)) {
                    channelCount += chans.length;
                    for (const ch of chans) {
                        sourceCount += ch.sources.length;
                        for (const src of ch.sources) {
                            if (src.latency > 0) workingCount++;
                        }
                    }
                }

                document.getElementById('channelCount').textContent = channelCount;
                document.getElementById('sourceCount').textContent = sourceCount;
                document.getElementById('workingCount').textContent = workingCount;
                document.getElementById('groupCount').textContent = groups.length;
            } catch (err) {
                console.error('加载统计失败:', err);
            }
        }

        // 立即获取数据
        async function fetchNow() {
            const status = document.getElementById('fetchStatus');
            status.textContent = '正在获取数据...';
            status.className = 'status show info';

            try {
                // 这里需要一个触发接口，暂时显示提示
                status.textContent = '数据获取会在后台定时执行，请稍后刷新查看';
                status.className = 'status show success';
            } catch (err) {
                status.textContent = '获取失败: ' + err;
                status.className = 'status show error';
            }
        }

        // 初始化
        loadStats();
        setInterval(loadStats, 30000); // 每30秒刷新
    </script>
</body>
</html>`
