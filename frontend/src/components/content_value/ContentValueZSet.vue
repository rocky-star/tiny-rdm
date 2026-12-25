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

const noColumn = createNoColumn()

const scoreColumn = computed(() => ({
    key: 'score',
    title: () => i18n.t('common.score'),
    align: textAlignValue.value,
    titleAlign: 'center',
    resizable: true,
    sorter: (row1, row2) => row1.s - row2.s,
    render: (row) => row.ss || row.s,
}))

const valueColumn = createValueColumn({ resizable: true, filterable: true })

const saveEdit = async (field, value, decode, format) => {
    try {
        const score = parseFloat(field)
        const row = props.value[currentEditRow.no - 1]
        if (row == null) {
            throw new Error('row not exists')
        }

        if (isEmpty(value)) {
            value = currentEditRow.value
        }

        const { success, msg } = await browserStore.updateZSetItem({
            server: props.name,
            db: props.db,
            key: keyName.value,
            value: row.v,
            newValue: value,
            score,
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
    getBindKey: (row) => row.v,
    onEdit: (row, index) => startEdit({ no: index + 1, score: row.s, value: row.v }),
    onDelete: async (row) => {
        try {
            const { success, msg } = await browserStore.removeZSetItem({
                server: props.name,
                db: props.db,
                key: keyName.value,
                value: row.v,
            })
            if (success) {
                $message.success(i18n.t('dialogue.delete.success', { key: row.v }))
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
        return [noColumn.value, valueColumn.value, scoreColumn.value, actionColumn]
    }
    return [noColumn.value, valueColumn.value]
})

const rowProps = (row, index) => ({
    onClick: () => {
        if (inEdit.value) {
            startEdit({ no: index + 1, score: row.s, value: row.v })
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
        :edit-field="currentEditRow.score"
        :edit-field-label="$t('common.score')"
        :edit-value="currentEditRow.value"
        :end="props.end"
        :format="props.format"
        :in-edit="inEdit"
        :key-code="props.keyCode"
        :key-path="props.keyPath"
        :key-type="redisTypes.ZSET"
        :length="props.length"
        :loading="props.loading"
        :name="props.name"
        :row-key="(row) => row.v"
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
