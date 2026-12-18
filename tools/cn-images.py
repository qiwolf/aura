"""Collect public Chinese app favicons and archive metadata for the Aura icon library."""
import base64, hashlib, io, json, re, zipfile, requests, socket, ipaddress
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urljoin, urlsplit
from PIL import Image, ImageDraw, ImageOps

REV='b617fe6e385a0694881a8e7beef0175df63749d7'
ROOT='https://raw.githubusercontent.com/o-ocn/icons/'+REV+'/'
CNS='loon/icons/ligeicon/03CNSoft/'
# slug 中文名 archive-name or public hostname
LIST="""
#国内办公
qq QQ qq
wecom 企业微信 work.weixin.qq.com
dingtalk 钉钉 dingding
feishu 飞书 www.feishu.cn
wps WPS办公 wps
meeting 腾讯会议 meeting.tencent.com
docs 腾讯文档 docs.qq.com
shimo 石墨文档 shimo.im
yuque 语雀 www.yuque.com
kdocs 金山文档 www.kdocs.cn
weiyun 腾讯微云 www.weiyun.com
teambition Teambition www.teambition.com
tapd 腾讯TAPD www.tapd.cn
jiyun 坚果云 jianguoyun
lanxin 蓝信 www.lanxin.cn
youdao 有道云笔记 note.youdao.com
tencentmail QQ邮箱 @qqmail
neteasemail 网易邮箱 mail.163.com
sina 新浪邮箱 mail.sina.com.cn
foxmail Foxmail www.foxmail.com
camscanner 扫描全能王 CSsaomiaoquannengwang
xuexitong 学习通 xuexitong
tencentclass 腾讯课堂 ke.qq.com
mubu 幕布 mubu.com
processon ProcessOn www.processon.com
xmind Xmind思维导图 xmind.cn
modao 墨刀 modao.cc
mastergo MasterGo mastergo.com
lanhu 蓝湖 lanhuapp.com
yiban 易班 www.yiban.cn
jinshuju 金数据 jinshuju.net
wjx 问卷星 www.wjx.cn
kingdee 金蝶 www.kingdee.com
yonyou 用友 www.yonyou.com
weaver 泛微OA www.weaver.com.cn
seeyon 致远协同 www.seeyon.com

#国内存储
baidupan 百度网盘 baidunetdisk
aliyundrive 阿里云盘 alidrive
quark 夸克网盘 quark
xunlei 迅雷 xunlei
pan115 115网盘 115
pan123 123云盘 123
cloud189 天翼云盘 189
mcloud 中国移动云盘 chinamobilemcloud
wo 联通云盘 chinaunicomcloud
lanzou 蓝奏云 www.lanzou.com
pan360 360安全云盘 yunpan.360.cn
pikpak PikPak pikpak
clouddrive CloudDrive2 clouddrive2
openlist OpenList OpenList
alist AList alist
fnos 飞牛NAS feiniufnOS
ugreen 绿联云 www.ugnas.com
zspace 极空间 www.zspace.cn
terra 铁威马 www.terra-master.com
orico 奥睿科 www.orico.com.cn
baota 宝塔面板 www.bt.cn
panel1 1Panel 1panel.cn
lucky Lucky !lucky
fastnas 迅雷玩客云 www.onethingcloud.com
ikuai 爱快路由 www.ikuai8.com
tplink 普联TP-Link www.tp-link.com.cn
tenda 腾达路由 www.tenda.com.cn
ruijie 锐捷网络 www.ruijie.com.cn
h3c 新华三 www.h3c.com
xiaomi 小米 Xiaomi
miwifi 小米路由器 www.miwifi.com
huawei 华为 www.huawei.com
hikvision 海康威视 www.hikvision.com
ezviz 萤石云 www.ys7.com
dahua 大华股份 www.dahuatech.com
#国内运维
siyuan 思源笔记 !siyuan
memos Memos !memos
jumpserver JumpServer !jumpserver
cloudreve Cloudreve !cloudreve
substore Sub-Store !sub-store
frp FRP !frp
sunpanel Sun-Panel !sun-panel
cookiecloud CookieCloud !cookiecloud
nastool NAS-Tools !nastool
moviepilot MoviePilot !movie-pilot
qinglong 青龙面板 !qinglong
nezha 哪吒监控 !nezha
lobe LobeChat !lobe-chat
bark Bark !bark
casaos CasaOS !casaos
aapanel aaPanel !aapanel
easytier EasyTier www.easytier.cn
istoreos iStoreOS www.istoreos.com
dpanel DPanel dpanel.cc
komari Komari komari-document.pages.dev
mtphotos MT-Photos mtmt.tech
zfile ZFile www.zfile.vip
kodbox 可道云 kodcloud.com
fastgpt FastGPT fastgpt.cn
dify Dify dify.ai
nacos Nacos nacos.io
kubesphere KubeSphere kubesphere.io
zentao 禅道 www.zentao.net
halo Halo www.halo.run
typecho Typecho typecho.org
ecloud 亿速云 www.yisu.com
oray 贝锐 www.oray.com
sunlogin 向日葵远程控制 sunlogin.oray.com
todesk ToDesk www.todesk.com
zerotiercn 蒲公英 pgy.oray.com
ddns 花生壳 hsk.oray.com
frpc 樱花内网穿透 www.natfrp.com
cpolar cpolar www.cpolar.com
kuaiyan 快解析 www.kuaijiexi.com
cloudflarecn 又拍云 www.upyun.com
dns DNSPod www.dnspod.cn
wanwang 万网 wanwang.aliyun.com
#国内影音
iqiyi 爱奇艺 aqiyi
youku 优酷 youkushipin
qqvideo 腾讯视频 tengxunshipin
mgtv 芒果TV mangguotv
migu 咪咕视频 migushipin
acfun AcFun acfun
sohuvideo 搜狐视频 tv.sohu.com
letv 乐视视频 leshishipin
fun 风行视频 fengxingshipin
pumpkin 南瓜电影 nanguadianying
hongguo 红果短剧 hongguoduanju
douyu 斗鱼直播 douyuzhibo
huya 虎牙直播 huyazhibo
douyin 抖音 @douyin
kuaishou 快手 kuaishou
jianying 剪映 jianying
meitu 美图秀秀 meituxiuxiu
vidhub VidHub vidhub
fileball Fileball fileball
senplayer SenPlayer senplayer
neteasemusic 网易云音乐 wyy
qqmusic QQ音乐 @qq-music
kugou 酷狗音乐 kugou
kuwo 酷我音乐 kuwomusic
qishui 汽水音乐 qishuiyinyue
bodian 波点音乐 bodianyinyue
ximalaya 喜马拉雅 ximalaya
qingting 蜻蜓FM qingtingfm
lanren 懒人听书 lanrentingshu
qidian 起点读书 qidian
fanqie 番茄小说 fanqiexiaoshuo
weread 微信读书 weread.qq.com
zhangyue 掌阅 www.ireader.com.cn
jjwxc 晋江文学城 www.jjwxc.net
zongheng 纵横中文网 www.zongheng.com
manhua 快看漫画 www.kuaikanmanhua.com
cctv 央视网 www.cctv.com
yangshipin 央视频 www.yangshipin.cn
maoyan 猫眼电影 www.maoyan.com
#国内社区
zhihu 知乎 zhihu
weibo 微博 weibo
tieba 百度贴吧 baidutieba
red 小红书 xiaohongshu
douban 豆瓣 @douban
soul Soul soul
zuiyou 最右 zuiyou
pipixia 皮皮虾 pipixia
coolapk 酷安 kuancoolapk
ithome IT之家 ithome
toutiao 今日头条 jinritoutiao
hupu 虎扑 www.hupu.com
dongqiudi 懂球帝 dongqiudi
qqsports 腾讯体育 tengxuntiyu
iqiyisports 爱奇艺体育 aiqiyitiyu
pojie 吾爱破解 52pojie
kook KOOK @kook
oopz Oopz @oopz
heybox 小黑盒 @xiaoheihe
xueqiu 雪球 xueqiu.com
netease 网易新闻 news.163.com
thepaper 澎湃新闻 www.thepaper.cn
caixin 财新网 www.caixin.com
people 人民网 www.people.com.cn
xinhua 新华网 www.news.cn
sina 新浪新闻 news.sina.com.cn
qqnews 腾讯新闻 news.qq.com
sohu 搜狐 www.sohu.com
ifeng 凤凰网 www.ifeng.com
kr36 36氪 36kr.com
huxiu 虎嗅 www.huxiu.com
sspai 少数派 sspai.com
v2ex V2EX www.v2ex.com
#国内生活
taobao 淘宝 taobao
tmall 天猫 www.tmall.com
jd 京东 jingdong
pdd 拼多多 pinduoduo
xianyu 闲鱼 xianyu
dewu 得物 dewu
shihuo 识货 shihuo
smzdm 什么值得买 @smzdm
vip 唯品会 www.vip.com
dangdang 当当 www.dangdang.com
suning 苏宁易购 www.suning.com
alibaba 阿里巴巴1688 www.1688.com
hc 慧聪网 www.hc360.com
meituan 美团 meituan
ele 饿了么 www.ele.me
dianping 大众点评 www.dianping.com
cainiao 菜鸟裹裹 cainiaoguoguo
sf 顺丰速运 shunfeng
zto 中通快递 www.zto.com
yto 圆通速递 www.yto.net.cn
sto 申通快递 www.sto.cn
yunda 韵达快递 www.yundaex.com
kuaidi100 快递100 www.kuaidi100.com
tc58 58同城 58tongcheng
ke 贝壳找房 www.ke.com
lianjia 链家 www.lianjia.com
anjuke 安居客 www.anjuke.com
boss BOSS直聘 www.zhipin.com
zhaopin 智联招聘 www.zhaopin.com
liepin 猎聘 www.liepin.com
job51 前程无忧 www.51job.com
qcc 企查查 www.qcc.com
tianyancha 天眼查 www.tianyancha.com
keep Keep keep
yibao 国家医保服务平台 guojiayibao
power 网上国网 wangshangguowang
caiyun 彩云天气 caiyuntianqi
mobile 中国移动 yidong
telecom 中国电信 dianxin
unicom 中国联通 liantong
cbn 中国广电 ChinaBroadcastNetwork
#国内出行
amap 高德地图 www.amap.com
baidumap 百度地图 map.baidu.com
qqmap 腾讯地图 tengxunditu
didi 滴滴出行 www.didiglobal.com
rail 铁路12306 12306
traffic 交管12123 12123
ctrip 携程旅行 xiechenglvxing
qunar 去哪儿 www.qunar.com
fliggy 飞猪 www.fliggy.com
mafengwo 马蜂窝 www.mafengwo.cn
umetrip 航旅纵横 hanglvzonghengumetrip
bus 车来了 buschelaile
niu 小牛电动 xiaoniudiandongche
ninebot 九号出行 jiuhaochuxing
pingancar 平安好车主 pinganhaochezhu
autohome 汽车之家 www.autohome.com.cn
dongchedi 懂车帝 www.dongchedi.com
yiche 易车 www.yiche.com
#国内金融
alipay 支付宝 alipay
unionpay 云闪付 yunshanfu
cmb 招商银行 zhaoshangyinhang
cmblife 掌上生活 zhangshangshenghuo
icbc 中国工商银行 www.icbc.com.cn
ccb 中国建设银行 www.ccb.com
abc 中国农业银行 www.abchina.com
boc 中国银行 www.boc.cn
bankcomm 交通银行 www.bankcomm.com
psbc 邮储银行 www.psbc.com
citic 中信银行 www.citicbank.com
cib 兴业银行 www.cib.com.cn
spdb 浦发银行 www.spdb.com.cn
cmbc 民生银行 www.cmbc.com.cn
ceb 光大银行 www.cebbank.com
cgb 广发银行 www.cgbchina.com.cn
pingan 平安银行 bank.pingan.com
eastmoney 东方财富 dongfangcaifu
ths 同花顺 www.10jqka.com.cn
gtja 国泰海通 www.gtja.com
#国内开发
baidu 百度 @baidu
sogou 搜狗 www.sogou.com
so360 360搜索 www.so.com
uc UC浏览器 UC
aliyun 阿里云 alicloud
tencentcloud 腾讯云 cloud.tencent.com
huaweicloud 华为云 www.huaweicloud.com
baiducloud 百度智能云 cloud.baidu.com
volcengine 火山引擎 www.volcengine.com
qiniu 七牛云 www.qiniu.com
qingcloud 青云 www.qingcloud.com
ucloud UCloud www.ucloud.cn
gitee 码云 gitee.com
atomgit AtomGit atomgit.com
csdn CSDN www.csdn.net
cnblogs 博客园 www.cnblogs.com
juejin 掘金 juejin.cn
segmentfault 思否 segmentfault.com
oschina 开源中国 www.oschina.net
runoob 菜鸟教程 www.runoob.com
apifox Apifox apifox.com
coding CODING coding.net
iconfont 阿里图标库 www.iconfont.cn
antdesign AntDesign ant.design
eleplus ElementPlus element-plus.org
bytedance 字节跳动 www.bytedance.com
kimi Kimi @kimi
doubao 豆包 @doubao
yuanbao 腾讯元宝 @yuanbao
glm 智谱清言 @glm
ernie 文心一言 yiyan.baidu.com
iflytek 讯飞星火 xinghuo.xfyun.cn
coze 扣子 www.coze.cn
zhipu 智谱开放平台 open.bigmodel.cn
"""
ARCH=Path("source.zip")
if not ARCH.is_file():
    data=requests.get('https://codeload.github.com/o-ocn/icons/zip/'+REV,timeout=100)
    data.raise_for_status()
    ARCH.write_bytes(data.content)
CACHE=Path('cache')
CACHE.mkdir(exist_ok=True)
z=zipfile.ZipFile(ARCH)
def fetch(url):
    p=CACHE/hashlib.sha256(url.encode()).hexdigest()
    if p.exists():return p.read_bytes()
    for _ in range(4):
        u=urlsplit(url)
        if u.scheme!='https' or u.port not in (None,443) or not all(ipaddress.ip_address(info[4][0]).is_global for info in socket.getaddrinfo(u.hostname,443)):raise ValueError(url)
        with requests.get(url,stream=True,timeout=5,allow_redirects=False,headers={'User-Agent':'Mozilla/5.0 (compatible; AuraIconLibrary/1.0)'}) as r:
            if r.is_redirect:
                url=urljoin(url,r.headers['location'])
                continue
            r.raise_for_status()
            b=next(r.iter_content(1024*1024))
            p.write_bytes(b)
            return b
def image(b):
    src=Image.open(io.BytesIO(b),formats=['ICO','PNG','JPEG','WEBP','GIF'])
    if min(src.size)<16 or max(src.size)>2048 or not .6<=src.width/src.height<=1.7:raise ValueError(src.size)
    return ImageOps.pad(src.convert('RGBA'), (max(src.size),)*2)
def load(path):
    if path.startswith('!'):
        entry='homarr-labs/dashboard-icons@a3b1928ca23eb004d33577c7473474aeb0d58bef/png/'+path[1:]+'.png'
        for url in ['https://raw.githubusercontent.com/'+entry.replace('@','/'),'https://cdn.jsdelivr.net/gh/'+entry]:
            try:return image(fetch(url)),url
            except Exception:pass
        raise ValueError('no dashboard icon')
    if '.' not in path:
        entry='icons/'+path[1:]+'.png' if path.startswith('@') else CNS+path+'.png'
        return image(z.read('icons-'+REV+'/'+entry)),ROOT+entry
    base='https://'+path+'/'
    fallback=None
    try:
        im=image(fetch(base+'favicon.ico'))
        fallback=(im,base+'favicon.ico')
        if im.width>=48:return fallback
    except Exception:pass
    try:
        page=fetch(base).decode('utf8','ignore')
        tags=re.findall('<link[^>]*?icon[^>]*?>',page,flags=re.I)
        for tag in sorted(tags,key=lambda t:'apple-touch' not in t)[:6]:
            href=re.search(r"""href\s*=\s*['"]([^'"]+)['"]""",tag,re.I)
            if not href or not re.search(r"""rel\s*=\s*['"](?:shortcut )?(?:apple-touch-)?icon""",tag,re.I):continue
            url=urljoin(base,href.group(1))
            if urlsplit(url).path.endswith('.svg'):continue
            try:
                im=image(fetch(url))
                if not fallback or im.width>fallback[0].width:fallback=(im,url)
                if im.width>=48:break
            except Exception:pass
    except Exception:pass
    if fallback:return fallback
    raise ValueError('no bitmap')
def collect(item):
    cat,slug,name,path=item
    try:
        im,url=load(path)
        im=im.resize((72,72),Image.Resampling.LANCZOS)
        mask=Image.new('L',(288,288))
        ImageDraw.Draw(mask).rounded_rectangle((0,0,287,287),radius=63,fill=255)
        im=Image.composite(im,Image.new('RGBA',im.size),mask.resize(im.size,Image.Resampling.LANCZOS))
        if slug in "memos qinglong iqiyi mgtv weibo pipixia thepaper sf keep power mobile unicom rail".split():
            im=Image.merge("RGBA",(*ImageOps.colorize(im.convert("L"),"#C9BBFA","#FFFFFF").split(),im.getchannel('A')))
        colors=im.getcolors(6000)
        c=max(colors,key=lambda x:x[0]*x[1][3]*(max(x[1][:3])-min(x[1][:3])+1))[1][:3]
        color='#%02X%02X%02X'%tuple(int(70+v*.72) for v in c)
        buf=io.BytesIO()
        im.save(buf,format='WEBP',quality=89,method=5)
        return dict(id='brand-cn-'+slug,name=name,aliases=slug+' '+name+' '+path.strip('@!'),category=cat,color=color,image='data:image/webp;base64,'+base64.b64encode(buf.getvalue()).decode(),source=url)
    except Exception as e:print('missing',slug,name,str(e)[:80],flush=True)
items=[]
for row in LIST.strip().splitlines():
    if row.startswith('#'):cat=row[1:]
    elif row:items.append([cat,*row.split()])
results=[]
seen=set()
with ThreadPoolExecutor(15) as pool:
    for record in pool.map(collect,items):
        if not record:continue
        if record['image'] in seen:
            print('duplicate',record['name'])
            continue
        results.append(record)
        seen.add(record['image'])
out=Path('out')
out.mkdir(exist_ok=True)
other=['国内生活','国内出行','国内金融']
for filename,selected in [('china-images',False),('extra',True)]:
    items=[r for r in results if (r['category'] in other)==selected]
    (out/(filename+'.json')).write_text(json.dumps(items,ensure_ascii=False))
    print(filename,len(items))

sheet=Image.new('RGB',(12*88,((len(results)+11)//12)*79),'#211D36')
draw=ImageDraw.Draw(sheet)
for i,r in enumerate(results):
    icon=Image.open(io.BytesIO(base64.b64decode(r['image'].split(',')[1]))).convert('RGBA').resize((48,48))
    x,y=(i%12)*88,(i//12)*79
    sheet.paste(icon,(x+20,y),icon)
    draw.text((x,y+52),r['id'][9:],fill='white')
sheet.save(out/'cn-review.jpg',quality=90)
