# _WeBan_ 安全微课 安全微伴 大学安全教育

## 介绍

如果本项目帮到了你，可以在右上角点亮 Star，谢谢你！

实现了课程学习和根据题库自动考试，支持多用户多线程运行，自动验证码识别等。

运行前后会自动合并题库，如果一次没满分可以再考一次。可将 `answer/answer.json` 文件提交 PR 一起完善题库。

## 功能特性

- **课程学习**：自动遍历项目 → 分类 → 课程，模拟翻页、答题、等待学习时长后完课；按项目交替完成课程与考试
- **自动考试**：基于题库自动答题，支持单选/多选，未匹配题目可随机作答或手动输入
- **验证码识别**：登录验证码使用内置模型，课程点选验证码使用 Go 图像匹配，识别失败会记录并跳过当前课程
- **多账号并发**：支持配置多个账号，可多线程同时执行
- **题库同步**：考试前后自动从服务器同步题库，支持多用户共享
- **断点续考**：追求满分模式下，一次未满分可再次考试
- **进度监控**：完课后自动检查进度是否更新，未更新则警告提示
- **调试模式**：开启 `debug` 可查看完整请求/响应日志
- **无交互运行**：Docker / cron / 后台环境自动无交互，数据目录持久化

## 使用

> **零基础三步上手**：① 下载二进制文件 → ② 双击/命令行运行 → ③ 输入学校、学号、密码。

### ⭐ 快速开始（推荐：下载即用）

**第 1 步：下载你的系统对应的文件**

点这里打开最新版下载页 → [**Releases**](https://github.com/hangone/WeBan/releases/latest)，按自己的电脑系统下载（不确定系统就按下面的表选）：

| 你的电脑                             | 点击下载（GitHub）                                                                                       | 下载太慢用镜像                                                                                                                               |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Windows（绝大多数电脑）              | [WeBan-windows-x64.exe](https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) |
| Mac 苹果电脑（Intel 芯片）           | [WeBan-macos-x64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64)             | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64)             |
| Mac 苹果电脑（M1/M2/M3/M4 芯片）     | [WeBan-macos-arm64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64)         | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64)         |
| Linux（Ubuntu/Debian/CentOS，64 位） | [WeBan-linux-x64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64)             | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64)             |
| Linux（树莓派/ARM 服务器）           | [WeBan-linux-arm64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64)         | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64)         |

> **Mac 怎么判断芯片**：屏幕左上角 → 关于本机，看"芯片"一栏写的是 Apple M 系列（arm64）还是 Intel（x64）。Windows 不确定就选 x64（2010 年后几乎都是）。

**第 2 步：运行**

- **Windows**：双击 `WeBan-windows-x64.exe`（第一次运行如被 SmartScreen 拦截，点"更多信息" → "仍要运行"；杀毒软件误报请添加信任）
- **Mac**：在文件目录打开终端运行：
  ```bash
  chmod +x WeBan-macos-*
  xattr -cr WeBan-macos-*
  ./WeBan-macos-arm64   # Intel 芯片换成 WeBan-macos-x64
  # 然后可能会卡一会，是苹果在验证签名，等就行
  ```
- **Linux**：
  ```bash
  chmod +x WeBan-linux-*
  ./WeBan-linux-x64     # ARM 服务器换成 WeBan-linux-arm64
  ```

**第 3 步：填账号，开始**

第一次运行（或还没有配置文件时），程序会**直接让你输入学校、用户名、密码**（不用编辑任何文件）：

```
请输入账号信息：
  学校全称（如：XX大学）: XX大学
  用户名（学号/考生号之类的）: <你的账号>
  密码（默认同用户名）: <你的密码>
```

输入后程序会**自动验证账号**：登录成功就会把账号自动保存到配置文件 `config.toml`，然后开始学习和考试；**如果学校全称或用户名密码错了，会提示你重新输入，不会写坏配置文件**。之后每次运行都会接着上次的进度继续。

> 配置文件 `config.toml` 在程序旁边（Windows 是 exe 所在文件夹，Mac/Linux 是运行命令的目录），下次运行前也可以手动改它。用 `--data-dir` 可以指定固定位置（见下方参数表）。

**不想交互输入？一条命令直接跑**（学校/学号/密码写在命令里，无需配置文件）：

```bash
# Windows (PowerShell)
$env:WB_TENANT_NAME="你的学校全称"; $env:WB_USERNAME="你的学号"; $env:WB_PASSWORD="你的密码"; .\WeBan-windows-x64.exe

# mac / Linux
WB_TENANT_NAME="你的学校全称" WB_USERNAME=你的学号 WB_PASSWORD=你的密码 ./WeBan-macos-arm64
```

> 全部参数对照表见下方"参数总览"；账号想保密的、或一个文件管理多个账号的，用配置文件方式。

### 参数总览

**每个配置项都有命令行参数和环境变量两种方式，三类名称一一对应**：配置文件键名（`snake_case`）= 命令行参数（`--kebab-case`）= 环境变量（`WB_SNAKE_CASE`），例如 `study_time` ↔ `--study-time` ↔ `WB_STUDY_TIME`。优先级均为 **命令行 > 环境变量 > 配置文件**：

| 配置文件键               | 参数                         | 环境变量                    | 说明                                                                               |
| ------------------------ | ---------------------------- | --------------------------- | ---------------------------------------------------------------------------------- |
| —                        | `--config PATH`              | `WB_CONFIG`                 | 配置文件路径（默认: 程序目录/config.toml）                                         |
| —                        | `--data-dir PATH`            | `WB_DATA_DIR`               | 数据目录（config/logs/answer 都在此，适合挂载）                                    |
| —                        | `--non-interactive`          | —                           | 无交互模式（环境变量用 `ENVIRONMENT=docker`/`container` 或 stdin 非 TTY 自动判定） |
| `study_mode`             | `--study-mode`               | `WB_STUDY_MODE`             | 学习模式（`false`/`true`/`force`）                                                 |
| `exam_mode`              | `--exam-mode`                | `WB_EXAM_MODE`              | 考试模式（`false`/`true`/`perfect`/`force`）                                       |
| `random_answer`          | `--random-answer`            | `WB_RANDOM_ANSWER`          | 题库外题目是否随机作答（`true`/`false`）                                           |
| `study_time`             | `--study-time SEC`           | `WB_STUDY_TIME`             | 每门课学习时长 `"基础,随机上限"`（秒），如 `"20,5"`                                |
| `video_speed`            | `--video-speed N`            | `WB_VIDEO_SPEED`            | 视频课程倍速：`0`=不按视频时长等待、`1`=原速、`2`=半速（默认）                       |
| `exam_question_time`     | `--exam-question-time SEC`   | `WB_EXAM_QUESTION_TIME`     | 每道考试题答题等待时长 `"基础,随机上限"`（秒）                                     |
| `exam_submit_match_rate` | `--exam-submit-match-rate N` | `WB_EXAM_SUBMIT_MATCH_RATE` | 允许交卷的最低题库匹配率（百分比）                                                 |
| `browser_path`           | `--browser-path PATH`        | `WB_BROWSER_PATH`           | 浏览器可执行文件路径                                                               |
| `cdp_host`               | `--cdp-host HOST`            | `WB_CDP_HOST`               | CDP 浏览器地址                                                                     |
| `cdp_port`               | `--cdp-port PORT`            | `WB_CDP_PORT`               | CDP 浏览器端口                                                                     |
| `captcha_url`            | `--captcha-url URL`          | `WB_CAPTCHA_URL`            | 验证码服务地址，默认 `http://127.0.0.1:8765`；本地地址自动启动或复用服务           |
| `captcha_token`          | `--captcha-token TOKEN`      | `WB_CAPTCHA_TOKEN`          | 验证码服务令牌，与账号登录 `token` 分开配置                                         |
| `jupiter_fallback`       | `--jupiter-fallback`         | `WB_JUPITER_FALLBACK`       | 对未加载 apicenext.js 的课程是否补发 jupiter 翻页轨迹                              |
| `max_workers`            | `--max-workers N`            | `WB_MAX_WORKERS`            | 多账号最大并发数                                                                   |
| `debug`                  | `--debug`                    | `WB_DEBUG`                  | 启用调试日志                                                                       |
| `tenant_name`            | `--tenant-name NAME`         | `WB_TENANT_NAME`            | 单账号学校全称（免配置文件）                                                       |
| `username`               | `--username USER`            | `WB_USERNAME`               | 单账号用户名                                                                       |
| `password`               | `--password PASS`            | `WB_PASSWORD`               | 单账号密码（默认同用户名）                                                         |
| `user_id`                | `--user-id ID`               | `WB_USER_ID`                | 单账号用户 ID（Token 登录）                                                        |
| `token`                  | `--token TOKEN`              | `WB_TOKEN`                  | 单账号登录 Token（配合 `--tenant-name --user-id`）                                 |
| `[ai].enable`            | `--ai-enable`                | `WB_AI_ENABLE`              | 是否启用 AI 搜题（`true`/`false`）                                                 |
| `[ai].base_url`          | `--ai-base-url URL`          | `WB_AI_BASE_URL`            | AI 服务 API 基础路径                                                               |
| `[ai].api_key`           | `--ai-api-key KEY`           | `WB_AI_API_KEY`             | AI 服务 API Key                                                                    |
| `[ai].model`             | `--ai-model NAME`            | `WB_AI_MODEL`               | AI 模型名称                                                                        |
| `[ai].timeout`           | `--ai-timeout SEC`           | `WB_AI_TIMEOUT`             | AI 请求超时秒数                                                                    |
| `[ai].max_retries`       | `--ai-max-retries N`         | `WB_AI_MAX_RETRIES`         | AI 请求失败最大重试次数                                                            |

无交互自动判定：`ENVIRONMENT=docker`（或 container）、stdin 非 TTY（cron/后台/管道）、或显式 `--non-interactive`。

**完全不写 config.toml 也能运行**（单账号 + 全部设置走 CLI/env）：

```bash
# 环境变量
WB_TENANT_NAME="你的学校全称" WB_USERNAME=你的学号 WB_PASSWORD=你的密码 \
WB_STUDY_TIME="20,5" WB_VIDEO_SPEED=0 ./WeBan-macos-arm64
# 或等价的命令行参数
./WeBan-macos-arm64 --tenant-name "你的学校全称" --username 你的学号 \
  --study-time "20,5" --video-speed 0
```

### 源码运行

不需要代码基础的用户跳过本节，直接下载二进制即可。开发者或想改代码时用：

1. 安装 [Go](https://go.dev/dl/) 1.24 或更新版本，以及 Git。

2. 克隆仓库并进入目录

```bash
git clone --depth 1 https://github.com/hangone/WeBan
cd WeBan
```

3. 安装依赖

```bash
go mod download
```

4. 运行

```bash
go run .
```

`go run . --help` 可查看全部参数，`go run . server` 启动辅助服务。程序内置配置模板、题库和登录验证码模型；外置配置、题库优先使用。

### Docker

多架构 amd64/arm64。默认 `latest` 是 `all`：同一个容器里运行客户端和本地辅助服务，客户端默认访问 `http://127.0.0.1:8765`。

| 镜像 | Tag | 说明 |
| --- | --- | --- |
| 客户端 | `client` / `<版本号>-client` | 只有客户端，不带浏览器。用 `WB_CAPTCHA_URL` 或 `--captcha-url` 指向验证码服务 |
| 验证码服务 | `server` / `<版本号>-server` | 构建时下载的 Obscura 最新发行版 + `WeBan server`。默认监听 `0.0.0.0:8765`，对外必须带 `WB_TOKEN` 或 `--token` |
| 两者 | `latest` / `all` / `<版本号>` | 客户端在进程内启动本地辅助服务，并复用容器里的 Obscura 浏览器 |

容器默认无交互运行（`ENVIRONMENT=docker` 自动判定），数据全部持久化在 `/app/data`：

```bash
mkdir -p data
docker run --rm \
  -v "$PWD/data":/app/data \
  hangyi/weban:latest
```

- 首次运行会在 `./data/` 生成 `config.toml` 模板，填写账号后重新运行即可
- 日志在 `./data/logs/<账号>/`，题库在 `./data/answer/`，全部挂载持久化
- 无交互：不弹编辑器、确认用默认值、验证码自动识别失败跳过当前课程、末尾不等待回车
- `docker run -it` 仍为无交互；要输入账号或考试答案，还需用 `-e ENVIRONMENT=local` 覆盖容器标记

所有配置项均可覆盖（命令行参数 > 环境变量 > 配置文件，名称一一对应，见上方参数表）。示例：

```bash
# 环境变量（单账号免配置文件）
docker run --rm -v "$PWD/data":/app/data \
  -e WB_TENANT_NAME="你的学校全称" -e WB_USERNAME=你的学号 -e WB_PASSWORD=你的密码 \
  -e WB_STUDY_TIME="20,5" -e WB_VIDEO_SPEED=0 \
  hangyi/weban:latest

# 命令行参数直接传给客户端
docker run --rm -v "$PWD/data":/app/data \
  hangyi/weban:latest --tenant-name "你的学校全称" --username 你的学号 \
  --study-time "20,5" --video-speed 0
```

`server` 和 `all` 在容器里启动 Obscura，CDP 只监听 `127.0.0.1:9222`。客户端镜像没有浏览器。容器里的 DNS 会把站点解析到私网地址，镜像设置了 `OBSCURA_ALLOW_PRIVATE_NETWORK=1`，否则 Obscura 拒绝打开页面。

单独跑客户端时，验证码服务要另外准备。地址用 `WB_CAPTCHA_URL`：

```bash
docker run --rm -v "$PWD/data":/app/data \
  -e WB_CAPTCHA_URL=http://host.docker.internal:8765 \
  -e WB_CAPTCHA_TOKEN=你的令牌 \
  hangyi/weban:client
```

验证码服务监听容器的 `0.0.0.0:8765`，发布端口时要带令牌：

```bash
docker run --rm -p 8765:8765 \
  -e WB_TOKEN=你的令牌 \
  hangyi/weban:server
```

### 浏览器检测

客户端默认自动启动本地辅助服务，或复用已通过身份与令牌校验的本地服务。设置 `captcha_url`（或 `--captcha-url` / `WB_CAPTCHA_URL`）可改用远程服务；浏览器在服务端运行。

本地服务按以下优先级选择浏览器：

1. **指定 CDP**：`cdp_host` + `cdp_port`（或 CLI/env）连接已启动的浏览器
2. **本机 CDP**：复用 `127.0.0.1:9222` 上的浏览器；Docker 的 `server` / `all` 在这里运行 Obscura
3. **指定程序**：`browser_path`（或 `--browser-path` / `WB_BROWSER_PATH`）
4. **自动检测**：先查找 Playwright 缓存中的 Chromium，再查找系统安装的 Chrome / Chromium / Edge

验证码服务使用无头浏览器，识别失败返回错误，由客户端记录并跳过当前课程。

## 油猴脚本（浏览器版）

[`weban.user.js`](weban.user.js) 在浏览器里完成整套流程：自动学完未完成课程、自动处理交互题、自动答题、自动交卷。

**安装**：Tampermonkey → 新建脚本 → 粘贴 `weban.user.js` → 先在官网登录 → 打开 <https://weiban.mycourse.cn/> → 面板点「开始」。

### 解决的实际问题

| 痛点 | 做法 |
| --- | --- |
| 动画太慢 | CSS `animation`/`transition` 压到 0.05s，长 `setTimeout` 按比例压缩 |
| 点击有声音 | **默认静音**：覆盖 audio/video 并拦截 `HTMLMediaElement.play()`，动态插入的媒体也处理 |
| 手动点翻页 | 自动翻到底，再触达完课按钮 |
| 交互题要手点 | 逐选项「点一个 → 提交 → 等复位 → 下一个」，走完页面才放行 |
| 考试手答 | 从辅助服务查题库，按答案文本匹配选项 |

### 控制面板

- **学习**：翻页间隔、动画加速开关、静音开关
- **考试**：答题间隔、题库外随机作答
- **辅助服务**：题库/验证码服务地址与 Token
- **日志**：实时滚动、可清空、可复制；顶部进度条显示当前第几门课

### 实测记录（真实课程 A11078，16 页）

- 15 页全流程 **19.8 秒**走完，`pageNums=9`，满足完课条件
- 3 个 `audio` 元素全部 `muted`，动画 `0.05s` 生效
- 交互题 5 个选项逐个点击 + 提交，全部变 `-1.png`，成功放出下一页

### 原理

主站是 Vue + Vuex 应用，接口都封装在 store actions 里。脚本用 `#app.__vue__` 拿根实例后直接 `dispatch` 官方 action，签名、加密、token 全交给页面。课程页则由脚本真实点击按钮驱动，完课请求由页面自己的 `finishWxCourse()` 发出。源码见 `src/online-*/ `（sourcemap 还原）。

### 课程结构适配（52 门实测）

平台课程页面差异极大，实测 52 门课至少 8 种完课方式。脚本不做逐课适配，而是用**通用状态机**：

| 类型 | 数量 | 处理方式 |
| --- | --- | --- |
| 标准翻页 + `btn-next-end` | 7 门 | 翻到底点完课按钮 |
| 翻页 + `btn-at` 选择题 | 4 门 | 从 `item.js` 的 `slFn()` 读答案勾选 |
| `apicenext` 轨迹上报 | 2 门 | 页面自己上报，脚本只管翻页 |
| 纯视频课 | 7 门 | 等播放结束，页面自动完课 |
| 混合型 | 32 门 | 按页面实际出现的元素逐项处理 |

通用机制覆盖率：`finishWxCourse` **49/52**（其余 3 门是视频课，由播放器回调触发）。

**前进按钮**共识别 12 种：`btn-start`、`btn-ce`、`btn-at`、`btn-next`、`page-next-btn`、`answer-btn-next`、`btn-ti`、`page-success-button2`、`pN_next` 等，另有兜底匹配。

### 已知限制

- **视频课不做倍速破解**：官方播放器 `playbackRates` 上限 2 倍，需在播放器菜单手动选；脚本只等它播完
- 页面报错会 `alert`（如重复完课提示"发送完成失败"），脚本已拦截并转为日志，不会卡死
- 已完成课程重复学习时，服务端会拒绝完课，脚本会提示但不算成功

## 辅助服务

Go 辅助服务提供**题库查询**和**验证码识别**，脚本不配也能跑，题库外的题随机、验证码要手点。

```bash
go run . server                                    # 127.0.0.1:8765，无鉴权
WB_TOKEN=随机串 go run . server                      # 开鉴权
go run . server --host 0.0.0.0 --token 随机串           # 对外，必须带 token
```

| 接口 | 作用 |
| --- | --- |
| `POST /answer/query` | 传 `{title, options}`，返回 `{hit, indexes, answers, matchedBy}` |
| `POST /answer/match` | 一次传多题，返回每题结果 |
| `POST /captcha/point` | 点选验证码 → 3 个坐标 |
| `POST /captcha/text` | 登录验证码 → 4 位字符 |
| `GET /answer/stats` / `GET /health` | 题库统计 / 健康检查 |

题库优先使用数据目录中的 `answer.json`、`answer/answer.json`，再使用程序目录的 `answer/answer.json`，都没有时使用内置题库。题目文本会做规范化（去空格标点、全角转半角、小写），所以「带空格或标点不同」的同一道题也能命中。

在脚本面板「辅助服务地址」里填 `http://127.0.0.1:8765` 即可。

安全约束：默认只监听回环地址；对外必须带 token；图片地址限制 https + 域名白名单 + DNS 内网校验（防 SSRF）；请求体与图片都有大小上限；按 IP 限流。

## 演示
![study](images/study.png)
![exam](images/exam.png)
![old](images/old.png)

## 常见问题

- ### 浏览器检测失败 / 启动失败

关闭代理软件的系统代理再试，或把 `127.0.0.1`、`localhost` 加入代理软件的 bypass 列表。

Chrome 自动更新后首次启动需要额外加载与签名校验，健康检查默认等 30 秒；机器更慢时用 `WB_BROWSER_START_TIMEOUT`（秒）放宽。

- ### 部分无法直接登录的学校/Token 登录方法

有些从迎新系统跳转的可以试试账号密码都是学号，也可以尝试使用 Token 登录，在电脑浏览器登录后按 F12 或者 Ctrl+Shift+I 打开开发者工具，找到本地存储，复制 user 的内容到 config.json 配置文件

![chrome](images/chrome.png)
![firefox](images/firefox.png)

- ### 学习

1. 学习时长太低不会计入进度
2. 课程点选验证码由辅助服务自动识别（无头浏览器 + Go 图像匹配），失败会跳过当前课程并告警
3. 账号锁定后，请等待1小时再按原方式登录
4. 有新手引导时，先在官网完成
5. 单课完课失败会跳过本门并继续后续课程，不自动重发完课请求。未完成课程下次运行会重新学习。账号锁定或登录失效仍停止当前账号，是否完成以平台进度为准。

- ### 考试

据观察，考试未提交是不会消耗考试次数的

## 鸣谢

- [Coaixy/weiban-tool](https://github.com/Coaixy/weiban-tool) 提供题库和一些代码思路
- [pooneyy/WeibanQuestionsBank](https://github.com/pooneyy/WeibanQuestionsBank) 提供题库

## 其他

1. 本项目仅供学习交流使用，请勿用于商业用途。
2. 欢迎 Star 喵，欢迎 PR 喵。
3. 截图时注意打码个人信息。
4. **如果看不懂上面说的也可以直接扫码备注微信号(不要wxid_开头的，搜不到)，乐意效劳。**

   |             微信             |
   | :--------------------------: |
   | ![wechat](images/wechat.png) |
