<script setup>
import { computed, h, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import useDialog from 'stores/dialog'
import usePreferencesStore from 'stores/preferences.js'
import { find, map, sortBy } from 'lodash'
import { typesIconStyle } from '@/consts/support_redis_type.js'
import Help from '@/components/icons/Help.vue'
import Delete from '@/components/icons/Delete.vue'
import IconButton from '@/components/common/IconButton.vue'
import { NButton, NEllipsis, NIcon, NSpace, NSwitch, NTag, NTooltip } from 'naive-ui'
import Edit from '@/components/icons/Edit.vue'
import Down from '@/components/icons/Down.vue'
import Up from '@/components/icons/Up.vue'
import AddLink from '@/components/icons/AddLink.vue'
import { BrowserOpenURL } from 'wailsjs/runtime/runtime.js'

const prefStore = usePreferencesStore()

const prevPreferences = ref({})
const tab = ref('general')
const dialogStore = useDialog()
const i18n = useI18n()
const loading = ref(false)

const initPreferences = async () => {
    try {
        loading.value = true
        tab.value = dialogStore.preferencesTag || 'general'
        await prefStore.loadPreferences()
        if (!prefStore.buildInDecoder || prefStore.buildInDecoder.length === 0) {
            await prefStore.loadBuildInDecoder()
        }
        prevPreferences.value = {
            general: prefStore.general,
            editor: prefStore.editor,
            cli: prefStore.cli,
            decoder: prefStore.decoder,
            decoderRules: prefStore.decoderRules,
        }
    } finally {
        loading.value = false
    }
}

watchEffect(() => {
    if (dialogStore.preferencesDialogVisible) {
        initPreferences()
    }
})

const keyOptions = computed(() => {
    const opts = map(typesIconStyle, (v) => ({
        value: v,
        label: 'preferences.general.key_icon_style' + v,
    }))
    return sortBy(opts, (o) => o.value)
})

const dragDecoderIndex = ref(-1)
const dragOverDecoderIndex = ref(-1)

const decoderList = computed(() => {
    const list = []
    for (const d of prefStore.unifiedDecoders || []) {
        list.push({
            name: d.name,
            builtin: !!d.builtin,
            available: d.available !== false,
            enable: d.enable !== false,
            auto: d.auto !== false,
        })
    }
    return list
})

const decoderRowProps = (row, index) => {
    return {
        draggable: true,
        class: [
            'decoder-draggable-row',
            dragDecoderIndex.value === index ? 'is-dragging' : '',
            dragOverDecoderIndex.value === index && dragDecoderIndex.value !== index ? 'is-drag-over' : '',
        ].join(' '),
        onDragstart: (e) => {
            dragDecoderIndex.value = index
            if (e.dataTransfer) {
                e.dataTransfer.effectAllowed = 'move'
                e.dataTransfer.setData('text/plain', String(index))
            }
        },
        onDragover: (e) => {
            e.preventDefault()
            if (e.dataTransfer) {
                e.dataTransfer.dropEffect = 'move'
            }
            if (dragOverDecoderIndex.value !== index) {
                dragOverDecoderIndex.value = index
            }
        },
        onDragleave: () => {
            if (dragOverDecoderIndex.value === index) {
                dragOverDecoderIndex.value = -1
            }
        },
        onDrop: (e) => {
            e.preventDefault()
            const from = dragDecoderIndex.value
            dragDecoderIndex.value = -1
            dragOverDecoderIndex.value = -1
            if (from !== -1 && from !== index) {
                prefStore.moveDecoderRule(from, index)
            }
        },
        onDragend: () => {
            dragDecoderIndex.value = -1
            dragOverDecoderIndex.value = -1
        },
    }
}

const decoderColumns = computed(() => {
    const total = decoderList.value.length
    return [
        {
            key: 'name',
            title: () => i18n.t('preferences.decoder.decoder_name'),
            align: 'left',
            titleAlign: 'left',
            render: ({ name, builtin, available }) => {
                const dragHandle = h(
                    'svg',
                    {
                        class: 'drag-handle',
                        width: 10,
                        height: 14,
                        viewBox: '0 0 10 14',
                        fill: 'currentColor',
                    },
                    [
                        h('circle', { cx: 3, cy: 3, r: 1.15 }),
                        h('circle', { cx: 7, cy: 3, r: 1.15 }),
                        h('circle', { cx: 3, cy: 7, r: 1.15 }),
                        h('circle', { cx: 7, cy: 7, r: 1.15 }),
                        h('circle', { cx: 3, cy: 11, r: 1.15 }),
                        h('circle', { cx: 7, cy: 11, r: 1.15 }),
                    ],
                )
                const children = [
                    dragHandle,
                    h(NEllipsis, { style: 'font-weight: 500' }, { default: () => name }),
                ]
                if (builtin && !available) {
                    children.push(
                        h(
                            NTooltip,
                            { trigger: 'hover' },
                            {
                                default: () => i18n.t('preferences.decoder.unavailable_tip'),
                                trigger: () =>
                                    h(
                                        NTag,
                                        { size: 'tiny', bordered: false, type: 'warning' },
                                        { default: () => i18n.t('preferences.decoder.unavailable') },
                                    ),
                            },
                        ),
                    )
                }
                return h(NSpace, { align: 'center', size: 8, wrap: false, wrapItem: false }, () => children)
            },
        },
        {
            key: 'enable',
            title: () => i18n.t('preferences.decoder.enable'),
            width: 80,
            align: 'center',
            titleAlign: 'center',
            render: ({ name, enable, available }) => {
                return h(NSwitch, {
                    size: 'small',
                    value: enable && available,
                    disabled: !available,
                    onUpdateValue: (val) => {
                        prefStore.updateDecoderRuleFlags(name, { enable: val })
                    },
                })
            },
        },
        {
            key: 'auto',
            title: () => i18n.t('preferences.decoder.auto'),
            width: 90,
            align: 'center',
            titleAlign: 'center',
            render: ({ name, auto, enable, available }) => {
                return h(NSwitch, {
                    size: 'small',
                    value: auto && available,
                    disabled: !enable || !available,
                    onUpdateValue: (val) => {
                        prefStore.updateDecoderRuleFlags(name, { auto: val })
                    },
                })
            },
        },
        {
            key: 'action',
            title: () => i18n.t('interface.action'),
            width: 132,
            align: 'left',
            titleAlign: 'left',
            render: ({ name, builtin }, index) => {
                const buttons = [
                    h(IconButton, {
                        icon: Up,
                        disabled: index <= 0,
                        tTooltip: 'preferences.decoder.move_up',
                        onClick: () => {
                            prefStore.moveDecoderRule(index, index - 1)
                        },
                    }),
                    h(IconButton, {
                        icon: Down,
                        disabled: index >= total - 1,
                        tTooltip: 'preferences.decoder.move_down',
                        onClick: () => {
                            prefStore.moveDecoderRule(index, index + 1)
                        },
                    }),
                ]
                if (!builtin) {
                    buttons.push(
                        h(IconButton, {
                            icon: Edit,
                            tTooltip: 'interface.edit_row',
                            onClick: () => {
                                const decoders = prefStore.decoder || []
                                const decoder = find(decoders, { name })
                                if (!decoder) return
                                dialogStore.openDecoderDialog({
                                    name: decoder.name,
                                    enable: decoder.enable !== false,
                                    auto: decoder.auto !== false,
                                    protocol: decoder.protocol || 'argv',
                                    timeoutSec: decoder.timeoutSec || 10,
                                    maxOutputMiB: decoder.maxOutputMiB || 64,
                                    decodePath: decoder.decodePath || '',
                                    decodeWorkDir: decoder.decodeWorkDir || '',
                                    decodeArgs: decoder.decodeArgs || [],
                                    encodePath: decoder.encodePath || '',
                                    encodeWorkDir: decoder.encodeWorkDir || '',
                                    encodeArgs: decoder.encodeArgs || [],
                                })
                            },
                        }),
                        h(IconButton, {
                            icon: Delete,
                            tTooltip: 'interface.delete_row',
                            onClick: () => {
                                prefStore.removeCustomDecoder(name)
                            },
                        }),
                    )
                }
                return h(NSpace, { wrapItem: false, wrap: false, justify: 'start', size: 4 }, () => buttons)
            },
        },
    ]
})

const onOpenPrivacy = () => {
    let helpUrl = ''
    switch (prefStore.currentLanguage) {
        case 'zh':
            helpUrl = 'https://tinyrdm.com/zh/guide/privacy.html'
            break
        default:
            helpUrl = 'https://tinyrdm.com/guide/privacy.html'
            break
    }
    BrowserOpenURL(helpUrl)
}

const openDecodeHelp = () => {
    let helpUrl = ''
    switch (prefStore.currentLanguage) {
        case 'zh':
            helpUrl = 'https://tinyrdm.com/zh/guide/custom-decoder.html'
            break
        default:
            helpUrl = 'https://tinyrdm.com/guide/custom-decoder.html'
            break
    }
    BrowserOpenURL(helpUrl)
}

const onSavePreferences = async () => {
    const success = await prefStore.savePreferences()
    if (success) {
        // $message.success(i18n.t('dialogue.handle_succ'))
        dialogStore.closePreferencesDialog()
    }
}

const onClose = () => {
    // restore to old preferences
    prefStore.resetToLastPreferences()
    dialogStore.closePreferencesDialog()
}
</script>

<template>
    <n-modal
        v-model:show="dialogStore.preferencesDialogVisible"
        :auto-focus="false"
        :closable="false"
        :mask-closable="false"
        :show-icon="false"
        :title="$t('preferences.name')"
        close-on-esc
        preset="dialog"
        style="width: 640px"
        transform-origin="center"
        @esc="onClose">
        <!-- FIXME: set loading will slow down appear animation of dialog in linux -->
        <!-- <n-spin :show="loading"> -->
        <n-tabs
            v-model:value="tab"
            animated
            pane-style="min-height: 300px"
            placement="left"
            tab-style="justify-content: right; font-weight: 420;"
            type="line">
            <!-- general pane -->
            <n-tab-pane :tab="$t('preferences.general.name')" display-directive="show" name="general">
                <n-form :disabled="loading" :model="prefStore.general" :show-require-mark="false" label-placement="top">
                    <n-grid :x-gap="10">
                        <n-form-item-gi :label="$t('preferences.general.theme')" :span="24" required>
                            <n-radio-group v-model:value="prefStore.general.theme" name="theme" size="medium">
                                <n-radio-button
                                    v-for="opt in prefStore.themeOption"
                                    :key="opt.value"
                                    :value="opt.value">
                                    {{ $t(opt.label) }}
                                </n-radio-button>
                            </n-radio-group>
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.language')" :span="24" required>
                            <n-select
                                v-model:value="prefStore.general.language"
                                :options="prefStore.langOption"
                                :render-label="({ label, value }) => (value === 'auto' ? $t(label) : label)"
                                filterable />
                        </n-form-item-gi>
                        <n-form-item-gi :span="24" required>
                            <template #label>
                                {{ $t('preferences.general.font') }}
                                <n-tooltip trigger="hover">
                                    <template #trigger>
                                        <n-icon :component="Help" />
                                    </template>
                                    <div class="text-block">
                                        {{ $t('preferences.font_tip') }}
                                    </div>
                                </n-tooltip>
                            </template>
                            <n-select
                                v-model:value="prefStore.general.fontFamily"
                                :options="prefStore.fontOption"
                                :placeholder="$t('preferences.general.font_tip')"
                                :render-label="({ label, value }) => (value === '' ? $t(label) : label)"
                                filterable
                                multiple
                                tag />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.font_size')" :span="24">
                            <n-input-number v-model:value="prefStore.general.fontSize" :max="65535" :min="1" />
                        </n-form-item-gi>
                        <n-form-item-gi :span="12">
                            <template #label>
                                {{ $t('preferences.general.scan_size') }}
                                <n-tooltip trigger="hover">
                                    <template #trigger>
                                        <n-icon :component="Help" />
                                    </template>
                                    <div class="text-block">
                                        {{ $t('preferences.general.scan_size_tip') }}
                                    </div>
                                </n-tooltip>
                            </template>
                            <n-input-number
                                v-model:value="prefStore.general.scanSize"
                                :min="1"
                                :show-button="false"
                                style="width: 100%" />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.key_icon_style')" :span="12">
                            <n-select
                                v-model:value="prefStore.general.keyIconStyle"
                                :options="keyOptions"
                                :render-label="({ label }) => $t(label)" />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.update')" :span="24">
                            <n-checkbox v-model:checked="prefStore.general.checkUpdate">
                                {{ $t('preferences.general.auto_check_update') }}
                            </n-checkbox>
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.privacy')" :span="24">
                            <n-checkbox v-model:checked="prefStore.general.allowTrack">
                                {{ $t('preferences.general.allow_track') }}
                                <n-button style="text-decoration: underline" text type="primary" @click="onOpenPrivacy">
                                    {{ $t('preferences.general.privacy') }}
                                </n-button>
                            </n-checkbox>
                        </n-form-item-gi>
                    </n-grid>
                </n-form>
            </n-tab-pane>

            <!-- editor pane -->
            <n-tab-pane :tab="$t('preferences.editor.name')" display-directive="show" name="editor">
                <n-form :disabled="loading" :model="prefStore.editor" :show-require-mark="false" label-placement="top">
                    <n-grid :x-gap="10">
                        <n-form-item-gi :span="24" required>
                            <template #label>
                                {{ $t('preferences.general.font') }}
                                <n-tooltip trigger="hover">
                                    <template #trigger>
                                        <n-icon :component="Help" />
                                    </template>
                                    <div class="text-block">
                                        {{ $t('preferences.font_tip') }}
                                    </div>
                                </n-tooltip>
                            </template>
                            <n-select
                                v-model:value="prefStore.editor.fontFamily"
                                :options="prefStore.fontOption"
                                :placeholder="$t('preferences.general.font_tip')"
                                :render-label="({ label, value }) => value || $t(label)"
                                filterable
                                multiple
                                tag />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.font_size')" :span="24">
                            <n-input-number v-model:value="prefStore.editor.fontSize" :max="65535" :min="1" />
                        </n-form-item-gi>
                        <n-form-item-gi :show-feedback="false" :show-label="false" :span="24">
                            <n-checkbox v-model:checked="prefStore.editor.showLineNum">
                                {{ $t('preferences.editor.show_linenum') }}
                            </n-checkbox>
                        </n-form-item-gi>
                        <n-form-item-gi :show-feedback="false" :show-label="false" :span="24">
                            <n-checkbox v-model:checked="prefStore.editor.showFolding">
                                {{ $t('preferences.editor.show_folding') }}
                            </n-checkbox>
                        </n-form-item-gi>
                        <n-form-item-gi :show-feedback="false" :show-label="false" :span="24">
                            <n-checkbox v-model:checked="prefStore.editor.dropText">
                                {{ $t('preferences.editor.drop_text') }}
                            </n-checkbox>
                        </n-form-item-gi>
                        <n-form-item-gi :show-feedback="false" :show-label="false" :span="24">
                            <n-checkbox v-model:checked="prefStore.editor.links">
                                {{ $t('preferences.editor.links') }}
                            </n-checkbox>
                        </n-form-item-gi>
                    </n-grid>
                </n-form>
            </n-tab-pane>

            <!-- cli pane -->
            <n-tab-pane :tab="$t('preferences.cli.name')" display-directive="show" name="cli">
                <n-form :disabled="loading" :model="prefStore.cli" :show-require-mark="false" label-placement="top">
                    <n-grid :x-gap="10">
                        <n-form-item-gi :span="24" required>
                            <template #label>
                                {{ $t('preferences.general.font') }}
                                <n-tooltip trigger="hover">
                                    <template #trigger>
                                        <n-icon :component="Help" />
                                    </template>
                                    <div class="text-block">
                                        {{ $t('preferences.font_tip') }}
                                    </div>
                                </n-tooltip>
                            </template>
                            <n-select
                                v-model:value="prefStore.cli.fontFamily"
                                :options="prefStore.fontOption"
                                :placeholder="$t('preferences.general.font_tip')"
                                :render-label="({ label, value }) => value || $t(label)"
                                filterable
                                multiple
                                tag />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.general.font_size')" :span="24">
                            <n-input-number v-model:value="prefStore.cli.fontSize" :max="65535" :min="1" />
                        </n-form-item-gi>
                        <n-form-item-gi :label="$t('preferences.cli.cursor_style')" :span="24">
                            <n-radio-group v-model:value="prefStore.cli.cursorStyle" name="theme" size="medium">
                                <n-radio-button
                                    v-for="opt in prefStore.cliCursorStyleOption"
                                    :key="opt.value"
                                    :value="opt.value">
                                    {{ $t(opt.label) }}
                                </n-radio-button>
                            </n-radio-group>
                        </n-form-item-gi>
                    </n-grid>
                </n-form>
            </n-tab-pane>

            <!-- custom decoder pane -->
            <n-tab-pane :tab="$t('preferences.decoder.name')" display-directive="show:lazy" name="decoder">
                <n-space vertical>
                    <n-space justify="space-between">
                        <n-button @click="dialogStore.openDecoderDialog()">
                            <template #icon>
                                <n-icon :component="AddLink" size="18" />
                            </template>
                            {{ $t('preferences.decoder.new') }}
                        </n-button>
                        <n-button @click="openDecodeHelp">
                            <template #icon>
                                <n-icon :component="Help" size="18" />
                            </template>
                            {{ $t('preferences.decoder.help') }}
                        </n-button>
                    </n-space>
                    <div class="decoder-order-tip">{{ $t('preferences.decoder.order_tip') }}</div>
                    <n-data-table
                        :columns="decoderColumns"
                        :data="decoderList"
                        :row-key="(row) => row.name"
                        :row-props="decoderRowProps"
                        :single-line="false"
                        max-height="340px" />
                </n-space>
            </n-tab-pane>
        </n-tabs>
        <!-- </n-spin> -->

        <template #action>
            <div class="flex-item-expand">
                <n-button :disabled="loading" @click="prefStore.restorePreferences">
                    {{ $t('preferences.restore_defaults') }}
                </n-button>
            </div>
            <div class="flex-item n-dialog__action">
                <n-button :disabled="loading" @click="onClose">{{ $t('common.cancel') }}</n-button>
                <n-button :disabled="loading" type="primary" @click="onSavePreferences">
                    {{ $t('common.save') }}
                </n-button>
            </div>
        </template>
    </n-modal>
</template>

<style lang="scss" scoped>
.inline-form-item {
    padding-right: 10px;
}

.decoder-order-tip {
    font-size: 12px;
    opacity: 0.7;
}

:deep(.decoder-draggable-row) {
    cursor: grab;
}

:deep(.decoder-draggable-row.is-dragging) {
    opacity: 0.45;
}

:deep(.decoder-draggable-row.is-drag-over td) {
    box-shadow: inset 0 2px 0 #18a058;
}

:deep(.drag-handle) {
    display: inline-block;
    flex-shrink: 0;
    opacity: 0.45;
    user-select: none;
}
</style>
