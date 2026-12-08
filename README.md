# WeBan 安全微伴

安全微伴自动学习和考试工具，支持多账号并发。

## 功能

- 自动翻页、处理课程选择题，按设定时长完成学习。
- 根据题库答题，支持单选和多选。题库外题目可随机作答或手动输入。
- 自动识别登录和课程验证码。
- 考试前后同步题库，满分模式可继续考试。
- 完课后检查平台进度。
- 支持Docker、定时任务和后台运行。
- 开启`debug`可查看请求和响应日志。

## 使用

### 下载运行

从[发行页](https://github.com/hangone/WeBan/releases/latest)下载对应系统的程序：

| 系统 | 下载 | 镜像 |
| --- | --- | --- |
| Windows x64 | [WeBan-windows-x64.exe](https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-windows-x64.exe) |
| macOS，Intel芯片 | [WeBan-macos-x64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-x64) |
| macOS，Apple M系列芯片 | [WeBan-macos-arm64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-macos-arm64) |
| Linux x64 | [WeBan-linux-x64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-x64) |
| Linux ARM64 | [WeBan-linux-arm64](https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64) | [镜像](https://gh-proxy.com/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64) [备用](https://ghfast.top/https://github.com/hangone/WeBan/releases/latest/download/WeBan-linux-arm64) |

Mac可在“关于本机”中查看芯片型号。Apple M系列选arm64，Intel选x64。

#### 运行

- Windows：双击`WeBan-windows-x64.exe`。
- macOS：在下载目录打开终端运行：
  ```bash
  chmod +x WeBan-macos-*
  xattr -cr WeBan-macos-*
  ./WeBan-macos-arm64   # Intel 芯片换成 WeBan-macos-x64
  ```
- Linux：
  ```bash
  chmod +x WeBan-linux-*
  ./WeBan-linux-x64     # ARM 服务器换成 WeBan-linux-arm64
  ```

#### 填写账号

首次运行时，按提示输入学校、账号和密码：

```
请输入账号信息：
  学校全称（如：XX大学）: XX大学
  用户名（学号/考生号之类的）: <你的账号>
  密码（默认同用户名）: <你的密码>
```

登录成功后，账号会保存到`config.toml`，随后开始学习和考试。登录失败时会提示重新输入。下次运行会读取配置并继续学习。

Windows的配置保存在程序目录，macOS和Linux保存在运行命令的目录。可用`--config`指定配置文件，或用`--data-dir`指定数据目录。

单账号也可以通过环境变量传入：

```bash
# Windows (PowerShell)
$env:WB_TENANT_NAME="你的学校全称"; $env:WB_USERNAME="你的学号"; $env:WB_PASSWORD="你的密码"; .\WeBan-windows-x64.exe

# mac / Linux
WB_TENANT_NAME="你的学校全称" WB_USERNAME=你的学号 WB_PASSWORD=你的密码 ./WeBan-macos-arm64
```

### 参数总览

配置优先级为：命令行 > 环境变量 > 配置文件。比如`study_time`对应`--study-time`和`WB_STUDY_TIME`。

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

检测到`ENVIRONMENT=docker`、`ENVIRONMENT=container`或标准输入非终端时，自动使用无交互模式。也可加`--non-interactive`指定。

命令行示例：

```bash
./WeBan-macos-arm64 --tenant-name "你的学校全称" --username 你的学号 \
  --study-time "20,5" --video-speed 0
```

### 源码运行

需要Go1.24或更新版本，以及Git。

```bash
git clone --depth 1 https://github.com/hangone/WeBan
cd WeBan
go mod download
go run .
```

`go run . --help`查看参数，`go run . server`启动辅助服务。配置模板、题库和登录验证码模型随程序打包，优先读取外置配置和题库。

### Docker

支持amd64和arm64。`latest`和`all`同时运行客户端和验证码服务，服务地址为`http://127.0.0.1:8765`。

| 镜像 | Tag | 说明 |
| --- | --- | --- |
| 客户端 | `client` / `<版本号>-client` | 只运行客户端，通过`WB_CAPTCHA_URL`连接验证码服务 |
| 服务端 | `server` / `<版本号>-server` | 提供题库查询和验证码识别，内置Obscura浏览器。对外提供服务时必须设置令牌 |
| 一体版 | `latest` / `all` / `<版本号>` | 同时运行客户端和验证码服务，内置Obscura浏览器 |

把`/app/data`挂载到本地，保存配置、日志和题库：

```bash
mkdir -p data
docker run --rm \
  -v "$PWD/data":/app/data \
  hangyi/weban:latest
```

- 首次运行会在`./data/`生成`config.toml`，填写账号后重新启动。
- 日志在`./data/logs/<账号>/`，题库在`./data/answer/`。
- 默认无交互运行。需要手动输入时，加`-it -e ENVIRONMENT=local`。

也可以用环境变量或命令行传入配置：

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

使用`client`镜像时，指定验证码服务地址和令牌：

```bash
docker run --rm -v "$PWD/data":/app/data \
  -e WB_CAPTCHA_URL=http://host.docker.internal:8765 \
  -e WB_CAPTCHA_TOKEN=你的令牌 \
  hangyi/weban:client
```

单独启动服务端：

```bash
docker run --rm -p 8765:8765 \
  -e WB_TOKEN=你的令牌 \
  hangyi/weban:server
```

### 浏览器检测

客户端默认启动本地验证码服务，也可连接已有服务。用`captcha_url`、`--captcha-url`或`WB_CAPTCHA_URL`指定远程服务地址。

浏览器在验证码服务所在的机器上运行，按以下顺序选择：

1. `cdp_host`和`cdp_port`指定的浏览器。
2. 本机`127.0.0.1:9222`上的浏览器。
3. `browser_path`指定的浏览器程序。
4. Playwright缓存中的Chromium，或本机安装的Chrome、Chromium、Edge。

Docker的`server`和`all`使用内置Obscura，CDP监听`127.0.0.1:9222`。验证码识别失败时，客户端会记录错误并跳过当前课程。

## 浏览器脚本

[`weban.user.js`](weban.user.js)可在浏览器中学习课程、处理交互题和参加考试。

安装Tampermonkey，新建脚本并粘贴`weban.user.js`。登录官网后打开<https://weiban.mycourse.cn/>，在面板中点击“开始”。

### 脚本功能

- 缩短动画时间和页面等待时间。
- 默认静音，处理页面中已有和后续加载的音视频。
- 自动翻页、点击完课按钮。
- 交互题逐项尝试，完成后继续翻页。
- 从辅助服务查询题库，按答案匹配选项。

### 控制面板

- 学习设置：翻页间隔、动画加速、静音。
- 考试设置：答题间隔、题库外随机作答。
- 辅助服务设置：题库和验证码服务地址、令牌。
- 日志支持清空和复制，顶部显示课程进度。

### 已知限制

- 视频课最高2倍速，需要在播放器中手动设置。
- 页面报错会写入日志。
- 重复学习已完成课程可能被平台拒绝，完成状态以平台返回为准。

## 辅助服务

辅助服务提供题库查询和验证码识别。

```bash
go run . server                                    # 127.0.0.1:8765，无鉴权
WB_TOKEN=随机串 go run . server                      # 开鉴权
go run . server --host 0.0.0.0 --token 随机串           # 对外，必须带 token
```

| 接口 | 作用 |
| --- | --- |
| `POST /answer/query` | 传 `{title, options}`，返回 `{hit, indexes, answers, matchedBy}` |
| `POST /answer/match` | 一次传多题，返回每题结果 |
| `POST /captcha/point` | 点选验证码，返回3个坐标 |
| `POST /captcha/text` | 登录验证码，返回4位字符 |
| `GET /answer/stats` / `GET /health` | 题库统计和健康检查 |

题库依次读取数据目录的`answer.json`、`answer/answer.json`、程序目录的`answer/answer.json`，最后使用内置题库。匹配前会去掉空格和标点、转换全角字符和大小写。

在脚本面板的“辅助服务地址”中填写`http://127.0.0.1:8765`。启用令牌后，在面板中填写同一令牌。

服务默认监听本机，对外提供服务时必须设置令牌。图片请求只接受HTTPS白名单域名，并检查DNS解析结果。请求和图片有大小限制，按IP限流。

## 演示
![study](images/study.png)
![exam](images/exam.png)
![old](images/old.png)

## 常见问题

### 浏览器启动失败

将`127.0.0.1`和`localhost`加入代理软件的绕过列表，或关闭系统代理后重试。

浏览器启动默认等待30秒。需要更长时间时，用`WB_BROWSER_START_TIMEOUT`设置秒数。

### Token登录

部分学校可尝试用学号同时作为账号和密码。需要Token登录时，在浏览器开发者工具的本地存储中找到`user`，将学校、用户ID和Token填入`config.toml`。也可用`--tenant-name`、`--user-id`和`--token`传入。

![chrome](images/chrome.png)
![firefox](images/firefox.png)

### 学习

- 学习时长过短可能导致平台不计进度。
- 课程验证码识别失败时，跳过当前课程并记录错误。
- 账号锁定后，等待1小时再登录。
- 新手引导需要先在官网完成。
- 单门课程提交失败后继续后续课程，下次运行时重新学习。账号锁定或登录失效时停止当前账号。

### 考试

此前使用时，考试次数在交卷后扣除。

## 鸣谢

- [Coaixy/weiban-tool](https://github.com/Coaixy/weiban-tool) 提供题库和一些代码思路
- [pooneyy/WeibanQuestionsBank](https://github.com/pooneyy/WeibanQuestionsBank) 提供题库

## 其他

- 仅供学习交流，请勿用于商业用途。
- 欢迎提交PR补充题库或修复问题。
- 截图前请遮挡账号等个人信息。
- 需要联系时，扫码并备注可搜索的微信号。

<img src="images/wechat.png" alt="微信支付" width="240">
