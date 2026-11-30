<template>
  <div class="view-fade-in flex flex-col h-full overflow-hidden">
    <!-- 页面头部 -->
    <div class="shrink-0 px-3 md:px-5 lg:px-6 pt-3 md:pt-4 lg:pt-5 pb-3 md:pb-4 select-none bg-canvas-parchment">
      <div class="flex flex-col md:flex-row md:items-center justify-between gap-3 md:gap-4">
        <div class="flex items-baseline gap-3 shrink-0">
          <h1 class="text-[28px] font-semibold tracking-tight text-slate-800 apple-headline">容器列表</h1>
          <span v-if="keyword.trim()" class="text-[12px] text-body-muted font-normal select-none">
            {{ visibleContainers.length }} / {{ sortedContainers.length }}
          </span>
        </div>

        <!-- 搜索框 -->
        <div class="relative min-w-0 w-full sm:w-56 md:w-64 lg:w-72 shrink-0">
          <input v-model="keyword" type="text" placeholder="搜索容器名 / 镜像 / 服务..."
            class="w-full pl-9 pr-8 py-1 md:py-1.5 bg-white sm:bg-slate-50 border border-hairline rounded-full text-[13px] text-slate-700 placeholder-slate-400 focus:outline-none focus:border-primary focus:bg-white transition-all font-sans shadow-2xs sm:shadow-none" />
          <span class="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400 select-none pointer-events-none">
            <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
              stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" />
            </svg>
          </span>
          <button v-if="keyword" @click="keyword = ''"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 w-4 h-4 flex items-center justify-center rounded-full bg-slate-200/80 hover:bg-slate-300 text-slate-500 transition-colors cursor-pointer"
            title="清空搜索">
            <svg class="w-2.5 h-2.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"
              stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        </div>
      </div>
    </div>

    <!-- 页面内容 -->
    <div class="flex-1 min-w-0 overflow-y-auto px-3 md:px-5 lg:px-6 pb-24">
      <!-- 容器网格 -->
      <div>
        <div v-if="dockerStore.loading && containers.length === 0" class="flex justify-center py-20">
          <n-spin size="large" />
        </div>

        <div v-else-if="containers.length === 0"
          class="apple-card p-12 text-center text-body-muted rounded-lg bg-white">
          未发现活动或已停止的容器
        </div>

        <div v-else-if="visibleContainers.length === 0"
          class="apple-card p-12 text-center text-body-muted rounded-lg bg-white">
          没有匹配「{{ keyword.trim() }}」的容器
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(310px,1fr))] gap-5">
          <container-card v-for="c in visibleContainers" :id="'container-card-' + c.name" :key="c.name" :container="c"
            mode="full" :show-lifecycle="true"
            :class="{ 'border-2! border-primary! shadow-md shadow-blue-500/10': c.name === highlightContainerName }"
            :operating-containers="actions.operatingContainers.value" @lifecycle="(act) => handleLifecycle(c.name, act)"
            @update="actions.updateContainer(c.name)" @defer="actions.openDeferModal(c.name)"
            @undefer="actions.undeferContainer(c.name)" @show-logs="actions.showLogs(c.name)"
            @update-to-version="actions.openUpdateVersionModal(c.name, c.image)"
            @check="actions.checkContainer(c.name)" />
        </div>
      </div>
    </div>

    <!-- 弹窗一：公共 Mac 日志终端 -->
    <terminal-modal :show="actions.logModalVisible.value" :log-lines="actions.logLines.value"
      :log-running="actions.logRunning.value" @close="actions.closeLogModal" />

    <!-- 弹窗二：公共暂挂选择框 -->
    <defer-modal v-model:show="actions.deferModalVisible.value" v-model:days="actions.deferDays.value"
      @submit="actions.submitDefer()" />

    <!-- 弹窗三：公共诊断运行日志 -->
    <diagnostics-modal :show="actions.diagnosticsVisible.value" :logs="actions.diagnosticsLogs.value"
      @close="actions.diagnosticsVisible.value = false" />

    <!-- 弹窗四：指定版本升级选择框 -->
    <update-version-modal v-model:show="actions.updateVersionModalVisible.value"
      v-model:version="actions.updateVersionValue.value" :current-image="actions.updateVersionCurrentImage.value"
      @submit="actions.submitUpdateVersion()" />
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { NSpin } from 'naive-ui'
import { useContainerActions } from '../composables/useContainerActions'
import { useDockerStore } from '../stores/useDockerStore'
import ContainerCard from '../components/ContainerCard.vue'
import TerminalModal from '../components/TerminalModal.vue'
import DeferModal from '../components/DeferModal.vue'
import DiagnosticsModal from '../components/DiagnosticsModal.vue'
import UpdateVersionModal from '../components/UpdateVersionModal.vue'

const route = useRoute()
const dockerStore = useDockerStore()
const highlightContainerName = ref<string>((route.query.name as string) || '')

// 直接订阅 Pinia 状态仓库中强排序的容器列表
const sortedContainers = computed(() => dockerStore.sortedContainers)
const containers = computed(() => dockerStore.containers)

// 关键字搜索：容器名、镜像名、compose 服务名
const keyword = ref<string>('')
const visibleContainers = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return sortedContainers.value
  return sortedContainers.value.filter((c: any) => {
    const hay = [c.name, c.image, c.compose_project]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return hay.includes(q)
  })
})

// 初始化共享 Composable 业务方法
const actions = useContainerActions()

const handleLifecycle = (name: string, act: 'start' | 'stop' | 'restart') => {
  if (act === 'start') {
    actions.startContainer(name)
  } else if (act === 'stop') {
    actions.stopContainer(name)
  } else if (act === 'restart') {
    actions.restartContainer(name)
  }
}

const checkAndScrollHighlight = () => {
  if (route.query.name) {
    highlightContainerName.value = route.query.name as string
    nextTick(() => {
      const el = document.getElementById('container-card-' + highlightContainerName.value)
      if (el) {
        el.scrollIntoView({ behavior: 'smooth', block: 'center' })
      }
    })
  }
}

watch(() => sortedContainers.value, () => {
  checkAndScrollHighlight()
}, { immediate: true })

onUnmounted(() => {
  actions.cleanup()
})
</script>
