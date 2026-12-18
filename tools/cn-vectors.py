"""python3 tools/cn-vectors.py SOURCE_DIR OUT_DIR [BASE_JS]
Read the five hash-pinned inputs listed below, and emit data and source notes.
Use the 300-icon v0.2.0 web/brands.js as BASE_JS, not the merged catalogue.
"""
from pathlib import Path
import hashlib, json, sys, tarfile, re, xml.etree.ElementTree as ET

sources = {
    'si.tgz': ('https://registry.npmjs.org/simple-icons/-/simple-icons-16.41.0.tgz', '1c3449241d3069e6cdb778f64477ac7e4ebc5fff3e315a46b06d5386eceb42c1'),
    'icons-static-svg.tgz': ('https://registry.npmjs.org/@lobehub/icons-static-svg/-/icons-static-svg-1.107.0.tgz','c3f6dd8001621c8e576f2b718cb0a2cea5ea988118b17b80d6a9fc95ee4ab225'),
    'ant-design.tgz': ('https://registry.npmjs.org/@iconify-json/ant-design/-/ant-design-1.2.9.tgz','d6351e677f9e51b7a15cf0702a0c151e5c663ec8a053ebf2aa79743ddf0438e2'),
    'lobe-license': ('https://raw.githubusercontent.com/lobehub/lobe-icons/979a584b5e04a0354532c3ec296092ce57d9a9c9/LICENSE','add9d7531d1b21646317a8958e38fc727506fa39d24bdecb44154d943c82753a'),
    'ant-license': ('https://raw.githubusercontent.com/ant-design/ant-design-icons/master/LICENSE','5d367fb0a07340571542eb4ee8eb1add62d37b71bad6786a57c2e9a86bf76c70'),
}
# Each row is a source slug, display name, and optional additional search aliases.
simple = """
1panel 1Panel 服务器面板
alist AList 网盘挂载
alibabacloud 阿里云 Aliyun Alibaba Cloud
alibabadotcom 阿里巴巴国际站 Alibaba
aliexpress 全球速卖通 AliExpress
alipay 支付宝 zhifubao
antdesign Ant-Design 蚂蚁设计
antv AntV 可视化
apifox Apifox 接口调试
baidu 百度
bitcomet 比特彗星
bytedance 字节跳动 zijietiaodong
cocos Cocos 游戏引擎
codebuddy 腾讯云代码助手 CodeBuddy
csdn CSDN 开发者社区
dazhongdianping 大众点评 dianping
deepin 深度操作系统 深度系统
dify Dify 工作流
douban 豆瓣
doubanread 豆瓣阅读
gitcode GitCode 代码托管
gitee 码云 代码托管
harmonyos 鸿蒙系统 华为鸿蒙
huawei 华为 Huawei
juejin 稀土掘金
kuaishou 快手
luogu 洛谷
meituan 美团
mihoyo 米哈游
minimax MiniMax 稀宇科技
modelscope 魔搭社区
moonshotai 月之暗面
neteasecloudmusic 网易云音乐 wangyiyun
paddlepaddle 飞桨 百度
qq 腾讯QQ
qzone QQ空间
renren 人人网
sinaweibo 新浪微博 weibo
sogou 搜狗
taobao 淘宝
tencenthy 腾讯混元 hunyuan
tiktok 抖音 Douyin TikTok
wegame 腾讯WeGame
wondersharefilmora 万兴喵影 Filmora
xiaohongshu 小红书 REDnote xhs
zcool 站酷
zhihu 知乎
apachedolphinscheduler DolphinScheduler 海豚调度
apachedoris Apache-Doris 数据仓库
apacheecharts ECharts 数据可视化
apachekylin Apache-Kylin 数据分析
apacherocketmq RocketMQ 消息队列
tidb TiDB PingCAP 数据库
"""
lobe = """
ai302 302.AI 模型聚合
ai360 360智脑 360AI
aihubmix AIHubMix
baai 智源研究院
baichuan 百川智能
baiducloud 百度智能云
bailian 阿里云百炼
bilibiliindex 哔哩哔哩Index B站大模型
bocha 博查搜索
chatglm ChatGLM 智谱
cherrystudio Cherry-Studio 樱桃工作室
codeflicker CodeFlicker 快手
codegeex CodeGeeX 智谱代码助手
cogvideo CogVideo 智谱视频
cogview CogView 智谱绘画
coze 扣子
doc2x Doc2X 文档解析
doubao 豆包
fastgpt FastGPT 知识库
flowith Flowith
giteeai Gitee-AI 码云模力方舟
glmv GLM-V 智谱视觉
hailuo 海螺AI
higress Higress 云原生网关
huaweicloud 华为云
iflytekcloud 讯飞开放平台 科大讯飞
infinigence 无问芯穹
internlm 书生浦语
jimeng 即梦AI
kimi Kimi 月之暗面
kling 可灵AI 快手
kolors 可图 快手
kwaikat KAT 快手大模型
kwaipilot 快手编程助手
ling 蚂蚁百灵
longcat LongCat 美团
lovart Lovart 设计智能体
manus Manus
metagpt MetaGPT
monica Monica
newapi New-API 模型网关
pixverse PixVerse 爱诗科技
ppio 派欧云
qingyan 智谱清言
qiniu 七牛云
qoder Qoder 阿里代码助手
rwkv RWKV
sensenova 商汤日日新
siliconcloud 硅基流动 SiliconFlow
skywork 天工超级智能体
sophnet 算能云
spark 讯飞星火 科大讯飞
stepfun 阶跃星辰
streamlake StreamLake 快手
sub2api Sub2API
tencent 腾讯
tencentcloud 腾讯云
tiangong 天工大模型
trae Trae 字节跳动
tripo Tripo 3D生成
vidu Vidu 生数科技
volcengine 火山引擎
wenxin 文心一言 百度
workbuddy WorkBuddy 腾讯
xiaomimimo 小米MiMo
xinference Xinference 推理框架
youmind YouMind
yuanbao 腾讯元宝
zeroone 零一万物
zhipu 智谱AI Z.ai
"""
ant = """
dingtalk-outlined 钉钉 dingding
wechat-work-filled 企业微信 WeCom
aliwangwang-filled 阿里旺旺
yuque-filled 语雀
ant-cloud-outlined 蚂蚁云
"""

src = Path(sys.argv[1])
out = Path(sys.argv[2])
base = Path(sys.argv[3] if len(sys.argv)>3 else 'web/brands.js').read_text()
existing = json.JSONDecoder().raw_decode(base[base.index('['):])[0]
ids = {a['id'] for a in existing}
paths = {a['path'] for a in existing}
names = {a['name'].casefold() for a in existing}
out.mkdir(exist_ok=True,parents=True)
notes = ['# 国内常用软件矢量图标来源','',
         '沿用品牌轮廓，按 Aura 玻璃主题重新配色。来源为 Simple Icons 16.41.0（汇编 CC0，详见 brands-LICENSE.md 和 brands-DISCLAIMER.md）、Lobe Icons 1.107.0（MIT）以及 Iconify 打包的 Ant Design Icons 1.2.9（MIT）。品牌权利归相应权利人，汇编许可不代表全部商标获授权。对应图标路径来自各包内 icons/slug.svg 或 icons.json 的同名条目。','']
for name,(url,digest) in sources.items():
    if hashlib.sha256((src/name).read_bytes()).hexdigest()!=digest: raise ValueError(name)
    notes.append(f'- [{name}]({url}) `{digest}`')
notes += ['','| 名称 | 包 | 源标识 | 单项来源和许可 |','|---|---|---|---|']
result=[]
for data,archive in [(simple,'si.tgz'),(lobe,'icons-static-svg.tgz'),(ant,'ant-design.tgz')]:
    with tarfile.open(src/archive) as tar:
        if archive=='si.tgz':
            meta={i['slug']:i for i in json.load(tar.extractfile('package/data/simple-icons.json'))}
        if archive=='ant-design.tgz':
            ad=json.load(tar.extractfile('package/icons.json'))
        for line in data.strip().splitlines():
            slug,name,*extra=line.split()
            name=name.replace('-',' ')
            id='brand-'+slug.removesuffix('-outlined').removesuffix('-filled')
            info='MIT'
            color=['8C7FFF','6FC5FF','66DCC9','F995C0','FABA71','9FB5FF'][len(result)%6]
            if archive=='si.tgz':
                m=meta[slug]
                color=m['hex']
                extra.append(m['title'])
                info=f"[来源]({m['source']}) "+m.get('license',{}).get('type','单项未列明')
            if archive=='ant-design.tgz':
                el=ET.fromstring(f'<svg viewBox="0 0 {ad["width"]} {ad["height"]}">'+ad['icons'][slug]['body']+'</svg>')
            else:
                el=ET.fromstring(tar.extractfile('package/icons/'+slug+'.svg').read())
            nodes=[e for e in el.iter() if e.tag.split('}')[-1]=='path']
            assert not any('transform' in e.attrib or e.tag.split('}')[-1] in ('circle','rect','ellipse','use','mask') for e in el.iter()), slug
            assert len(nodes)==1 or all(e.get('d','').startswith('M') for e in nodes), slug
            d=' '.join(e.attrib['d'] for e in nodes)
            assert re.fullmatch(r'[MmLlCcSsQqTtAaZzHhVvEe0-9.,+\s-]+',d),slug
            if d in paths or id in ids or name.casefold() in names:
                print('Skip duplicate',slug)
                continue
            names.add(name.casefold());ids.add(id);paths.add(d)
            obj=dict(id=id,name=name,category='国内软件',aliases=' '.join([slug,*extra]),color='#'+color,path=d)
            if el.get('viewBox')!='0 0 24 24':obj['viewBox']=el.get('viewBox')
            if any(e.get('fill-rule')=='evenodd' for e in [el,*nodes]):obj['rule']='evenodd'
            result.append(obj)
            notes.append(f'| {name} | {archive} | {slug} | {info} |')
for file in ['lobe-license','ant-license']:
    notes.extend(['','## '+file,'','```',(src/file).read_text().strip(),'```'])
(out/'china-vectors.json').write_text(json.dumps(result,ensure_ascii=False,separators=(',',':'))+'\n')
(out/'cn-vectors.md').write_text('\n'.join(notes)+'\n')
print('Generated',len(result),'unique icons')
