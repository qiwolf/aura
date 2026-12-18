# Aura

[![Build and release](https://github.com/qiwolf/aura/actions/workflows/release.yml/badge.svg)](https://github.com/qiwolf/aura/actions/workflows/release.yml) · [下载发行版](https://github.com/qiwolf/aura/releases) · [开发计划](ROADMAP.md)

Aura 是自托管的 Web 应用导航页。一个 Go 程序包含界面、图标和可选的 Chromium 扩展，不依赖数据库或 Node.js。首次启动为空目录。

- 按分组与常用入口浏览，按 `/` 搜索，回车打开。右击卡片编辑，右上角管理应用、网段和备份。
- 每个入口可设内外网地址。自动模式按直接连接的来源 IP 匹配 CIDR。内网优先内网地址，缺失时用外网地址。外网只用外网地址。手动选择只改变目标地址，不能用作访问控制。
- 可选单管理员登录、浏览器本地加密账号绑定，支持直接打开、辅助填写和自动提交。

## 二进制运行

从 Release 下载适合系统的文件及 SHA256SUMS。Linux、macOS 提供 amd64 和 arm64，Windows 提供 amd64。以 Linux x86-64 为例，在下载目录执行

```sh
grep '  aura-linux-amd64$' SHA256SUMS | sha256sum -c -
chmod +x aura-linux-amd64
./aura-linux-amd64 -data ./data
```

打开 [本机入口](http://127.0.0.1:18767/)。默认仅监听回环地址，未指定 `-auth` 时所有能访问服务的人均可编辑目录。服务提供 HTTP，请限定在本机或隔离的可信网络，切勿直接暴露到互联网。访问网关、HTTPS 反代适配和用户分权尚在计划中。

| 参数 | 用途 |
| --- | --- |
| `-listen` | 监听 IPv4 地址，默认 127.0.0.1 |
| `-port` | 服务端口，默认 18767 |
| `-host` | 浏览器实际使用的主机名或 IPv4 加端口。监听 0.0.0.0 时必须提供，Host 和写操作 Origin 需匹配 |
| `-data` | 可写目录，默认 private。目录文件为 catalog.json，提取的图标在 icons/ |
| `-auth` | 可选管理员认证 JSON，详见下节 |

## 内网测试与认证

在空的私有目录中执行一次以下命令。示例需要 OpenSSL 和 Python 3。私钥与配置须由服务账号持有并限制为 0600。登录会话有效期 8 小时，重启服务后失效。HTTP 无传输加密，请使用独立测试密码。

```sh
umask 077
mkdir auth && openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out auth/key.pem
python3 - <<'PY'
import secrets, getpass, hashlib, json
salt = secrets.token_bytes(24)
pw = getpass.getpass("Aura admin password: ")
if not pw: raise SystemExit("empty password")
digest = hashlib.pbkdf2_hmac("sha256", pw.encode(), salt, 600000)
with open("auth/admin.json", "x") as f:
    json.dump(dict(Username="admin", Subject="admin", Email="admin@example.invalid",
                   Salt=salt.hex(), PasswordHash=digest.hex(), SigningKey="key.pem"), f)
PY
./aura-linux-amd64 -listen 192.0.2.10 -port 18767 -auth auth/admin.json -data ./data
```

将示例地址换成服务器内网 IP，用该 IP 和端口访问，在“管理应用 → 内网网段”中添加实际客户端网段。默认仅 127.0.0.1/32 属于内网。启用认证后请一并保护配置文件和签名密钥。恢复或迁移请备份整个数据目录，JSON 导出不含图标文件、站点账号和密码。

## 容器

私有包需要有读取权限的账号先登录 ghcr.io。示例只发布本机端口，使用持久卷。镜像以 UID/GID 65532 运行，绑定宿主机目录时需给该账号写权限。

```sh
docker run -d --name aura --restart unless-stopped \
  -p 127.0.0.1:18767:18767 -v aura-data:/data ghcr.io/qiwolf/aura:0.1.0
```

容器内默认监听 0.0.0.0:18767，接受的 Host 为 127.0.0.1:18767。覆盖启动命令时请完整传入 `-listen 0.0.0.0 -port 18767 -host 主机名:端口 -data /data` 及所需认证选项，并挂载认证目录。网桥和代理可能改变服务看到的客户端 IP。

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
