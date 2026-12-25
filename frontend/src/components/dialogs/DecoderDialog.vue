<script setup>
import useDialog from 'stores/dialog.js'
import { computed, reactive, ref, toRaw, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import FileOpenInput from '@/components/common/FileOpenInput.vue'
import Delete from '@/components/icons/Delete.vue'
import Add from '@/components/icons/Add.vue'
import Copy from '@/components/icons/Copy.vue'
import IconButton from '@/components/common/IconButton.vue'
import { cloneDeep, get, isEmpty, trim } from 'lodash'
import usePreferencesStore from 'stores/preferences.js'
import { joinCommand } from '@/utils/decoder_cmd.js'
import Help from '@/components/icons/Help.vue'
import ContentImageViewer from '@/components/content_value/ContentImageViewer.vue'
import { ClipboardSetText } from 'wailsjs/runtime/runtime.js'

const i18n = useI18n()
const editName = ref('')
const decoderForm = reactive({
    name: '',
    enable: true,
    auto: true,
    protocol: 'stdin',
    timeoutSec: 10,
    maxOutputMiB: 64,
    decodePath: '',
    decodeWorkDir: '',
    decodeArgs: [],
    encodePath: '',
    encodeWorkDir: '',
    encodeArgs: [],
})

const testInputBase64 = ref('')
const testing = ref(false)
const testResult = ref(null)
const testError = ref('')

const dialogStore = useDialog()
const prefStore = usePreferencesStore()

const isStdinProtocol = computed(() => decoderForm.protocol === 'stdin')

const protocolOptions = computed(() => [
    { label: i18n.t('dialogue.decoder.protocol_stdin'), value: 'stdin' },
    { label: i18n.t('dialogue.decoder.protocol_argv'), value: 'argv' },
])

watch(
    () => dialogStore.decodeDialogVisible,
    (visible) => {
        if (visible) {
            testResult.value = null
            testError.value = ''
            const name = get(dialogStore.decodeParam, 'name', '')
            if (!isEmpty(name)) {
                editName.value = decoderForm.name = name
                decoderForm.enable = dialogStore.decodeParam.enable !== false
                decoderForm.auto = dialogStore.decodeParam.auto !== false
                decoderForm.protocol = get(dialogStore.decodeParam, 'protocol', 'argv') || 'argv'
                decoderForm.timeoutSec = get(dialogStore.decodeParam, 'timeoutSec', 10) || 10
                decoderForm.maxOutputMiB = get(dialogStore.decodeParam, 'maxOutputMiB', 64) || 64
                decoderForm.decodePath = get(dialogStore.decodeParam, 'decodePath', '')
                decoderForm.decodeWorkDir = get(dialogStore.decodeParam, 'decodeWorkDir', '')
                decoderForm.decodeArgs = cloneDeep(get(dialogStore.decodeParam, 'decodeArgs', []) || [])
                decoderForm.encodePath = get(dialogStore.decodeParam, 'encodePath', '')
                decoderForm.encodeWorkDir = get(dialogStore.decodeParam, 'encodeWorkDir', '')
                decoderForm.encodeArgs = cloneDeep(get(dialogStore.decodeParam, 'encodeArgs', []) || [])
            } else {
                editName.value = ''
                decoderForm.name = ''
                decoderForm.enable = true
                decoderForm.auto = true
                decoderForm.protocol = 'stdin'
                decoderForm.timeoutSec = 10
                decoderForm.maxOutputMiB = 64
                decoderForm.decodePath = ''
                decoderForm.decodeWorkDir = ''
                decoderForm.encodePath = ''
                decoderForm.encodeWorkDir = ''
                decoderForm.decodeArgs = []
                decoderForm.encodeArgs = []
            }
        } else {
            editName.value = ''
            testResult.value = null
            testError.value = ''
        }
    },
)

const decodeCmdPreview = computed(() => {
    return joinCommand(decoderForm.decodePath, decoderForm.decodeArgs, '', decoderForm.protocol)
})

const effectiveEncodePath = computed(() => {
    return trim(decoderForm.encodePath) || trim(decoderForm.decodePath)
})

const encodeCmdPreview = computed(() => {
    return joinCommand(effectiveEncodePath.value, decoderForm.encodeArgs, '', decoderForm.protocol)
})

const buildPayload = () => {
    const raw = cloneDeep(toRaw(decoderForm))
    raw.name = trim(raw.name)
    raw.decodePath = trim(raw.decodePath)
    raw.decodeWorkDir = trim(raw.decodeWorkDir)
    raw.encodePath = trim(raw.encodePath)
    raw.encodeWorkDir = trim(raw.encodeWorkDir)
    return raw
}

const onRunTest = async (mode) => {
    if (!trim(decoderForm.decodePath)) {
        $message.warning(i18n.t('dialogue.decoder.err_decode_path_required'))
        return
    }
    testing.value = true
    testResult.value = null
    testError.value = ''
    try {
        const resp = await prefStore.testCustomDecoder({
            decoder: buildPayload(),
            inputBase64: testInputBase64.value || '',
            mode,
        })
        if (!resp?.success) {
            testError.value = resp?.msg || 'Test failed'
            return
        }
        testResult.value = resp.data
    } catch (e) {
        testError.value = e?.message || String(e)
    } finally {
        testing.value = false
    }
}

const onCopyBase64 = async (val) => {
    if (!val) return
    await ClipboardSetText(val)
    $message.success(i18n.t('interface.copy_succ'))
}

const commitSave = () => {
    const payload = buildPayload()
    if (isEmpty(editName.value)) {
        return prefStore.addCustomDecoder(payload)
    }
    payload.newName = payload.name
    payload.name = editName.value
    return prefStore.updateCustomDecoder(payload)
}

const onAddOrUpdate = () => {
    const cleanName = trim(decoderForm.name)
    if (!cleanName) {
        $message.warning(i18n.t('dialogue.decoder.err_name_required'))
        return false
    }
    if (prefStore.isDecoderNameConflict(cleanName, editName.value)) {
        $message.warning(i18n.t('dialogue.decoder.err_name_duplicate'))
        return false
    }
    if (!trim(decoderForm.decodePath)) {
        $message.warning(i18n.t('dialogue.decoder.err_decode_path_required'))
        return false
    }

    if (isEmpty(editName.value)) {
        // First-time save of a new external decoder prompts current-user permission warning
        $dialog.warning(i18n.t('dialogue.decoder.security_confirm'), () => {
            if (commitSave()) {
                dialogStore.closeDecoderDialog()
            }
        })
        return false
    }

    if (!commitSave()) {
        $message.warning(i18n.t('dialogue.decoder.err_name_duplicate'))
        return false
    }
    return true
}

const onClose = () => {}
</script>

<template>
    <n-modal
        v-model:show="dialogStore.decodeDialogVisible"
        :closable="false"
        :mask-closable="false"
        :negative-button-props="{ focusable: false, size: 'medium' }"
        :negative-text="$t('common.cancel')"
        :positive-button-props="{ focusable: false, size: 'medium' }"
        :positive-text="$t('common.confirm')"
        :show-icon="false"
        :title="editName ? $t('dialogue.decoder.edit_name') : $t('dialogue.decoder.name')"
        close-on-esc
        preset="dialog"
        style="width: 680px"
        transform-origin="center"
        @esc="onClose"
        @positive-click="onAddOrUpdate"
        @negative-click="onClose">
        <n-scrollbar style="max-height: 70vh; padding-right: 8px">
            <n-form :model="decoderForm" :show-require-mark="false" label-align="left" label-placement="top" size="small">
                <n-grid :cols="2" :x-gap="12">
                    <n-form-item-gi :label="$t('dialogue.decoder.decoder_name')" required show-require-mark>
                        <n-input v-model:value="decoderForm.name" />
                    </n-form-item-gi>
                    <n-form-item-gi>
                        <template #label>
                            <n-space :size="5" :wrap-item="false" align="center">
                                <span>{{ $t('dialogue.decoder.protocol') }}</span>
                                <n-tooltip trigger="hover">
                                    <template #trigger>
                                        <n-icon :component="Help" />
                                    </template>
                                    <div class="text-block" style="max-width: 420px">
                                        {{ $t('dialogue.decoder.protocol_help').replace('[', '{').replace(']', '}') }}
                                    </div>
                                </n-tooltip>
                            </n-space>
                        </template>
                        <n-select v-model:value="decoderForm.protocol" :options="protocolOptions" />
                    </n-form-item-gi>
                </n-grid>

                <n-grid :cols="2" :x-gap="12">
                    <n-form-item-gi :label="$t('dialogue.decoder.timeout')">
                        <n-input-number
                            v-model:value="decoderForm.timeoutSec"
                            :max="120"
                            :min="1"
                            style="width: 100%" />
                    </n-form-item-gi>
                    <n-form-item-gi :label="$t('dialogue.decoder.max_output')">
                        <n-input-number
                            v-model:value="decoderForm.maxOutputMiB"
                            :max="512"
                            :min="1"
                            style="width: 100%" />
                    </n-form-item-gi>
                </n-grid>

                <n-tabs type="line">
                    <!-- decode pane -->
                    <n-tab-pane :tab="$t('dialogue.decoder.decoder')" name="decode">
                        <n-form-item required show-require-mark>
                            <template #label>
                                <n-space :size="5" :wrap-item="false" align="center">
                                    <span>{{ $t('dialogue.decoder.decode_path') }}</span>
                                    <n-tooltip trigger="hover">
                                        <template #trigger>
                                            <n-icon :component="Help" />
                                        </template>
                                        <div class="text-block" style="max-width: 500px">
                                            {{ $t('dialogue.decoder.path_help') }}
                                        </div>
                                    </n-tooltip>
                                </n-space>
                            </template>
                            <file-open-input
                                v-model:value="decoderForm.decodePath"
                                :placeholder="$t('dialogue.decoder.decode_path')" />
                        </n-form-item>
                        <n-form-item :label="$t('dialogue.decoder.work_dir')">
                            <file-open-input
                                v-model:value="decoderForm.decodeWorkDir"
                                :placeholder="$t('dialogue.decoder.work_dir_placeholder')"
                                directory />
                        </n-form-item>
                        <n-form-item>
                            <template #label>
                                <n-space :size="5" :wrap-item="false" align="center">
                                    <span>{{ $t('dialogue.decoder.args') }}</span>
                                    <n-tooltip trigger="hover">
                                        <template #trigger>
                                            <n-icon :component="Help" />
                                        </template>
                                        <div class="text-block" style="max-width: 500px">
                                            {{
                                                isStdinProtocol
                                                    ? $t('dialogue.decoder.args_help_stdin')
                                                    : $t('dialogue.decoder.args_help').replace('[', '{').replace(']', '}')
                                            }}
                                        </div>
                                    </n-tooltip>
                                </n-space>
                            </template>
                            <n-dynamic-input v-model:value="decoderForm.decodeArgs" @create="() => ''">
                                <template #action="{ index, create, remove }">
                                    <icon-button :icon="Add" size="18" @click="() => create(index)" />
                                    <icon-button :icon="Delete" size="18" @click="() => remove(index)" />
                                </template>
                            </n-dynamic-input>
                        </n-form-item>
                        <n-card
                            v-if="decodeCmdPreview"
                            content-class="cmd-line"
                            content-style="padding: 8px 10px;"
                            embedded
                            size="small">
                            {{ decodeCmdPreview }}
                        </n-card>
                    </n-tab-pane>

                    <!-- encode pane -->
                    <n-tab-pane :tab="$t('dialogue.decoder.encoder')" name="encode">
                        <n-form-item>
                            <template #label>
                                <n-space :size="5" :wrap-item="false" align="center">
                                    <span>{{ $t('dialogue.decoder.encode_path') }}</span>
                                    <n-tooltip trigger="hover">
                                        <template #trigger>
                                            <n-icon :component="Help" />
                                        </template>
                                        <div class="text-block" style="max-width: 500px">
                                            {{ $t('dialogue.decoder.encode_path_help') }}
                                        </div>
                                    </n-tooltip>
                                </n-space>
                            </template>
                            <file-open-input
                                v-model:value="decoderForm.encodePath"
                                :placeholder="$t('dialogue.decoder.encode_path_placeholder')" />
                        </n-form-item>
                        <n-form-item :label="$t('dialogue.decoder.work_dir')">
                            <file-open-input
                                v-model:value="decoderForm.encodeWorkDir"
                                :placeholder="$t('dialogue.decoder.work_dir_placeholder')"
                                directory />
                        </n-form-item>
                        <n-form-item>
                            <template #label>
                                <n-space :size="5" :wrap-item="false" align="center">
                                    <span>{{ $t('dialogue.decoder.args') }}</span>
                                    <n-tooltip trigger="hover">
                                        <template #trigger>
                                            <n-icon :component="Help" />
                                        </template>
                                        <div class="text-block" style="max-width: 500px">
                                            {{
                                                isStdinProtocol
                                                    ? $t('dialogue.decoder.args_help_stdin')
                                                    : $t('dialogue.decoder.args_help').replace('[', '{').replace(']', '}')
                                            }}
                                        </div>
                                    </n-tooltip>
                                </n-space>
                            </template>
                            <n-dynamic-input v-model:value="decoderForm.encodeArgs" @create="() => ''">
                                <template #action="{ index, create, remove }">
                                    <icon-button :icon="Add" size="18" @click="() => create(index)" />
                                    <icon-button :icon="Delete" size="18" @click="() => remove(index)" />
                                </template>
                            </n-dynamic-input>
                        </n-form-item>
                        <n-card
                            v-if="encodeCmdPreview"
                            content-class="cmd-line"
                            content-style="padding: 8px 10px;"
                            embedded
                            size="small">
                            {{ encodeCmdPreview }}
                        </n-card>
                    </n-tab-pane>
                </n-tabs>

                <n-form-item :show-feedback="false" style="margin-top: 8px">
                    <n-space :size="16" align="center">
                        <n-checkbox v-model:checked="decoderForm.enable" :label="$t('dialogue.decoder.enable')" />
                        <n-space :size="4" align="center">
                            <n-checkbox v-model:checked="decoderForm.auto" :label="$t('dialogue.decoder.auto')" />
                            <n-tooltip trigger="hover">
                                <template #trigger>
                                    <n-icon :component="Help" />
                                </template>
                                <div class="text-block" style="max-width: 420px">
                                    {{ $t('dialogue.decoder.auto_help') }}
                                </div>
                            </n-tooltip>
                        </n-space>
                    </n-space>
                </n-form-item>

                <!-- Pre-save test panel -->
                <n-divider style="margin: 12px 0 8px">{{ $t('dialogue.decoder.test_section') }}</n-divider>
                <n-space vertical :size="8">
                    <n-input
                        v-model:value="testInputBase64"
                        :placeholder="$t('dialogue.decoder.test_input_placeholder')"
                        :rows="2"
                        class="mono-input"
                        type="textarea" />
                    <n-space :size="8">
                        <n-button
                            :disabled="testing || !decoderForm.decodePath"
                            :loading="testing"
                            secondary
                            size="small"
                            @click="onRunTest('decode')">
                            {{ $t('dialogue.decoder.test_decode') }}
                        </n-button>
                        <n-button
                            :disabled="testing || !decoderForm.decodePath"
                            :loading="testing"
                            secondary
                            size="small"
                            @click="onRunTest('roundtrip')">
                            {{ $t('dialogue.decoder.test_roundtrip') }}
                        </n-button>
                    </n-space>

                    <n-alert v-if="testError" :show-icon="true" type="error">
                        {{ testError }}
                    </n-alert>

                    <n-card v-if="testResult" embedded size="small" content-style="padding: 8px 10px;">
                        <n-space vertical :size="6">
                            <!-- Decode result -->
                            <div class="test-step">
                                <n-space :size="8" align="center">
                                    <n-tag :type="testResult.decode?.ok ? 'success' : 'error'" size="small">
                                        Decode: {{ testResult.decode?.ok ? 'OK' : 'FAIL' }}
                                    </n-tag>
                                    <n-tag v-if="testResult.decode?.mimeType" size="small" type="info">
                                        MIME: {{ testResult.decode.mimeType }}
                                    </n-tag>
                                    <span class="test-meta">
                                        {{ $t('dialogue.decoder.test_exit_code') }}: {{ testResult.decode?.exitCode }} ·
                                        {{ testResult.decode?.durationMs }} ms
                                    </span>
                                </n-space>
                                <div v-if="testResult.decode?.errMsg" class="test-err">
                                    {{ testResult.decode.errMsg }}
                                </div>
                                <div v-if="testResult.decode?.ok" class="test-field">
                                    <n-space :size="4" align="center">
                                        <span class="test-label">{{ $t('dialogue.decoder.test_output_b64') }}:</span>
                                        <icon-button
                                            v-if="testResult.decode?.outputBase64"
                                            :icon="Copy"
                                            size="14"
                                            @click="onCopyBase64(testResult.decode.outputBase64)" />
                                    </n-space>
                                    <pre class="test-pre">{{ testResult.decode.outputBase64 || '(empty)' }}</pre>
                                </div>
                                <div v-if="testResult.decode?.ok && testResult.decode?.imageDataUri" class="test-field">
                                    <content-image-viewer
                                        :mime="testResult.decode.mimeType"
                                        :size="testResult.decode.decodedSize"
                                        :src="testResult.decode.imageDataUri"
                                        compact />
                                </div>
                                <div v-else-if="testResult.decode?.ok && testResult.decode?.outputText" class="test-field">
                                    <span class="test-label">{{ $t('dialogue.decoder.test_output_text') }}:</span>
                                    <pre class="test-pre">{{ testResult.decode.outputText.slice(0, 1024) }}</pre>
                                </div>
                                <div v-if="testResult.decode?.stderr" class="test-field">
                                    <span class="test-label">{{ $t('dialogue.decoder.test_stderr') }}:</span>
                                    <pre class="test-pre test-err">{{ testResult.decode.stderr }}</pre>
                                </div>
                            </div>

                            <!-- Encode result (roundtrip) -->
                            <div v-if="testResult.encode" class="test-step">
                                <n-divider style="margin: 4px 0" />
                                <n-space :size="8" align="center">
                                    <n-tag :type="testResult.encode?.ok ? 'success' : 'error'" size="small">
                                        Encode: {{ testResult.encode?.ok ? 'OK' : 'FAIL' }}
                                    </n-tag>
                                    <span class="test-meta">
                                        {{ $t('dialogue.decoder.test_exit_code') }}: {{ testResult.encode?.exitCode }} ·
                                        {{ testResult.encode?.durationMs }} ms
                                    </span>
                                </n-space>
                                <div v-if="testResult.encode?.errMsg" class="test-err">
                                    {{ testResult.encode.errMsg }}
                                </div>
                                <div v-if="testResult.encode?.ok" class="test-field">
                                    <n-tag :type="testResult.matched ? 'success' : 'warning'" size="small">
                                        {{
                                            testResult.matched
                                                ? $t('dialogue.decoder.test_roundtrip_matched')
                                                : $t('dialogue.decoder.test_roundtrip_mismatch')
                                        }}
                                    </n-tag>
                                    <n-space :size="4" align="center" style="margin-top: 4px">
                                        <span class="test-label">{{ $t('dialogue.decoder.test_output_b64') }}:</span>
                                        <icon-button
                                            v-if="testResult.encode?.outputBase64"
                                            :icon="Copy"
                                            size="14"
                                            @click="onCopyBase64(testResult.encode.outputBase64)" />
                                    </n-space>
                                    <pre class="test-pre">{{ testResult.encode.outputBase64 || '(empty)' }}</pre>
                                </div>
                                <div v-if="testResult.encode?.stderr" class="test-field">
                                    <span class="test-label">{{ $t('dialogue.decoder.test_stderr') }}:</span>
                                    <pre class="test-pre test-err">{{ testResult.encode.stderr }}</pre>
                                </div>
                            </div>
                        </n-space>
                    </n-card>
                </n-space>
            </n-form>
        </n-scrollbar>
    </n-modal>
</template>

<style lang="scss" scoped>
@use '@/styles/content';

.mono-input :deep(textarea) {
    font-family: monospace;
    font-size: 12px;
}

.test-step {
    font-size: 12px;
}

.test-meta {
    opacity: 0.75;
    font-size: 12px;
}

.test-label {
    opacity: 0.8;
    font-size: 12px;
}

.test-pre {
    margin: 2px 0 0;
    padding: 4px 6px;
    border-radius: 4px;
    background: rgba(128, 128, 128, 0.1);
    font-family: monospace;
    font-size: 12px;
    white-space: pre-wrap;
    word-break: break-all;
    max-height: 120px;
    overflow: auto;
}

.test-err {
    color: #d03050;
}
</style>
