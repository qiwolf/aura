# Aura

[![Build and release](https://github.com/qiwolf/aura/actions/workflows/release.yml/badge.svg)](https://github.com/qiwolf/aura/actions/workflows/release.yml) · [下载发行版](https://github.com/qiwolf/aura/releases) · [开发计划](ROADMAP.md)

Aura 是自托管的 Web 应用导航页。一个 Go 程序包含界面、图标和可选的 Chromium 扩展，不依赖数据库或 Node.js。首次启动为空目录。

- 按分组与常用入口浏览，按 `/` 搜索，回车打开。右击卡片编辑，右上角管理应用、网段和备份。
- 每个入口可设内外网地址。自动模式按直接连接的来源 IP 匹配 CIDR。内网优先内网地址，缺失时用外网地址。外网优先使用外网地址。默认不代理。手动选择只改变目标地址，不能用作访问控制。
- 内置单管理员登录、浏览器本地加密账号绑定，支持直接打开、辅助填写和自动提交。

「管理应用」支持按名称、分组、用途、内外网地址模糊检索。可用空格组合关键词，支持全半角、大小写、跳字与忽略标点。例如输入 `pv1` 可以匹配 `PVE01`，输入 `MusicTag` 可找到 `Music·Tag`。按 Esc 清空，回车编辑首项。

首页和「管理应用」中的图标右上角会显示地址配置。🟢 绿点表示已填写外网地址，🔵 蓝点表示只有内网地址。编辑应用并保存后，圆点立即更新。切换网络模式不会改变颜色，圆点也不表示服务是否在线。

## 产品截图

![Aura 桌面首页，按常用和分组浏览应用](docs/screenshots/desktop.jpg)

<p align="center">
  <img src="docs/screenshots/library.jpg" width="65%" alt="应用图标库，按软件名、别名或分类查找图标">
  <img src="docs/screenshots/mobile.jpg" width="30%" alt="手机首页，同一组应用自动调整为四列">
</p>

截图使用示例应用。首次启动后可在「管理应用」中添加自己的入口。

## 二进制运行

从 Release 下载适合系统的文件及 SHA256SUMS。Linux、macOS 提供 amd64 和 arm64，Windows 提供 amd64。以 Linux x86-64 为例，在下载目录执行

```sh
grep '  aura-linux-amd64$' SHA256SUMS | sha256sum -c -
chmod +x aura-linux-amd64
./aura-linux-amd64 -data ./data
```

打开 [本机入口](http://127.0.0.1:18767/)。默认仅监听回环地址，首次访问按提示创建管理员账号及密码。服务提供 HTTP，请限定在本机或隔离的可信网络，切勿直接暴露到互联网。如需通过反向代理访问，请先阅读下方的部署限制。

| 参数 | 用途 |
| --- | --- |
| `-listen` | 监听 IPv4 地址，默认 127.0.0.1 |
| `-port` | 服务端口，默认 18767 |
| `-host` | 浏览器实际使用的主机名或 IPv4 加端口。监听 0.0.0.0 时必须提供，Host 和写操作 Origin 需匹配 |
| `-data` | 可写目录，默认 private。目录文件为 catalog.json，提取的图标在 icons/ |
| `-auth` | 指定已有管理员配置文件，默认在数据目录下自动管理 |
| `-no-auth` | 关闭认证，仅供隔离测试，不能与 `-auth` 同时使用 |

## 首次设置和账号管理

第一次运行后打开首页，输入自定义管理员账号、密码和确认密码。账号支持 1 至 128 位英文字母、数字、下划线和连字符，密码长度 12 至 256 个字符。非回环监听（包括容器）需要填写本次启动日志中的 `Aura setup code`。可用 `docker logs aura` 或 `journalctl -u aura` 查找。创建成功后该入口关闭。

点首页右上角人像进入「账号管理」，验证当前密码后可修改账号、密码或两者。仅改名时新密码和确认栏留空。保存后所有设备需要重新登录 Aura，浏览器密码库和下游应用账号不受影响。会话有效期 8 小时，服务重启后失效。

内网示例为 `./aura-linux-amd64 -listen 192.0.2.10 -data ./data`，请替换为服务器的实际地址。登录后在「管理应用 → 内网网段」添加客户端网段。默认仅 127.0.0.1/32 属于内网。

升级时保留数据目录。默认认证文件在数据目录的 auth 子目录，包含 admin.json 和 key.pem，请限制访问并安全备份。使用旧版 `-auth` 的实例可继续使用原文件，服务账号需要对所在目录有写入及重命名权限。Linux/macOS 下配置与私钥权限设为 0600，Windows 用 ACL 限制到服务账号。JSON 导出不含认证信息、图标文件或站点账号密码。

## 应用图标

右击应用，或从管理页选择添加或编辑应用。编辑窗最上方可预览图标、打开「选择图标」或填写网址后点「提取图标」。图标库支持按分类、软件名、别名搜索，选择后保存应用即可。内置 1000 款软件图标，包含微信、企业微信、钉钉、飞书、腾讯会议、WPS 和常用网盘。矢量标志使用深色适配的渐变，位图转为 WebP。图标按需从 Aura 本机加载。详见[来源及许可](licenses/icon-index.md)。保留原有图标和已提取的网站图标。

## 首页布局

在「管理应用 → 首页图标大小」选择自动、小、中或大。设置保存在当前浏览器。自动模式按当前分组或搜索结果数量调整图标、间距、列数和分页。6 个以内用大图标，超过 18 个用小图标，其余用中图标。窗口高度不足 850 像素时，超过 12 个就用小图标。

## 容器

[Aura 容器镜像](https://github.com/users/qiwolf/packages/container/package/aura) 可免登录拉取。使用 `0.3.0` 固定版本，或用 `latest` 获取最新发行版。示例只发布本机端口，使用持久卷。镜像以 UID/GID 65532 运行，绑定宿主机目录时需给该账号写权限。

```sh
docker pull ghcr.io/qiwolf/aura:0.3.0
docker run -d --name aura --restart unless-stopped \
  -p 127.0.0.1:18767:18767 -v aura-data:/data ghcr.io/qiwolf/aura:0.3.0
```

容器内默认监听 0.0.0.0:18767，接受的 Host 为 127.0.0.1:18767。覆盖启动命令时请完整传入 `-listen 0.0.0.0 -port 18767 -host 主机名:端口 -data /data` 及所需认证选项，并挂载认证目录。网桥和代理可能改变服务看到的客户端 IP。

## 反向代理与访问范围

默认按直接连接的对端 IP 判断内外网。启用网关后，携带正确入口密钥的门户请求按外网处理。使用反向代理时，Aura 看到的是代理的出口地址，不会读取 `X-Forwarded-For` 来判断访客来源。若希望公网入口始终按外网处理，请确认该出口地址不在「内网网段」内。

HTTPS 入口需要在代理侧校验公网 Host 和 Origin，再按后端配置转发，并为会话 Cookie 设置 Secure。内置扩展下载包按后端 HTTP 地址生成，使用 HTTPS 域名时需单独适配扩展的站点绑定。发布包不包含特定站点的反代配置。

管理员登录后可查看和编辑整个目录，包括内网地址。仅配置内网地址的应用默认不在外网自动跳转。

### 内置应用代理（试点）

**需要泛域名解析吗？** 普通导航和外网直跳无需额外域名。v0.3.0 的网关要求每个代理应用拥有独立的 HTTPS 主机名，**泛解析和通配证书都可选**。只有一个门户主机名时，暂不支持按路径代理多个应用。

应用少时可以逐个配置 DNS 和证书。应用多时，建议为代理应用单独划出 `*.apps.example.org`，集中配置泛解析和通配证书。每个应用仍需在网关登记具体主机名并开启「允许代理」。[查看 DNS 和证书配置示例](docs/gateway.md#域名与证书) · [部署与撤回指南](docs/gateway.md)

仅供单管理员试点。服务端可通过环境变量 `AURA_GATEWAY_FILE` 指定受限的 JSON 配置文件，需重启生效。未设置时保持原有行为，禁止与 `-no-auth` 合用。

- `Portal` 填 HTTPS 门户主机名，`Secret` 使用独立高强度随机值（建议 32 随机字节转十六进制）。`Routes` 按应用 ID 映射到包含 `Host` 和 `LAN` 的对象。每个 Host 使用独立 HTTPS 域名，LAN 必须是与目录一致、以 / 结尾的私网 IP 根地址。
- HTTPS 上游采用私有证书时，可在对应路由设置 `CAFile` 指向只含可信 CA 公有证书的 PEM 文件。只对该路由生效，仍校验地址及有效期。网络可达性由部署环境负责。EasyTier 若在 `/api_meta.js` 写入内网地址，可设置 `Adapter` 为 `easytier`，由浏览器按入口来源连接 API。
- 仅允许受信入口经加密网络连接后端。入口覆盖 `X-Aura-Gateway` 为上述密钥，禁止将密钥发给浏览器、上游应用或写入日志。门户按上节转发。应用站点保留原始 Host 和 Origin，支持 WebSocket Upgrade，关闭代理缓存。请确认父域下无不可信站点或共享敏感 Cookie。
- 在「管理应用 → 编辑应用」打开「允许代理」，蓝点保留，右下角显示盾牌。已配置外网地址时优先直连。修改目标、导入备份会清除相应授权。关闭开关即撤权，退出门户后不再接受原会话，新请求逐次校验，长连接每秒复查。
- 从公网门户自动模式进入。应用仍需自身登录，不复用内网扩展凭据。门户退出不会清除下游存储。试点不提供多用户隔离或二次验证，不建议开放高权限管理面板。

## 可选浏览器扩展

在应用编辑页下载扩展，解压到固定位置，打开 Chrome 扩展管理页，启用开发者模式并加载已解压的扩展程序。刷新 Aura 后选择登录方式和应用类型，保存后点“绑定账号”。服务下载包会绑定当前配置的访问地址。Release 的通用 ZIP 只匹配默认本机地址。请通过可信渠道取得扩展并检查实际授权地址。

仅在扩展专属页面输入主密码和应用账号。密码库用 PBKDF2-SHA256 和 AES-256-GCM 加密存储在当前浏览器配置中。完全重启浏览器后解锁一次即可，工具栏可手动锁定。忘记主密码或删除扩展数据后需重新绑定。HTTP 登录存在传输风险。额外验证和协议确认仍由本人完成。

已有表单模板包括 AList、EasyTier、TokenGo、qBittorrent、Emby、MT Photos、飞牛 NAS、Music·Tag、道理鱼音乐、SmartStrm、文档预查和 Hermes。页面版本或路径变化可能需要重新适配。

## 构建与发布

Go 1.24 或更高版本，在仓库根目录运行 `go test ./...` 和 `go build -o aura .`。推送 main 或提交 PR 运行测试、跨平台编译及容器启动检查。推送形如 v0.1.0 的版本标签后，Actions 发布二进制、扩展和 SHA256SUMS，并向 GHCR 推送 linux/amd64 与 linux/arm64 镜像。Dockerfile 直接使用 CI 生成的 dist/aura-linux-架构 文件。
### Aura 常用图标来源

- [selfh.st Icons](https://github.com/selfhst/icons/tree/16e26c975c6c7f7ef8ac225272d755de9cac0238/png) 的 fnos、jumpserver、searxng、emby 和 alist 浅色 PNG，作者 selfh.st，按 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 署名使用。文件以 aura- 前缀保存，原始像素未改动，网页以 CSS 遮罩渲染渐变。
- [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons/tree/a3b1928ca23eb004d33577c7473474aeb0d58bef/png) 的 proxmox-light、Firefox 和 qBittorrent 使用原始彩色图标。品牌标识归相应权利人。
- GPU 监控和 TokenGo 图形为本地设计的入口图形。编辑应用时可以换回 pulse 和 orbit。
