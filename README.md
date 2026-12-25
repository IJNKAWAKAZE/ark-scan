# 寻访终端

一个 Telegram 小程序：用手机拍身边的东西，获得《明日方舟》里对应的干员，收集图鉴。

拍一头驴或一把小提琴会遇到阿米娅，拍钟表是莫斯提马，拍猫则从菲林干员里按寻访概率随机出一位。

<p>
  <img src="docs/reveal.png" width="240" alt="获得干员">
  <img src="docs/dex.png" width="240" alt="图鉴">
  <img src="docs/detail.png" width="240" alt="干员详情">
</p>

## 玩法

- **扫描**：对准东西按快门，照片交给视觉模型识别，认出主体是什么。
- **出干员**：一次扫描只出一位。
  - 主体是某些干员的专属触发词（信物、爱好、梗……），就从这些干员里随机出一位。
  - 主体是某个种族对应的动物，就从这个种族里出：先按寻访概率抽星级（6★ 2%、5★ 8%、4★ 50%、3★ 及以下 40%），再在这个星级里随机。
  - 主体在词表里找不到，算没扫到，不扣次数。
- **次数**：每人每天 10 次（可配置），北京时间 0 点刷新，只有获得干员才扣。管理员可以额外赠送次数。
- **图鉴**：按星级、职业、性别筛选，按星级、获得时间、获得次数排序。第一次获得时拍的那张照片会留在干员详情里。
- **档案**：干员档案按获得次数逐段解锁。
- **演出**：获得干员时有登场动画和报到语音，语音可选日语、中文、英语、韩语。

## 它是怎么工作的

```
手机（Telegram 小程序）──照片──▶ Go 后端 ──照片 + 词表──▶ 视觉模型
        ▲                          │                        │
        └────── 干员、剩余次数 ◀────┴──── 主体对应的触发词 ◀──┘
```

- 前端是一个不依赖任何框架的静态页面，放在 Telegram 的网页容器里运行。
- 后端用 Go 写，数据存在 SQLite 里。玩家身份用 Telegram 传来的 `initData` 验证，不需要注册。
- 识别走 OpenAI 兼容的 `chat/completions` 接口，任何能看图的模型都可以，换模型只改配置。模型只能从词表里选词，后端还会再过滤一遍。
- 立绘、头像、语音都是直接引用 [PRTS](https://prts.wiki) 的外链，仓库和服务器上都不存这些素材。

## 目录

| 目录 | 内容 |
|---|---|
| `server/` | Go 后端：识别、抽取、图鉴、玩家数据 |
| `web/` | 小程序页面（HTML + CSS + JS，没有构建步骤） |
| `data/` | 干员数据和触发词 |
| `tools/` | 生成干员数据、检查触发词的 Python 脚本 |
| `deploy/` | Docker 部署用的文件和服务器上的维护脚本 |

`data/` 里有四个文件：

| 文件 | 来源 | 说明 |
|---|---|---|
| `operators.json` | 脚本生成 | 干员的名字、星级、职业、种族、语音等 |
| `profiles.json` | 脚本生成 | 干员档案 |
| `races.yaml` | 手工维护 | 种族 → 触发词，例如 `菲林: [猫]` |
| `triggers.yaml` | 手工维护 | 干员 → 专属触发词，例如 `阿米娅: [驴, 小提琴]` |

## 在本机跑起来

需要 Go 1.26 或更新的版本，以及一个能看图的模型的接口密钥。

```sh
cd server
cp config.example.yaml config.yaml
```

编辑 `config.yaml`：

- `model` 一段填模型的地址、密钥和型号。
- `telegram.dev_user_id` 填任意一个非 0 的数字。这样会跳过 Telegram 的身份验证，所有请求都算作这个玩家，只在本机调试时用。

然后启动：

```sh
go run . serve
```

用浏览器打开 <http://127.0.0.1:8080/> 就能看到页面。手机浏览器只在 HTTPS 下才允许网页开相机，所以在本机上一般只能调页面；想单独验证识别准不准，可以不启动服务，直接拿照片试：

```sh
go run . scan 照片1.jpg 照片2.jpg
```

它会打印认出了哪些词、每个词能出哪些干员、最后抽到了谁。

跑测试：

```sh
go test ./...
```

## 部署

下面是用 Docker 部署的做法，需要一台有域名和 HTTPS 的服务器。

1. 在开发机上编译，得到 `deploy/ark-scan`：

   ```sh
   ./deploy/build.sh
   ```

2. 在服务器上建一个目录（例如 `/opt/ark-scan`），把这些东西放进去：

   ```
   ark-scan            编译好的程序
   Dockerfile
   docker-compose.yml
   config.yaml         从 deploy/config.server.example.yaml 复制后填写
   apply.sh  gift.sh  update.sh
   data/  web/  tools/
   ```

3. 填 `config.yaml`：模型的密钥，以及 `telegram.bot_token`（用来打开小程序的那个机器人的令牌）。线上 `dev_user_id` 必须是 0。

4. 启动：

   ```sh
   docker compose up -d --build
   ```

   服务只监听本机的 18090 端口。

5. 用 Nginx 把一个 HTTPS 路径转发过来，配置见 `deploy/nginx-location.conf`。

6. 在 [@BotFather](https://t.me/BotFather) 里给机器人配置小程序，地址填上一步的 HTTPS 地址。

数据库和玩家的照片都在 `storage/` 目录下，要备份就备份它。

## 维护触发词

触发词决定了“拍什么出谁”，是这个项目里最需要人来维护的部分。两个文件都是一行一条：

```yaml
# triggers.yaml
阿米娅: [驴, 小提琴]
莫斯提马: [钟表, 钥匙, 锁]

# races.yaml
菲林: [猫]
札拉克: [老鼠, 松鼠, 仓鼠]
```

改完之后在服务器上运行：

```sh
./apply.sh
```

它会先检查有没有写错（比如干员名字打错了），没问题才重启服务让改动生效。想看覆盖情况和完整词表：

```sh
python3 tools/check.py -v
```

起触发词时的几条经验：

- **要是能拍到的实物。** 食物、日用品、动物、乐器、工具都行；屏幕上显示的、画出来的、做成玩具的也算。
- **专属词不要用种族词。** 如果给某个干员写了“猫”，以后拍猫就只出这一位，整个菲林种族都出不来了。
- **不要用太泛的承载物。** “桌子”“草”“地板”这类词会把放在上面的主体截走。
- **多个干员可以共用一个词。** 扫到时从这些干员里随机出一位。

## 跟着游戏更新

`deploy/update.sh` 会从 [ArknightsGameData](https://github.com/Kengxxiao/ArknightsGameData) 下载最新的游戏数据，重新生成 `operators.json` 和 `profiles.json`，有变化才替换并重启。新出的干员会自动以 `名字: []` 的形式追加到 `triggers.yaml` 末尾，等人来补触发词。

配一个定时任务让它每天跑一次：

```
0 5 * * * root /opt/ark-scan/update.sh >> /opt/ark-scan/update.log 2>&1
```

也可以手动生成：

```sh
python3 tools/gen_operators.py <游戏数据目录> data
```

游戏数据目录里要有 `character_table.json`、`handbook_info_table.json`、`charword_table.json`、`char_patch_table.json` 四个文件。

## 赠送次数

在服务器上运行，不用停服务，立刻生效：

```sh
./gift.sh list            # 列出玩家和各自的 ID
./gift.sh all 10          # 给所有玩过的人每人送 10 次
./gift.sh 123456789 5     # 给一个玩家送 5 次
./gift.sh 123456789 -5    # 写负数是扣回去，最少扣到 0
```

赠送的次数不过期，每天的次数用完后才会扣。

## 配置项

完整的说明在 `server/config.example.yaml` 里，常改的有这几个：

| 配置 | 默认 | 说明 |
|---|---|---|
| `daily_scans` | 10 | 每人每天能获得几次干员 |
| `star_rates` | 2 / 8 / 50 / 40 | 按种族出干员时各星级的概率 |
| `profile_unlock` | `[1, 1, 1, 1, 2, 3, 4, 5, 5]` | 档案第 n 段要获得几次才解锁 |
| `model.json_schema` | true | 模型不支持结构化输出时改成 false |

## 说明

代码以 [MIT 许可证](LICENSE) 开源。

这是一个爱好者做的非官方项目，与鹰角网络没有关联。《明日方舟》的角色、美术、语音和文本的版权归鹰角网络所有。干员数据来自 [ArknightsGameData](https://github.com/Kengxxiao/ArknightsGameData)，图片和语音引用自 [PRTS](https://prts.wiki)。
