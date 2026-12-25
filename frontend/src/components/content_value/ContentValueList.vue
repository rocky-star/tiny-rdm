<script setup>
import { computed } from 'vue'
import { isEmpty } from 'lodash'
import { types as redisTypes } from '@/consts/support_redis_type.js'
import useBrowserStore from 'stores/browser.js'
import ContentValueTable from '@/components/content_value/ContentValueTable.vue'
import {
    collectionValueEmits,
    collectionValueProps,
    useCollectionValue,
} from '@/components/content_value/useCollectionValue.js'

const props = defineProps(collectionValueProps)
const emit = defineEmits(collectionValueEmits)

const browserStore = useBrowserStore()
const {
    i18n,
    tableViewRef,
    keyName,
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

const noColumn = createNoColumn({ getRowNo: (row) => row.index + 1 })
const valueColumn = createValueColumn({ resizable: false, filterable: true })

const saveEdit = async (pos, value, decode, format) => {
    try {
        const index = parseInt(pos) - 1
        const row = props.value[index]
        if (row == null) {
            throw new Error('row not exists')
        }

        if (isEmpty(value)) {
            value = currentEditRow.value
        }

        const { success, msg } = await browserStore.updateListItem({
            server: props.name,
            db: props.db,
            key: keyName.value,
            index: row.index,
            value,
            decode,
            format,
        })
        if (success) {
            $message.success(i18n.t('interface.save_value_succ'))
        } else {
            $message.error(msg)
        }
    } catch (e) {
        $message.error(e.message)
    }
}

const actionColumn = createActionColumn({
    getBindKey: (row) => `#${row.index + 1}`,
    onEdit: (row) => startEdit({ no: row.index + 1, value: row.v }),
    onDelete: async (row) => {
        try {
            const { success, msg } = await browserStore.removeListItem({
                server: props.name,
                db: props.db,
                key: keyName.value,
                index: row.index,
            })
            if (success) {
                $message.success(i18n.t('dialogue.delete.success', { key: `#${row.index + 1}` }))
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
        return [noColumn.value, valueColumn.value, actionColumn]
    }
    return [noColumn.value, valueColumn.value]
})

const rowProps = (row) => ({
    onClick: () => {
        if (inEdit.value) {
            startEdit({ no: row.index + 1, value: row.v })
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
        :edit-field="currentEditRow.no"
        :edit-field-label="$t('common.index')"
        :edit-field-readonly="true"
        :edit-value="currentEditRow.value"
        :end="props.end"
        :format="props.format"
        :in-edit="inEdit"
        :key-code="props.keyCode"
        :key-path="props.keyPath"
        :key-type="redisTypes.LIST"
        :length="props.length"
        :loading="props.loading"
        :name="props.name"
        :row-key="(row) => row.index"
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
