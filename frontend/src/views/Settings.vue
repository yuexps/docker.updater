<template>
  <div class="view-fade-in flex flex-col h-full overflow-hidden">
    <!-- Page Header -->
    <div class="shrink-0 px-3 md:px-5 lg:px-6 pt-3 md:pt-4 lg:pt-5 pb-3 md:pb-4 select-none bg-canvas-parchment">
      <div class="flex flex-col gap-2 sm:flex-row sm:items-baseline sm:justify-between">
        <div class="flex items-baseline space-x-3">
          <h1 class="text-[28px] font-semibold tracking-tight text-slate-800 apple-headline">设置</h1>
          <span class="text-[12px] text-body-muted transition-all duration-300 select-none"
            :class="showFeedback ? 'opacity-100 translate-x-0' : 'opacity-0 -translate-x-1 pointer-events-none'">
            {{ feedbackText }}
          </span>
        </div>
      </div>
    </div>

    <!-- 页面内容 -->
    <div class="flex-1 min-w-0 overflow-y-auto px-3 md:px-5 lg:px-6 pb-24">
      <!-- Configuration Cards stack -->
      <div class="space-y-6">

        <!-- Card 1: 外观 -->
        <div
          class="apple-card rounded-lg p-5 sm:p-6 flex flex-col gap-4 hover:border-primary/30 hover:shadow-[0_12px_28px_rgba(0,0,0,0.02)] transition-all duration-300 bg-white">
          <div class="flex flex-col gap-1.5">
            <div class="text-[16px] font-bold text-slate-800 tracking-tight leading-snug">外观</div>
            <div class="text-[13px] text-body-muted leading-relaxed">
              默认跟随系统深色模式；飞牛桌面自身的明暗设置不会传给本应用，需要单独选。
            </div>
          </div>
          <n-radio-group v-model:value="themeMode" name="themeMode" size="medium" @update:value="applyThemeMode">
            <n-radio-button value="auto">跟随系统</n-radio-button>
            <n-radio-button value="light">浅色</n-radio-button>
            <n-radio-button value="dark">深色</n-radio-button>
          </n-radio-group>
        </div>

        <!-- Card 2: Auto Check & Update Config -->
        <div
          class="apple-card rounded-lg p-5 sm:p-6 flex flex-col gap-4 hover:border-primary/30 hover:shadow-[0_12px_28px_rgba(0,0,0,0.02)] transition-all duration-300 bg-white">
          <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            <div class="min-w-0 flex-1">
              <div class="text-[16px] font-bold text-slate-800 tracking-tight leading-snug">镜像更新检测频率</div>
              <div class="text-[13px] text-body-muted mt-1.5 leading-relaxed">自定义后台自动检测容器镜像新版本的执行间隔频率。</div>
            </div>
            <div class="flex items-center gap-2 shrink-0 mt-3 sm:mt-0">
              <n-input-number v-model:value="settings.check_value" :min="1" @update:value="autoSaveSettings" />
              <n-select v-model:value="settings.check_type" :options="checkTypeOptions"
                style="width: 82px; min-width: 82px" @update:value="autoSaveSettings" />
            </div>
          </div>

          <div
            class="border-t border-hairline pt-4 flex flex-col gap-3">
            <div class="flex items-start justify-between gap-4">
              <div class="min-w-0 flex-1">
                <div class="text-[14px] font-bold text-slate-700 leading-snug">自动更新容器</div>
                <div class="text-[12px] text-body-muted mt-1 leading-relaxed">定时检测到新版本时，自动为选中的容器执行升级。</div>
              </div>
              <div class="shrink-0 pt-0.5">
                <n-switch v-model:value="settings.auto_update_enabled" @update:value="autoSaveSettings" />
              </div>
            </div>

            <div v-if="settings.auto_update_enabled">
              <n-select
                v-model:value="settings.auto_update_whitelist"
                multiple
                filterable
                clearable
                placeholder="选择需要自动更新的容器..."
                :options="containerOptions"
                @update:value="autoSaveSettings"
              />
            </div>
          </div>

            <div
              class="border-t border-hairline pt-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0 flex-1">
                <div class="text-[14px] font-bold text-slate-700 leading-snug">镜像发布页链接</div>
                <div class="text-[12px] text-body-muted mt-1 leading-relaxed">点击容器卡片镜像名右侧外链图标时打开的目标页面，按镜像自带的标签推导。</div>
              </div>
              <div class="shrink-0 mt-1 sm:mt-0">
                <n-select v-model:value="settings.source_link_mode" :options="sourceLinkOptions"
                  style="width: 172px" @update:value="autoSaveSettings" />
              </div>
            </div>

            <div
              class="border-t border-hairline pt-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0 flex-1">
                <div class="text-[14px] font-bold text-slate-700 leading-snug">按 digest 反查版本号</div>
                <div class="text-[12px] text-body-muted mt-1 leading-relaxed">
                  镜像自身没写版本标签时，去源端找指向同一个 digest 的版本 tag（如 easytier:latest → v1.2.2）。
                  需要镜像源支持 tags 列表，首次扫描会慢 1~2 秒，结果按 digest 缓存。
                </div>
              </div>
              <div class="shrink-0 mt-1 sm:mt-0">
                <n-switch v-model:value="settings.tag_lookup_enabled" @update:value="autoSaveSettings" />
              </div>
            </div>
        </div>

        <!-- Card 3.7: Notification Settings -->
        <div
          class="apple-card rounded-lg p-5 sm:p-6 hover:border-primary/30 hover:shadow-[0_12px_28px_rgba(0,0,0,0.02)] transition-all duration-300 bg-white flex flex-col gap-4">
          <div class="flex items-start justify-between gap-4">
            <div class="min-w-0 flex-1">
              <div class="text-[16px] font-bold text-slate-800 tracking-tight leading-snug">通知服务</div>
              <div class="text-[13px] text-body-muted mt-1.5 leading-relaxed">在后台静默检测到更新或自动更新容器操作完成时发送通知报告。</div>
            </div>
            <div class="shrink-0 pt-0.5">
              <n-switch v-model:value="settings.notify_enabled" @update:value="autoSaveSettings" />
            </div>
          </div>

          <!-- Notification Config Form：多渠道列表 -->
          <div v-if="settings.notify_enabled" class="mt-2 flex flex-col gap-4 border-t border-hairline pt-4">
            <!-- 通知类型：沿用原版两类 -->
            <div>
              <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-2">通知类型</label>
              <n-radio-group v-model:value="settings.notify_type" name="notify_type" size="medium" @update:value="autoSaveSettings">
                <n-radio-button value="email">邮件通知 (SMTP)</n-radio-button>
                <n-radio-button value="webhook">Webhook 推送</n-radio-button>
              </n-radio-group>
            </div>

            <div v-if="settings.notify_type === 'webhook'" class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <div class="text-[14px] font-bold text-slate-700">推送渠道</div>
                <div class="text-[12px] text-body-muted mt-1 leading-relaxed">可同时开启多条，例如 Telegram 与企业微信应用一起推。</div>
              </div>
              <n-button size="tiny" round secondary
                class="active-scale shrink-0 bg-surface-pearl border border-divider-soft text-slate-700 font-medium"
                @click="addNotifyTarget">
                添加渠道
              </n-button>
            </div>

            <div v-if="settings.notify_type === 'webhook'" class="flex flex-col gap-3">
              <div v-for="(t, i) in settings.notify_targets" :key="i"
                class="rounded-xl border border-hairline p-3.5 bg-slate-50/40 flex flex-col gap-3">
                <div class="flex items-center gap-2.5">
                  <n-select v-model:value="t.platform" :options="webhookPlatformOptions" size="small" class="flex-1 min-w-0"
                    @update:value="() => onNotifyTargetPlatformChange(t)" />
                  <div class="flex items-center gap-1.5 shrink-0 select-none">
                    <span class="text-[11px] text-body-muted">启用</span>
                    <n-switch v-model:value="t.enabled" size="small" @update:value="autoSaveSettings" />
                  </div>
                  <n-button size="tiny" type="error" ghost round class="shrink-0 active-scale" @click="removeNotifyTarget(i)">
                    删除
                  </n-button>
                </div>

                <div v-if="t.platform === 'email'" class="text-[12px] text-body-muted">
                  使用下方 SMTP 邮件配置发送，这里不用再填。
                </div>

                <div v-else-if="t.platform === 'wecomapp'" class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                  <n-input v-model:value="t.wecom_corpid" size="small" placeholder="corpid（ww********）" @blur="autoSaveSettings" />
                  <n-input v-model:value="t.wecom_secret" size="small" type="password" show-password-on="click"
                    placeholder="应用 Secret" @blur="autoSaveSettings" />
                  <n-input v-model:value="t.wecom_agentid" size="small" placeholder="AgentId（如 1000002）" @blur="autoSaveSettings" />
                </div>

                <div v-else class="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
                  <n-input v-model:value="t.url" size="small" class="sm:col-span-3" :placeholder="targetUrlPlaceholder(t.platform)"
                    @blur="autoSaveSettings" />
                  <n-select v-model:value="t.method" size="small" :options="webhookMethodOptions"
                    @update:value="autoSaveSettings" />
                </div>

                <details class="text-[12px]">
                  <summary class="cursor-pointer text-slate-500 select-none">自定义推送内容（留空用内置模板）</summary>
                  <div class="mt-2 flex flex-col gap-2">
                    <n-input v-model:value="t.template" type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" size="small"
                      placeholder="升级完成通知模板，占位符 {container_name} {action_type} {status} {time} {logs}"
                      @blur="autoSaveSettings" />
                    <n-input v-model:value="t.template_check" type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" size="small"
                      placeholder="发现新版本通知模板，占位符同上" @blur="autoSaveSettings" />
                  </div>
                </details>

                <div class="flex items-center justify-end">
                  <n-button size="tiny" round secondary
                    class="active-scale bg-surface-pearl border border-divider-soft text-slate-700 font-medium"
                    :loading="testingTargetIndex === i" @click="testNotifyTarget(t, i)">
                    发送测试
                  </n-button>
                </div>
              </div>

              <div v-if="!settings.notify_targets || settings.notify_targets.length === 0"
                class="text-center py-6 text-body-muted text-[12px] bg-slate-50/20 rounded-xl border border-dashed border-hairline select-none">
                还没有渠道，点右上角「添加渠道」
              </div>
            </div>

            <!-- SMTP 配置：列表里有邮件渠道时才显示 -->
            <div v-if="settings.notify_type === 'email'" class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div class="sm:col-span-2">
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">邮件服务商</label>
                <n-select v-model:value="smtpProvider" :options="providerOptions" @update:value="onProviderChange" />
              </div>
              <div>
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">SMTP 服务器</label>
                <n-input v-model:value="settings.smtp_host" placeholder="例如: smtp.qq.com" class="rounded-lg"
                  :disabled="smtpProvider !== 'custom'" @blur="autoSaveSettings" />
              </div>
              <div>
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">SMTP 端口</label>
                <n-input v-model:value="settings.smtp_port" placeholder="例如: 465 或 587" class="rounded-lg"
                  :disabled="smtpProvider !== 'custom'" @blur="autoSaveSettings" />
              </div>
              <div>
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">发件人账号 / 邮箱</label>
                <n-input v-model:value="settings.smtp_username" placeholder="请输入发件邮箱账号" class="rounded-lg"
                  @blur="autoSaveSettings" />
              </div>
              <div>
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">授权码 / 密码</label>
                <n-input v-model:value="settings.smtp_password" type="password" show-password-on="click"
                  placeholder="请输入授权码或密码" class="rounded-lg" @blur="autoSaveSettings" />
              </div>
              <div>
                <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">接收者邮箱（多个用逗号分隔）</label>
                <n-input v-model:value="settings.smtp_to" placeholder="接收邮箱，多个用逗号分隔" class="rounded-lg"
                  @blur="autoSaveSettings" />
              </div>
              <div class="sm:col-span-2 flex items-center justify-between gap-6">
                <div class="flex items-center gap-2">
                  <span class="text-[13px] text-slate-600 font-medium">启用 SSL 加密</span>
                  <n-switch v-model:value="settings.smtp_ssl" :disabled="smtpProvider !== 'custom'"
                    @update:value="autoSaveSettings" />
                </div>
              </div>
            </div>

            <div v-if="settings.notify_type === 'webhook'" class="text-[11px] text-body-muted leading-relaxed">
              支持占位变量：
              <code class="text-primary font-mono font-bold bg-slate-50 border border-hairline px-1 rounded">{container_name}</code>（容器名）、
              <code class="text-primary font-mono font-bold bg-slate-50 border border-hairline px-1 rounded">{action_type}</code>（容器升级/回滚恢复/可用版本更新提醒）、
              <code class="text-primary font-mono font-bold bg-slate-50 border border-hairline px-1 rounded">{status}</code>（执行成功/执行失败/发现新版本）、
              <code class="text-primary font-mono font-bold bg-slate-50 border border-hairline px-1 rounded">{time}</code>（执行时间）、
              <code class="text-primary font-mono font-bold bg-slate-50 border border-hairline px-1 rounded">{logs}</code>（日志/更新明细）。
            </div>
          </div>
        </div>


        <!-- Card 4: Private Registry Credentials Management -->
        <div
          class="apple-card rounded-lg p-5 sm:p-6 hover:border-primary/30 hover:shadow-[0_12px_28px_rgba(0,0,0,0.02)] transition-all duration-300 bg-white flex flex-col gap-5">
          <!-- Card Header (Title & Button in one row) -->
          <div class="flex flex-col gap-1.5">
            <div class="flex items-center justify-between gap-4">
              <div class="text-[16px] font-bold text-slate-800 tracking-tight leading-snug">仓库凭证</div>
              <n-button secondary circle size="small"
                class="active-scale bg-surface-pearl border border-divider-soft text-slate-700 font-semibold shrink-0"
                title="添加仓库凭证"
                @click="openAddRegistryModal">
                <template #icon>
                  <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
                    stroke-linecap="round" stroke-linejoin="round">
                    <line x1="12" y1="5" x2="12" y2="19"></line>
                    <line x1="5" y1="12" x2="19" y2="12"></line>
                  </svg>
                </template>
              </n-button>
            </div>
            <div class="text-[13px] text-body-muted leading-relaxed">配置镜像源仓库（如阿里云、自建 Harbor 等）的认证账号，用于拉取和比对私有镜像。</div>
          </div>

          <!-- Credentials List -->
          <div>
            <div v-if="registries.length > 0" class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
              <div v-for="r in registries" :key="r.id"
                class="flex items-center justify-between p-3.5 bg-slate-50/40 hover:bg-slate-50 border border-hairline rounded-xl transition-all duration-200">
                <div class="min-w-0 flex-1 pr-3">
                  <div class="text-[14px] font-semibold text-slate-800 break-all leading-tight" :title="r.registry">{{
                    r.registry }}</div>
                  <div class="text-[12px] text-body-muted mt-1.5 font-mono">用户名: <span
                      class="text-slate-600 font-sans font-medium">{{ r.username }}</span></div>
                </div>
                <div class="flex items-center gap-2 shrink-0">
                  <n-button size="tiny" round class="active-scale text-[11px] font-medium" @click="editRegistry(r)">
                    编辑
                  </n-button>
                  <n-button size="tiny" type="error" ghost round class="active-scale text-[11px] font-medium"
                    @click="deleteRegistry(r.id)">
                    删除
                  </n-button>
                </div>
              </div>
            </div>

            <div v-else
              class="text-center py-8 text-body-muted text-[13px] bg-slate-50/20 rounded-xl border border-dashed border-hairline select-none flex flex-col items-center justify-center">
              暂未配置任何仓库凭证
            </div>
          </div>
        </div>

        <!-- Card 4: Registry Mirrors -->
        <div
          class="apple-card rounded-lg p-5 sm:p-6 hover:border-primary/30 hover:shadow-[0_12px_28px_rgba(0,0,0,0.02)] transition-all duration-300 bg-white flex flex-col gap-5">
          <!-- Card Header (Title & Button in one row) -->
          <div class="flex flex-col gap-1.5">
            <div class="flex items-center justify-between gap-4">
              <div class="text-[16px] font-bold text-slate-800 tracking-tight leading-snug">镜像加速源</div>
              <div class="flex items-center gap-2 shrink-0">
                <n-button size="tiny" round secondary
                  class="active-scale bg-surface-pearl border border-divider-soft text-slate-700 font-medium text-[12px]"
                  :loading="addingAllMirrors" title="把内置的常用镜像源一次性全部加入"
                  @click="addAllRecommendedMirrors">
                  一键添加常用源
                </n-button>
                <n-button secondary circle size="small"
                  class="active-scale bg-surface-pearl border border-divider-soft text-slate-700 font-semibold shrink-0"
                  title="添加镜像加速源"
                  @click="openMirrorModal">
                  <template #icon>
                    <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
                      stroke-linecap="round" stroke-linejoin="round">
                      <line x1="12" y1="5" x2="12" y2="19"></line>
                      <line x1="5" y1="12" x2="19" y2="12"></line>
                    </svg>
                  </template>
                </n-button>
              </div>
            </div>
            <div class="text-[13px] text-body-muted leading-relaxed">配置当前应用的 DockerHub 及 GHCR 镜像加速源。</div>
          </div>

          <div class="flex flex-col gap-3">
            <!-- Temporary Mirrors List -->
            <div v-if="allMirrorsList.length > 0"
              class="border border-hairline rounded-xl overflow-hidden divide-y divide-hairline bg-slate-50/5">
              <div v-for="(m, idx) in allMirrorsList" :key="idx"
                class="flex items-center justify-between p-3.5">
                <div class="flex items-center min-w-0 pr-4">
                  <n-tag v-if="m.type === 'dockerhub'" size="small" type="info" round class="mr-2 shrink-0 font-mono font-semibold">DockerHub</n-tag>
                  <n-tag v-else size="small" type="success" round class="mr-2 shrink-0 font-mono font-semibold">GHCR</n-tag>
                  <span class="text-[13px] font-mono text-slate-700 break-all truncate">{{ m.url }}</span>
                </div>
                <n-button size="tiny" type="error" ghost round class="active-scale shrink-0"
                  @click="removeMirror(m.type, m.index)">
                  删除
                </n-button>
              </div>
            </div>
            <div v-else
              class="text-center py-6 text-body-muted text-[12px] bg-slate-50/20 rounded-xl border border-dashed border-hairline select-none flex flex-col items-center justify-center">
              暂未配置任何镜像加速源
            </div>
          </div>
        </div>

      </div>
    </div>

    <!-- Registry Credentials Modal -->
    <n-modal v-model:show="registryModalVisible" transform-origin="center">
      <div class="w-[90vw] max-w-115 bg-white rounded-lg border border-hairline p-6 shadow-xl relative select-none">
        <div class="text-[18px] font-bold text-slate-800 tracking-tight mb-4">
          {{ editingRegistryId ? '编辑仓库凭据' : '添加仓库凭据' }}
        </div>

        <div class="space-y-4 py-2">
          <div>
            <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">仓库域名</label>
            <n-input v-model:value="registryForm.registry" placeholder="例如: registry.cn-hangzhou.aliyuncs.com"
              class="rounded-lg" />
          </div>
          <div>
            <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">用户名</label>
            <n-input v-model:value="registryForm.username" placeholder="请输入用户名" class="rounded-lg" />
          </div>
          <div>
            <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">密码 / Token</label>
            <n-input v-model:value="registryForm.password" type="password" show-password-on="click"
              placeholder="请输入密码或 Token" class="rounded-lg" />
          </div>
        </div>

        <div class="flex items-center justify-end gap-3 mt-6">
          <n-button round class="active-scale px-5" @click="registryModalVisible = false">
            取消
          </n-button>
          <n-button type="primary" round class="active-scale px-5 font-semibold" :loading="submittingRegistry"
            @click="submitRegistry">
            保存凭据
          </n-button>
        </div>
      </div>
    </n-modal>

    <!-- Add Mirror Modal -->
    <n-modal v-model:show="mirrorModalVisible" transform-origin="center">
      <div class="w-[90vw] max-w-115 bg-white rounded-lg border border-hairline p-6 shadow-xl relative select-none">
        <div class="text-[18px] font-bold text-slate-800 tracking-tight mb-4">
          添加镜像加速源
        </div>

        <div class="space-y-4 py-2">
          <div>
            <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-2">镜像源类型</label>
            <n-radio-group v-model:value="newTempMirrorType" name="mirrorType" size="medium">
              <n-radio-button value="dockerhub">DockerHub</n-radio-button>
              <n-radio-button value="ghcr">GHCR</n-radio-button>
            </n-radio-group>
          </div>

          <div>
            <label class="text-[12px] font-semibold tracking-wider text-slate-500 block mb-1.5">加速源地址</label>
            <n-input v-model:value="newTempMirror"
              :placeholder="newTempMirrorType === 'dockerhub' ? '例如: https://docker.m.daocloud.io' : '例如: https://ghcr.nju.edu.cn'"
              class="rounded-lg" @keyup.enter="addTempMirror" />
          </div>

          <!-- 添加前先在本机实测连通性 -->
          <div class="flex items-center justify-between gap-3 rounded-xl border border-hairline px-3 py-2.5 bg-slate-50/40">
            <div class="min-w-0">
              <div class="text-[13px] font-medium text-slate-700">添加前先测试连通性</div>
            </div>
            <n-switch v-model:value="testMirrorBeforeAdd" class="shrink-0" />
          </div>

          <div v-if="mirrorTestError"
            class="text-[12px] text-rose-600 bg-rose-50 border border-rose-100 rounded-lg px-3 py-2 leading-relaxed break-all">
            测试未通过：{{ mirrorTestError }}
          </div>

          <div class="pt-1.5">
            <div class="text-[12px] font-semibold tracking-wider text-slate-500 mb-2">常用镜像源</div>
            <div class="flex flex-wrap gap-2">
              <button
                v-for="url in currentRecommendedMirrors"
                :key="url"
                class="px-2.5 py-1 text-[11px] font-mono rounded-lg border border-slate-200 hover:border-primary hover:text-primary bg-slate-50/50 hover:bg-primary-50/20 active:scale-95 transition-all cursor-pointer select-none"
                @click="newTempMirror = url"
              >
                {{ url.replace('https://', '') }}
              </button>
            </div>
          </div>
        </div>

        <div class="flex items-center justify-end gap-3 mt-6">
          <n-button round class="active-scale px-5" @click="mirrorModalVisible = false">
            取消
          </n-button>
          <n-button type="primary" round class="active-scale px-5 font-semibold" :loading="addingMirror"
            @click="addTempMirror">
            确定
          </n-button>
        </div>
      </div>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, h, watch } from 'vue'
import { NButton, NSwitch, NSelect, NInput, NInputNumber, NModal, useDialog, NRadioGroup, NRadioButton, NTag } from 'naive-ui'
import { useDockerStore } from '../stores/useDockerStore'
import {
  getSettingsApi,
  saveSettingsApi,
  testNotificationApi,
  getRegistriesApi,
  saveRegistryApi,
  deleteRegistryApi,
  type SettingsData,
  type RegistryItem,
  probeMirrorsApi,
  type MirrorProbeResult
} from '../api/settings'
import { message } from '../utils/discrete'

const dialog = useDialog()
const dockerStore = useDockerStore()

// 外观：跟随系统 / 浅色 / 深色（存 localStorage，App.vue 监听事件切换）
const themeMode = ref<string>(localStorage.getItem('wb_theme_mode') || 'auto')
const applyThemeMode = (mode: string) => {
  themeMode.value = mode || 'auto'
  localStorage.setItem('wb_theme_mode', themeMode.value)
  window.dispatchEvent(new Event('wb-theme-mode-change'))
}

const settings = ref<SettingsData>({
  auto_update_enabled: false,
  auto_update_whitelist: [],
  dockerhub_mirrors: [],
  ghcr_mirrors: [],
  check_type: 'day',
  check_value: 1,
  source_link_mode: 'release',
  tag_lookup_enabled: true,
  notify_enabled: false,
  notify_type: 'email',
  notify_targets: [],
  smtp_host: '',
  smtp_port: '465',
  smtp_username: '',
  smtp_password: '',
  smtp_ssl: true,
  smtp_to: '',
  smtp_subject_template: '',
  smtp_body_template: '',
  smtp_subject_template_check: '',
  smtp_body_template_check: '',
  webhook_url: '',
  webhook_method: 'POST',
  webhook_type: 'custom',
  wecom_corpid: '',
  wecom_corpsecret: '',
  wecom_agentid: '',
  webhook_template_custom: '',
  webhook_template_wechat: '',
  webhook_template_dingtalk: '',
  webhook_template_feishu: '',
  webhook_template_check_custom: '',
  webhook_template_check_wechat: '',
  webhook_template_check_dingtalk: '',
  webhook_template_check_feishu: ''
})

// 推送平台清单（企业微信应用 = 自建应用，走 corpid/secret/agentid，不是群机器人）
const webhookPlatformOptions = [
  { label: '企业微信应用（自建应用）', value: 'wecomapp' },
  { label: '企业微信群机器人', value: 'wechat' },
  { label: '钉钉群机器人', value: 'dingtalk' },
  { label: '飞书群机器人', value: 'feishu' },
  { label: 'Telegram Bot', value: 'telegram' },
  { label: 'Bark（iOS）', value: 'bark' },
  { label: 'Gotify', value: 'gotify' },
  { label: 'ntfy', value: 'ntfy' },
  { label: 'PushPlus', value: 'pushplus' },
  { label: 'Server酱', value: 'serverchan' },
  { label: 'WxPusher', value: 'wxpusher' },
  { label: 'PushDeer', value: 'pushdeer' },
  { label: 'Discord', value: 'discord' },
  { label: 'Slack', value: 'slack' },
  { label: '自定义 Payload', value: 'custom' }
]

// 各平台 URL 填写样例
const webhookUrlPlaceholder = computed(() => {
  const map: Record<string, string> = {
    wechat: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx',
    dingtalk: 'https://oapi.dingtalk.com/robot/send?access_token=xxx',
    feishu: 'https://open.feishu.cn/open-apis/bot/v2/hook/xxx',
    telegram: 'https://api.telegram.org/bot<BotToken>/sendMessage',
    bark: 'https://api.day.app/<你的Key>',
    gotify: 'https://你的gotify域名/message?token=<AppToken>',
    ntfy: 'https://ntfy.sh',
    pushplus: 'http://www.pushplus.plus/send',
    serverchan: 'https://sctapi.ftqq.com/<SendKey>.send',
    wxpusher: 'https://wxpusher.zjiecode.com/api/send/message',
    pushdeer: 'https://api2.pushdeer.com/message/push',
    discord: 'https://discord.com/api/webhooks/xxx',
    slack: 'https://hooks.slack.com/services/xxx'
  }
  return map[settings.value.webhook_type] || 'https://api.example.com/notify'
})

// 各平台 URL 填写样例（按平台取，渠道列表用）
const webhookMethodOptions = [
  { label: 'POST', value: 'POST' },
  { label: 'GET', value: 'GET' },
  { label: 'PUT', value: 'PUT' }
]

const targetUrlPlaceholder = (platform: string) => {
  const map: Record<string, string> = {
    wechat: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx',
    dingtalk: 'https://oapi.dingtalk.com/robot/send?access_token=xxx',
    feishu: 'https://open.feishu.cn/open-apis/bot/v2/hook/xxx',
    telegram: 'https://api.telegram.org/bot<BotToken>/sendMessage',
    bark: 'https://api.day.app/<你的Key>',
    gotify: 'https://你的gotify域名/message?token=<AppToken>',
    ntfy: 'https://ntfy.sh',
    pushplus: 'http://www.pushplus.plus/send',
    serverchan: 'https://sctapi.ftqq.com/<SendKey>.send',
    wxpusher: 'https://wxpusher.zjiecode.com/api/send/message',
    pushdeer: 'https://api2.pushdeer.com/message/push',
    discord: 'https://discord.com/api/webhooks/xxx',
    slack: 'https://hooks.slack.com/services/xxx'
  }
  return map[platform] || 'https://api.example.com/notify'
}

// 列表里是否有邮件渠道（决定是否显示 SMTP 表单）
const hasEmailTarget = computed(() => {
  return (settings.value.notify_targets || []).some((t: any) => t.platform === 'email')
})

const testingTargetIndex = ref<number>(-1)

const addNotifyTarget = async () => {
  if (!settings.value.notify_targets) settings.value.notify_targets = []
  settings.value.notify_targets.push({
    platform: 'telegram',
    enabled: true,
    url: '',
    method: 'POST',
    wecom_corpid: '',
    wecom_secret: '',
    wecom_agentid: '',
    template: '',
    template_check: ''
  })
  await autoSaveSettings()
}

const removeNotifyTarget = async (index: number) => {
  if (!settings.value.notify_targets) return
  settings.value.notify_targets.splice(index, 1)
  await autoSaveSettings()
}

// 切平台时把模板清空，避免把企微模板发给 Telegram
const onNotifyTargetPlatformChange = async (t: any) => {
  t.template = ''
  t.template_check = ''
  await autoSaveSettings()
}

const testNotifyTarget = async (t: any, index: number) => {
  testingTargetIndex.value = index
  try {
    const payload: any = {
      notify_type: t.platform === 'email' ? 'email' : 'webhook',
      webhook_type: t.platform,
      webhook_url: t.url,
      webhook_method: t.method || 'POST',
      wecom_corpid: t.wecom_corpid,
      wecom_corpsecret: t.wecom_secret,
      wecom_agentid: t.wecom_agentid
    }
    // 邮件渠道沿用当前表单里的 SMTP 配置
    if (t.platform === 'email') {
      Object.assign(payload, {
        smtp_host: settings.value.smtp_host,
        smtp_port: settings.value.smtp_port,
        smtp_username: settings.value.smtp_username,
        smtp_password: settings.value.smtp_password,
        smtp_ssl: settings.value.smtp_ssl,
        smtp_to: settings.value.smtp_to
      })
    }
    const res = await testNotificationApi(payload)
    message.success(res?.response ? `测试成功：${res.response}` : '测试推送已发送')
  } catch (err: any) {
    const detail = err?.response?.data?.error || err?.message || '未知错误'
    message.error(`测试失败：${detail}`)
  } finally {
    testingTargetIndex.value = -1
  }
}

const webhookTemplateTitle = computed(() => {
  switch (settings.value.webhook_type) {
    case 'feishu':
      return '飞书群机器人通知模板'
    case 'wechat':
      return '企业微信群机器人通知模板'
    case 'dingtalk':
      return '钉钉群机器人通知模板'
    default:
      return '自定义推送服务模板'
  }
})

const webhookTemplateCheckTitle = computed(() => {
  switch (settings.value.webhook_type) {
    case 'feishu':
      return '飞书群机器人更新提醒模板'
    case 'wechat':
      return '企业微信群机器人更新提醒模板'
    case 'dingtalk':
      return '钉钉群机器人更新提醒模板'
    default:
      return '自定义推送服务更新提醒模板'
  }
})

// 容器多选下拉选项（优先根据系统实时容器构建，并兼容已保存的白名单项）
const containerOptions = computed(() => {
  const optionsMap = new Map<string, { label: string; value: string }>()

  dockerStore.containers.forEach((c) => {
    optionsMap.set(c.name, {
      label: c.name,
      value: c.name
    })
  })

  if (settings.value.auto_update_whitelist) {
    settings.value.auto_update_whitelist.forEach((name) => {
      if (!optionsMap.has(name)) {
        optionsMap.set(name, {
          label: name,
          value: name
        })
      }
    })
  }

  return Array.from(optionsMap.values())
})

const registries = ref<any[]>([])
const registryModalVisible = ref<boolean>(false)
const submittingRegistry = ref<boolean>(false)
const editingRegistryId = ref<number | null>(null)
const registryForm = ref({
  registry: '',
  username: '',
  password: ''
})

const newTempMirror = ref<string>('')
const newTempMirrorType = ref<'dockerhub' | 'ghcr'>('dockerhub')
const mirrorModalVisible = ref<boolean>(false)
const addingAllMirrors = ref<boolean>(false)
const addingMirror = ref<boolean>(false)
const mirrorTestError = ref<string>('')
// 添加前先测连通性：默认开，记住上次选择
const testMirrorBeforeAdd = ref<boolean>(localStorage.getItem('wb_mirror_test_before_add') !== 'false')

// 2026-10-31 用应用同款代码（go-containerregistry + docker UA）在飞牛 OS x86 实机实测：
// 点「一键添加」时会再实时测一遍，这里只放基准清单。
// 原版自带 4 个 DockerHub 源里 atomhub(404)、fxxk.dedyn.io(超时) 已失效，hub.rat.dev 会 401（跳到 1ms.run 后 token 失效）。
const recommendedDockerhubMirrors = [
  'https://docker.m.daocloud.io',
  'https://docker.1ms.run',
  'https://docker.xuanyuan.me'
]

const recommendedGHCRMirrors = [
  'https://ghcr.m.daocloud.io',
  'https://ghcr.1ms.run',
  'https://ghcr.nju.edu.cn'
]

const currentRecommendedMirrors = computed(() => {
  return newTempMirrorType.value === 'dockerhub' ? recommendedDockerhubMirrors : recommendedGHCRMirrors
})

const allMirrorsList = computed(() => {
  const list: { type: 'dockerhub' | 'ghcr'; url: string; index: number }[] = []
  if (settings.value.dockerhub_mirrors) {
    settings.value.dockerhub_mirrors.forEach((url, index) => {
      list.push({ type: 'dockerhub', url, index })
    })
  }
  if (settings.value.ghcr_mirrors) {
    settings.value.ghcr_mirrors.forEach((url, index) => {
      list.push({ type: 'ghcr', url, index })
    })
  }
  return list
})

const saving = ref<boolean>(false)
const showFeedback = ref<boolean>(false)
const feedbackText = ref<string>('')
let feedbackTimer: any = null
let autoSaveTimer: any = null

const hoursOptions = [
  { label: '保留 12 小时', value: 12 },
  { label: '保留 1 天', value: 24 },
  { label: '保留 3 天', value: 72 },
  { label: '保留 7 天', value: 168 },
  { label: '保留 1 个月', value: 720 },
  { label: '永久保留', value: -1 }
]

const checkTypeOptions = [
  { label: '时', value: 'hour' },
  { label: '天', value: 'day' },
  { label: '周', value: 'week' },
  { label: '月', value: 'month' }
]

const sourceLinkOptions = [
  { label: 'Releases 发布页', value: 'release' },
  { label: '源码仓库主页', value: 'repo' },
  { label: '镜像仓库页', value: 'registry' },
  { label: '官网 / 文档', value: 'official' }
]

const testingEmail = ref<boolean>(false)

const smtpProvider = ref<string>('custom')

const providerOptions = [
  { label: '自定义', value: 'custom' },
  { label: 'QQ 邮箱', value: 'qq' },
  { label: '163 网易邮箱', value: '163' },
  { label: 'Gmail', value: 'gmail' },
  { label: 'Outlook', value: 'outlook' }
]

const providerPresets: Record<string, { host: string; port: string; ssl: boolean }> = {
  qq: { host: 'smtp.qq.com', port: '465', ssl: true },
  '163': { host: 'smtp.163.com', port: '465', ssl: true },
  gmail: { host: 'smtp.gmail.com', port: '465', ssl: true },
  outlook: { host: 'smtp.office365.com', port: '587', ssl: false }
}

const onProviderChange = (val: string) => {
  if (val !== 'custom') {
    const preset = providerPresets[val]
    if (preset) {
      settings.value.smtp_host = preset.host
      settings.value.smtp_port = preset.port
      settings.value.smtp_ssl = preset.ssl
      autoSaveSettings()
    }
  }
}

const detectProvider = () => {
  const host = settings.value.smtp_host
  const port = settings.value.smtp_port
  const ssl = settings.value.smtp_ssl

  for (const [key, preset] of Object.entries(providerPresets)) {
    if (preset.host === host && preset.port === port && preset.ssl === ssl) {
      smtpProvider.value = key
      return
    }
  }
  smtpProvider.value = 'custom'
}

const sendTestNotification = async () => {
  await flushPendingSave()
  if (settings.value.notify_type === 'email') {
    if (!settings.value.smtp_host || !settings.value.smtp_username || !settings.value.smtp_password || !settings.value.smtp_to) {
      message.warning('请先填写完整的邮件通知配置（SMTP 服务器、账号、授权码和收件人）')
      return
    }
  } else if (settings.value.notify_type === 'webhook') {
    if (!settings.value.webhook_url) {
      message.warning('请先填写 Webhook URL')
      return
    }
  }
  testingEmail.value = true
  try {
    const res = await testNotificationApi({
      notify_type: settings.value.notify_type,
      smtp_host: settings.value.smtp_host,
      smtp_port: settings.value.smtp_port,
      smtp_username: settings.value.smtp_username,
      smtp_password: settings.value.smtp_password,
      smtp_ssl: settings.value.smtp_ssl,
      smtp_to: settings.value.smtp_to,
      smtp_subject_template: settings.value.auto_update_enabled ? settings.value.smtp_subject_template : settings.value.smtp_subject_template_check,
      smtp_body_template: settings.value.auto_update_enabled ? settings.value.smtp_body_template : settings.value.smtp_body_template_check,
      webhook_url: settings.value.webhook_url,
      webhook_method: settings.value.webhook_method,
      webhook_type: settings.value.webhook_type,
      webhook_template_custom: settings.value.auto_update_enabled ? settings.value.webhook_template_custom : settings.value.webhook_template_check_custom,
      webhook_template_wechat: settings.value.auto_update_enabled ? settings.value.webhook_template_wechat : settings.value.webhook_template_check_wechat,
      webhook_template_dingtalk: settings.value.auto_update_enabled ? settings.value.webhook_template_dingtalk : settings.value.webhook_template_check_dingtalk,
      webhook_template_feishu: settings.value.auto_update_enabled ? settings.value.webhook_template_feishu : settings.value.webhook_template_check_feishu
    })
    const respBody = res?.response
    if (settings.value.notify_type === 'email') {
      message.success('测试邮件发送成功，请前往您的收件箱查收！')
    } else {
      let displayResp = respBody || ''
      if (displayResp.length > 80) {
        displayResp = displayResp.substring(0, 80) + '...'
      }
      message.success(`测试 Webhook 发送成功！平台响应: ${displayResp || '无'}`)
    }
  } catch (err: any) {
    const errorMsg = err.response?.data?.error || err.message || '网络连接异常'
    const respBody = err.response?.data?.response
    if (respBody) {
      dialog.error({
        title: '测试发送失败',
        content: () => h('pre', { class: 'bg-slate-50/50 border border-slate-200/80 rounded-lg p-3 text-[11px] font-mono text-slate-600 whitespace-pre-wrap break-all overflow-x-auto mt-2 max-h-[220px] overflow-y-auto' }, respBody),
        positiveText: '好的'
      })
    } else {
      message.error(`测试发送失败: ${errorMsg}`)
    }
  } finally {
    testingEmail.value = false
  }
}

const loadSettings = async () => {
  try {
    const data = await getSettingsApi()
    settings.value = data
    if (!settings.value.auto_update_whitelist) {
      settings.value.auto_update_whitelist = []
    }
    if (!settings.value.dockerhub_mirrors) {
      settings.value.dockerhub_mirrors = []
    }
    if (!settings.value.ghcr_mirrors) {
      settings.value.ghcr_mirrors = []
    }
    if (settings.value.notify_type === undefined || settings.value.notify_type === '') {
      settings.value.notify_type = 'email'
    }
    if (settings.value.webhook_method === undefined || settings.value.webhook_method === '') {
      settings.value.webhook_method = 'POST'
    }

    if (settings.value.smtp_subject_template_check === undefined) {
      settings.value.smtp_subject_template_check = ''
    }
    if (settings.value.smtp_body_template_check === undefined) {
      settings.value.smtp_body_template_check = ''
    }
    if (settings.value.webhook_type === undefined || settings.value.webhook_type === '') {
      settings.value.webhook_type = 'custom'
    }
    const tplKeys = [
      'webhook_template_custom', 'webhook_template_wechat', 'webhook_template_dingtalk', 'webhook_template_feishu',
      'webhook_template_check_custom', 'webhook_template_check_wechat', 'webhook_template_check_dingtalk', 'webhook_template_check_feishu'
    ]
    tplKeys.forEach(k => {
      if (settings.value[k] === undefined) {
        settings.value[k] = ''
      }
    })
    detectProvider()
  } catch (err) {
    message.error('载入配置失败')
  }
}

const flushPendingSave = async () => {
  if (autoSaveTimer) {
    clearTimeout(autoSaveTimer)
    autoSaveTimer = null
    try {
      await saveSettingsApi(settings.value)
      saving.value = false
    } catch {}
  }
}

const autoSaveSettings = async () => {
  if (autoSaveTimer) {
    clearTimeout(autoSaveTimer)
    autoSaveTimer = null
  }
  if (feedbackTimer) {
    clearTimeout(feedbackTimer)
    feedbackTimer = null
  }

  feedbackText.value = '正在同步...'
  showFeedback.value = true
  saving.value = true

  autoSaveTimer = setTimeout(async () => {
    autoSaveTimer = null
    try {
      await saveSettingsApi(settings.value)
      saving.value = false
      feedbackText.value = '配置已自动保存'

      feedbackTimer = setTimeout(() => {
        showFeedback.value = false
        feedbackTimer = null
      }, 2500)
    } catch (err) {
      saving.value = false
      feedbackText.value = '保存配置失败'
      feedbackTimer = setTimeout(() => {
        showFeedback.value = false
        feedbackTimer = null
      }, 3000)
    }
  }, 300)
}

const loadRegistries = async () => {
  try {
    const data = await getRegistriesApi()
    registries.value = data || []
  } catch (err) {
    message.error('载入私有源列表失败')
  }
}

watch(testMirrorBeforeAdd, (v) => {
  localStorage.setItem('wb_mirror_test_before_add', v ? 'true' : 'false')
})

const openMirrorModal = () => {
  mirrorTestError.value = ''
  mirrorModalVisible.value = true
}

const addTempMirror = async () => {
  const url = newTempMirror.value.trim()
  mirrorTestError.value = ''
  if (!url) {
    message.warning('请输入加速源地址')
    return
  }

  const targetKey = newTempMirrorType.value === 'dockerhub' ? 'dockerhub_mirrors' : 'ghcr_mirrors'
  if (!settings.value[targetKey]) {
    settings.value[targetKey] = []
  }

  if (settings.value[targetKey].includes(url)) {
    message.warning(`镜像加速源 [${url}] 已存在`)
    return
  }

  // 先在本机实测：通了才加；不通就停在弹窗里，输入内容原样保留
  if (testMirrorBeforeAdd.value) {
    addingMirror.value = true
    try {
      const resp = await probeMirrorsApi(newTempMirrorType.value, [url])
      const r = (resp.results || [])[0]
      if (!r || !r.ok) {
        mirrorTestError.value = `${url} ${r && r.error ? '— ' + r.error : '无法连通'}`
        return
      }
    } catch {
      mirrorTestError.value = '本机探测接口调用失败，请稍后重试'
      return
    } finally {
      addingMirror.value = false
    }
  }

  {
    settings.value[targetKey].push(url)
    newTempMirror.value = ''
    mirrorTestError.value = ''
    mirrorModalVisible.value = false
    await autoSaveSettings()
    message.success(`已添加镜像加速源 [${url}]`)
  }
}

// 一键添加常用镜像源：两组源并行探测，只加实测能拉到清单的
const addAllRecommendedMirrors = async () => {
  if (!settings.value.dockerhub_mirrors) settings.value.dockerhub_mirrors = []
  if (!settings.value.ghcr_mirrors) settings.value.ghcr_mirrors = []

  addingAllMirrors.value = true
  const skipped: string[] = []
  let addedDockerhub = 0
  let addedGHCR = 0

  try {
    const allGroups: Array<{ kind: 'dockerhub' | 'ghcr'; urls: string[] }> = [
      { kind: 'dockerhub', urls: recommendedDockerhubMirrors },
      { kind: 'ghcr', urls: recommendedGHCRMirrors }
    ]
    const groups = allGroups.filter(g => {
      const target = g.kind === 'dockerhub' ? settings.value.dockerhub_mirrors! : settings.value.ghcr_mirrors!
      return g.urls.some(u => !target.includes(u))
    })

    // 关键：两组同时发出，不要串行等待
    const settled = await Promise.all(
      groups.map(async g => {
        const target = g.kind === 'dockerhub' ? settings.value.dockerhub_mirrors! : settings.value.ghcr_mirrors!
        const pending = g.urls.filter(u => !target.includes(u))
        try {
          const resp = await probeMirrorsApi(g.kind, pending)
          return { g, target, results: resp.results || [] as MirrorProbeResult[], failed: false }
        } catch {
          skipped.push(`${g.kind === 'dockerhub' ? 'DockerHub' : 'GHCR'} 探测接口调用失败`)
          return { g, target, results: [] as MirrorProbeResult[], failed: true }
        }
      })
    )

    for (const { g, target, results, failed } of settled) {
      if (failed) continue
      for (const r of results) {
        if (r.ok) {
          if (!target.includes(r.url)) target.push(r.url)
          if (g.kind === 'dockerhub') addedDockerhub++
          else addedGHCR++
        } else {
          skipped.push(`${r.url.replace('https://', '')}（${r.error || '不可用'}）`)
        }
      }
    }

    const total = addedDockerhub + addedGHCR
    if (total === 0) {
      message.warning(skipped.length ? `没有可用的镜像源：${skipped.join('、')}` : '常用镜像源已全部在列表中，无需重复添加')
      return
    }

    await autoSaveSettings()
    if (skipped.length) {
      message.warning(`已添加 ${total} 个可用源；跳过 ${skipped.length} 个：${skipped.join('、')}`)
    } else {
      message.success(`已添加 ${total} 个可用镜像源（DockerHub ${addedDockerhub} / GHCR ${addedGHCR}），全部实测通过`)
    }
  } finally {
    addingAllMirrors.value = false
  }
}

const removeMirror = async (type: 'dockerhub' | 'ghcr', index: number) => {
  const targetKey = type === 'dockerhub' ? 'dockerhub_mirrors' : 'ghcr_mirrors'
  if (settings.value[targetKey]) {
    settings.value[targetKey].splice(index, 1)
    await autoSaveSettings()
  }
}

const openAddRegistryModal = () => {
  editingRegistryId.value = null
  registryForm.value = { registry: '', username: '', password: '' }
  registryModalVisible.value = true
}

const editRegistry = (item: any) => {
  editingRegistryId.value = item.id
  registryForm.value = {
    registry: item.registry,
    username: item.username,
    password: item.password
  }
  registryModalVisible.value = true
}

const submitRegistry = async () => {
  if (!registryForm.value.registry || !registryForm.value.username || !registryForm.value.password) {
    message.warning('请填写完整的认证信息')
    return false
  }

  submittingRegistry.value = true
  const regName = registryForm.value.registry
  try {
    await saveRegistryApi({
      id: editingRegistryId.value || 0,
      registry: regName,
      username: registryForm.value.username,
      password: registryForm.value.password
    })
    message.success(`私有仓 [${regName}] 凭证保存成功`)
    loadRegistries()
    registryModalVisible.value = false
  } catch (err) {
    message.error(`保存私有仓 [${regName}] 凭证失败`)
    return false
  } finally {
    submittingRegistry.value = false
  }
}

const deleteRegistry = (id: number) => {
  const targetItem = registries.value.find((r: any) => r.id === id)
  const regName = targetItem?.registry || ''
  dialog.warning({
    title: '删除 Registry 凭据',
    content: regName ? `确认删除镜像源 [${regName}] 的认证凭据吗？` : '确认删除该 Registry 镜像认证凭证吗？',
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: () => {
      executeDeleteRegistry(id, regName)
    }
  })
}

const executeDeleteRegistry = async (id: number, regName?: string) => {
  try {
    await deleteRegistryApi(id)
    message.success(`已删除私有仓 ${regName ? '[' + regName + '] ' : ''}凭证`)
    loadRegistries()
  } catch (err) {
    message.error(`删除私有仓 ${regName ? '[' + regName + '] ' : ''}凭证失败`)
  }
}

onMounted(() => {
  loadSettings()
  loadRegistries()
})

onUnmounted(() => {
  if (autoSaveTimer) {
    clearTimeout(autoSaveTimer)
    autoSaveTimer = null
    // 组件卸载时若有未决防抖任务，立即安全持久化
    saveSettingsApi(settings.value).catch(() => {})
  }
  if (feedbackTimer) {
    clearTimeout(feedbackTimer)
    feedbackTimer = null
  }
})
</script>
