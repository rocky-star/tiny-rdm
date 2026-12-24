<script setup>
import useDialogStore from 'stores/dialog.js'
import { NIcon, useThemeVars } from 'naive-ui'
import AddGroup from '@/components/icons/AddGroup.vue'
import AddLink from '@/components/icons/AddLink.vue'
import IconButton from '@/components/common/IconButton.vue'
import Filter from '@/components/icons/Filter.vue'
import ConnectionTree from './ConnectionTree.vue'
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import More from '@/components/icons/More.vue'
import Import from '@/components/icons/Import.vue'
import { useRender } from '@/utils/render.js'
import Export from '@/components/icons/Export.vue'
import Checkbox from '@/components/icons/Checkbox.vue'
import Checked from '@/components/icons/Checked.vue'
import Close from '@/components/icons/Close.vue'
import Connect from '@/components/icons/Connect.vue'
import Unlink from '@/components/icons/Unlink.vue'
import Delete from '@/components/icons/Delete.vue'
import useConnectionStore from 'stores/connections.js'
import useTabStore from 'stores/tab.js'
import { isEmpty } from 'lodash'
import { isMacOS } from '@/utils/platform.js'

const themeVars = useThemeVars()
const dialogStore = useDialogStore()
const connectionStore = useConnectionStore()
const tabStore = useTabStore()
const render = useRender()

const connectionTreeRef = ref(null)
const filterPattern = ref('')
const inCheckState = ref(false)
const manualCheckMode = ref(false)
const hasAutoCheckInteraction = ref(false)
const initialAutoCheckedKeys = ref(null)
const isShiftPressed = ref(false)
const isCtrlPressed = ref(false)

const checkedState = reactive({
    checkedKeyCount: 0,
    effectiveCount: 0,
    serverCount: 0,
    groupCount: 0,
    totalServerCount: 0,
    totalKeyCount: 0,
    connectedCount: 0,
    unconnectedCount: 0,
    allSelected: false,
})

const onCheckedChange = (summary) => {
    Object.assign(checkedState, summary)
}

const onCheckInteract = () => {
    if (inCheckState.value) {
        hasAutoCheckInteraction.value = true
    }
}

const checkedTip = computed(() => {
    if (checkedState.groupCount > 0 && checkedState.serverCount === 0) {
        return `${checkedState.groupCount}`
    }
    return `${checkedState.serverCount} / ${checkedState.totalServerCount}`
})

const moreOptions = computed(() => {
    const hasChecked = inCheckState.value && checkedState.checkedKeyCount > 0
    return [
        { key: 'import', label: 'interface.import_conn', icon: Import },
        hasChecked
            ? { key: 'export_selected', label: 'interface.export_checked_conn', icon: Export }
            : { key: 'export', label: 'interface.export_conn', icon: Export },
    ]
})

const onSelectOptions = async (select) => {
    switch (select) {
        case 'import':
            await connectionStore.importConnections()
            await connectionStore.initConnections(true)
            break
        case 'export':
            await connectionStore.exportConnections()
            break
        case 'export_selected':
            await connectionTreeRef.value?.exportCheckedItems()
            break
    }
}

const sameKeyList = (a, b) => {
    if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) {
        return false
    }
    const setB = new Set(b)
    for (const k of a) {
        if (!setB.has(k)) {
            return false
        }
    }
    return true
}

const exitCheckMode = () => {
    manualCheckMode.value = false
    hasAutoCheckInteraction.value = false
    initialAutoCheckedKeys.value = null
    inCheckState.value = false
    connectionTreeRef.value?.clearChecked()
}

const tryAutoExitCheckMode = () => {
    if (!inCheckState.value || manualCheckMode.value) {
        return
    }
    if (connectionTreeRef.value?.isContextMenuOpen()) {
        return
    }
    const currentKeys = connectionTreeRef.value?.getCheckedKeys() || []
    if (currentKeys.length === 0) {
        if (hasAutoCheckInteraction.value) {
            connectionTreeRef.value?.clearSelection()
        }
        hasAutoCheckInteraction.value = false
        initialAutoCheckedKeys.value = null
        inCheckState.value = false
        return
    }
    if (initialAutoCheckedKeys.value != null && sameKeyList(currentKeys, initialAutoCheckedKeys.value)) {
        hasAutoCheckInteraction.value = false
        initialAutoCheckedKeys.value = null
        inCheckState.value = false
        return
    }
    // User committed a multi-select change; stay in check mode until cleared or manually exited
    initialAutoCheckedKeys.value = null
}

const toggleManualCheckMode = () => {
    if (inCheckState.value) {
        exitCheckMode()
    } else {
        manualCheckMode.value = true
        hasAutoCheckInteraction.value = false
        initialAutoCheckedKeys.value = null
        inCheckState.value = true
    }
}

const onConnectChecked = () => {
    connectionTreeRef.value?.connectCheckedItems()
}

const onDisconnectChecked = () => {
    connectionTreeRef.value?.disconnectCheckedItems()
}

const onDeleteChecked = () => {
    connectionTreeRef.value?.deleteCheckedItems()
}

const onToggleSelectAll = () => {
    connectionTreeRef.value?.toggleSelectAll()
}

const isEditableElement = (el) => {
    if (!el || !(el instanceof Element)) {
        return false
    }
    const tag = el.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') {
        return true
    }
    if (el.isContentEditable) {
        return true
    }
    return el.closest('.monaco-editor, .xterm') != null
}

const hasActiveModal = () => {
    return document.querySelector('.n-modal-mask') != null
}

const canAutoEnterCheckMode = (e) => {
    if (tabStore.nav !== 'server') {
        return false
    }
    if (isEmpty(connectionStore.connections)) {
        return false
    }
    if (e.altKey) {
        return false
    }
    if (hasActiveModal()) {
        return false
    }
    if (isEditableElement(e.target) || isEditableElement(document.activeElement)) {
        return false
    }
    return true
}

const syncModifiersOnKeyDown = (e) => {
    if (e.key === 'Shift') {
        isShiftPressed.value = true
    } else {
        isShiftPressed.value = !!e.shiftKey
    }
    if (e.key === 'Control' || (isMacOS() && e.key === 'Meta')) {
        isCtrlPressed.value = true
    } else {
        isCtrlPressed.value = isMacOS() ? !!(e.metaKey || e.ctrlKey) : !!e.ctrlKey
    }
}

const syncModifiersOnKeyUp = (e) => {
    // On Linux/X11/WebKitGTK, e.ctrlKey/e.shiftKey can still be true on the modifier's own keyup event
    if (e.key === 'Shift') {
        isShiftPressed.value = false
    } else {
        isShiftPressed.value = !!e.shiftKey
    }
    if (e.key === 'Control') {
        isCtrlPressed.value = isMacOS() ? !!e.metaKey : false
    } else if (isMacOS() && e.key === 'Meta') {
        isCtrlPressed.value = !!e.ctrlKey
    } else {
        isCtrlPressed.value = isMacOS() ? !!(e.metaKey || e.ctrlKey) : !!e.ctrlKey
    }
}

const isMultiSelectModifierKey = (e) => {
    return e.key === 'Control' || e.key === 'Shift' || (isMacOS() && e.key === 'Meta')
}

const onWindowKeyDown = (e) => {
    syncModifiersOnKeyDown(e)

    if (e.key === 'Escape') {
        if (tabStore.nav === 'server' && !hasActiveModal()) {
            if (connectionTreeRef.value?.isContextMenuOpen()) {
                connectionTreeRef.value.closeContextMenu()
            } else if (inCheckState.value) {
                exitCheckMode()
            } else if (!isEditableElement(e.target) && !isEditableElement(document.activeElement)) {
                connectionTreeRef.value?.clearSelection()
            }
        }
        return
    }

    if (isCtrlPressed.value && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'a' && canAutoEnterCheckMode(e)) {
        e.preventDefault()
        inCheckState.value = true
        hasAutoCheckInteraction.value = true
        initialAutoCheckedKeys.value = null
        connectionTreeRef.value?.selectAll()
        return
    }

    if (isMultiSelectModifierKey(e)) {
        if (!inCheckState.value && canAutoEnterCheckMode(e)) {
            manualCheckMode.value = false
            hasAutoCheckInteraction.value = false
            initialAutoCheckedKeys.value = connectionTreeRef.value?.seedCheckedFromSelected() || []
            inCheckState.value = true
        }
    }
}

const onWindowKeyUp = (e) => {
    syncModifiersOnKeyUp(e)
    if (!isShiftPressed.value && !isCtrlPressed.value) {
        tryAutoExitCheckMode()
    }
}

const onWindowBlur = () => {
    isShiftPressed.value = false
    isCtrlPressed.value = false
    tryAutoExitCheckMode()
}

watch(
    () => tabStore.nav,
    (nav) => {
        if (nav !== 'server') {
            isShiftPressed.value = false
            isCtrlPressed.value = false
            tryAutoExitCheckMode()
        }
    },
)

onMounted(() => {
    window.addEventListener('keydown', onWindowKeyDown)
    window.addEventListener('keyup', onWindowKeyUp)
    window.addEventListener('blur', onWindowBlur)
})

onUnmounted(() => {
    window.removeEventListener('keydown', onWindowKeyDown)
    window.removeEventListener('keyup', onWindowKeyUp)
    window.removeEventListener('blur', onWindowBlur)
})
</script>

<template>
    <div class="nav-pane-container flex-box-v">
        <connection-tree
            ref="connectionTreeRef"
            :check-mode="inCheckState"
            :ctrl-pressed="isCtrlPressed"
            :filter-pattern="filterPattern"
            :shift-pressed="isShiftPressed"
            @checked-change="onCheckedChange"
            @check-interact="onCheckInteract"
            @exit-check-mode="exitCheckMode" />

        <!-- bottom function bar -->
        <div class="nav-pane-bottom flex-box-v">
            <!-- check mode batch action bar -->
            <transition name="fade">
                <div v-if="inCheckState" class="nav-pane-func nav-pane-batch flex-box-h">
                    <icon-button
                        :button-class="['nav-pane-func-btn']"
                        :disabled="checkedState.unconnectedCount <= 0"
                        :icon="Connect"
                        :stroke-width="3.5"
                        size="19"
                        t-tooltip="interface.connect_checked"
                        @click="onConnectChecked" />
                    <icon-button
                        :button-class="['nav-pane-func-btn']"
                        :disabled="checkedState.connectedCount <= 0"
                        :icon="Unlink"
                        :stroke-width="3.5"
                        size="19"
                        t-tooltip="interface.disconnect_checked"
                        @click="onDisconnectChecked" />
                    <icon-button
                        :button-class="['nav-pane-func-btn']"
                        :disabled="checkedState.checkedKeyCount <= 0"
                        :icon="Delete"
                        :stroke-width="3.5"
                        size="19"
                        t-tooltip="interface.delete_checked"
                        @click="onDeleteChecked" />
                    <div class="flex-item-expand ellipsis" style="text-align: center; margin: 0 5px">
                        <n-text>{{ checkedTip }}</n-text>
                    </div>
                    <icon-button
                        :button-class="['nav-pane-func-btn']"
                        :color="checkedState.allSelected ? themeVars.primaryColor : ''"
                        :disabled="checkedState.totalKeyCount <= 0"
                        :icon="Checked"
                        :stroke-width="3.5"
                        size="19"
                        :t-tooltip="checkedState.allSelected ? 'interface.clear_selection' : 'interface.select_all'"
                        @click="onToggleSelectAll" />
                    <icon-button
                        :button-class="['nav-pane-func-btn']"
                        :icon="Close"
                        :stroke-width="3.5"
                        size="19"
                        t-tooltip="interface.quit_check_mode"
                        @click="exitCheckMode" />
                </div>
            </transition>

            <div class="nav-pane-func flex-box-h">
                <icon-button
                    :button-class="['nav-pane-func-btn']"
                    :icon="AddLink"
                    :stroke-width="3.5"
                    size="20"
                    t-tooltip="interface.new_conn"
                    @click="dialogStore.openNewDialog()" />
                <icon-button
                    :button-class="['nav-pane-func-btn']"
                    :icon="AddGroup"
                    :stroke-width="3.5"
                    size="20"
                    t-tooltip="interface.new_group"
                    @click="dialogStore.openNewGroupDialog()" />
                <n-divider vertical />
                <n-input v-model:value="filterPattern" :autofocus="false" :placeholder="$t('interface.filter')" clearable>
                    <template #prefix>
                        <n-icon :component="Filter" size="20" />
                    </template>
                </n-input>
                <icon-button
                    :button-class="['nav-pane-func-btn']"
                    :color="inCheckState ? themeVars.primaryColor : ''"
                    :disabled="checkedState.totalKeyCount <= 0"
                    :icon="Checkbox"
                    :stroke-width="3.5"
                    size="19"
                    :t-tooltip="inCheckState ? 'interface.quit_check_mode' : 'interface.check_mode'"
                    @click="toggleManualCheckMode" />
                <n-dropdown
                    :options="moreOptions"
                    :render-icon="({ icon }) => render.renderIcon(icon, { strokeWidth: 3.5 })"
                    :render-label="({ label }) => $t(label)"
                    placement="top-end"
                    style="min-width: 150px"
                    trigger="click"
                    @select="onSelectOptions">
                    <icon-button :button-class="['nav-pane-func-btn']" :icon="More" :stroke-width="3.5" size="20" />
                </n-dropdown>
            </div>
        </div>
    </div>
</template>

<style lang="scss" scoped>
.nav-pane-bottom {
    color: v-bind('themeVars.iconColor');
    border-top: v-bind('themeVars.borderColor') 1px solid;
}

.nav-pane-batch {
    border-bottom: v-bind('themeVars.borderColor') 1px solid;
}
</style>
