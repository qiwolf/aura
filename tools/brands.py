"""Generate Aura's browser-local brand index from a pinned Simple Icons tarball.

python3 tools/brands.py simple-icons-16.41.0.tgz
"""
import base64
import colorsys
import hashlib
import json
import re
import sys
import tarfile
import xml.etree.ElementTree as ET
from pathlib import Path

VERSION = '16.41.0'
URL = f'https://registry.npmjs.org/simple-icons/-/simple-icons-{VERSION}.tgz'
DIGEST = '29nOUWjDlGmcPn2IOPbYRsvDDPnQgtI3WHv2Fm/BD4eVe8rtdf+h07v4rAEco0B/jx9H3vsFjPbKZzrbzs/xbQ=='
GROUPS = """
主机与系统 proxmox vmware virtualbox qemu vagrant linux ubuntu debian centos archlinux opensuse alpinelinux kalilinux gentoo linuxmint manjaro freebsd openbsd nixos raspberrypi macos android redhat rockylinux almalinux unraid openmediavault truenas synology qnap yunohost linuxcontainers linuxserver
网络与安全 openwrt mikrotik ubiquiti pfsense opnsense wireguard tailscale zerotier openvpn openssl pihole adguard cloudflare caddy nginx nginxproxymanager apache authentik authelia bitwarden vaultwarden keepassxc protonvpn 1password wireshark burpsuite fortinet cisco haproxy traefikproxy vault speedtest rustdesk
容器与运维 docker portainer kubernetes rancher k3s helm podman containerd istio linkerd argo ansible terraform packer consul nomad puppet chef saltproject pulumi cockpit grafana prometheus influxdb kibana logstash opentelemetry datadog sentry uptimekuma netdata checkmk jaeger graylog newrelic redhatopenshift homarr homepage
存储与同步 nextcloud owncloud seafile syncthing minio ceph rclone filezilla dropbox googledrive icloud mega protondrive duplicati backblaze
媒体与下载 jellyfin plex emby kodi immich frigate soundcloud spotify youtube youtubemusic bilibili twitch netflix steam obsstudio ffmpeg audacity davinciresolve blender audiobookshelf radarr sonarr qbittorrent transmission vlcmediaplayer
数据服务 mysql mariadb postgresql sqlite mongodb redis clickhouse elasticsearch opensearch neo4j cockroachlabs apachecassandra dbeaver phpmyadmin adminer supabase firebase planetscale timescale arangodb duckdb rabbitmq apachekafka apacheflink apachespark apachehadoop apachesuperset metabase snowflake apacheairflow apachedruid
开发与工具 github gitlab gitea forgejo git bitbucket githubactions jenkins drone circleci sourcetree gitpod replit vscodium vim neovim jetbrains intellijidea pycharm webstorm xcode postman insomnia swagger graphql curl firefox googlechrome brave safari opera torbrowser npm yarn pnpm pypi go python rust nodedotjs bun php typescript kotlin ruby swift react angular svelte nextdotjs django fastapi flask laravel springboot vite sonarqubeserver
智能与自动化 claude googlegemini huggingface ollama perplexity deepseek mistralai langchain pytorch tensorflow jupyter anaconda cursor n8n nodered homeassistant homebridge zigbee2mqtt esphome openhab zapier ifttt qwen mqtt
办公与协作 notion obsidian logseq joplin anytype affine evernote trilium bookstack wikidotjs confluence wordpress ghost hugo hexo onlyoffice libreoffice overleaf figma miro trello jira todoist linear discord telegram signal whatsapp wechat matrix element mattermost rocketdotchat zulip zoom jitsi thunderbird protonmail gmail roundcube googlemeet googledocs googlesheets googlecalendar
主机与系统 artixlinux asahilinux cachyos endeavouros elementary gnome gnu kde kdeneon kubuntu lubuntu lineageos popos qubesos solus suse tails voidlinux xubuntu zorin xfce osmc appimage flatpak flathub snapcraft chocolatey homebrew androidstudio alacritty hyper iterm2 tmux starship zsh gitforwindows
网络与安全 1dot1dot1dot1 2fas adaway adblock adblockplus aegisauthenticator akamai anydesk auth0 avast avira betterauth bitdefender bunnydotnet cilium cloudflarepages cloudflareworkers dashlane duckduckgo envoyproxy fastly googleauthenticator googlecloud hostinger ipfs kaspersky keybase lastpass malwarebytes metasploit mullvad netlify nordvpn okta openstreetmap opsgenie passbolt rollbar simplelogin snort snyk splunk surfshark teamviewer trivy vercel virustotal wappalyzer webauthn webmin
容器与运维 apachecloudstack apacheguacamole appveyor artifacthub backstage bazel betterstack bitrise borgbackup buildkite cachet caprover changedetection cirrusci citrix cloudfoundry cloudron codacy codecov codefresh coder codesandbox coolify cpanel databricks dependencycheck dependabot digitalocean eclipseche elasticstack etcd flydotio fluentbit fluentd githubpages gradle hetzner icinga jfrog jsdelivr jsonwebtokens k6 kong make openstack ovh pingdom plesk posthog precommit railway renovate render serverless sonarqubecloud spinnaker statuspage teamcity travisci vultr wpengine yaml
数据服务 airbyte algolia apachearrow apachecouchdb apachehbase apachehive apachelucene apachenifi apachepulsar apachesolr apachestorm appsmith appwrite baserow beekeeperstudio bentoml celery cloudera cloudinary dataiku dgraph directus erlang eventstore googleanalytics googlebigquery googlecolab hasura hibernate kaggle knexdotjs liquibase looker matomo meilisearch mongoose neon numpy opencv openlayers pandas polars prisma qdrant r rocksdb scikitlearn scipy sequelize sonatype surrealdb trino turso upstash vitess
存储与同步 7zip addydotio box filen googlephotos mediafire piwigo scaleway vimeo wetransfer
媒体与下载 abdownloadmanager antennapod applemusic applepodcasts appletv aseprite audible bandcamp bittorrent blogger bluesky calibreweb cinema4d crunchyroll deezer epicgames facebook flickr foobar2000 gimp godotengine googleplay gstreamer hbomax imdb inkscape instagram itchdotio kdenlive krita lastdotfm mastodon mpv musicbrainz newpipe pandora peertube pinterest playstation pocketcasts reddit retroarch rss sketch streamlabs stremio tidal tumblr unity unrealengine unsplash youtubestudio
开发与工具 adonisjs aiohttp airtable apacheant apachecordova apachegroovy apachejmeter apachemaven apachenetbeanside apachetomcat apollographql appium arc asciinema astro autohotkey autoit avaloniaui axios babel blazor bruno bulma c cakephp camunda capacitor charles chartdotjs clion clojure cmake codeberg codeblocks codecademy codeigniter codemirror codewars composer css cucumber cypress dart delphi devdotto dotnet docusaurus eclipseide editorconfig electron elixir emberdotjs eslint express fastify flutter fontawesome freecodecamp gatsby gitbook gitkraken gnometerminal goland gulp haskell hono html5 httpie ionic jest jquery json junit5 keras latex leetcode lighthouse lua markdown mdnwebdocs mermaid mocha moodle nestjs nodemon nuget nuxt octopusdeploy pandoc perl phpstorm postcss prettier pydantic pytest qt quarkus reactrouter readthedocs redux remix rider rubygems rubyonrails scala selenium socketdotio solid sourceforge spring stackblitz stackoverflow strapi stylelint sublimetext symfony tailwindcss threedotjs turborepo vitest vivaldi vulkan webflow w3schools xml zig
智能与自动化 anthropic arduino arxiv claudecode cline coderabbit crewai deepl elevenlabs googleassistant googlehome googlescholar imagej lmstudio mediapipe micropython nvidia octoprint openrouter philipshue platformio ray replicate roon ros sonos streamlit v0 vllm weightsandbiases wikipedia wolfram zigbee
办公与协作 actualbudget alfred alternativeto apacheopenoffice asana basecamp behance bigbluebutton budibase caldotcom calendly chatwoot cinny clickup clockify coda contentful coursera discourse dovecot dribbble drupal duolingo feedly flipboard google googlechat googleclassroom googleearth googleforms googlekeep googlemaps googlenews googleslides googletasks googletranslate grammarly hackmd hoppscotch hubspot imgur instapaper intercom jabber joomla kakaotalk line linktree loom mailchimp mailgun mailtrap medium messenger paypal penpot pocketbase protoncalendar quora snapchat squarespace stackexchange stripe substack surveymonkey teamspeak threads tuta typeform udemy viber wire wix x zendesk zoho
"""
LABELS = {
    'qbittorrent':'qBittorrent', 'radarr':'Radarr', 'sonarr':'Sonarr',
    'cockroachlabs':'CockroachDB', 'linuxcontainers':'Linux Containers',
    'linuxserver':'LinuxServer.io', 'openmediavault':'OpenMediaVault',
}
SEARCH = {
    '主机与系统':'服务器 虚拟化 虚拟机 操作系统',
    '网络与安全':'路由 网络 安全 防火墙 代理',
    '容器与运维':'容器 集群 监控 日志 运维',
    '存储与同步':'存储 云盘 网盘 文件 备份 同步',
    '媒体与下载':'媒体 影音 视频 下载',
    '数据服务':'数据 数据库 查询',
    '开发与工具':'开发 工具 编程',
    '智能与自动化':'智能 自动化',
    '办公与协作':'办公 协作',
    'proxmox':'PVE PBS', 'vmware':'ESXi vCenter', 'virtualbox':'VBox',
    'linuxcontainers':'LXC LXD', 'ubuntu':'乌班图', 'redhat':'红帽 RHEL',
    'raspberrypi':'树莓派 RPi', 'macos':'苹果 Apple', 'android':'安卓',
    'synology':'群晖 DSM NAS', 'truenas':'FreeNAS NAS', 'unraid':'NAS',
    'openmediavault':'OMV NAS', 'qnap':'威联通 NAS', 'openwrt':'软路由',
    'mikrotik':'RouterOS ROS', 'ubiquiti':'UniFi', 'wireguard':'WG VPN',
    'tailscale':'VPN 组网', 'zerotier':'VPN 组网', 'openvpn':'VPN',
    'adguard':'AdGuard Home AGH 去广告 DNS', 'pihole':'去广告 DNS',
    'nginxproxymanager':'NPM 反代', 'traefikproxy':'反代 网关',
    'cloudflare':'CF DNS CDN', 'vaultwarden':'密码库', 'bitwarden':'密码库',
    'keepassxc':'密码库', 'speedtest':'测速', 'rustdesk':'远程桌面',
    'docker':'鲸鱼 码头工人', 'kubernetes':'K8s', 'rancher':'牧场主',
    'grafana':'仪表盘', 'prometheus':'普罗米修斯', 'uptimekuma':'在线状态',
    'homarr':'导航页', 'homepage':'导航页', 'seafile':'海文互知',
    'googledrive':'谷歌硬盘', 'syncthing':'同步', 'icloud':'苹果云',
    'jellyfin':'果冻 影视', 'emby':'影视', 'plex':'影视', 'kodi':'影音中心',
    'qbittorrent':'QB BT 种子', 'transmission':'TR BT 种子',
    'immich':'照片 相册', 'frigate':'摄像头 监控', 'steam':'游戏平台',
    'bilibili':'哔哩哔哩 B站', 'youtube':'油管', 'netflix':'奈飞 网飞',
    'spotify':'音乐', 'audiobookshelf':'有声书', 'sonarr':'剧集', 'radarr':'电影',
    'obsstudio':'直播 录屏', 'vlcmediaplayer':'播放器', 'davinciresolve':'达芬奇',
    'postgresql':'PG Postgres', 'elasticsearch':'ES 搜索', 'rabbitmq':'消息队列',
    'github':'代码仓库', 'gitlab':'代码仓库', 'gitea':'代码仓库',
    'googlechrome':'谷歌浏览器', 'firefox':'火狐浏览器', 'safari':'苹果浏览器',
    'intellijidea':'IDEA', 'go':'Golang', 'nodedotjs':'NodeJS',
    'typescript':'TS', 'nextdotjs':'NextJS', 'springboot':'Spring',
    'claude':'AI 大模型', 'deepseek':'AI 深度求索', 'qwen':'AI 通义千问',
    'googlegemini':'AI 谷歌 双子座', 'huggingface':'AI 抱抱脸',
    'ollama':'AI 本地大模型', 'cursor':'AI 编程', 'perplexity':'AI 搜索',
    'homeassistant':'HA HASS 智能家居', 'zigbee2mqtt':'Z2M 智能家居',
    'n8n':'工作流', 'nodered':'工作流', 'wechat':'微信', 'telegram':'电报 TG',
    'obsidian':'黑曜石 笔记', 'notion':'笔记', 'joplin':'笔记', 'logseq':'笔记',
    'evernote':'印象笔记', 'bookstack':'知识库', 'wikidotjs':'知识库 WikiJS',
    'androidstudio':'安卓开发', 'homebrew':'酿酒 包管理', 'iterm2':'终端',
    'tmux':'终端', 'alacritty':'终端', 'kde':'桌面', 'gnome':'桌面',
    'adblock':'去广告', 'adblockplus':'去广告', 'adaway':'去广告',
    'cloudflarepages':'CF 托管', 'cloudflareworkers':'CF 函数',
    'teamviewer':'远程桌面', 'anydesk':'远程控制', 'googleauthenticator':'谷歌验证器',
    'kaspersky':'卡巴斯基', 'virustotal':'病毒检测', 'openstreetmap':'地图 OSM',
    'lastpass':'密码库', 'passbolt':'密码库', 'dashlane':'密码库',
    'googlecloud':'谷歌云 GCP', 'cloudron':'应用管理', 'coolify':'部署',
    'apacheguacamole':'堡垒机 远程桌面', 'borgbackup':'备份',
    'googleanalytics':'谷歌统计 GA', 'googlebigquery':'谷歌大数据',
    'googlecolab':'AI 谷歌', 'googlephotos':'谷歌相册', '7zip':'压缩 解压',
    'calibreweb':'电子书 阅读', 'newpipe':'视频', 'pocketcasts':'播客',
    'applemusic':'苹果音乐', 'applepodcasts':'苹果播客', 'appletv':'苹果电视',
    'bittorrent':'BT 下载', 'facebook':'脸书', 'instagram':'照片 IG',
    'gimp':'修图', 'inkscape':'矢量 绘图', 'krita':'绘画', 'foobar2000':'音乐',
    'kdenlive':'视频剪辑', 'unrealengine':'虚幻引擎 UE', 'epicgames':'游戏平台',
    'apachetomcat':'服务器', 'goland':'Go IDE', 'eclipseide':'Java IDE',
    'phpstorm':'PHP IDE', 'dotnet':'.NET', 'mermaid':'流程图', 'leetcode':'力扣',
    'gnometerminal':'终端', 'gitbook':'文档', 'sublimetext':'代码编辑器',
    'googlehome':'智能家居', 'googlescholar':'谷歌学术', 'nvidia':'英伟达 GPU',
    'anthropic':'AI', 'claudecode':'AI 编程', 'cline':'AI 编程', 'lmstudio':'AI 本地大模型',
    'openrouter':'AI 大模型', 'vllm':'AI 推理', 'deepl':'翻译', 'wikipedia':'维基百科',
    'actualbudget':'记账', 'apacheopenoffice':'办公套件', 'google':'谷歌 搜索',
    'googlemaps':'谷歌地图', 'googleearth':'谷歌地球', 'googletranslate':'谷歌翻译',
    'googlekeep':'谷歌笔记', 'googleforms':'谷歌表单', 'googleslides':'谷歌幻灯片',
    'googletasks':'谷歌任务', 'googlechat':'谷歌聊天', 'googlenews':'谷歌新闻',
    'googleclassroom':'谷歌课堂', 'duolingo':'多邻国', 'feedly':'订阅 RSS',
    'x':'推特 Twitter', 'mailgun':'邮箱', 'mailtrap':'邮箱', 'dovecot':'邮件',
    'gmail':'谷歌邮箱', 'protonmail':'邮箱', 'roundcube':'邮箱',
    'thunderbird':'雷鸟 邮件', 'googledocs':'谷歌文档', 'googlesheets':'谷歌表格',
    'googlecalendar':'谷歌日历', 'zoom':'视频会议', 'googlemeet':'谷歌会议',
}

def tint(rgb):
    # Keep each hue recognisable against Aura's tinted cards. Neutral marks
    # get an icy highlight; cap intense hues and lift darker pigments.
    h,l,s = colorsys.rgb_to_hls(*(c/255 for c in bytes.fromhex(rgb)))
    if s < .09:
        h,s,l = .685,.58,.88
    else:
        s = min(.94, max(.56,s))
        l = min(.82, max(.64,l))
    while True:
        channels = colorsys.hls_to_rgb(h,l,s)
        if sum(c*w for c,w in zip(channels, (.213,.715,.072))) >= .575:
            return '#' + bytes(round(255*c) for c in channels).hex().upper()
        l += .0125

def generate(archive):
    assert base64.b64encode(hashlib.sha512(archive.read_bytes()).digest()).decode()==DIGEST
    icons = []
    with tarfile.open(archive, 'r:gz') as tg:
        files = {m.name:tg.extractfile(m).read() for m in tg if m.isfile() and
                 (m.name.startswith('package/icons/') or m.name in
                 ('package/data/simple-icons.json','package/LICENSE.md','package/DISCLAIMER.md'))}
    metadata = {item['slug']:item for item in json.loads(files['package/data/simple-icons.json'])}
    notes = [
        '# Aura 软件图标来源','',
        f'[Simple Icons {VERSION}]({URL}) · [项目](https://github.com/simple-icons/simple-icons)',
        '', '以 Simple Icons 贡献者提供的 24 × 24 品牌轮廓为基础，保留矢量路径，按 Aura 深色界面重新调色和绘制渐变。品牌及商标权归各自权利人，收录不代表授权或背书。Simple Icons 汇编采用 CC0，单项图标的许可可能不同。下表保留来源、已知单项许可及品牌指南。未列明许可的条目不据此推定属于公有领域。Apache-2.0 许可正文见同目录 dashboard-icons.txt。','',
        '| 软件及来源 | 单项许可 | 指南 |','|---|---|---|'
    ]
    for row in GROUPS.strip().splitlines():
        category,*slugs=row.split()
        for slug in slugs:
            item=metadata[slug]
            svg=ET.fromstring(files['package/icons/'+slug+'.svg'])
            assert svg.attrib['viewBox']=='0 0 24 24' and len(svg.findall('{*}path'))==1
            d=svg.find('{*}path').attrib['d']
            assert re.fullmatch(r'[AaCcHhLlMmQqSsTtVvZz0-9eE., +\-]+',d),slug
            name=LABELS.get(slug,item['title'])
            aliases=' '.join([slug,SEARCH[category],SEARCH.get(slug,'')]).strip()
            icons.append(dict(id='brand-'+slug,name=name,category=category,aliases=aliases,
                              color=tint(item['hex']),path=d))
            info=item.get('license',{})
            license_id=info.get('type','未列明')
            link=info.get('url')
            if not link and license_id.startswith('CC-BY'):
                link='https://creativecommons.org/licenses/'+license_id[3:-4].lower()+'/'+license_id[-3:]+'/'
            if link: license_id=f'[{license_id}]({link})'
            guide='[指南]('+item['guidelines']+')' if item.get('guidelines') else '—'
            notes.append(f"| [{name}]({item['source']}) | {license_id} | {guide} |")
    for k in ('id','name','path'):
        assert len(set(i[k] for i in icons))==len(icons)==800, (k,len(icons))
    js=',\n'.join(json.dumps(i,ensure_ascii=False,separators=(',',':')) for i in icons)
    output=Path('review/release-021/base.js')
    output.parent.mkdir(parents=True,exist_ok=True)
    output.write_text('// Simple Icons '+VERSION+' · licenses/brands.md\nconst brandIcons=[\n'+js+'\n]\n')
    Path('licenses/brands.md').write_text('\n'.join(notes)+'\n')
    for name in ('LICENSE','DISCLAIMER'):
        Path('licenses/brands-'+name+'.md').write_bytes(files['package/'+name+'.md'])
    print('800 unique icon names, IDs and SVG paths validated')
if __name__=='__main__':
    generate(Path(sys.argv[1]))
