"""Build the offline catalog from the verified source sets and Apple CN snapshots.
Run in a fresh staging dir containing base.js, china-{vectors,images}.json, extra.json,
apple.json, raw/ and old.tgz. Outputs only static images, an index and credits.
"""
import base64, collections, hashlib, io, json, re, tarfile, xml.etree.ElementTree as ET
from pathlib import Path
from PIL import Image
def read(name):
    return json.loads(Path(name+'.json').read_text())
base=json.loads(Path('base.js').read_text().split('brandIcons=')[1])
vectors=read('china-vectors')
photos=read('china-images')+read('extra')
apple=read('apple')
out=Path('web/marks')
out.mkdir(parents=True,exist_ok=True)
Path('licenses').mkdir(exist_ok=True)
renames={'腾讯QQ':'QQ','新浪微博':'微博','稀土掘金':'掘金','WPS办公':'WPS','阿里巴巴1688':'阿里巴巴','Xmind思维导图':'Xmind','哔哩哔哩':'Bilibili','微信':'WeChat','千问':'QWen','菜鸟裹裹':'菜鸟','飞猪':'飞猪旅行','去哪儿':'去哪儿旅行','平安银行':'平安口袋银行','斗鱼直播':'斗鱼','虎牙直播':'虎牙','晋江文学城':'晋江小说阅读','萤石云':'萤石云视频','普联TP-Link':'TP-LINK','小米路由器':'小米WiFi','财新网':'财新','AntDesign':'Ant Design','百度搜索':'百度','智谱开放平台':'智谱AI','飞牛OS':'飞牛NAS'}
aliases={'QQ':'腾讯QQ 腾讯企鹅 tencentqq','QQ音乐':'qqmusic','QQ邮箱':'qqmail','WeChat':'微信 weixin wx','Bilibili':'哔哩哔哩 B站 哔站','QWen':'千问 通义千问','飞书':'lark feishu','企业微信':'企微 企业版微信 wecom wework','WPS':'金山办公 wps office','钉钉':'dingding dingtalk','小红书':'rednote xhs','淘宝闪购':'饿了么外卖','腾讯会议':'voov meeting','百度网盘':'百度云 pan.baidu.com','阿里云盘':'阿里盘 阿里网盘 alipan aliyundrive','飞牛NAS':'fnos 飞牛云 飞牛私有云','DeepSeek':'深度求索','高德地图':'amap gaode','哔哩哔哩漫画':'b漫','腾讯元宝':'yuanbao','豆包':'doubao','抖音':'douyin','南京银行':'南京银行','铁路12306':'火车票','交管12123':'交通管理','网易云音乐':'云音乐 netease','智谱清言':'chatglm','宝塔面板':'宝塔 bt baota','阿里巴巴':'1688','米家':'小米智能家居 mihome','小米WiFi':'小米路由器','极空间':'zspace','绿联云':'UGREEN UGOS','爱快路由':'iKuai','华为智慧生活':'AI Life'}
priority='WeChat QQ 企业微信 钉钉 飞书 腾讯会议 WPS 腾讯文档 金山文档 微信读书 QQ邮箱 网易邮箱 百度网盘 阿里云盘 夸克网盘 115网盘 天翼云盘 中国移动云盘 腾讯微云 飞牛NAS 绿联云 极空间 宝塔面板 1Panel AList OpenList 阿里云 腾讯云 华为云 百度智能云 码云 语雀 知乎 Bilibili 腾讯视频 爱奇艺 优酷 芒果TV QQ音乐 网易云音乐 抖音 快手 微博 小红书 支付宝 淘宝 京东 拼多多 美团 百度 高德地图 豆包 QWen DeepSeek Kimi 腾讯元宝 文心一言 智谱清言'.split()
def simple(x):return re.sub(r'[ ._·-]','',x.lower())
def color(c,amt):
    a=[int(c[n:n+2],16) for n in [1,3,5]]
    return '#'+bytes(round(x*(1-amt)+255*amt) for x in a).hex()
def asset(e):
    if 'path' in e:
        d=e['path']
        assert re.fullmatch(r'[AaCcHhLlMmQqSsTtVvZz0-9eE., +\-\n\t]+',d),e['id']
        rule=e.get('rule','nonzero')
        assert rule in ['evenodd','nonzero']
        view=e.get('viewBox','0 0 24 24')
        assert view in ('0 0 24 24','0 0 1024 1024')
        c=e['color']
        fill=color(c,.14 if max(bytes.fromhex(c[1:]))>210 else .4)
        return 'svg',f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{view}"><defs><linearGradient id="a" x1="20%" y1="0%" x2="80%" y2="100%"><stop stop-color="{color(c,.85)}"/><stop offset=".47" stop-color="{color(fill,.23)}"/><stop offset="1" stop-color="{fill}"/></linearGradient></defs><path d="{d}" fill-rule="{rule}" fill="url(#a)"/></svg>'.encode()
    raw=base64.b64decode(e['image'].split(',')[1]) if 'image' in e else Path('raw',e['id']+'.png').read_bytes()
    im=Image.open(io.BytesIO(raw))
    assert im.width<=512 and im.height<=512
    im=im.convert('RGBA')
    im.thumbnail((100,100),Image.Resampling.LANCZOS)
    buf=io.BytesIO()
    im.save(buf,format='WEBP',quality=89,method=6)
    return 'webp',buf.getvalue()
legacy='windows microsoftedge visualstudiocode visualstudio microsoftword microsoftexcel microsoftpowerpoint microsoftteams microsoftoutlook microsoftonedrive microsoftonenote microsoftsharepoint microsoftazure microsoftsqlserver microsoftbing microsoftvisio microsoftexchange oracle amazonaws amazons3 amazon openai adobephotoshop adobeillustrator adobeaftereffects adobepremierepro adobeacrobatreader adobelightroom'.split()
assert hashlib.sha256(Path('old.tgz').read_bytes()).hexdigest()=='caa3519dffa4f39a427abc35d903b26071d5211ed5ecd7ba876f98602563a961'
old=[]
with tarfile.open('old.tgz') as t:
    info={simple(x['title']):x for x in json.load(t.extractfile('package/_data/simple-icons.json'))['icons']}
    for slug in legacy:
        f=t.extractfile(f'package/icons/{slug}.svg')
        svg=ET.fromstring(f.read())
        title=svg.find('{*}title').text
        meta=info[simple(title)]
        old.append(dict(id='brand-'+slug,name='ChatGPT' if slug=='openai' else title,category='办公与协作',color='#'+meta['hex'],path=svg.find('{*}path').attrib['d'],aliases=slug+' '+('微软 Office' if slug.startswith('microsoft') else 'OpenAI' if slug=='openai' else ''),source=meta['source']))
allitems={}
seen={}
ids=set()
credits=[]
sourcecount=collections.Counter()
def include(e,src):
    name=renames.get(e['name'],e['name'])
    key=simple(name)
    words=[e['name'],e.get('aliases',''),aliases.get(name,'')]
    if key in allitems:
        a=allitems[key]
        a['aliases']=' '.join(dict.fromkeys((' '.join([a['aliases']]+words)).split()))
        return
    if len(allitems)>=1000:return
    uid=e['id']
    assert re.fullmatch(r'brand-[a-zA-Z0-9_-]+',uid),uid
    assert re.fullmatch('#[a-fA-F0-9]{6}',e.get('color','#938BFA'))
    kind,data=asset(e)
    fingerprint=e.get('path',hashlib.sha256(data).hexdigest())
    if fingerprint in seen or uid in ids:
        print('duplicate',name,uid,seen.get(fingerprint))
        return
    seen[fingerprint]=name
    ids.add(uid)
    cat=e['category']
    if cat=='国内软件':
        cat='国内 AI' if vectors.index(e)>=52 and name not in ('语雀','钉钉','企业微信','阿里旺旺','蚂蚁云') else '国内软件'
    cat={'国内社区':'国内社交','国内生活':'生活服务','国内金融':'支付金融','国内出行':'地图出行'}.get(cat,cat)
    target=out/(uid+'.'+kind)
    target.write_bytes(data)
    allitems[key]=dict(id=uid,name=name,category=cat,aliases=' '.join(dict.fromkeys(' '.join(words).split())),color=e.get('color','#938BFA'),file=target.name)
    link=e.get('source')
    credits.append('| '+name+' | '+uid+' | '+('['+src+']('+link+')' if link else src)+' |')
    sourcecount[src]+=1
for e in base[:300]:include(e,'Simple Icons 16.41')
for e in vectors:include(e,'cn-vectors.md')
for e in photos:include(e,'项目图标或官网')
for e in apple:include(e,'中国区 App Store')
for e in old:include(e,'Simple Icons 11.14')
print('before extras',len(allitems),sourcecount)
popular='homebrew androidstudio iterm2 tmux zsh anydesk auth0 bitdefender cloudflarepages cloudflareworkers duckduckgo googleauthenticator googlecloud ipfs lastpass netlify openstreetmap splunk teamviewer vercel virustotal webmin apacheguacamole bazel borgbackup caprover coder coolify cpanel digitalocean etcd fluentbit githubpages gradle hetzner jfrog kong openstack plesk vultr apachecouchdb apachehive appwrite directus googleanalytics googlecolab matomo opencv prisma qdrant 7zip googlephotos piwigo vimeo applemusic appletv calibreweb epicgames facebook gimp instagram mpv reddit unity unrealengine apachetomcat electron flutter gitbook goland leetcode phpstorm selenium stackoverflow sublimetext tailwindcss claudecode cline deepl lmstudio nvidia openrouter vllm wikipedia alfred asana discourse duolingo google googlemaps googletranslate paypal x'.split()
for e in sorted(base[300:],key=lambda e:e['id'][6:] not in popular):include(e,'Simple Icons 16.41')
assert len(allitems)==1000
assert not [n for n in priority if simple(n) not in allitems], [n for n in priority if simple(n) not in allitems]
items=sorted(allitems.values(),key=lambda e:priority.index(e['name']) if e['name'] in priority else len(priority))
Path('web/brands.js').write_text('// See licenses/icon-index.md\nconst brandIcons=[\n'+',\n'.join(json.dumps(i,ensure_ascii=False,separators=(',',':')) for i in items)+'\n]\n')
Path('licenses/icon-index.md').write_text('# Aura 软件图标索引\n\n本表仅列实际发行的 1000 个图标。品牌标志用于识别对应服务，权利归各权利人。矢量图采用品牌路径和适合深色背景的渐变。位图由项目图标、网站公开图标和中国区软件商店图标转码为 WebP。\n\n来源包括 [Simple Icons 16.41](brands.md)、[Simple Icons 11.14](https://registry.npmjs.org/simple-icons/-/simple-icons-11.14.0.tgz)、[国内矢量来源与许可](cn-vectors.md)、[Dashboard Icons](dashboard-icons.txt) 和 [Apple 中国区榜单](https://itunes.apple.com/cn/rss/topfreeapplications/limit=100/json)。\n\n| 软件 | 标识 | 来源 |\n|---|---|---|\n'+'\n'.join(credits)+'\n')
print('1000 unique assets',sourcecount,collections.Counter(i['category'] for i in items))
