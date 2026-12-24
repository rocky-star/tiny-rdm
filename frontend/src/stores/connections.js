import { defineStore } from 'pinia'
import { get, isEmpty, isObject, union, uniq } from 'lodash'
import {
    CreateGroup,
    DeleteConnection,
    DeleteConnections,
    DeleteGroup,
    ExportConnections,
    ExportSelectedConnections,
    GetConnection,
    ImportConnections,
    ListConnection,
    ParseConnectURL,
    RenameGroup,
    SaveConnection,
    SaveLastDB,
    SaveRefreshInterval,
    SaveSortedConnection
} from 'wailsjs/go/services/connectionService.js'
import { ConnectionType } from '@/consts/connection_type.js'
import { KeyViewType } from '@/consts/key_view_type.js'
import {
    joinGroupPath,
    makeGroupKey,
    makeServerKey,
    splitGroupPath,
} from '@/utils/group_path.js'
import useBrowserStore from 'stores/browser.js'
import { i18nGlobal } from '@/utils/i18n.js'
import { ClipboardGetText } from 'wailsjs/runtime/runtime.js'

const useConnectionStore = defineStore('connections', {
    /**
     * @typedef {Object} ConnectionItem
     * @property {string} key
     * @property {string} label display label
     * @property {string} name database name or group segment name
     * @property {string} [groupPath] full group path (for group nodes)
     * @property {string} [group] parent group path (for server nodes)
     * @property {number} type
     * @property {boolean} [cluster] is cluster node
     * @property {ConnectionItem[]} [children]
     */

    /**
     * @typedef {Object} ConnectionProfile
     * @property {string} defaultFilter
     * @property {string} keySeparator
     * @property {string} markColor
     * @property {number} refreshInterval
     */

    /**
     * @typedef {Object} ConnectionState
     * @property {string[]} groups
     * @property {Array<{key: string, label: string, children?: Array}>} groupTree
     * @property {ConnectionItem[]} connections
     * @property {Object.<string, ConnectionProfile>} serverProfile
     */

    /**
     *
     * @returns {ConnectionState}
     */
    state: () => ({
        groups: [], // all group path list
        groupTree: [], // hierarchical group tree options for tree-select
        connections: [], // all connections
        serverProfile: {}, // all server profile in flat list
    }),
    getters: {},
    actions: {
        /**
         * Rebuild groups and groupTree metadata from current connections tree
         */
        syncGroupMeta() {
            const groups = []
            const buildGroupTree = (items) => {
                const tree = []
                for (const item of items || []) {
                    if (item.type === ConnectionType.Group) {
                        const groupPath = item.groupPath || item.label
                        groups.push(groupPath)
                        const subTree = buildGroupTree(item.children)
                        const option = {
                            key: groupPath,
                            label: item.label,
                        }
                        if (subTree.length > 0) {
                            option.children = subTree
                        }
                        tree.push(option)
                    }
                }
                return tree
            }
            this.groupTree = buildGroupTree(this.connections)
            this.groups = uniq(groups)
        },

        /**
         * load all store connections struct from local profile
         * @param {boolean} [force]
         * @returns {Promise<void>}
         */
        async initConnections(force) {
            if (!force && !isEmpty(this.connections)) {
                return
            }
            const rootItems = []
            const groupMap = new Map()
            const profiles = {}

            const ensureGroupEntry = (groupPath) => {
                if (groupMap.has(groupPath)) {
                    return groupMap.get(groupPath)
                }
                const segments = splitGroupPath(groupPath)
                let currentPath = ''
                let parentEntry = null
                for (const seg of segments) {
                    currentPath = joinGroupPath(currentPath, seg)
                    if (!groupMap.has(currentPath)) {
                        const node = {
                            key: makeGroupKey(currentPath),
                            label: seg,
                            name: seg,
                            groupPath: currentPath,
                            type: ConnectionType.Group,
                            children: [],
                        }
                        const entry = { node, groupChildren: [], serverChildren: [] }
                        groupMap.set(currentPath, entry)
                        if (parentEntry == null) {
                            rootItems.push(node)
                        } else {
                            parentEntry.groupChildren.push(node)
                        }
                    }
                    parentEntry = groupMap.get(currentPath)
                }
                return parentEntry
            }

            const { data = [] } = await ListConnection()
            for (const conn of data || []) {
                if (conn.type !== 'group') {
                    // top level server
                    rootItems.push({
                        key: makeServerKey('', conn.name),
                        label: conn.name,
                        name: conn.name,
                        group: '',
                        type: ConnectionType.Server,
                        cluster: get(conn, 'cluster.enable', false),
                    })
                    profiles[conn.name] = {
                        defaultFilter: conn.defaultFilter,
                        keySeparator: conn.keySeparator,
                        markColor: conn.markColor,
                        refreshInterval: conn.refreshInterval,
                    }
                } else {
                    // custom group (flat storage path separated by GROUP_SEPARATOR)
                    const entry = ensureGroupEntry(conn.name)
                    if (entry == null) {
                        continue
                    }
                    const subConns = get(conn, 'connections', [])
                    for (const item of subConns) {
                        entry.serverChildren.push({
                            key: makeServerKey(conn.name, item.name),
                            label: item.name,
                            name: item.name,
                            group: conn.name,
                            type: ConnectionType.Server,
                            cluster: get(item, 'cluster.enable', false),
                        })
                        profiles[item.name] = {
                            defaultFilter: item.defaultFilter,
                            keySeparator: item.keySeparator,
                            markColor: item.markColor,
                            refreshInterval: item.refreshInterval,
                        }
                    }
                }
            }

            for (const entry of groupMap.values()) {
                entry.node.children = [...entry.groupChildren, ...entry.serverChildren]
            }

            this.connections = rootItems
            this.serverProfile = profiles
            this.syncGroupMeta()
        },

        /**
         * get connection by name from local profile
         * @param name
         * @returns {Promise<ConnectionProfile|null>}
         */
        async getConnectionProfile(name) {
            try {
                const { data, success } = await GetConnection(name)
                if (success) {
                    this.serverProfile[name] = {
                        defaultFilter: data.defaultFilter,
                        keySeparator: data.keySeparator,
                        markColor: data.markColor,
                    }
                    return data
                }
            } finally {
            }
            return null
        },

        /**
         * create a new default connection
         * @param {string} [name]
         * @returns {{}}
         */
        newDefaultConnection(name) {
            return {
                group: '',
                name: name || '',
                network: 'tcp',
                sock: '/tmp/redis.sock',
                addr: '127.0.0.1',
                port: 6379,
                username: '',
                password: '',
                defaultFilter: '*',
                keySeparator: ':',
                connTimeout: 60,
                execTimeout: 60,
                dbFilterType: 'none',
                dbFilterList: [],
                keyView: KeyViewType.Tree,
                loadSize: 10000,
                markColor: '',
                alias: {},
                ssl: {
                    enable: false,
                    allowInsecure: true,
                    sni: '',
                    certFile: '',
                    keyFile: '',
                    caFile: '',
                },
                ssh: {
                    enable: false,
                    addr: '',
                    port: 22,
                    loginType: 'pwd',
                    username: '',
                    password: '',
                    pkFile: '',
                    passphrase: '',
                },
                sentinel: {
                    enable: false,
                    master: 'mymaster',
                    username: '',
                    password: '',
                },
                cluster: {
                    enable: false,
                },
                proxy: {
                    type: 0,
                    schema: 'http',
                    addr: '',
                    port: 0,
                    auth: false,
                    username: '',
                    password: '',
                },
            }
        },

        mergeConnectionProfile(dest, src) {
            const mergeObj = (destObj, srcObj) => {
                const keys = union(Object.keys(destObj), Object.keys(srcObj))
                for (const k of keys) {
                    const t = typeof srcObj[k]
                    if (t === 'string') {
                        destObj[k] = srcObj[k] || destObj[k] || ''
                    } else if (t === 'number') {
                        destObj[k] = srcObj[k] || destObj[k] || 0
                    } else if (t === 'object') {
                        mergeObj(destObj[k], srcObj[k] || {})
                    } else {
                        destObj[k] = srcObj[k]
                    }
                }
                return destObj
            }
            return mergeObj(dest, src)
        },

        /**
         * find any tree node (group or server) by key recursively
         * @param {string} key
         * @returns {ConnectionItem|null}
         */
        findNodeByKey(key) {
            const walk = (nodes) => {
                for (const node of nodes || []) {
                    if (node.key === key) {
                        return node
                    }
                    if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
                        const found = walk(node.children)
                        if (found != null) {
                            return found
                        }
                    }
                }
                return null
            }
            return walk(this.connections)
        },

        /**
         * get database server by name or key
         * @param name
         * @returns {ConnectionItem|null}
         */
        getConnection(name) {
            const walk = (nodes) => {
                for (const node of nodes || []) {
                    if (node.type === ConnectionType.Server && (node.key === name || node.name === name)) {
                        return node
                    }
                    if (node.type === ConnectionType.Group && !isEmpty(node.children)) {
                        const found = walk(node.children)
                        if (found != null) {
                            return found
                        }
                    }
                }
                return null
            }
            return walk(this.connections)
        },

        /**
         * create a new connection or update current connection profile
         * @param {string} name set null if create a new connection
         * @param {{}} param
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async saveConnection(name, param) {
            const { success, msg } = await SaveConnection(name, param)
            if (!success) {
                return { success: false, msg }
            }

            // reload connection list
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * save connection after sort (flatten nested tree back into 1-level flat groups for YAML storage)
         * @returns {Promise<boolean>}
         */
        async saveConnectionSorted() {
            const list = []
            const emitGroup = (groupNode, parentPath = '') => {
                const groupPath = joinGroupPath(parentPath, groupNode.label)
                const directServers = []
                const subGroups = []
                for (const child of groupNode.children || []) {
                    if (child.type === ConnectionType.Group) {
                        subGroups.push(child)
                    } else if (child.type === ConnectionType.Server) {
                        directServers.push({ name: child.name })
                    }
                }
                list.push({
                    name: groupPath,
                    type: 'group',
                    connections: directServers,
                })
                for (const sub of subGroups) {
                    emitGroup(sub, groupPath)
                }
            }
            for (const conn of this.connections) {
                if (conn.type === ConnectionType.Group) {
                    emitGroup(conn, '')
                } else if (conn.type === ConnectionType.Server) {
                    list.push({
                        name: conn.name,
                    })
                }
            }
            const { success, msg } = await SaveSortedConnection(list)
            if (!success) {
                if (!isEmpty(msg)) {
                    $message.error(msg)
                }
                await this.initConnections(true)
                return false
            }
            this.syncGroupMeta()
            return true
        },

        /**
         * remove connection
         * @param name
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async deleteConnection(name) {
            // close connection first
            const browser = useBrowserStore()
            await browser.closeConnection(name)
            const { success, msg } = await DeleteConnection(name)
            if (!success) {
                return { success: false, msg }
            }
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * batch remove connections and groups
         * @param {string[]} serverNames
         * @param {string[]} groupPaths
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async deleteConnections(serverNames = [], groupPaths = []) {
            if (isEmpty(serverNames) && isEmpty(groupPaths)) {
                return { success: true }
            }
            const browser = useBrowserStore()
            const affectedServers = new Set(serverNames)
            for (const groupPath of groupPaths) {
                for (const s of this.collectServersInGroup(groupPath)) {
                    affectedServers.add(s)
                }
            }
            for (const serverName of affectedServers) {
                if (browser.isConnected(serverName)) {
                    await browser.closeConnection(serverName)
                }
            }
            const { success, msg } = await DeleteConnections(serverNames, groupPaths)
            if (!success) {
                return { success: false, msg }
            }
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * create a connection group
         * @param name
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async createGroup(name) {
            const { success, msg } = await CreateGroup(name)
            if (!success) {
                return { success: false, msg }
            }
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * rename connection group
         * @param name
         * @param newName
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async renameGroup(name, newName) {
            if (name === newName) {
                return { success: true }
            }
            const { success, msg } = await RenameGroup(name, newName)
            if (!success) {
                return { success: false, msg }
            }
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * collect all server names recursively under a group path
         * @param {string} groupPath
         * @returns {string[]}
         */
        collectServersInGroup(groupPath) {
            const groupNode = this.findNodeByKey(makeGroupKey(groupPath))
            if (groupNode == null) {
                return []
            }
            const servers = []
            const walk = (nodes) => {
                for (const node of nodes || []) {
                    if (node.type === ConnectionType.Server) {
                        servers.push(node.name)
                    } else if (node.type === ConnectionType.Group) {
                        walk(node.children)
                    }
                }
            }
            walk(groupNode.children)
            return servers
        },

        /**
         * delete group by path (and all nested subgroups under it)
         * @param {string} name
         * @param {boolean} [includeConn]
         * @returns {Promise<{success: boolean, [msg]: string}>}
         */
        async deleteGroup(name, includeConn) {
            if (includeConn !== true) {
                const browser = useBrowserStore()
                const servers = this.collectServersInGroup(name)
                for (const serverName of servers) {
                    if (browser.isConnected(serverName)) {
                        await browser.closeConnection(serverName)
                    }
                }
            }
            const { success, msg } = await DeleteGroup(name, includeConn === true)
            if (!success) {
                return { success: false, msg }
            }
            await this.initConnections(true)
            return { success: true }
        },

        /**
         * save last selected database
         * @param {string} name
         * @param {number} db
         * @return {Promise<{success: boolean, [msg]: string}>}
         */
        async saveLastDB(name, db) {
            const { success, msg } = await SaveLastDB(name, db)
            if (!success) {
                return { success: false, msg }
            }
            return { success: true }
        },

        /**
         * get default key filter pattern by server name
         * @param name
         * @return {string}
         */
        getDefaultKeyFilter(name) {
            const { defaultFilter = '*' } = this.serverProfile[name] || {}
            return defaultFilter
        },

        /**
         * get default key separator by server name
         * @param name
         * @return {string}
         */
        getDefaultSeparator(name) {
            const { keySeparator = ':' } = this.serverProfile[name] || {}
            return keySeparator
        },

        /**
         * get default status refresh interval by server name
         * @param {string} name
         * @return {number}
         */
        getRefreshInterval(name) {
            const { refreshInterval = 5 } = this.serverProfile[name] || {}
            return refreshInterval
        },

        /**
         * set and save default refresh interval
         * @param {string} name
         * @param {number} interval
         * @return {Promise<{success: boolean}|{msg: undefined, success: boolean}>}
         */
        async saveRefreshInterval(name, interval) {
            const profile = this.serverProfile[name] || {}
            profile.refreshInterval = interval
            const { success, msg } = await SaveRefreshInterval(name, interval)
            if (!success) {
                return { success: false, msg }
            }
            return { success: true }
        },

        /**
         * export connections to zip
         * @return {Promise<void>}
         */
        async exportConnections() {
            const {
                success,
                msg,
                data: { path = '' } = {},
            } = await ExportConnections()
            if (!success) {
                if (!isEmpty(msg)) {
                    $message.error(msg)
                }
                return
            }

            $message.success(i18nGlobal.t('dialogue.handle_succ'))
        },

        /**
         * export selected connections and groups to zip
         * @param {string[]} serverNames
         * @param {string[]} groupPaths
         * @return {Promise<boolean>}
         */
        async exportSelectedConnections(serverNames = [], groupPaths = []) {
            if (isEmpty(serverNames) && isEmpty(groupPaths)) {
                return false
            }
            const { success, msg } = await ExportSelectedConnections(serverNames, groupPaths)
            if (!success) {
                if (!isEmpty(msg)) {
                    $message.error(msg)
                }
                return false
            }

            $message.success(i18nGlobal.t('dialogue.handle_succ'))
            return true
        },

        /**
         * import connections from zip
         * @return {Promise<void>}
         */
        async importConnections() {
            const { success, msg } = await ImportConnections()
            if (!success) {
                if (!isEmpty(msg)) {
                    $message.error(msg)
                }
                return
            }

            $message.success(i18nGlobal.t('dialogue.handle_succ'))
        },

        /**
         * parse redis url from text in clipboard
         * @return {Promise<{}>}
         */
        async parseUrlFromClipboard() {
            const urlString = await ClipboardGetText()
            if (isEmpty(urlString)) {
                throw new Error('no text in clipboard')
            }

            const { success, msg, data } = await ParseConnectURL(urlString)
            if (!success || !isObject(data)) {
                throw new Error(msg || 'unknown')
            }

            data.url = urlString
            return data
        },
    },
})

export default useConnectionStore
