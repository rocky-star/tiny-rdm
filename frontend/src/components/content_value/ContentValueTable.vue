<script setup>
import { computed, ref } from 'vue'
import { NButton, NIcon, useThemeVars } from 'naive-ui'
import { size } from 'lodash'
import useDialogStore from 'stores/dialog.js'
import AddLink from '@/components/icons/AddLink.vue'
import LoadList from '@/components/icons/LoadList.vue'
import LoadAll from '@/components/icons/LoadAll.vue'
import AlignLeft from '@/components/icons/AlignLeft.vue'
import AlignCenter from '@/components/icons/AlignCenter.vue'
import IconButton from '@/components/common/IconButton.vue'
import SwitchButton from '@/components/common/SwitchButton.vue'
import ContentEntryEditor from '@/components/content_value/ContentEntryEditor.vue'
import FormatSelector from '@/components/content_value/FormatSelector.vue'
import ContentSearchInput from '@/components/content_value/ContentSearchInput.vue'
import { formatBytes } from '@/utils/byte_convert.js'
import { decodeTypes, formatTypes } from '@/consts/value_view_type.js'

const themeVars = useThemeVars()
const dialogStore = useDialogStore()

const props = defineProps({
    name: String,
    db: Number,
    keyPath: String,
    keyCode: {
        type: Array,
        default: null,
    },
    keyType: {
        type: String,
        required: true,
    },
    value: {
        type: [String, Array],
        default: () => [],
    },
    size: Number,
    length: Number,
    format: {
        type: String,
        default: formatTypes.RAW,
    },
    decode: {
        type: String,
        default: decodeTypes.NONE,
    },
    end: Boolean,
    loading: Boolean,
    textAlign: Number,
    columns: {
        type: Array,
        required: true,
    },
    rowKey: {
        type: Function,
        required: true,
    },
    rowProps: {
        type: Function,
        default: undefined,
    },
    inEdit: Boolean,
    editField: [String, Number],
    editFieldLabel: String,
    editFieldReadonly: Boolean,
    editValue: [String, Array],
})

const editDecode = defineModel('editDecode', { type: String, default: decodeTypes.NONE })
const editFormat = defineModel('editFormat', { type: String, default: formatTypes.RAW })

const emit = defineEmits([
    'loadmore',
    'loadall',
    'reload',
    'match',
    'update:textAlign',
    'filter-change',
    'save-edit',
    'close-edit',
])

const fullEdit = ref(false)
const searchInputRef = ref(null)

const entries = computed(() => {
    const len = size(props.value)
    return `${len} / ${Math.max(len, props.length)}`
})

const loadProgress = computed(() => {
    const len = size(props.value)
    return (len * 100) / Math.max(len, props.length)
})

const showMemoryUsage = computed(() => {
    return !isNaN(props.size) && props.size > 0
})

const onAddRow = () => {
    dialogStore.openAddFieldsDialog(props.name, props.db, props.keyPath, props.keyCode, props.keyType)
}

const onFilterInput = (val) => {
    emit('filter-change', val)
}

const onMatchInput = (matchVal, filterVal) => {
    emit('filter-change', filterVal)
    emit('match', matchVal)
}

const onUpdateFilter = (filters, sourceColumn) => {
    emit('filter-change', filters[sourceColumn.key])
}

const onFormatChanged = (selDecode, selFormat) => {
    emit('reload', selDecode, selFormat)
}

defineExpose({
    reset: () => {
        searchInputRef.value?.reset()
    },
})
</script>

<template>
    <div class="content-wrapper flex-box-v">
        <slot name="toolbar" />
        <div class="tb2 value-item-part flex-box-h">
            <div class="flex-box-h" style="max-width: 50%">
                <content-search-input
                    ref="searchInputRef"
                    @filter-changed="onFilterInput"
                    @match-changed="onMatchInput" />
            </div>
            <div class="flex-item-expand"></div>
            <switch-button
                :icons="[AlignCenter, AlignLeft]"
                :stroke-width="3.5"
                :t-tooltips="['interface.text_align_center', 'interface.text_align_left']"
                :value="props.textAlign"
                size="medium"
                unselect-stroke-width="3"
                @update:value="(val) => emit('update:textAlign', val)" />
            <n-divider vertical />
            <n-button-group>
                <icon-button
                    :disabled="props.end || props.loading"
                    :icon="LoadList"
                    border
                    size="18"
                    t-tooltip="interface.load_more_entries"
                    @click="emit('loadmore')" />
                <icon-button
                    :disabled="props.end || props.loading"
                    :icon="LoadAll"
                    border
                    size="18"
                    t-tooltip="interface.load_all_entries"
                    @click="emit('loadall')" />
            </n-button-group>
            <n-button :focusable="false" plain @click="onAddRow">
                <template #icon>
                    <n-icon :component="AddLink" size="18" />
                </template>
                {{ $t('interface.add_row') }}
            </n-button>
        </div>
        <!-- loaded progress -->
        <n-progress
            :border-radius="0"
            :color="props.end ? '#0000' : themeVars.primaryColor"
            :height="2"
            :percentage="loadProgress"
            :processing="props.loading"
            :show-indicator="false"
            status="success"
            type="line" />
        <div class="value-wrapper value-item-part flex-box-h flex-item-expand">
            <!-- table -->
            <n-data-table
                :bordered="false"
                :bottom-bordered="false"
                :columns="props.columns"
                :data="props.value"
                :loading="props.loading"
                :row-key="props.rowKey"
                :row-props="props.rowProps"
                :single-column="true"
                :single-line="false"
                class="flex-item-expand"
                flex-height
                size="small"
                striped
                virtual-scroll
                @update:filters="onUpdateFilter" />

            <!-- edit pane -->
            <div
                v-show="props.inEdit"
                :style="{ position: fullEdit ? 'static' : 'relative' }"
                class="entry-editor-container flex-item-expand"
                style="width: 100%">
                <content-entry-editor
                    v-model:decode="editDecode"
                    v-model:format="editFormat"
                    v-model:fullscreen="fullEdit"
                    :field="props.editField"
                    :field-label="props.editFieldLabel"
                    :field-readonly="props.editFieldReadonly"
                    :key-path="props.keyPath"
                    :show="props.inEdit"
                    :value="props.editValue"
                    :value-label="$t('common.value')"
                    class="flex-item-expand"
                    style="width: 100%"
                    @close="emit('close-edit')"
                    @save="(...args) => emit('save-edit', ...args)" />
            </div>
        </div>
        <div class="value-footer flex-box-h">
            <n-text v-if="!isNaN(props.length)">{{ $t('interface.entries') }}: {{ entries }}</n-text>
            <n-divider v-if="showMemoryUsage" vertical />
            <n-text v-if="showMemoryUsage">{{ $t('interface.memory_usage') }}: {{ formatBytes(props.size) }}</n-text>
            <div class="flex-item-expand"></div>
            <format-selector
                v-show="!props.inEdit"
                :decode="props.decode"
                :disabled="props.inEdit"
                :format="props.format"
                @format-changed="onFormatChanged" />
        </div>
    </div>
</template>

<style lang="scss" scoped>
.value-footer {
    border-top: v-bind('themeVars.borderColor') 1px solid;
    background-color: v-bind('themeVars.tableHeaderColor');
}
</style>
