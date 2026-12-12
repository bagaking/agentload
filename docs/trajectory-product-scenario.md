# Trajectory 知识工作区

## 从一次失败查到原始证据

以再次排查 Proxy 为例。示例只演示操作方式，机器上没有相应记录时须诚实显示空态。

- 菜单栏默认打开“在线”。底部“知识”适合快速搜索，地址为 `/?view=knowledge&lang=zh`。
- 在 Dashboard 工作台，“轨迹”用于查会话和阅读时间线，“知识库”用于查知识记录
  和实体，两者都需要当前实例凭据且由用户开启内容访问。“实时”可独立查看负载。
  缺少凭据时从本地应用打开，直接地址和分享的事件 ID 都不会授予访问权限。
- 关闭内容访问后无法再读取内容或标注。原有私有数据的保留规则见
  [轨迹需求](trajectory-requirements.md#目标与边界)。

以下操作以菜单栏“知识”页为例。

1. 打开“知识”，输入 `Proxy`、`tool:exec_command` 或 `skill:proxy-debugger`，
   按 Enter 或点击“搜索”提交。输入期间不反复发送查询，后台回溯不自动重查当前词。
   结果来自本地服务。同一 Session 的命中聚为一条会话，默认匹配数留空。
   命中片段是结果主体，关键词高亮。会话标题与 Agent 为辅助信息。
2. 选择命中，默认在“过程”打开该记录及前后文，不先展示与命中无关的最后动作。
   “详情”和“关系”保留进一步查看入口，工具回执成功不显示成任务成功。
3. 在“过程”阅读请求、调用、回执和摘要，展开行号、offset、digest、event ID
   或原始字节。片段超过预算时提供前后续读，不假装完整历史。
4. 读 Context 时区分 archive、actual_input、workspace 和 query_window。
   历史里存在约束不等于某次模型实际收到它。输入成员没有证据时显示 unknown。
   压缩里程碑可回到前后观察分段。
5. 按需打开“关系”。图围绕当前真实记录，边保留原生类型、来源及解析状态。
   选择节点回到对应的原始事件。越窗、缺失及歧义边可见。
6. 查询 `in:knowledge kind:candidate` 或 `in:knowledge kind:counterexample`，
   查看候选、来源、提取规则及支持或反驳的证据。`state:withdrawn` 筛选已撤回的记录，
   可与种类条件 `kind:candidate` 组合。
7. 返回经历列表保留查询。不存在的词显示无匹配与覆盖范围，不保留旧结果冒充命中。

## 交互契约

- 搜索编译成同一 Go 服务选择器。帮助展示支持的条件，未知字段与不支持组合报错。
- 首屏只放问题、行动和相关记录，不堆实体分类、全图数量与术语说明。
- 搜索等待显示实际已用时间与取消操作。超过请求预算显示“搜索超时”和明确重试入口。
  不把超时显示为无命中，不用循环刷新维持永久加载状态。
- 结果行以会话标题定位任务、以高亮原句说明命中，并明确标注“查看前后文”。
  Popover 默认请求 4 个会话，工作台轨迹列表请求 20 个，按服务游标继续读取。
  空词列表直接展示已观测的会话元信息，原文在用户打开会话时按需读取。
- 普通词搜索不要求掌握选择器语法。高级条件收起，检索覆盖历史归档。
  默认显示本页返回的记录数，精确匹配数与总数仅在显式计数后显示。
  索引仍在准备时展示已完成与已知来源数，区分未覆盖与未命中。关闭页面后后台继续处理。
- 项目归属只来自已观测证据。只有 command hint、没有解析日志或缺少 cwd 时，
  保留未归属状态，不根据名称、时间邻近或其他会话补造项目。
- 阅读详情时暂停列表的自动查询刷新。返回列表保留查询并重新读取结果，
  请求失败不能留下无法恢复的空白加载状态。历史回溯继续由后台服务推进。
- 选择、查询与来源保持一致。请求取消、旧响应和分页不会覆盖新的选择。
- 键盘支持 Enter 提交搜索、Escape 取消或清除、Tab 选择结果、标签切换、证据和返回。
- 图按需加载，稳定有界，不持续运行力导向布局。状态有文字表达，不能只靠颜色。
- en/zh/ja、深浅主题和 430px 窄 Popover 可用，无横向溢出。
- 原文当作文本显示，不执行 HTML、命令或外部链接抓取。
- 资源、movement、Token 和公开诊断的语义保持独立。

## 给 Agent 的使用方式

`agentload --skill` 输出内嵌的使用说明，`agentload --skill --dir DIR` 将其原子安装到
`DIR/agentload/SKILL.md`。是否启用内容访问由用户决定。Agent 应先确认访问已开启，
再通过当前运行的本地应用检索。搜索和标注都不会执行历史中的操作。

1. 用任务名词、工具名或报错文字查询。`recall` 组合一页命中会话与同词的有效
   知识记录。`--workspace .` 只筛选工作目录位于当前目录或其子目录的会话。
   知识记录仍按同词跨项目检索。工作目录缺失的会话会留下覆盖缺口。
2. 从命中原句取得会话和事件 ID。检查候选、验证、反例及其适用范围，回到原文
   核对工具调用与回执。需要精确总数时单独用 `--count`，它只覆盖已授权、已准备
   范围。无命中且覆盖不全时，只能说“当前未找到”。
3. 使用返回的 `next` 延续同一查询。切换计数模式或遇到来源变更时重新查询。
   如需跟踪新观察，从支持订阅的查询取得 `watch_cursor`，用相同条件调用
   `watch`。分页和订阅游标不能混用，`workspace` 查询不支持订阅。
4. 需要沉淀经验时，用当前会话的原始事件作为来源，通过 `traj annotate`
   记录观察、候选、验证或反例。验证和反例指向已有候选，可提供 `target_session_id`
   重建指定会话中的候选。字段、请求预算及错误见
   [API Reference](api-reference.md#trajectory-content-api)。

```bash
agentload traj recall Proxy --workspace . --format json
agentload traj query sessions --text Proxy --count --format json
agentload traj query knowledge --session SESSION_ID --state active --format json
agentload traj get KNOWLEDGE_ID --session SESSION_ID --format json
agentload traj get EVENT_ID --around 3 --raw --format json
agentload traj query events --tool exec_command --format json
agentload traj watch events --tool exec_command --cursor WATCH_CURSOR --format ndjson
```

## 知识记录与限制

知识记录 kind 分为 observation、candidate、verification、counterexample。
state 分为 active、withdrawn。原生来源状态、记录状态和验证适用范围分开。
验证/反证是独立记录。一次成功不让候选自动成为通用结论。

自动候选保留确定性规则版本与绑定的行动/回执，明确因果和任务完成未证明。
显式笔记可补充当时未记录的判断及 configuration、environment、version、
evaluation_refs、artifact_refs。未提供的值留白，不用当前文件补历史事实。
来源被修改或撤回时，派生候选消失或读取失效，笔记显示来源缺口。

局部关系图只表达有原生证据的关系。完整模型输入、
历史 Git Diff/产物快照、任务级 Review Digest、实验回放和全量 Dashboard 图谱
属于单独的未来范围。

存储、迁移、权限与证据保留要求见[轨迹需求](trajectory-requirements.md#存储与维护)。
容量与查询性能属于独立验收目标，不能从搜索可用或已显示部分结果推断达标。

## 验收要求

验收路径包含真实 query → 经历 → 详情/过程/Context/关系/知识 → 原始来源 → 返回。
工具与 Skill 条件、限定经验和反证、来源失效、权限关闭、键盘、三语言、
深浅主题及窄窗口均须经过真实服务夹具验证。生产构建须通过语言包校验与 Go 测试。

性能目标为内容已就绪时原生 Popover 展开至有意义首绘 ≤150 ms，空闲 CPU <1%。
两项都须在真实应用测量，网页测试结果只能证明网页行为。环境无法自动验证时，
验收记录应标明未验证，不要求用户手工开合或计时。其他可自动执行的检查继续进行。
