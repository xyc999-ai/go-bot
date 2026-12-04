# 长期记忆改为运行时背景快照

日期：2026-11-28。状态：已实现并验证。

## 目标与范围

system 只放固定行为规范和记忆使用说明。USER.md 的用户事实/偏好及 MEMORY.md 的 Agent notes 通过现有 runtime-context 用户角色快照提供，明确为历史背景，当前请求优先，不作为新的执行任务。保留现有账户共享存储、字符限制、memory 工具、权限与历史检索，不新增记忆服务、版本字段或客户端界面。

## 组装方式

1. 从 renderPresetPrompt 移除记忆条目，保留 memory:instruction 固定说明。
2. NativeFactory 的运行时上下文源每步读取当前账户记忆，将 memory:user、memory:notes 转为 RuntimeContextSection，来源均为 builtin:memory；与其他运行时资料合并。
3. 复用现有快照机制：内容相同时不重复追加；修改时追加替代快照；删除最后条目时撤回对应 section；压缩后当前快照已不在模型视图中时重新提供。记忆更新不再触发 system 消息改写。
4. 快照仍写入原有 v4 事件日志并经已有 checkpoint 提交，不改变日志结构。旧日志不重写：恢复后的下一步骤用新的固定 system 替换当前系统消息，并从当前记忆文件生成运行时快照。

每次读取遇到无效记忆文件，维持已有的记录警告、保留文件、继续使用其他有效记忆的行为。文件内容不因注入失败而被覆盖。原有 runtime provider 错误仍阻止该步骤调用模型。

## Preset 边界

| 配置 | 控制内容 |
| --- | --- |
| PromptSections / memory:instruction、builtin:memory | system 中的固定记忆说明 |
| RuntimeSources / memory:user、memory:notes、builtin:memory | 实际记忆条目 |
| Persona.IncludeRuntimeContext=false | 关闭运行时上下文及对应读取，包括记忆 |
| Tools / memory | 是否可调用记忆写入工具，与读取背景独立 |

Persona.Complete 仍只决定 system 是否使用完整替代提示词，不额外关闭运行时资料；需要关闭记忆背景时使用上述现有 RuntimeSources 配置。内置 Standard、Space Agent 和后台个人 Agent 默认继续共享同一账户记忆。已有通过 PromptSections 排除记忆内容的自定义 preset，需要把内容筛选迁到 RuntimeSources；不增加旧字段与新字段的双重隐式规则。

## 更新、删除与压缩

当前文件是有效记忆的来源。新快照声明覆盖旧的 runtime-context 快照；历史对话、工具回执和既有摘要保留其日志语义，不宣称删除记忆会抹除对话历史。

自动上下文压力压缩和模型溢出后的重试都可能在同一步把刚提供的 runtime-context 压缩掉。压缩成功后，在重试模型前恢复当前运行时快照；不能只在下一步骤恢复。手动压缩后的下一轮、恢复会话和 fork 继续通过相同上下文源读取最新文件。

## 验证与交付

- 检查实际模型请求：固定规则仍在 system，记忆正文只在 runtime-context；写入后的同轮下一步立即可见。
- 覆盖替换、删除至空、无变化不重复追加、恢复、fork、手动压缩、压力压缩及溢出重试。
- 验证 preset 的用户记忆/Agent notes 独立筛选、关闭运行时读取，以及记忆工具与记忆注入相互独立。
- Docker 验证同轮写入、跨会话共享、Host 替换后读取及账户隔离，并保留既有历史检索测试。
- 执行 make test vet check 及相关 race 检查；不需要调用真实收费模型，不改客户端版本或构建号。

实现位置：harness/assembly/native_preset.go、native_runtime.go，harness/agent/native_compaction.go、native_pressure.go 及相应测试；同步更新记忆设计和协议说明。

2026-11-28 验证结果：

- `make test vet check` 全部通过。
- assembly、agent、memory、Host 的记忆、preset、运行时上下文和相关压缩定向 race 检查通过。
- 更新 Host 镜像后，`TestDockerMemoryAndHistoryRebuild` 实际执行通过，覆盖同轮可见、跨会话共享、Host 重建、历史召回和账户隔离。
- 使用本地模型替身检查实际组装请求与 Docker 内的模型 HTTP 请求；未调用收费模型。`git diff --check` 通过。
