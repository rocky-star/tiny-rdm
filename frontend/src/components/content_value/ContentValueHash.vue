<script setup>
import { computed, h } from 'vue'
import { isEmpty } from 'lodash'
import { types as redisTypes } from '@/consts/support_redis_type.js'
import useBrowserStore from 'stores/browser.js'
import { decodeRedisKey } from '@/utils/key_convert.js'
import ContentValueTable from '@/components/content_value/ContentValueTable.vue'
import {
    collectionValueEmits,
    collectionValueProps,
    DEFAULT_ELLIPSIS,
    useCollectionValue,
} from '@/components/content_value/useCollectionValue.js'

const props = defineProps(collectionValueProps)
const emit = defineEmits(collectionValueEmits)

const browserStore = useBrowserStore()
const {
    i18n,
    tableViewRef,
    filterOption,
    keyName,
    textAlignValue,
    currentEditRow,
    inEdit,
    startEdit,
    resetEdit,
    createNoColumn,
    createValueColumn,
    createActionColumn,
    onFilterChange,
    reset,
} = useCollectionValue(props, emit)

const findValueIndexByKey = (fieldKey) => {
    if (!(props.value instanceof Array)) {
        return -1
    }
    return props.value.findIndex((item) => item.k === fieldKey)
}

const noColumn = createNoColumn()

const fieldColumn = computed(() => ({
    key: 'key',
    title: () => i18n.t('common.field'),
    align: textAlignValue.value,
    titleAlign: 'center',
    resizable: true,
    sorter: (row1, row2) =>
        `${row1?.k || ''}`.localeCompare(`${row2?.k || ''}`, undefined, {
            numeric: true,
            sensitivity: 'base',
        }),
    ellipsis: DEFAULT_ELLIPSIS,
    filterOptionValue: filterOption.value,
    className: inEdit.value ? 'clickable wordline' : 'wordline',
    filter: (value, row) => {
        if (isEmpty(value)) {
            return true
        }
        return !!~row.k.indexOf(value.toString())
    },
    render: (row) => {
        if (row.rm === true) {
            return h('s', {}, decodeRedisKey(row.k))
        }
        return decodeRedisKey(row.k)
    },
}))

const valueColumn = createValueColumn({
    resizable: true,
    filterable: false,
    strikethroughRemoved: true,
})

const saveEdit = async (field, value, decode, format) => {
    try {
        const rowIndex = findValueIndexByKey(currentEditRow.key)
        const row = rowIndex >= 0 ? props.value[rowIndex] : null
        if (row == null) {
            throw new Error('row not exists')
        }

        if (isEmpty(field)) {
            field = currentEditRow.key
        }

        const { success, msg } = await browserStore.setHash({
            server: props.name,
            db: props.db,
            key: keyName.value,
            field: row.k,
            newField: field,
            value,
            decode,
            format,
            retDecode: props.decode,
            retFormat: props.format,
            index: rowIndex >= 0 ? [rowIndex] : undefined,
        })
        if (success) {
            currentEditRow.key = field
            currentEditRow.value = value
            $message.success(i18n.t('interface.save_value_succ'))
        } else {
            $message.error(msg)
        }
    } catch (e) {
        $message.error(e.message)
    }
}

const actionColumn = createActionColumn({
    getBindKey: (row) => row.k,
    canRefresh: true,
    onRefresh: async (row) => {
        const { success, msg } = await browserStore.getHashField({
            server: props.name,
            db: props.db,
            key: keyName.value,
            field: row.k,
            decode: props.decode,
            format: props.format,
        })
        if (success) {
            const rowIndex = findValueIndexByKey(row.k)
            if (rowIndex >= 0) {
                delete props.value[rowIndex]['rm']
            }
            $message.success(i18n.t('dialogue.reload_succ'))
        } else {
            // update fail, the key may have been deleted
            $message.error(msg)
            const rowIndex = findValueIndexByKey(row.k)
            if (rowIndex >= 0) {
                props.value[rowIndex]['rm'] = true
            }
        }
    },
    onEdit: (row, index) => startEdit({ no: index + 1, key: row.k, value: row.v }),
    onDelete: async (row) => {
        try {
            const { success, msg } = await browserStore.removeHashField({
                server: props.name,
                db: props.db,
                key: keyName.value,
                field: row.k,
                reload: false,
            })
            if (success) {
                const rowIndex = findValueIndexByKey(row.k)
                if (rowIndex >= 0) {
                    props.value.splice(rowIndex, 1)
                }
                $message.success(i18n.t('dialogue.delete.success', { key: row.k }))
            } else {
                $message.error(msg)
            }
        } catch (e) {
            $message.error(e.message)
        }
    },
})

const columns = computed(() => {
    if (!inEdit.value) {
        return [noColumn.value, fieldColumn.value, valueColumn.value, actionColumn]
    }
    return [noColumn.value, fieldColumn.value]
})

const rowProps = (row, index) => ({
    onClick: () => {
        if (inEdit.value) {
            startEdit({ no: index + 1, key: row.k, value: row.v })
        }
    },
})

defineExpose({ reset })
</script>

<template>
    <content-value-table
        ref="tableViewRef"
        v-model:edit-decode="currentEditRow.decode"
        v-model:edit-format="currentEditRow.format"
        :columns="columns"
        :db="props.db"
        :decode="props.decode"
        :edit-field="currentEditRow.key"
        :edit-field-label="$t('common.field')"
        :edit-value="currentEditRow.value"
        :end="props.end"
        :format="props.format"
        :in-edit="inEdit"
        :key-code="props.keyCode"
        :key-path="props.keyPath"
        :key-type="redisTypes.HASH"
        :length="props.length"
        :loading="props.loading"
        :name="props.name"
        :row-key="(row) => row.k"
        :row-props="rowProps"
        :size="props.size"
        :text-align="props.textAlign"
        :value="props.value"
        @close-edit="resetEdit"
        @filter-change="onFilterChange"
        @loadall="emit('loadall')"
        @loadmore="emit('loadmore')"
        @match="(val) => emit('match', val)"
        @reload="(selDecode, selFormat) => emit('reload', selDecode, selFormat)"
        @save-edit="saveEdit"
        @update:text-align="(val) => emit('update:textAlign', val)">
        <template #toolbar>
            <slot name="toolbar" />
        </template>
    </content-value-table>
</template>
