<script setup>
import useDialogStore from 'stores/dialog.js'
import { computed, h, markRaw, nextTick, reactive, ref, watch, watchEffect } from 'vue'
import useConnectionStore from 'stores/connections.js'
import { NIcon, NSpace, NText, useThemeVars } from 'naive-ui'
import { ConnectionType } from '@/consts/connection_type.js'
import Folder from '@/components/icons/Folder.vue'
import Server from '@/components/icons/Server.vue'
import Cluster from '@/components/icons/Cluster.vue'
import AddGroup from '@/components/icons/AddGroup.vue'
import AddLink from '@/components/icons/AddLink.vue'
import { debounce, get, includes, indexOf, isEmpty } from 'lodash'
import {
    formatGroupDisplayPath,
    joinGroupPath,
    makeGroupKey,
    makeServerKey,
} from '@/utils/group_path.js'
import Config from '@/components/icons/Config.vue'
import Delete from '@/components/icons/Delete.vue'
import Unlink from '@/components/icons/Unlink.vue'
import CopyLink from '@/components/icons/CopyLink.vue'
import Connect from '@/components/icons/Connect.vue'
import { useI18n } from 'vue-i18n'
import useTabStore from 'stores/tab.js'
import Edit from '@/components/icons/Edit.vue'
import { hexGammaCorrection, parseHexColor, toHexColor } from '@/utils/rgb.js'
import IconButton from '@/components/common/IconButton.vue'
import usePreferencesStore from 'stores/preferences.js'
import useBrowserStore from 'stores/browser.js'
import { useRender } from '@/utils/render.js'
import { isMacOS } from '@/utils/platform.js'

const themeVars = useThemeVars()
const i18n = useI18n()
const render = useRender()
const connectingServer = ref('')
const batchConnecting = reactive({
    active: false,
    current: '',
    done: 0,
    total: 0,
    cancelled: false,
})
const connectionStore = useConnectionStore()
const browserStore = useBrowserStore()
const tabStore = useTabStore()
const prefStore = usePreferencesStore()
const dialogStore = useDialogStore()

const expandedKeys = ref([])
const selectedKeys = ref([])
const checkedKeys = ref([])
const anchorKey = ref('')
const shiftBaseKeys = ref([])

const displaySelectedKeys = computed(() => {
    return props.checkMode ? checkedKeys.value : selectedKeys.value
})

const props = defineProps({
    filterPattern: {
        type: String,
    },
    checkMode: {
        type: Boolean,
        default: false,
    },
    shiftPressed: {
        type: Boolean,
        default: false,
    },
    ctrlPressed: {
        type: Boolean,
        default: false,
    },
})

const emit = defineEmits(['checked-change', 'exit-check-mode', 'check-interact'])

const contextMenuParam = reactive({
    show: false,
    x: 0,
    y: 0,
    options: null,
    currentNode: null,
})

const menuOptions = {
    [ConnectionType.Group]: () => [
        {
            key: 'group_new_conn',
            label: 'interface.new_conn',
            icon: AddLink,
        },
        {
            key: 'group_new_sub',
            label: 'interface.new_sub_group',
            icon: AddGroup,
        },
        {
            type: 'divider',
            key: 'd_group',
        },
        {
            key: 'group_rename',
            label: 'interface.rename_conn_group',
            icon: Edit,
        },
        {
            key: 'group_delete',
            label: 'interface.remove_conn_group',
            icon: Delete,
        },
    ],
    [ConnectionType.Server]: ({ name }) => {
        const connected = browserStore.isConnected(name)
        if (connected) {
            return [
                {
                    key: 'server_close',
                    label: 'interface.disconnect',
                    icon: Unlink,
                },
                {
                    key: 'server_edit',
                    label: 'interface.edit_conn',
                    icon: Config,
                },
                {
                    key: 'server_dup',
                    label: 'interface.dup_conn',
                    icon: CopyLink,
                },
                {
                    type: 'divider',
                    key: 'd1',
                },
                {
                    key: 'server_remove',
                    label: 'interface.remove_conn',
                    icon: Delete,
                },
            ]
        } else {
            return [
                {
                    key: 'server_open',
                    label: 'interface.open_connection',
                    icon: Connect,
                },
                {
                    key: 'server_edit',
                    label: 'interface.edit_conn',
                    icon: Config,
                },
                {
                    key: 'server_dup',
                    label: 'interface.dup_conn',
                    icon: CopyLink,
                },
                {
                    type: 'divider',
                    key: 'd1',
                },
                {
                    key: 'server_remove',
                    label: 'interface.remove_conn',
                    icon: Delete,
                },
            ]
        }
    },
}

/**
 * get mark color of server saved in preferences
 * @param name
 * @return {null|string}
 */
const getServerMarkColor = (name) => {
    const { markColor = '' } = connectionStore.serverProfile[name] || {}
    if (!isEmpty(markColor)) {
        const rgb = parseHexColor(markColor)
        const rgb2 = hexGammaCorrection(rgb, 0.75)
        return toHexColor(rgb2)
    }
    return null
}

const renderLabel = ({ option }) => {
    if (option.type === ConnectionType.Server) {
        const color = getServerMarkColor(option.name)
        if (color != null) {
            return h(
                NText,
                {
                    style: {
                        color,
                        fontWeight: '450',
                    },
                },
                () => option.label,
            )
        }
    }
    return option.label
}

// render horizontal item
const renderIconMenu = (items) => {
    return h(
        NSpace,
        {
            align: 'center',
            inline: true,
            size: 3,
            wrapItem: false,
            wrap: false,
            style: 'margin-right: 5px',
            onClick: (e) => e.stopPropagation(),
        },
        () => items,
    )
}

const renderPrefix = ({ option }) => {
    const iconTransparency = prefStore.isDark ? 0.75 : 1
    switch (option.type) {
        case ConnectionType.Group:
            const opened = indexOf(expandedKeys.value, option.key) !== -1
            return h(
                NIcon,
                { size: 20 },
                {
                    default: () =>
                        h(Folder, {
                            open: opened,
                            fillColor: `rgba(255,206,120,${iconTransparency})`,
                        }),
                },
            )
        case ConnectionType.Server:
            const connected = browserStore.isConnected(option.name)
            const color = getServerMarkColor(option.name)
            const icon = option.cluster === true ? Cluster : Server
            return h(
                NIcon,
                { size: 20, color: !!!connected ? color : '#dc423c' },
                {
                    default: () =>
                        h(icon, {
                            inverse: !!connected,
                            fillColor: `rgba(220,66,60,${iconTransparency})`,
                        }),
                },
            )
    }
}

const getServerMenu = (connected, option) => {
    const btns = []
    if (connected) {
        btns.push(
            h(IconButton, {
                tTooltip: 'interface.disconnect',
                icon: Unlink,
                onClick: () => handleMenuAction('server_close', option),
            }),
            h(IconButton, {
                tTooltip: 'interface.edit_conn',
                icon: Config,
                onClick: () => handleMenuAction('server_edit', option),
            }),
        )
    } else {
        btns.push(
            h(IconButton, {
                tTooltip: 'interface.open_connection',
                icon: Connect,
                onClick: () => handleMenuAction('server_open', option),
            }),
            h(IconButton, {
                tTooltip: 'interface.edit_conn',
                icon: Config,
                onClick: () => handleMenuAction('server_edit', option),
            }),
            h(IconButton, {
                tTooltip: 'interface.remove_conn',
                icon: Delete,
                onClick: () => handleMenuAction('server_remove', option),
            }),
        )
    }
    return btns
}

const getGroupMenu = (option) => {
    return [
        h(IconButton, {
            tTooltip: 'interface.new_sub_group',
            icon: AddGroup,
            onClick: () => handleMenuAction('group_new_sub', option),
        }),
        h(IconButton, {
            tTooltip: 'interface.rename_conn_group',
            icon: Config,
            onClick: () => handleMenuAction('group_rename', option),
        }),
        h(IconButton, {
            tTooltip: 'interface.remove_conn_group',
            icon: Delete,
            onClick: () => handleMenuAction('group_delete', option),
        }),
    ]
}

const isCtrlOrCmd = (e) => {
    return isMacOS() ? e.metaKey || e.ctrlKey : e.ctrlKey
}

const matchNodeFilter = (pattern, node) => {
    if (isEmpty(pattern)) {
        return true
    }
    return String(node?.label || '')
        .toLowerCase()
        .includes(String(pattern).toLowerCase())
}

const collectSubtreeKeys = (node) => {
    if (!node) {
        return []
    }
    const keys = [node.key]
    if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
        for (const child of node.children) {
            keys.push(...collectSubtreeKeys(child))
        }
    }
    return keys
}

const collectAllTreeKeys = (nodes = connectionStore.connections) => {
    const keys = []
    for (const node of nodes || []) {
        keys.push(node.key)
        if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
            keys.push(...collectAllTreeKeys(node.children))
        }
    }
    return keys
}

const countTotalServers = (nodes = connectionStore.connections) => {
    let count = 0
    for (const node of nodes || []) {
        if (node.type === ConnectionType.Server) {
            count += 1
        } else if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
            count += countTotalServers(node.children)
        }
    }
    return count
}

const normalizeCheckedKeys = (rawSet) => {
    const result = []
    const walk = (nodes) => {
        let allChecked = true
        for (const node of nodes || []) {
            if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
                const childrenAllChecked = walk(node.children)
                if (childrenAllChecked) {
                    result.push(node.key)
                } else {
                    allChecked = false
                }
            } else {
                if (rawSet.has(node.key)) {
                    result.push(node.key)
                } else {
                    allChecked = false
                }
            }
        }
        return allChecked
    }
    walk(connectionStore.connections)
    return result
}

const getEffectiveExpandedKeySet = () => {
    const expandedSet = new Set(expandedKeys.value)
    if (!isEmpty(props.filterPattern)) {
        const markMatchedAncestors = (nodes) => {
            let hasMatch = false
            for (const node of nodes || []) {
                let matched = matchNodeFilter(props.filterPattern, node)
                if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
                    if (markMatchedAncestors(node.children)) {
                        expandedSet.add(node.key)
                        matched = true
                    }
                }
                if (matched) {
                    hasMatch = true
                }
            }
            return hasMatch
        }
        markMatchedAncestors(connectionStore.connections)
    }
    return expandedSet
}

const getVisibleFlatNodes = () => {
    const expandedSet = getEffectiveExpandedKeySet()
    const list = []
    const walk = (nodes) => {
        for (const node of nodes || []) {
            list.push(node)
            if (node.type === ConnectionType.Group && expandedSet.has(node.key) && !isEmpty(node.children)) {
                walk(node.children)
            }
        }
    }
    walk(connectionStore.connections)
    return list
}

const getCheckedTargets = () => {
    const checkedSet = new Set(checkedKeys.value)
    const effectiveNodes = []
    const topGroupPaths = []
    const topServerNames = []
    const allServerNames = []
    const seenServers = new Set()

    const addServer = (name) => {
        if (!seenServers.has(name)) {
            seenServers.add(name)
            allServerNames.push(name)
        }
    }

    const collectServers = (node) => {
        if (node.type === ConnectionType.Server) {
            addServer(node.name)
        } else if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
            for (const child of node.children) {
                collectServers(child)
            }
        }
    }

    const walk = (nodes, ancestorChecked = false) => {
        for (const node of nodes || []) {
            const isChecked = checkedSet.has(node.key)
            if (!ancestorChecked && isChecked) {
                effectiveNodes.push(node)
                if (node.type === ConnectionType.Group) {
                    topGroupPaths.push(node.groupPath)
                    collectServers(node)
                } else if (node.type === ConnectionType.Server) {
                    topServerNames.push(node.name)
                    addServer(node.name)
                }
            } else if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
                walk(node.children, ancestorChecked || isChecked)
            }
        }
    }
    walk(connectionStore.connections, false)

    const connectedServers = allServerNames.filter((name) => browserStore.isConnected(name))
    const unconnectedServers = allServerNames.filter((name) => !browserStore.isConnected(name))

    return {
        effectiveNodes,
        topGroupPaths,
        topServerNames,
        allServerNames,
        connectedServers,
        unconnectedServers,
    }
}

const isNodeInCheckedScope = (option) => {
    if (!option || checkedKeys.value.length === 0) {
        return false
    }
    const checkedSet = new Set(checkedKeys.value)
    if (checkedSet.has(option.key)) {
        return true
    }
    if (option.type === ConnectionType.Group && !isEmpty(option.children)) {
        return collectSubtreeKeys(option).some((k) => checkedSet.has(k))
    }
    return false
}

const checkedSummary = computed(() => {
    const targets = getCheckedTargets()
    const allKeys = collectAllTreeKeys()
    const totalServerCount = countTotalServers()
    return {
        checkedKeyCount: checkedKeys.value.length,
        effectiveCount: targets.effectiveNodes.length,
        serverCount: targets.allServerNames.length,
        groupCount: targets.topGroupPaths.length,
        totalServerCount,
        totalKeyCount: allKeys.length,
        connectedCount: targets.connectedServers.length,
        unconnectedCount: targets.unconnectedServers.length,
        allSelected: allKeys.length > 0 && checkedKeys.value.length === allKeys.length,
    }
})

watchEffect(() => {
    emit('checked-change', checkedSummary.value)
})

const seedCheckedFromSelected = () => {
    if (checkedKeys.value.length > 0 || isEmpty(selectedKeys.value)) {
        return [...checkedKeys.value]
    }
    const seedSet = new Set()
    for (const key of selectedKeys.value) {
        const node = connectionStore.findNodeByKey(key)
        if (node) {
            for (const k of collectSubtreeKeys(node)) {
                seedSet.add(k)
            }
        }
    }
    checkedKeys.value = normalizeCheckedKeys(seedSet)
    if (isEmpty(anchorKey.value) && !isEmpty(selectedKeys.value)) {
        anchorKey.value = selectedKeys.value[0]
    }
    return [...checkedKeys.value]
}

watch(
    () => props.checkMode,
    (enabled) => {
        if (!enabled) {
            checkedKeys.value = []
            shiftBaseKeys.value = []
        } else {
            seedCheckedFromSelected()
            shiftBaseKeys.value = []
        }
    },
)

watch(
    () => connectionStore.connections,
    () => {
        if (checkedKeys.value.length > 0) {
            checkedKeys.value = normalizeCheckedKeys(new Set(checkedKeys.value))
            shiftBaseKeys.value = normalizeCheckedKeys(new Set(shiftBaseKeys.value))
        }
    },
)

const toggleNodeChecked = (node) => {
    const nextSet = new Set(checkedKeys.value)
    const keys = collectSubtreeKeys(node)
    if (nextSet.has(node.key)) {
        for (const k of keys) {
            nextSet.delete(k)
        }
    } else {
        for (const k of keys) {
            nextSet.add(k)
        }
    }
    checkedKeys.value = normalizeCheckedKeys(nextSet)
    anchorKey.value = node.key
    shiftBaseKeys.value = [...checkedKeys.value]
    emit('check-interact')
}

const applyShiftRangeSelect = (targetKey, additive = false) => {
    const visibleNodes = getVisibleFlatNodes()
    const expandedSet = getEffectiveExpandedKeySet()
    const targetIdx = visibleNodes.findIndex((n) => n.key === targetKey)
    if (targetIdx === -1) {
        return
    }
    const anchorIdx = anchorKey.value ? visibleNodes.findIndex((n) => n.key === anchorKey.value) : -1
    const baseSet = new Set(additive ? checkedKeys.value : shiftBaseKeys.value)

    if (anchorIdx === -1) {
        anchorKey.value = targetKey
        for (const k of collectSubtreeKeys(visibleNodes[targetIdx])) {
            baseSet.add(k)
        }
    } else {
        const start = Math.min(anchorIdx, targetIdx)
        const end = Math.max(anchorIdx, targetIdx)
        for (let i = start; i <= end; i++) {
            const item = visibleNodes[i]
            if (item.type === ConnectionType.Server) {
                baseSet.add(item.key)
            } else if (item.type === ConnectionType.Group) {
                if (isEmpty(item.children) || !expandedSet.has(item.key) || start === end) {
                    for (const k of collectSubtreeKeys(item)) {
                        baseSet.add(k)
                    }
                }
            }
        }
    }

    checkedKeys.value = normalizeCheckedKeys(baseSet)
    if (additive) {
        shiftBaseKeys.value = [...checkedKeys.value]
    }
    emit('check-interact')
}

const buildBatchMenuOptions = () => {
    const { connectedServers, unconnectedServers } = getCheckedTargets()
    const opts = []
    if (unconnectedServers.length > 0) {
        opts.push({
            key: 'batch_open',
            label: 'interface.connect_checked',
            icon: Connect,
        })
    }
    if (connectedServers.length > 0) {
        opts.push({
            key: 'batch_close',
            label: 'interface.disconnect_checked',
            icon: Unlink,
        })
    }
    if (opts.length > 0) {
        opts.push({
            type: 'divider',
            key: 'd_batch',
        })
    }
    opts.push({
        key: 'batch_delete',
        label: 'interface.delete_checked',
        icon: Delete,
    })
    return opts
}

const renderSuffix = ({ option }) => {
    if (!props.checkMode && includes(selectedKeys.value, option.key)) {
        switch (option.type) {
            case ConnectionType.Server:
                const connected = browserStore.isConnected(option.name)
                return renderIconMenu(getServerMenu(connected, option))
            case ConnectionType.Group:
                return renderIconMenu(getGroupMenu(option))
        }
    }
    return null
}

const onUpdateExpandedKeys = (keys, option) => {
    expandedKeys.value = keys
}

const onUpdateSelectedKeys = (keys, option) => {
    if (props.checkMode) {
        return
    }
    selectedKeys.value = keys
    anchorKey.value = get(keys, 0, '')
}

const onUpdateCheckedKeys = (keys, options, meta) => {
    if (props.shiftPressed && meta?.node) {
        applyShiftRangeSelect(meta.node.key, props.ctrlPressed)
        return
    }
    checkedKeys.value = normalizeCheckedKeys(new Set(keys))
    if (meta?.node) {
        anchorKey.value = meta.node.key
    }
    shiftBaseKeys.value = [...checkedKeys.value]
    emit('check-interact')
}

/**
 * Open connection
 * @param name
 * @returns {Promise<void>}
 */
const openConnection = async (name) => {
    try {
        connectingServer.value = name
        if (!browserStore.isConnected(name)) {
            await browserStore.openConnection(name)
        }
        // check if connection already canceled before finish open
        if (!isEmpty(connectingServer.value)) {
            tabStore.upsertTab({
                server: name,
                db: browserStore.getSelectedDB(name),
                forceSwitch: true,
            })
        }
    } catch (e) {
        $message.error(e.message)
        // node.isLeaf = undefined
    } finally {
        connectingServer.value = ''
    }
}

const removeConnection = (name) => {
    $dialog.warning(
        i18n.t('dialogue.remove_tip', { type: i18n.t('dialogue.connection.conn_name'), name }),
        async () => {
            connectionStore.deleteConnection(name).then(({ success, msg }) => {
                if (!success) {
                    $message.error(msg)
                }
            })
        },
    )
}

const removeGroup = async (groupPath) => {
    $dialog.warning(i18n.t('dialogue.remove_group_tip', { name: formatGroupDisplayPath(groupPath) }), async () => {
        connectionStore.deleteGroup(groupPath).then(({ success, msg }) => {
            if (!success) {
                $message.error(msg)
            }
        })
    })
}

const connectCheckedItems = async () => {
    const { unconnectedServers } = getCheckedTargets()
    if (isEmpty(unconnectedServers)) {
        return
    }
    batchConnecting.active = true
    batchConnecting.done = 0
    batchConnecting.total = unconnectedServers.length
    batchConnecting.cancelled = false
    const succeeded = []
    const failed = []

    try {
        for (const name of unconnectedServers) {
            if (batchConnecting.cancelled) {
                break
            }
            batchConnecting.current = name
            try {
                if (!browserStore.isConnected(name)) {
                    await browserStore.openConnection(name)
                }
                if (batchConnecting.cancelled) {
                    await browserStore.closeConnection(name)
                    break
                }
                succeeded.push(name)
            } catch (e) {
                failed.push(`${name}: ${e.message}`)
            } finally {
                batchConnecting.done += 1
            }
        }
    } finally {
        batchConnecting.active = false
        batchConnecting.current = ''
    }

    for (let i = 0; i < succeeded.length; i++) {
        const name = succeeded[i]
        tabStore.upsertTab({
            server: name,
            db: browserStore.getSelectedDB(name),
            forceSwitch: i === succeeded.length - 1,
        })
    }

    if (failed.length > 0) {
        $message.error(failed.join('; '))
    }
}

const disconnectCheckedItems = async () => {
    const { connectedServers } = getCheckedTargets()
    if (isEmpty(connectedServers)) {
        return
    }
    let closedAny = false
    for (const name of connectedServers) {
        const closed = await browserStore.closeConnection(name)
        if (closed) {
            closedAny = true
        }
    }
    if (closedAny) {
        $message.success(i18n.t('dialogue.handle_succ'))
    }
}

const deleteCheckedItems = () => {
    const { topServerNames, topGroupPaths, allServerNames } = getCheckedTargets()
    if (isEmpty(topServerNames) && isEmpty(topGroupPaths)) {
        return
    }
    let tip = ''
    if (topGroupPaths.length > 0 && allServerNames.length > 0) {
        tip = i18n.t('dialogue.batch_remove_group_and_conn_tip', {
            groupCount: topGroupPaths.length,
            connCount: allServerNames.length,
        })
    } else if (topGroupPaths.length > 0) {
        tip = i18n.t('dialogue.batch_remove_group_tip', {
            count: topGroupPaths.length,
        })
    } else {
        tip = i18n.t('dialogue.batch_remove_conn_tip', {
            count: topServerNames.length,
        })
    }

    $dialog.warning(tip, async () => {
        const { success, msg } = await connectionStore.deleteConnections(topServerNames, topGroupPaths)
        if (!success) {
            $message.error(msg)
            return
        }
        checkedKeys.value = []
        shiftBaseKeys.value = []
        $message.success(i18n.t('dialogue.handle_succ'))
        emit('exit-check-mode')
    })
}

const exportCheckedItems = async () => {
    const { topServerNames, topGroupPaths } = getCheckedTargets()
    if (isEmpty(topServerNames) && isEmpty(topGroupPaths)) {
        return false
    }
    return await connectionStore.exportSelectedConnections(topServerNames, topGroupPaths)
}

const selectAll = () => {
    const allKeys = collectAllTreeKeys()
    checkedKeys.value = allKeys
    shiftBaseKeys.value = [...allKeys]
    emit('check-interact')
}

const clearChecked = () => {
    checkedKeys.value = []
    shiftBaseKeys.value = []
}

const clearSelection = () => {
    selectedKeys.value = []
    anchorKey.value = ''
}

const toggleSelectAll = () => {
    if (checkedSummary.value.allSelected) {
        clearChecked()
        emit('check-interact')
    } else {
        selectAll()
    }
}

const expandKey = (key) => {
    const idx = indexOf(expandedKeys.value, key)
    if (idx === -1) {
        expandedKeys.value.push(key)
    } else {
        expandedKeys.value.splice(idx, 1)
    }
}

const onWrapperClick = (e) => {
    if (props.checkMode) {
        return
    }
    if (e.target instanceof Element && e.target.closest('.n-tree-node, .n-dropdown, .n-scrollbar-rail')) {
        return
    }
    if (selectedKeys.value.length > 0) {
        selectedKeys.value = []
        anchorKey.value = ''
    }
}

const handledClickEvents = new WeakSet()

const nodeProps = ({ option }) => {
    return {
        onClick: (e) => {
            if (!props.checkMode || handledClickEvents.has(e)) {
                return
            }
            if (e.target instanceof Element && e.target.closest('[data-checkbox], [data-switcher]')) {
                return
            }
            handledClickEvents.add(e)
            if (e.shiftKey) {
                e.preventDefault()
                e.stopPropagation()
                applyShiftRangeSelect(option.key, isCtrlOrCmd(e))
            } else if (isCtrlOrCmd(e)) {
                e.preventDefault()
                e.stopPropagation()
                toggleNodeChecked(option)
            } else {
                toggleNodeChecked(option)
            }
        },
        onDblclick: async () => {
            if (props.checkMode) {
                if (option.type === ConnectionType.Group) {
                    nextTick().then(() => expandKey(option.key))
                }
                return
            }
            if (option.type === ConnectionType.Server) {
                openConnection(option.name).then(() => {})
            } else if (option.type === ConnectionType.Group) {
                // toggle expand
                nextTick().then(() => expandKey(option.key))
            }
        },
        onContextmenu(e) {
            e.preventDefault()
            if (props.checkMode && isNodeInCheckedScope(option)) {
                contextMenuParam.show = false
                nextTick().then(() => {
                    contextMenuParam.options = markRaw(buildBatchMenuOptions())
                    contextMenuParam.currentNode = option
                    contextMenuParam.x = e.clientX
                    contextMenuParam.y = e.clientY
                    contextMenuParam.show = true
                })
                return
            }
            const mop = menuOptions[option.type]
            if (mop == null) {
                return
            }
            contextMenuParam.show = false
            nextTick().then(() => {
                contextMenuParam.options = markRaw(mop(option))
                contextMenuParam.currentNode = option
                contextMenuParam.x = e.clientX
                contextMenuParam.y = e.clientY
                contextMenuParam.show = true
                if (!props.checkMode) {
                    selectedKeys.value = [option.key]
                    anchorKey.value = option.key
                }
            })
        },
    }
}

const handleMenuAction = (key, targetNode = null) => {
    contextMenuParam.show = false
    switch (key) {
        case 'batch_open':
            connectCheckedItems().then(() => {})
            return
        case 'batch_close':
            disconnectCheckedItems().then(() => {})
            return
        case 'batch_delete':
            deleteCheckedItems()
            return
    }
    const node = targetNode || connectionStore.findNodeByKey(get(selectedKeys.value, 0))
    if (node == null) {
        return
    }
    const name = node.type === ConnectionType.Server ? node.name : ''
    const groupPath = node.type === ConnectionType.Group ? node.groupPath : ''
    switch (key) {
        case 'server_open':
            if (!isEmpty(name)) {
                openConnection(name).then(() => {})
            }
            break
        case 'server_edit':
            if (!isEmpty(name)) {
                // ask for close relevant connections before edit
                if (browserStore.isConnected(name)) {
                    $dialog.warning(i18n.t('dialogue.edit_close_confirm'), () => {
                        browserStore.closeConnection(name)
                        dialogStore.openEditDialog(name)
                    })
                } else {
                    dialogStore.openEditDialog(name)
                }
            }
            break
        case 'server_dup':
            if (!isEmpty(name)) {
                dialogStore.openDuplicateDialog(name)
            }
            break
        case 'server_remove':
            if (!isEmpty(name)) {
                removeConnection(name)
            }
            break
        case 'server_close':
            if (!isEmpty(name)) {
                browserStore.closeConnection(name).then((closed) => {
                    if (closed) {
                        $message.success(i18n.t('dialogue.handle_succ'))
                    }
                })
            }
            break
        case 'group_new_conn':
            if (!isEmpty(groupPath)) {
                if (!includes(expandedKeys.value, node.key)) {
                    expandedKeys.value = [...expandedKeys.value, node.key]
                }
                dialogStore.openNewDialog(groupPath)
            }
            break
        case 'group_new_sub':
            if (!isEmpty(groupPath)) {
                dialogStore.openNewGroupDialog(groupPath, () => {
                    if (!includes(expandedKeys.value, node.key)) {
                        expandedKeys.value = [...expandedKeys.value, node.key]
                    }
                })
            }
            break
        case 'group_rename':
            if (!isEmpty(groupPath)) {
                dialogStore.openRenameGroupDialog(groupPath)
            }
            break
        case 'group_delete':
            if (!isEmpty(groupPath)) {
                removeGroup(groupPath)
            }
            break
        default:
            console.warn('TODO: handle context menu:' + key)
    }
}

const handleSelectContextMenu = (key) => {
    handleMenuAction(key, contextMenuParam.currentNode)
}

const findNodePosition = (targetKey, nodes, parent = null) => {
    if (!nodes) {
        return { parent: null, siblings: null, index: null }
    }
    for (let i = 0; i < nodes.length; ++i) {
        const siblingNode = nodes[i]
        if (siblingNode.key === targetKey) {
            return { parent, siblings: nodes, index: i }
        }
        if (siblingNode.children) {
            const res = findNodePosition(targetKey, siblingNode.children, siblingNode)
            if (res.siblings && res.index !== null) {
                return res
            }
        }
    }
    return { parent: null, siblings: null, index: null }
}

const isDescendant = (parentNode, targetKey) => {
    if (!parentNode || parentNode.type !== ConnectionType.Group || !parentNode.children) {
        return false
    }
    for (const child of parentNode.children) {
        if (child.key === targetKey || isDescendant(child, targetKey)) {
            return true
        }
    }
    return false
}

// WebKitGTK (GTK3) drops DnD targets when dataTransfer is empty, so populate text/plain on dragstart
const handleDragStart = ({ event, node }) => {
    if (event?.dataTransfer) {
        event.dataTransfer.effectAllowed = 'move'
        event.dataTransfer.setData('text/plain', String(node?.key || 'connection'))
    }
}

// delay save until drop stopped after 1.5 seconds
const saveSort = debounce(connectionStore.saveConnectionSorted, 1500, { trailing: true })
const handleDrop = ({ node, dragNode, dropPosition }) => {
    if (!node || !dragNode) {
        return
    }
    if (dropPosition === 'inside' && node.type !== ConnectionType.Group) {
        return
    }

    // determine whether this is a batch move (dragging a checked node in check mode) or single-node move
    let movingNodes = [dragNode]
    if (props.checkMode && checkedKeys.value.length > 0) {
        const { effectiveNodes } = getCheckedTargets()
        const isDragInEffective = effectiveNodes.some(
            (m) => m.key === dragNode.key || (m.type === ConnectionType.Group && isDescendant(m, dragNode.key)),
        )
        if (isDragInEffective && effectiveNodes.length > 0) {
            movingNodes = effectiveNodes
        }
    }

    // reject dropping onto any moving node itself or into any moving group's descendant
    for (const m of movingNodes) {
        if (m.key === node.key) {
            return
        }
        if (m.type === ConnectionType.Group && isDescendant(m, node.key)) {
            return
        }
    }

    let targetParent = null
    let targetSiblings = null
    if (dropPosition === 'inside') {
        targetParent = node
        targetSiblings = node.children || []
    } else {
        const targetPos = findNodePosition(node.key, connectionStore.connections)
        if (targetPos.siblings === null || targetPos.index === null) {
            return
        }
        targetParent = targetPos.parent
        targetSiblings = targetPos.siblings
    }

    const targetParentPath = targetParent ? targetParent.groupPath : ''
    const movingKeySet = new Set(movingNodes.map((m) => m.key))

    // prevent duplicate sibling group names in target parent (including among moving groups themselves)
    const existingGroupLabels = new Set(
        targetSiblings
            .filter((item) => item.type === ConnectionType.Group && !movingKeySet.has(item.key))
            .map((item) => item.label),
    )
    const incomingGroupLabels = new Set()
    for (const m of movingNodes) {
        if (m.type === ConnectionType.Group) {
            if (existingGroupLabels.has(m.label) || incomingGroupLabels.has(m.label)) {
                $message.error(i18n.t('dialogue.group.duplicate_name'))
                return
            }
            incomingGroupLabels.add(m.label)
        }
    }

    // remove all moving nodes from their current positions
    const detachedNodes = []
    for (const m of movingNodes) {
        const pos = findNodePosition(m.key, connectionStore.connections)
        if (pos.siblings !== null && pos.index !== null) {
            const [removed] = pos.siblings.splice(pos.index, 1)
            if (removed) {
                detachedNodes.push(removed)
            }
        }
    }
    if (detachedNodes.length === 0) {
        return
    }

    // insert all moving nodes together at the drop target preserving relative order
    if (dropPosition === 'inside') {
        if (node.children) {
            node.children.unshift(...detachedNodes)
        } else {
            node.children = [...detachedNodes]
        }
    } else {
        const targetPos = findNodePosition(node.key, connectionStore.connections)
        if (targetPos.siblings === null || targetPos.index === null) {
            return
        }
        const insertIndex = dropPosition === 'before' ? targetPos.index : targetPos.index + 1
        targetPos.siblings.splice(insertIndex, 0, ...detachedNodes)
    }

    // refresh keys and group paths for all moved nodes and their subtrees
    const keyMap = new Map()
    const refreshSubtreeKeys = (item, parentPath) => {
        const oldKey = item.key
        if (item.type === ConnectionType.Group) {
            const newPath = joinGroupPath(parentPath, item.label)
            item.groupPath = newPath
            item.key = makeGroupKey(newPath)
            if (oldKey !== item.key) {
                keyMap.set(oldKey, item.key)
            }
            for (const child of item.children || []) {
                refreshSubtreeKeys(child, newPath)
            }
        } else if (item.type === ConnectionType.Server) {
            item.group = parentPath
            item.key = makeServerKey(parentPath, item.name)
            if (oldKey !== item.key) {
                keyMap.set(oldKey, item.key)
            }
        }
    }
    for (const m of detachedNodes) {
        refreshSubtreeKeys(m, targetParentPath)
    }

    if (keyMap.size > 0) {
        expandedKeys.value = expandedKeys.value.map((k) => keyMap.get(k) || k)
        selectedKeys.value = selectedKeys.value.map((k) => keyMap.get(k) || k)
        checkedKeys.value = normalizeCheckedKeys(new Set(checkedKeys.value.map((k) => keyMap.get(k) || k)))
        shiftBaseKeys.value = normalizeCheckedKeys(new Set(shiftBaseKeys.value.map((k) => keyMap.get(k) || k)))
        if (keyMap.has(anchorKey.value)) {
            anchorKey.value = keyMap.get(anchorKey.value)
        }
    } else if (checkedKeys.value.length > 0) {
        checkedKeys.value = normalizeCheckedKeys(new Set(checkedKeys.value))
        shiftBaseKeys.value = normalizeCheckedKeys(new Set(shiftBaseKeys.value))
    }
    if (dropPosition === 'inside' && !includes(expandedKeys.value, node.key)) {
        expandedKeys.value = [...expandedKeys.value, node.key]
    }

    connectionStore.connections = Array.from(connectionStore.connections)
    connectionStore.syncGroupMeta()
    saveSort()
}

const onCancelOpen = () => {
    if (batchConnecting.active) {
        batchConnecting.cancelled = true
        if (!isEmpty(batchConnecting.current)) {
            browserStore.closeConnection(batchConnecting.current)
        }
        return
    }
    if (!isEmpty(connectingServer.value)) {
        browserStore.closeConnection(connectingServer.value)
        connectingServer.value = ''
    }
}

defineExpose({
    connectCheckedItems,
    disconnectCheckedItems,
    deleteCheckedItems,
    exportCheckedItems,
    selectAll,
    clearChecked,
    clearSelection,
    toggleSelectAll,
    seedCheckedFromSelected,
    getCheckedKeys: () => [...checkedKeys.value],
    isContextMenuOpen: () => contextMenuParam.show,
    closeContextMenu: () => {
        contextMenuParam.show = false
    },
})
</script>

<template>
    <div
        :class="['connection-tree-wrapper', { 'check-mode': props.checkMode }]"
        @click="onWrapperClick"
        @keydown.esc="contextMenuParam.show = false">
        <n-tree
            :animated="false"
            :block-line="true"
            :block-node="true"
            :cancelable="false"
            :cascade="true"
            :checkable="props.checkMode"
            :checked-keys="checkedKeys"
            :data="connectionStore.connections"
            :draggable="true"
            :expanded-keys="expandedKeys"
            :filter="matchNodeFilter"
            :node-props="nodeProps"
            :pattern="props.filterPattern"
            :render-label="renderLabel"
            :render-prefix="renderPrefix"
            :render-suffix="renderSuffix"
            :selectable="!props.checkMode"
            :selected-keys="displaySelectedKeys"
            check-strategy="all"
            class="fill-height"
            virtual-scroll
            @dragstart="handleDragStart"
            @drop="handleDrop"
            @update:selected-keys="onUpdateSelectedKeys"
            @update:expanded-keys="onUpdateExpandedKeys"
            @update:checked-keys="onUpdateCheckedKeys">
            <template #empty>
                <n-empty :description="$t('interface.empty_server_list')" class="empty-content" />
            </template>
        </n-tree>

        <!-- status display modal -->
        <n-modal :show="connectingServer !== '' || batchConnecting.active" transform-origin="center">
            <n-card
                :bordered="false"
                :content-style="{ textAlign: 'center' }"
                aria-model="true"
                role="dialog"
                style="width: 400px">
                <n-spin>
                    <template #description>
                        <n-space vertical>
                            <n-text strong>
                                {{
                                    batchConnecting.active
                                        ? `${$t('dialogue.opening_connection')} (${batchConnecting.done}/${batchConnecting.total}) ${batchConnecting.current}`
                                        : $t('dialogue.opening_connection')
                                }}
                            </n-text>
                            <n-button :focusable="false" secondary size="small" @click="onCancelOpen">
                                {{ $t('dialogue.interrupt_connection') }}
                            </n-button>
                        </n-space>
                    </template>
                </n-spin>
            </n-card>
        </n-modal>

        <!-- context menu -->
        <n-dropdown
            :keyboard="true"
            :options="contextMenuParam.options"
            :render-icon="({ icon }) => render.renderIcon(icon)"
            :render-label="({ label }) => render.renderLabel($t(label), { class: 'context-menu-item' })"
            :show="contextMenuParam.show"
            :x="contextMenuParam.x"
            :y="contextMenuParam.y"
            placement="bottom-start"
            trigger="manual"
            @clickoutside="contextMenuParam.show = false"
            @select="handleSelectContextMenu" />
    </div>
</template>

<style lang="scss" scoped>
@use '@/styles/content';

.connection-tree-wrapper {
    height: 100%;
    overflow: hidden;

    &.check-mode :deep(.n-tree-node-content) {
        cursor: pointer;
    }
}
</style>
